package eval

import (
	"fmt"
	"strings"
)

// Selector references: ways for a nested selector to name an enclosing one
// other than its direct parent.
//
//	.a                    &       .a .b .c     the parent
//	  .b                  ../     .a .b        one level above the parent's child
//	    .c                ../../  .a           and so on
//	      ../ .x          ~/      .a           the outermost
//	        …             /       (nothing)    the root
//	                      ^[0]    .a           level 0, counted from the outside
//	                      ^[-1]   .a .b        counted from the inside
//	                      ^[1..2] .b .c        the selectors written at levels 1 to 2
//
// The first three only count at the start of a selector, `&` and `^[…]`
// anywhere. `\&` and `\^` are the characters themselves.
//
// combineSelectors works on the parents' compiled selectors, one level at a
// time, which is all `&` needs. The others look at the levels in between, so a
// selector that has one is compiled from the whole stack here, as Stylus
// compiles all of them.

// hasSelectorRef reports whether sel has a reference that combineSelectors
// doesn't handle.
func hasSelectorRef(sel string) bool {
	return strings.HasPrefix(sel, "/") && !strings.HasPrefix(sel, "/deep") ||
		strings.HasPrefix(sel, "../") || strings.HasPrefix(sel, "~/") ||
		strings.Contains(sel, "^[") || strings.Contains(sel, `\&`) || strings.Contains(sel, `\^`)
}

func anySelectorRef(sels []string) bool {
	for _, s := range sels {
		if hasSelectorRef(s) {
			return true
		}
	}
	return false
}

// nestSelectors compiles the selectors written at a new level (selfs) below the
// levels of stack, whose compiled selectors are parents.
//
// Each parent goes into each selector, once for every `&` in it. In a sandbox the
// text is measured before it is made, as a few levels of `&&` are enough to fill
// the memory.
func (ev *evaluator) nestSelectors(stack [][]string, parents, selfs []string, pretty bool) ([]string, error) {
	if anySelectorRef(selfs) {
		return ev.compileStack(append(stack[:len(stack):len(stack)], selfs), pretty)
	}
	if ev.opts.Sandbox != nil {
		size, parentSize := 0, textSize(parents)
		for _, s := range selfs {
			size += len(s)*len(parents) + max(1, strings.Count(s, "&"))*parentSize
		}
		if err := ev.roomFor(size); err != nil {
			return nil, err
		}
	}
	return combineSelectors(parents, selfs, pretty), nil
}

// textSize is the length of all of texts together.
func textSize(texts []string) int {
	n := 0
	for _, s := range texts {
		n += len(s)
	}
	return n
}

// selPath is one way through the levels: the selector picked at each, as
// written, and what each came to.
type selPath struct{ written, compiled []string }

func (p selPath) last() string {
	if len(p.compiled) == 0 {
		return ""
	}
	return p.compiled[len(p.compiled)-1]
}

// compileStack compiles nested selector lists from the outside in. A reference
// to a level that isn't there drops the selector, as in Stylus.
func (ev *evaluator) compileStack(levels [][]string, pretty bool) ([]string, error) {
	paths := []selPath{{}}
	size := 0
	for _, level := range levels {
		// The new level varies slowest, as in combineSelectors.
		next := make([]selPath, 0, len(level)*len(paths))
		for _, sel := range level {
			for _, p := range paths {
				written := append(p.written[:len(p.written):len(p.written)], sel)
				if ev.opts.Sandbox != nil {
					// A reference puts in what a level came to, and a range what is
					// written at several, so none is longer than all of them.
					refs := 1 + strings.Count(sel, "&") + strings.Count(sel, "^[")
					if err := ev.roomFor(size + len(sel) + refs*(textSize(p.compiled)+textSize(p.written))); err != nil {
						return nil, err
					}
				}
				full, ok := p.nest(sel, written, pretty)
				if !ok {
					full = ""
				}
				size += len(full)
				next = append(next, selPath{written, append(p.compiled[:len(p.compiled):len(p.compiled)], full)})
			}
		}
		if len(next) > maxSelectors {
			return nil, fmt.Errorf("combined selector count exceeds %d — runaway selector nesting?", maxSelectors)
		}
		paths = next
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if s := p.last(); s != "" {
			out = append(out, s)
		}
	}
	return uniqueStrings(out), nil
}

// nest compiles sel below the path. ok is false when it refers to a level that
// doesn't exist.
func (p selPath) nest(sel string, written []string, pretty bool) (string, bool) {
	parent := p.last()
	if !hasSelectorRef(sel) {
		if parent == "" {
			if out := combineSelectors(nil, []string{sel}, pretty); len(out) == 1 {
				return out[0], true
			}
			return "", false
		}
		return combine(parent, sel, pretty), true
	}
	text, nested, ok := p.resolve(sel, written, false)
	if !ok {
		return "", false
	}
	if nested && parent != "" {
		text = parent + " " + text
	}
	return strings.TrimSpace(text), true
}

