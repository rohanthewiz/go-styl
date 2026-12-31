package parser

import (
	"strings"
	"unicode"
)

// Stylus accepts both the indentation syntax and a CSS-like brace/semicolon
// syntax. The rest of the parser is indentation-based, so when a source uses
// braces we normalize it into the equivalent indented form up front
// (bracesToIndent) and feed that to the existing line-tree builder. The
// indentation itself is handed over as a number per line, not as blanks.
//
// Interpolation (`{expr}`) shares the brace character with block delimiters. They
// are told apart structurally: an interpolation brace is glued (no space) to an
// identifier on its left or right and holds an expression, whereas a block brace
// stands alone or holds declarations (`.a{color:red}`). An `{expr}` that stands
// alone is interpolation where a block can't be (`{a} {b} {`, see isLoneInterp).
// This means a stand-alone `{expr}` in value position (e.g. `width {x}`) is not
// supported in brace syntax — use the bare variable (`width x`) instead. So is a
// glued block of one bare call (`.a{clearfix()}`), which reads as interpolation;
// write `.a {clearfix()}`.

// usesBraces reports whether src contains a block-delimiting `{...}` (as opposed
// to only interpolation), in which case it should be normalized before parsing.
func usesBraces(src string) bool {
	runes := []rune(src)
	found := false
	scanStructural(runes, scanHandlers{
		block: func(open, close int) bool {
			// A block's body spans lines or carries a declaration separator.
			// One in a string isn't: `{'a:hover'}`.
			blank := true
			for i := open + 1; i < close && !found; i++ {
				switch c := runes[i]; c {
				case '"', '\'':
					i = skipString(runes, i) - 1
					blank = false
				case '\n', ';', ':':
					found = true
				default:
					blank = blank && isSpace(c)
				}
			}
			found = found || blank || isDefBrace(runes, open, close)
			return found // stop early once we know
		},
	})
	return found
}

