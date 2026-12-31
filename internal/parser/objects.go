package parser

import (
	"regexp"
	"slices"
	"strings"
)

// Object literals share the `{` character with block braces and
// interpolation, so two parser stages need to recognize them before any
// expression is lexed:
//
//   - joinObjectLiterals folds a multi-line literal onto its first line, so
//     the indentation tree sees one statement:
//
//     theme = {                      theme = {, bg: #fff,, fg: #333, }
//     bg: #fff,              →      (blank)
//     fg: #333                      (blank)
//     }                             (blank)
//
//     Each newline inside the literal becomes ", " (the object parser skips
//     empty entries, so lines that already end in a comma are fine), and the
//     removed newlines are re-emitted after the statement's line so later
//     line numbers don't shift.
//
//   - the brace-syntax scanner (scanStructural) treats a literal's braces as
//     text rather than a block.
//
// An object literal is recognized by what precedes its `{` in the statement:
// an assignment (`x = {`, `x ?= {`), an argument position (`f({` or
// `f(a, {`), or `return {`. No block brace or interpolation can follow those,
// since a selector never ends in `=`, `(` or `,` right before its block, and an
// interpolation after `=`/`(`/`,` is glued (`[a={v}]`, `:not({s})`), holds no
// newline and isn't touched by the fold.
//
// One can also be a later item of a value: `c = 1 {z: 1}`, `f(a {z: 1})`. The text
// right before it says nothing then, so that depends on the statement it is in
// (statement.laterObject).

// joinObjectLiterals folds each multi-line object literal onto one line.
// Sources without an object opener followed by a newline are returned as-is.
func joinObjectLiterals(src string) string {
	if !strings.Contains(src, "{") {
		return src
	}
	// Comments are removed first, so a `// note` inside a literal can't
	// swallow the rest of the folded line. stripComments keeps line structure
	// and the parser drops every comment anyway, so this changes nothing else.
	runes := []rune(stripComments(src))
	// Code literals first: their newlines become markers, so the ones left in
	// an object around them separate its pairs.
	runes, changed := foldCode(runes)
	var b strings.Builder
	pending := 0 // newlines removed from the current line, re-emitted at its end
	brackets := 0
	var stmt statement

	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch {
		case c == '"' || c == '\'':
			j := skipString(runes, i)
			b.WriteString(string(runes[i:j]))
			i = j - 1
			continue
		case c == '[':
			brackets++
		case c == ']':
			if brackets > 0 {
				brackets--
			}
		case c == '(' || c == ')':
			stmt.paren(c)
		case c == '\n':
			b.WriteRune('\n')
			b.WriteString(strings.Repeat("\n", pending))
			pending, brackets = 0, 0
			stmt.begin(i + 1)
			continue
		case c == '{' && brackets == 0 && stmt.opensObject(runes, i):
			end := matchObjectBrace(runes, i)
			if end < 0 {
				break
			}
			// All of it is copied here, so that the statement is still the same
			// one after it.
			body := string(runes[i : end+1])
			if n := strings.Count(body, "\n"); n > 0 {
				body = foldLines(body)
				pending += n
				changed = true
			}
			b.WriteString(body)
			i = end
			continue
		case c == '{' || c == '}' || c == ';' && stmt.parens == 0:
			stmt.begin(i + 1)
		}
		b.WriteRune(c)
	}
	b.WriteString(strings.Repeat("\n", pending))
	if !changed {
		return src
	}
	return b.String()
}