// resolve replaces the references in sel. nested is whether the result still
// goes below the parent. With raw set, references give nothing: that is how the
// pieces of a range are joined, each one's `&` standing for the piece before
// it.
func (p selPath) resolve(sel string, written []string, raw bool) (text string, nested, ok bool) {
	var b strings.Builder
	nested = true
	rest := sel
	level := func(i int) bool {
		if i < 0 || i >= len(p.compiled) || p.compiled[i] == "" {
			return false
		}
		b.WriteString(p.compiled[i])
		return true
	}

	switch {
	case strings.HasPrefix(rest, "/") && !strings.HasPrefix(rest, "/deep"):
		nested, rest = false, rest[1:]
	case strings.HasPrefix(rest, "~/"):
		nested, rest = false, rest[2:]
		if !level(0) {
			return "", false, false
		}
	case strings.HasPrefix(rest, "../"):
		nested = false
		up := 1
		for strings.HasPrefix(rest, "../") {
			rest = rest[3:]
			up++
		}
		if !raw && !level(len(p.compiled)-up) {
			return "", false, false
		}
	}

	for rest != "" {
		switch {
		case strings.HasPrefix(rest, `\&`), strings.HasPrefix(rest, `\^`):
			b.WriteByte(rest[1])
			rest = rest[2:]
		case rest[0] == '&':
			nested, rest = false, rest[1:]
			if !raw {
				b.WriteString(p.last())
			}
		case strings.HasPrefix(rest, "^["):
			from, to, isRange, n := parseLevels(rest)
			if n == 0 {
				b.WriteString("^[")
				rest = rest[2:]
				continue
			}
			nested, rest = false, rest[n:]
			if !isRange {
				if from < 0 {
					from += len(p.compiled) - 1
				}
				if !level(from) {
					return "", false, false
				}
				continue
			}
			joined, ok := p.joinLevels(from, to, written)
			if !ok {
				return "", false, false
			}
			b.WriteString(joined)
		default:
			b.WriteByte(rest[0])
			rest = rest[1:]
		}
	}
	return strings.TrimRight(b.String(), " "), nested, true
}

// joinLevels joins the selectors written at levels from to to.
func (p selPath) joinLevels(from, to int, written []string) (string, bool) {
	n := len(written)
	if from < 0 {
		from += n - 1
	}
	if to < 0 {
		to += n - 1
	}
	if from > to {
		from, to = to, from
	}
	if from < 0 || to >= n-1 { // the last one is the selector being compiled
		return "", false
	}
	var b strings.Builder
	for _, sel := range written[from : to+1] {
		text, nested, ok := p.resolve(sel, written, true)
		if !ok {
			return "", false
		}
		if nested {
			b.WriteByte(' ')
		}
		b.WriteString(text)
	}
	s := strings.TrimSpace(b.String())
	return s, s != ""
}

// parseLevels reads `^[n]` or `^[a..b]` at the start of s. n is its length, 0
// when s has something else.
func parseLevels(s string) (from, to int, isRange bool, n int) {
	i := 2
	blanks := func() {
		for i < len(s) && s[i] == ' ' {
			i++
		}
	}
	number := func() (int, bool) {
		start, v, neg := i, 0, false
		if i < len(s) && s[i] == '-' {
			neg = true
			i++
		}
		digits := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' && i-digits < 6 {
			v = v*10 + int(s[i]-'0')
			i++
		}
		if neg {
			v = -v
		}
		return v, i > digits && i > start
	}
	blanks()
	from, ok := number()
	if !ok {
		return 0, 0, false, 0
	}
	if strings.HasPrefix(s[i:], "..") {
		i += 2
		isRange = true
		if to, ok = number(); !ok {
			return 0, 0, false, 0
		}
	}
	blanks()
	if i >= len(s) || s[i] != ']' {
		return 0, 0, false, 0
	}
	return from, to, isRange, i + 1
}

// unescapeSelector turns a doubled backslash into a single one, as Stylus
// does: its lexer drops one backslash of every escape, so `.w-1\\/2` is how a
// Stylus sheet writes the class w-1/2. A single one is kept too (`.w-1\/2`);
// Stylus drops it, which breaks the selector. Strings and attribute tests are
// left as written, except that a comma in a string loses its backslash
// (`[a='\,']`). It has no meaning in CSS, and Stylus sheets have it because a
// bare comma there used to end the selector.
func unescapeSelector(sel string) string {
	if !strings.Contains(sel, `\\`) && !strings.Contains(sel, `\,`) {
		return sel
	}
	var b strings.Builder
	var quote byte
	depth := 0
	for i := 0; i < len(sel); i++ {
		c := sel[i]
		switch {
		case quote != 0:
			if c == '\\' && i+1 < len(sel) {
				i++
				if sel[i] != ',' {
					b.WriteByte(c)
				}
				c = sel[i]
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[':
			depth++
		case c == ']':
			depth--
		case c == '\\' && depth == 0 && i+1 < len(sel) && sel[i+1] == '\\':
			i++
		}
		b.WriteByte(c)
	}
	return b.String()
}