// bracesToIndent rewrites brace/semicolon source into indentation form: each block
// `{` opens an indented child block, `}` closes it, and `;` (and newlines)
// separate statements. Interpolation braces and string/comment contents are
// preserved verbatim; comments are dropped (the line-tree builder strips them
// anyway).
//
// Statements are emitted on their original source line (padding with blank
// lines as needed) so that comment attachment, which keys on line numbers,
// still lines up. Only statements sharing a source line (one-liner blocks)
// drift downward; the positions they report come from the returned position
// table instead (see "Source positions" below), so errors and source maps
// stay exact even for those.
//
// Mixed files. Stylus lets one file use both syntaxes — an indented mixin whose
// body contains brace blocks, or a brace block followed by indented rules — so
// the output depth of a statement comes from one of two places:
//
//   - Inside braces, structure is the braces': a statement sits one level below
//     the header of the innermost open `{`, whatever its source indentation.
//   - Outside all braces, structure is the source indentation, resolved with the
//     same pop-until-shallower stack the line-tree builder uses (indentStack).
//
// For example:
//
//	m()                 depth 0  (indentation)
//	  .a {              depth 1  (indentation) ── opens brace, base = 1
//	    color: red;     depth 2  (brace: base + 1)
//	    .b { x: 1 }     depth 2, its body 3
//	  }                 closes; `.a` is now a closed braced header
//	  .d                depth 1  (indentation)
//	    color blue      depth 2
//
// A header whose block was braced never adopts indentation children: a later
// line indented deeper than it becomes its sibling. This keeps pure brace files
// (where indentation is cosmetic) behaving exactly as before, e.g. a stray
// indent after `}` does not nest the next rule inside the closed one.
//
// The output's lines. The text has no indentation. The second result has an
// entry for each line of it, with the statement's depth and its position in the
// source:
//
//	source                 text      depth  position
//	.a { x: 1; y: 2 }      .a          0      1:1
//	                       x: 1        1      1:6
//	                       y: 2        1      1:12
//
// The depth is apart from the text because its blanks would be most of the text
// where blocks nest deep: a megabyte of short statements in 250 blocks came to
// 85 MB, and each step after this one copies the text (N-089).
//
// The position is there because a one-line block spreads over several output
// lines, so an output line's number doesn't say where the statement sits in the
// source. buildTree copies it onto each line, and it is what statement and value
// positions (errors, source maps) report. The statement text itself is copied
// verbatim (only comments are dropped), so an offset into it is an offset from
// that column.
//
// A line that no statement begins on has the zero outLine: a padding line, or the
// rest of a statement with a newline in it, inside the parentheses of an
// interpolation or in a string that isn't closed on its line. The latter keeps the
// indentation it has in the source.
func bracesToIndent(src string) (string, []outLine) {
	runes := []rune(src)
	var lines []outLine
	var out strings.Builder
	var lineBuf strings.Builder
	srcLine := 1 // source line currently being scanned
	bufLine := 1 // source line where the buffered statement began
	hasContent := false

	// braceDepths holds the output depth of the header of each open `{`,
	// innermost last. Empty means we are outside all braces.
	var braceDepths []int

	// indentStack is the indentation ancestry for statements outside braces.
	// braced marks a header whose `{…}` block has been opened: it can have
	// siblings at deeper indentation but never indentation children.
	type indentEntry struct {
		indent, depth int
		braced        bool
	}
	var indentStack []indentEntry

	// Per-statement facts captured when its first non-space character arrives.
	scanAt := 0             // rune index of the run being buffered (the `at` hook)
	bufCol := 0             // 1-based source column where the buffered statement began
	bufIndent := 0          // source indentation width of the buffered statement
	bufAtLineStart := false // statement begins its source line (vs after `;`/`}`)
	lineFlushed := false    // something was already emitted/consumed on this line

	empty := false     // the innermost open `{` has had no statement yet
	lastDepth := 0     // output depth of the most recently emitted statement
	lastStmt := ""     // text of the most recently emitted statement
	lastIndented := -1 // indentStack index of the last statement placed by indentation

	// depthOf decides the output depth of the buffered statement s.
	depthOf := func(s string) int {
		if len(braceDepths) > 0 {
			lastIndented = -1
			return braceDepths[len(braceDepths)-1] + 1
		}
		// Outside braces. A statement that shares a line with a previous one
		// (`a; b`, `} .b {`) is its sibling; so is the line after a selector
		// that ends in a comma (a multi-line selector group).
		if !bufAtLineStart {
			lastIndented = -1
			return lastDepth
		}
		if strings.HasSuffix(lastStmt, ",") {
			// Continuation of a selector group: the group's first line keeps
			// the indentStack entry (lastIndented), so a `{` after the group
			// marks that entry braced.
			return lastDepth
		}
		for len(indentStack) > 0 && indentStack[len(indentStack)-1].indent >= bufIndent {
			indentStack = indentStack[:len(indentStack)-1]
		}
		depth := 0
		if n := len(indentStack); n > 0 {
			top := indentStack[n-1]
			if top.braced {
				depth = top.depth // sibling of a closed braced header
			} else {
				depth = top.depth + 1
			}
		}
		indentStack = append(indentStack, indentEntry{indent: bufIndent, depth: depth})
		lastIndented = len(indentStack) - 1
		return depth
	}

	// colOf returns the 1-based column of runes[at]. Statements arrive in
	// source order, so it scans forward from where the last call stopped,
	// tracking the latest line start; counting back from each statement
	// instead would be quadratic on a long single-line (minified) file.
	lineStart, scannedTo := 0, 0
	colOf := func(at int) int {
		for ; scannedTo < at; scannedTo++ {
			if runes[scannedTo] == '\n' {
				lineStart = scannedTo + 1
			}
		}
		return at - lineStart + 1
	}

	flush := func() {
		s := strings.TrimSpace(lineBuf.String())
		lineBuf.Reset()
		hasContent = false
		if s == "" {
			return
		}
		depth := depthOf(s)
		// lines grows with the text, so the statement lands on line
		// len(lines)+1. Pad up to the line it has in the source.
		for len(lines)+1 < bufLine {
			out.WriteByte('\n')
			lines = append(lines, outLine{})
		}
		lines = append(lines, outLine{srcPos: srcPos{line: bufLine, col: bufCol}, depth: depth})
		out.WriteString(s)
		out.WriteByte('\n')
		for range strings.Count(s, "\n") {
			lines = append(lines, outLine{})
		}
		lastDepth, lastStmt = depth, s
		lineFlushed = true
		empty = false
	}

	buffer := func(s string) {
		if !hasContent && strings.TrimSpace(s) != "" {
			hasContent = true
			bufLine = srcLine
			// The run starts at scanAt; skip any leading blanks in it.
			// Measuring against the original runes (not lineBuf) keeps
			// comments dropped earlier on the line in the column.
			bufCol = colOf(scanAt + len([]rune(s)) - len([]rune(strings.TrimLeft(s, " \t"))))
			bufAtLineStart = !lineFlushed
			// lineBuf holds only this line's leading whitespace so far.
			bufIndent, _ = splitIndent(lineBuf.String() + "x")
		}
		lineBuf.WriteString(s)
		srcLine += strings.Count(s, "\n")
	}

	scanStructural(runes, scanHandlers{
		at:     func(i int) { scanAt = i },
		text:   buffer,
		interp: buffer,
		open: func() {
			// The buffered text is the block header (selector/at-rule). When it
			// is empty (`{` on its own line) the header is the previous statement.
			flush()
			if len(braceDepths) == 0 && lastIndented >= 0 && lastIndented < len(indentStack) {
				indentStack[lastIndented].braced = true
			}
			braceDepths = append(braceDepths, lastDepth)
			lineFlushed = true
			empty = true
		},
		close: func() {
			flush()
			if empty && len(braceDepths) > 0 {
				// `.a {}`: an empty statement keeps the header a block line.
				// (expandSemicolons drops it from the body.)
				lineBuf.WriteString(";")
				bufLine, bufCol, bufAtLineStart = srcLine, 0, false
				flush()
			}
			empty = false
			if n := len(braceDepths); n > 0 {
				// The closed block's header becomes the reference point for a
				// statement that follows on the same line (`} .next {`).
				lastDepth = braceDepths[n-1]
				braceDepths = braceDepths[:n-1]
			}
			lastStmt = ""
			lastIndented = -1
			lineFlushed = true
		},
		semi: func() { flush() },
		newline: func() {
			flush()
			srcLine++
			lineFlushed = false
		},
		skip: func(n int) { srcLine += n },
	})
	flush()
	return out.String(), lines
}