// foldLines joins a literal's lines with ", ", dropping each line's
// indentation.
func foldLines(body string) string {
	lines := strings.Split(body, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.Join(lines, ", ")
}

// statement is where a forward scan is: what it knows of the statement around the
// cursor, which tells whether a `{` there begins an object. The scans go over
// strings and comments, so that none of their characters count.
//
// Everything is about the statement and not the line it is on. Minified CSS is one
// long line, and looking back over all of it for every `{` took minutes for a large
// file.
type statement struct {
	start  int  // index of its first character
	parens int  // open parentheses, on this line
	value  int8 // whether it goes on with a value: 1 or -1, 0 when not looked at yet
}

// begin moves on to the statement that starts at index at.
func (s *statement) begin(at int) { *s = statement{start: at} }

// paren counts a parenthesis.
func (s *statement) paren(c rune) {
	if c == '(' {
		s.parens++
	} else if s.parens > 0 {
		s.parens--
	}
}

// opensObject reports whether the `{` at open begins an object literal.
func (s *statement) opensObject(runes []rune, open int) bool {
	return objectOpener(runes[s.start:open]) || s.laterObject(runes, open)
}

// objectOpener reports whether the text before a `{` in its statement (prefix)
// places the brace in value position: after `=`, `(` or `,`, after the `?` or
// `:` of a ternary, or after the `return` keyword.
func objectOpener(prefix []rune) bool {
	end := len(prefix)
	for end > 0 && isSpace(prefix[end-1]) {
		end--
	}
	if end == 0 {
		return false
	}
	switch prefix[end-1] {
	case '=', '(', ',', '?':
		return true
	case ':':
		// The second branch of a ternary, not `prop: {`.
		return slices.Contains(prefix, '?')
	case 'n':
		return startsWithReturn(prefix[:end]) && end-indentation(prefix) == len("return")
	}
	return false
}

// indentation is the number of blanks that text starts with.
func indentation(text []rune) int {
	n := 0
	for n < len(text) && isSpace(text[n]) {
		n++
	}
	return n
}

func startsWithReturn(stmt []rune) bool {
	stmt = stmt[indentation(stmt):]
	const word = "return"
	if len(stmt) < len(word) {
		return false
	}
	for i, c := range word {
		if stmt[i] != c {
			return false
		}
	}
	return true
}

// valueStatement matches the start of a statement that goes on with a value: an
// assignment to a variable, a key or an item, or a return.
//
//	c = 1 {        theme.sizes[0] ?= a {        return 1 {
var valueStatement = regexp.MustCompile(`^\s*(?:return\s|[\p{L}\p{N}_$-]+(?:\.[\p{L}\p{N}_$-]+|\[[^\]]*\])*\s*[-+*/%?:]?=[^=])`)

// laterObject reports whether the `{` at open begins an object literal that isn't
// the first item of its value. A block can't begin in a statement that goes on with
// a value, nor inside parentheses. The object has to stand apart from what is before
// it, as interpolation is glued to it (`c = a-{b}`).
func (s *statement) laterObject(runes []rune, open int) bool {
	if open == 0 || !isSpace(runes[open-1]) {
		return false
	}
	if s.parens > 0 {
		// Unless the parenthesis was never closed, as in `.a:not(.b { top: 0 }`.
		// Then nothing follows on the line.
		for i := matchObjectBrace(runes, open) + 1; i > 0 && i < len(runes) && runes[i] != '\n'; i++ {
			if !isSpace(runes[i]) {
				return true
			}
		}
		return false
	}
	if s.value == 0 {
		s.value = -1
		// Nearly every `{` is that of a block, with neither of these before it.
		stmt := runes[s.start:open]
		if (slices.Contains(stmt, '=') || startsWithReturn(stmt)) && valueStatement.MatchString(string(stmt)) {
			s.value = 1
		}
	}
	// A code literal has a block after its `@(…)` or `@block`.
	return s.value > 0 && !isCodeBrace(runes, open)
}

// matchObjectBrace returns the index of the '}' closing the '{' at open,
// skipping string literals, or -1.
func matchObjectBrace(runes []rune, open int) int {
	depth := 0
	for i := open; i < len(runes); i++ {
		switch runes[i] {
		case '"', '\'':
			i = skipString(runes, i) - 1
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// skipString returns the index just past the string literal starting at i
// (escapes honored; an unterminated string runs to the end of its line).
func skipString(runes []rune, i int) int {
	q := runes[i]
	j := i + 1
	for j < len(runes) && runes[j] != '\n' {
		if runes[j] == '\\' && j+1 < len(runes) {
			j += 2
			continue
		}
		if runes[j] == q {
			return j + 1
		}
		j++
	}
	return j
}