// outLine describes a line of the text that bracesToIndent returns.
type outLine struct {
	srcPos     // of the statement that begins on the line, zero if none does
	depth  int // how many blocks it is in
}

// indent returns the indentation width that stands for the line's depth. Two
// columns a level is what a sheet usually has. It matters where a comment, which
// has the indentation of the source, is compared to a line (see
// commentAttacher.place).
func (l outLine) indent() int { return 2 * l.depth }

// scanHandlers receives structural events from scanStructural. Any handler may be
// nil. block is only used by usesBraces to classify (and short-circuit on) a
// candidate block brace; returning true stops the scan.
type scanHandlers struct {
	text   func(string) // run of ordinary characters (and strings) to copy
	interp func(string) // an interpolation `{...}` group, copied verbatim
	// at, when set, is told the rune index in the scanned source where the
	// next text or interp run begins, just before that handler runs. It
	// lets bracesToIndent recover the source column of each statement it
	// re-emits (the text handlers carry no position of their own).
	at      func(i int)
	open    func()    // a block-opening brace
	close   func()    // a block-closing brace
	semi    func()    // a top-level ';'
	newline func()    // a source newline
	skip    func(int) // newlines consumed silently (inside skipped comments)
	block   func(int, int) bool
}

// scanStructural walks runes outside of strings and comments, classifying braces
// as interpolation vs block delimiters and reporting structural events. Comments
// are skipped (dropped). String literals are passed through via the text handler.
func scanStructural(runes []rune, h scanHandlers) {
	n := len(runes)
	emitText := func(at int, s string) {
		if h.text != nil && s != "" {
			if h.at != nil {
				h.at(at)
			}
			h.text(s)
		}
	}

	// stmt.parens is the ( ) nesting depth on the current line. A `;` inside
	// parentheses is text, not a statement end, so an unquoted data URI
	// (`url(data:image/png;base64,…)`) survives. The depth resets at each
	// newline and block brace, so an unbalanced `(` can only swallow the
	// `;` of its own line.
	var stmt statement

	for i := 0; i < n; i++ {
		c := runes[i]
		switch {
		case c == '(':
			stmt.paren(c)
			emitText(i, "(") // a constant, as string(c) would allocate

		case c == ')':
			stmt.paren(c)
			emitText(i, ")")

		case c == '"' || c == '\'':
			// String literal: copy verbatim, honoring escapes.
			j := i + 1
			for j < n {
				if runes[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				if runes[j] == c {
					j++
					break
				}
				j++
			}
			emitText(i, string(runes[i:j]))
			i = j - 1

		case c == '/' && i+1 < n && runes[i+1] == '*':
			j := i + 2
			for j+1 < n && !(runes[j] == '*' && runes[j+1] == '/') {
				j++
			}
			if h.skip != nil {
				nl := 0
				for k := i; k <= j+1 && k < n; k++ {
					if runes[k] == '\n' {
						nl++
					}
				}
				if nl > 0 {
					h.skip(nl)
				}
			}
			i = j + 1 // skip past "*/"

		case c == '/' && i+1 < n && runes[i+1] == '/' &&
			(i == 0 || isSpace(runes[i-1]) || runes[i-1] == '\n'):
			for i+1 < n && runes[i+1] != '\n' {
				i++
			}

		case c == '{':
			// Interpolation, object literals (`x = {a: 1}`), code literals
			// (`x = @block {…}`) and `{name}` slots are copied verbatim;
			// only a block brace is structure.
			end := matchRuneBrace(runes, i)
			if isCodeBrace(runes, i) {
				end = matchObjectBrace(runes, i) // its strings may hold braces
			}
			if end >= 0 &&
				(isInterpBrace(runes, i, end) || isLoneInterp(runes, i, end) || stmt.opensObject(runes, i) ||
					isCodeBrace(runes, i) || isSlotBrace(runes, i, end)) {
				if h.interp != nil {
					if h.at != nil {
						h.at(i)
					}
					h.interp(string(runes[i : end+1]))
				}
				i = end
			} else {
				if h.block != nil {
					if stop := h.block(i, braceEnd(runes, end)); stop {
						return
					}
				}
				stmt.begin(i + 1)
				if h.open != nil {
					h.open()
				}
			}

		case c == '}':
			stmt.begin(i + 1)
			if h.close != nil {
				h.close()
			}

		case c == ';' && stmt.parens > 0:
			emitText(i, ";")

		case c == ';':
			stmt.begin(i + 1)
			if h.semi != nil {
				h.semi()
			}

		case c == '\n':
			stmt.begin(i + 1)
			if h.newline != nil {
				h.newline()
			}

		default:
			emitText(i, string(c))
		}
	}
}

// isSlotBrace reports whether the `{…}` spanning [open,close] is the slot of a
// block (`{block}`, `{theme.card}`) rather than a block of one bare word: it
// holds a name with no blanks and stands alone in its statement.
func isSlotBrace(runes []rune, open, close int) bool {
	if close == open+1 {
		return false
	}
	for _, c := range runes[open+1 : close] {
		if !isGlue(c) && c != '.' && c != '[' && c != ']' || c == '}' {
			return false
		}
	}
	edge := func(i, step int) bool {
		for ; i >= 0 && i < len(runes); i += step {
			switch runes[i] {
			case ' ', '\t', '\r':
			case '\n', ';':
				return true
			case '{':
				return step < 0
			case '}':
				return true
			default:
				return false
			}
		}
		return true
	}
	return edge(open-1, -1) && edge(close+1, 1)
}

// braceEnd returns end if non-negative, else the slice length (used so usesBraces
// can examine a block body even when the matching brace is missing).
func braceEnd(runes []rune, end int) int {
	if end >= 0 {
		return end
	}
	return len(runes)
}

// matchRuneBrace returns the index of the '}' matching the '{' at open, or -1.
func matchRuneBrace(runes []rune, open int) int {
	depth := 0
	for i := open; i < len(runes); i++ {
		switch runes[i] {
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

// isInterpBrace reports whether the `{...}` spanning [open,close] is an
// interpolation group rather than a block delimiter: it is glued (no whitespace)
// to an identifier-like character on its left or immediately after its close.
func isInterpBrace(runes []rune, open, close int) bool {
	if holdsDeclarations(runes[open+1:close]) || isDefBrace(runes, open, close) {
		return false
	}
	if open > 0 && isGlue(runes[open-1]) {
		return true
	}
	// A ':' after it makes it a property's name or takes a pseudo-class:
	// `{prop}: 1px`, `{sel}:hover`.
	return close+1 < len(runes) && (isGlue(runes[close+1]) || runes[close+1] == ':')
}

// isLoneInterp reports whether the `{…}` spanning [open,close] is interpolation
// although blanks set it apart from the rest of its line. It holds an
// expression, and stands where a block can't:
//
//	{a} {b} {           before another `{`
//	{sel}, .c {         at the start of a statement that goes on after it, or
//	.d, {sel} > .c {    before a comma or combinator
//	{i * 10 + '%'}      alone on its line, over an indented body
//	  top i
//
// `body {form} li {` stays ambiguous, as `.a {clearfix()} .b {` has a block
// there, and is read as one.
func isLoneInterp(runes []rune, open, close int) bool {
	if holdsDeclarations(runes[open+1 : close]) {
		return false
	}
	// No statement starts with a string, so `{'foo' + i}` can't be a block.
	for _, c := range runes[open+1 : close] {
		if !isSpace(c) {
			if c == '"' || c == '\'' {
				return true
			}
			break
		}
	}
	// The nearest characters around it on the line, 0 at either end.
	near := func(i, step int) rune {
		for ; i >= 0 && i < len(runes) && runes[i] != '\n'; i += step {
			if !isSpace(runes[i]) {
				return runes[i]
			}
		}
		return 0
	}
	before, after := near(open-1, -1), near(close+1, 1)
	starts := before == 0 || strings.ContainsRune(";{}", before)
	switch {
	case after == '{', strings.ContainsRune(",>+~", after) && after != 0:
		return true
	case starts && after != 0:
		return !strings.ContainsRune(";}", after)
	case before == 0:
		// Over a deeper line it is a selector. A header with its braces on the
		// next line has nothing below them: `.a` over `{ clearfix() }`.
		return indentAfter(runes, close) > lineIndent(runes, open)
	case after == 0 && lineStartsWith(runes, open, '@'):
		// `@keyframes {name}` over its indented body.
		return indentAfter(runes, close) > lineIndent(runes, open)
	}
	return false
}

// lineStartsWith reports whether c is the first character, after indentation,
// of the line that runes[at] is on.
func lineStartsWith(runes []rune, at int, c rune) bool {
	first := at
	for i := at; i >= 0 && runes[i] != '\n'; i-- {
		if !isSpace(runes[i]) {
			first = i
		}
	}
	return runes[first] == c
}

// lineIndent returns the indentation width of the line that runes[at] is on.
func lineIndent(runes []rune, at int) int {
	for at > 0 && runes[at-1] != '\n' {
		at--
	}
	end := at
	for end < len(runes) && isSpace(runes[end]) {
		end++
	}
	width, _ := splitIndent(string(runes[at:end]) + "x")
	return width
}

// indentAfter returns the indentation width of the first line below runes[at]
// that isn't blank, or -1.
func indentAfter(runes []rune, at int) int {
	for i := at; i < len(runes); i++ {
		if runes[i] != '\n' {
			continue
		}
		j := i + 1
		for j < len(runes) && isSpace(runes[j]) {
			j++
		}
		if j < len(runes) && runes[j] != '\n' {
			return lineIndent(runes, j)
		}
	}
	return -1
}

// isDefBrace reports whether the `{…}` spanning [open,close] is the body of a
// function written on one line, `big(n){ n > 100 }`. Its header is all there is
// in front of it, and nothing follows it.
func isDefBrace(runes []rune, open, close int) bool {
	// What follows comes first. It is cheap, and leaves one brace of a line at most
	// for which to look back over the line.
	for i := close + 1; i < len(runes) && runes[i] != '\n'; i++ {
		if !isSpace(runes[i]) {
			return false
		}
	}
	start := open
	for start > 0 && runes[start-1] != '\n' {
		start--
	}
	head := strings.TrimSpace(string(runes[start:open]))
	name, args, ok := strings.Cut(head, "(")
	return ok && isPlainWord(name) && strings.HasSuffix(args, ")") && !strings.ContainsAny(args, "({")
}

// holdsDeclarations reports whether the text between a pair of braces is a
// block's body: empty, or with a statement separator, a declaration's colon or
// another block outside strings and brackets. The colon of `a ? b : c` belongs to its
// `?`.
func holdsDeclarations(body []rune) bool {
	depth, ternaries := 0, 0
	blank := true
	for i := 0; i < len(body); i++ {
		c := body[i]
		blank = blank && isSpace(c)
		switch {
		case c == '"' || c == '\'':
			i = skipString(body, i) - 1
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case depth > 0:
		case c == '{':
			return true // a rule nested in the block
		case c == ';' || c == '\n':
			return true
		case c == '?' && (i+1 >= len(body) || body[i+1] != '='):
			ternaries++
		case c == ':':
			if ternaries == 0 {
				return true
			}
			ternaries--
		}
	}
	return blank
}

// isGlue reports whether c can be part of an interpolated identifier/selector
// adjacent to a brace.
func isGlue(c rune) bool {
	return unicode.IsLetter(c) || unicode.IsDigit(c) ||
		c == '_' || c == '-' || c == '$' || c == '%' || c == ')' || c == '}'
}
