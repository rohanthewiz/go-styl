// Package parser turns Stylus source into an AST. It first builds an indentation
// line-tree (comments stripped), then classifies each line as a ruleset,
// declaration, or assignment. Selectors are kept as raw strings; only values and
// conditions are tokenized and parsed as expressions (see expr.go).
package parser

import (
	"bytes"
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/diag"
	"github.com/rohanthewiz/go-styl/internal/lexer"
	"github.com/rohanthewiz/go-styl/internal/token"
)

const tabWidth = 4

// line is a node in the indentation tree.
type line struct {
	text   string // content with leading indentation and comments removed
	indent int    // indentation width (tabs expanded to tabWidth)
	lineNo int    // 1-based source line number
	// srcLine and srcCol are the 1-based source position of text's first
	// character, the position every statement parsed from the line
	// reports. They differ from lineNo and indent+1 in two cases: indent
	// is a width (a tab counts to the next multiple of tabWidth) where
	// srcCol counts characters, and in brace syntax the line is a
	// re-indented rewrite whose true position comes from bracesToIndent
	// (a one-line block's statements land on later output lines).
	srcLine, srcCol int
	children        []*line

	// inFunc marks a line of a function or mixin body, outside any ruleset
	// nested in it (see enterFunc). There `a + b` is an expression, the
	// function's implicit return value.
	inFunc bool

	// emptyBody marks a selector whose body is nothing but comments, so it is
	// an empty rule. Without this it would be read as the first line of a
	// selector group and join the next rule.
	emptyBody bool

	// Comments attached to the line (ParseWithComments only): lead ones
	// become statements before the line's own statement, trail ones after
	// it. Comments never enter the tree as lines of their own, so they
	// can't turn a leaf into a block or split an if/else chain.
	lead, trail []srcComment
}

// enterFunc marks the lines of a definition's body as function code, including
// those inside its conditions and loops.
func enterFunc(body []*line) {
	for _, ln := range body {
		ln.inFunc = true
		if len(ln.children) == 0 {
			continue
		}
		for _, kw := range []string{"if", "unless", "else", "for"} {
			if wordPrefix(ln.text, kw) {
				enterFunc(ln.children)
				break
			}
		}
	}
}

// Parse parses Stylus source into a Stylesheet AST. Comments are dropped.
func Parse(src string) (*ast.Stylesheet, error) {
	return parse(src, false)
}

// ParseWithComments is Parse keeping comments as *ast.Comment statements
// (see ast.Comment for where each one lands). The migration uses it; the
// evaluator treats a Comment as a no-op.
func ParseWithComments(src string) (*ast.Stylesheet, error) {
	return parse(src, true)
}

// ParseForOutput is Parse, or ParseWithComments when the source has a comment
// that belongs in the CSS: any `/* … */` in expanded output, only `/*! … */`
// (a license header) in compressed. Keeping comments costs a second scan, so a
// sheet without such a comment doesn't pay for it.
func ParseForOutput(src string, pretty bool) (*ast.Stylesheet, error) {
	mark := "/*!"
	if pretty {
		mark = "/*"
	}
	return parse(src, strings.Contains(src, mark))
}

func parse(src string, withComments bool) (*ast.Stylesheet, error) {
	// A byte order mark isn't part of the first selector.
	src = strings.TrimPrefix(src, "\ufeff")
	if line, col := tooDeep(src); line > 0 {
		return nil, nestingError(line, col)
	}

	// Comments are positioned against the source as written. The two
	// rewrites below keep every statement on its source line (except the
	// statements of a one-line brace block), so those positions still
	// match the lines buildTree sees.
	var comments []srcComment
	if withComments {
		comments = scanComments(src)
	}

	root, err := parseTree(src, comments)
	if err != nil {
		return nil, err
	}

	stmts, err := parseBlock(root.children)
	if err != nil {
		return nil, err
	}
	// Comments in a sheet with no statements have no line to attach to.
	stmts = append(commentStmts(root.lead), stmts...)
	stmts = append(stmts, commentStmts(root.trail)...)
	return &ast.Stylesheet{Statements: stmts}, nil
}

// parseTree turns source in either syntax into an indentation tree.
func parseTree(src string, comments []srcComment) (*line, error) {
	written := src

	// A multi-line object literal (`theme = {` … `}`) is folded onto one line
	// first, so neither the brace normalizer nor the indentation tree sees
	// its braces and pair lines as structure. The same goes for the code
	// literals `@(…) {…}` and `@block {…}`.
	src = joinObjectLiterals(src)

	// Brace/semicolon syntax is normalized into the indentation form first.
	var rewritten []outLine
	if usesBraces(src) {
		src, rewritten = bracesToIndent(src)
	}
	root, err := buildTree(src, comments, rewritten)
	if err == nil {
		markEmptyBodies(root, written)
	}
	return root, err
}

// markEmptyBodies sets emptyBody on the lines whose body is nothing but
// comments. Comments don't count as structure, except that one indented below a
// lone selector shows it has a body:
//
//	body
//	  // color red
//
// src is the source as written, since the rewrites before the tree is built
// drop the comments. It has the lines the tree's source positions refer to.
func markEmptyBodies(root *line, src string) {
	if !strings.Contains(src, "//") && !strings.Contains(src, "/*") {
		return
	}
	var lines, code []string // src's lines, with and without comments; on demand
	var inComment []bool     // lines that start inside a comment

	commentBelow := func(ln *line) bool {
		if lines == nil {
			lines = strings.Split(src, "\n")
			code = strings.Split(stripComments(src), "\n")
			inComment = blockCommentStarts(src, len(lines))
		}
		if ln.srcLine < 1 || ln.srcLine > len(lines) {
			return false
		}
		own, _ := splitIndent(lines[ln.srcLine-1])
		for i := ln.srcLine; i < len(lines) && strings.TrimSpace(code[i]) == ""; i++ {
			if inComment[i] {
				continue
			}
			if at, text := splitIndent(lines[i]); text != "" && at > own {
				return true
			}
		}
		return false
	}

	var walk func(ln *line)
	walk = func(ln *line) {
		for _, kid := range ln.children {
			walk(kid)
		}
		if len(ln.children) == 0 && ln.indent >= 0 && canHaveBody(ln.text) {
			ln.emptyBody = commentBelow(ln)
		}
	}
	walk(root)
}

// canHaveBody reports whether a line without children could be the header of a
// block. A bare word is a type selector or a mixin call (see
// ast.MixinCall.EmptyBody).
func canHaveBody(text string) bool {
	switch {
	case isPlainWord(text):
		return true
	case text[0] == '@':
		return isBlockAtRule(text)
	case isLetterByte(text[0]):
		return isControlLine(text)
	}
	return isSigilSelector(text)
}

// buildTree strips comments and assembles the indentation tree under a
// synthetic root line (indent -1). comments, when given, are attached to
// the tree's lines (see commentAttacher). rewritten, when given, has the depth
// and source position of each line of a brace-syntax rewrite, whose text has no
// indentation (see bracesToIndent). Without it both come from the line itself:
// its indentation, its number and the character column after the indentation.
func buildTree(src string, comments []srcComment, rewritten []outLine) (*line, error) {
	cleaned := stripComments(src)
	att := newCommentAttacher(comments, cleaned)

	// stack holds the current ancestry; stack[0] is a synthetic root.
	root := &line{indent: -1}
	stack := []*line{root}

	// cont is the line whose text ends in a trailing comma, if any. As in
	// Stylus, a trailing comma continues the statement on the next non-blank
	// line whatever that line's indentation, so the next line's content is
	// appended to cont instead of entering the tree:
	//
	//	.a,          →  ".a, .b"  (line 1, indent 0)
	//	  .b         ┘
	//	  color red  →  child of ".a, .b"
	//
	// This covers multi-line selector groups and multi-line value lists
	// (`transition opacity 1s,` / `transform 2s`) in both syntaxes, since
	// bracesToIndent leaves each group line as its own output line.
	//
	// So do an opening parenthesis, a backslash (which is dropped) and the
	// colon of `prop:` with its value on the next line. A line that starts with
	// a comma or a closing parenthesis continues the one before it.
	var cont *line
	var last *line // the line most recently added or continued
	// joined is the text of last when it has been continued. It is set as last's
	// text once that is complete, as adding each line to a string would copy a long
	// selector group once per line.
	var joined []byte
	settle := func() {
		if joined != nil {
			last.text, joined = string(joined), nil
		}
	}

	for i, raw := range strings.Split(cleaned, "\n") {
		indent, content := splitIndent(raw)
		if content == "" {
			continue // blank or comment-only (see markEmptyBodies)
		}
		// Whether a statement of a rewrite begins here (see outLine).
		moved := i < len(rewritten) && rewritten[i].line > 0
		if moved {
			indent = rewritten[i].indent()
		}

		if cont == nil && last != nil && startsContinued(content) {
			cont = last
		}
		// (A line that has been continued is no open property any more.)
		if cont != nil && !(joined == nil && isOpenProperty(cont.text) && len(rewritten) == 0 && indent <= cont.indent) {
			if joined == nil {
				joined = []byte(cont.text)
			}
			joined = joinLines(joined, content)
			att.continued(cont, i+1)
			if !continues(content) {
				cont = nil
			}
			continue
		}
		settle()

		ln := &line{text: content, indent: indent, lineNo: i + 1, srcLine: i + 1,
			// Indentation is ASCII blanks, so its byte length is its
			// character count.
			srcCol: len(raw) - len(strings.TrimLeft(raw, " \t")) + 1}
		if moved {
			ln.srcLine, ln.srcCol = rewritten[i].line, rewritten[i].col
		}
		att.place(ln, stack)
		last, cont = ln, nil
		if continues(content) {
			cont = ln
		}

		// Pop until we find a parent with smaller indentation.
		for len(stack) > 1 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		parent := stack[len(stack)-1]
		parent.children = append(parent.children, ln)
		stack = append(stack, ln)
	}

	settle()
	att.finish(root, stack)
	return root, nil
}

// continues reports whether a line of code goes on in the next one.
func continues(text string) bool {
	switch {
	case strings.HasSuffix(text, ","), strings.HasSuffix(text, "("):
		return true
	case strings.HasSuffix(text, `\`):
		return !strings.HasSuffix(text, `\\`)
	}
	return isOpenProperty(text)
}

// startsContinued reports whether a line of code belongs to the one before it.
func startsContinued(text string) bool {
	return strings.HasPrefix(text, ",") || strings.HasPrefix(text, ")")
}

// isOpenProperty reports whether text is `prop:` and nothing else, the first
// line of a declaration whose value is indented below it:
//
//	transition:
//	  opacity 1s,
//	  color 2s
func isOpenProperty(text string) bool {
	name, ok := strings.CutSuffix(text, ":")
	return ok && isPlainWord(strings.TrimLeft(name, "*"))
}

// joinLines appends a continuation line's code to the line before it.
func joinLines(a []byte, b string) []byte {
	if bytes.HasSuffix(a, []byte(`\`)) {
		a = bytes.TrimRight(a[:len(a)-1], " \t")
	}
	if !bytes.HasSuffix(a, []byte("(")) && !strings.HasPrefix(b, ")") {
		a = append(a, ' ')
	}
	return append(a, b...)
}

// srcPos is a 1-based source position; the zero value means unknown.
type srcPos struct{ line, col int }

// splitIndent returns the indentation width and the trimmed content of a line.
func splitIndent(raw string) (int, string) {
	width := 0
	i := 0
	for i < len(raw) {
		switch raw[i] {
		case ' ':
			width++
		case '\t':
			width += tabWidth - (width % tabWidth)
		default:
			return width, strings.TrimRight(raw[i:], " \t\r")
		}
		i++
	}
	return width, ""
}

// lexLine tokenizes a single line's text (a thin wrapper over the lexer so other
// files in this package need not import it directly).
func lexLine(text string, line int) ([]token.Token, error) {
	return lexer.Lex(text, line)
}

// onlyEOF reports whether toks is just a trailing EOF (i.e. nothing of substance).
func onlyEOF(toks []token.Token) bool {
	return len(toks) == 1 && toks[0].Kind == token.EOF
}

// parseBlock parses a list of sibling lines into statements, grouping
// if/else-if/else chains into single If statements.
func parseBlock(lines []*line) ([]ast.Stmt, error) {
	// Semicolons split first, so a selector run or an if/else chain sees
	// each statement as its own line.
	lines = expandSemicolons(lines)
	lines = groupSelectorLines(lines)
	var stmts []ast.Stmt
	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		if ln.text == "" {
			// Comments of a block whose only statements were `;` (see
			// expandSemicolons).
			stmts = append(stmts, commentStmts(ln.lead)...)
			continue
		}
		if isCondStart(ln.text) {
			stmt, next, err := parseConds(lines, i)
			if err != nil {
				return nil, diag.WrapPos(err, "", ln.srcLine, ln.srcCol)
			}
			// The chain is one statement. Comments leading its first line
			// go before the If; the rest (on or above an else line, or
			// closing a branch) come later in the source, so they follow it.
			stmts = append(stmts, commentStmts(ln.lead)...)
			stmts = append(stmts, stmt)
			for k, l := range lines[i:next] {
				if k > 0 {
					stmts = append(stmts, commentStmts(l.lead)...)
				}
				stmts = append(stmts, commentStmts(l.trail)...)
			}
			i = next - 1
			continue
		}
		stmt, err := parseLine(ln)
		if err != nil {
			// Anchor errors from the line's lexing/expression parsing (which only
			// know the line) at the line's leading column.
			return nil, diag.WrapPos(err, "", ln.srcLine, ln.srcCol)
		}
		stmts = append(stmts, commentStmts(ln.lead)...)
		if stmt != nil {
			stmts = append(stmts, stmt)
		}
		stmts = append(stmts, commentStmts(ln.trail)...)
	}
	return stmts, nil
}

// parseLine classifies a single line (and its children) into a statement.
func parseLine(ln *line) (ast.Stmt, error) {
	text := ln.text

	// --- Block lines (have an indented body) ---
	if len(ln.children) > 0 {
		// `name =` over an indented block or function body.
		if stmt, ok, err := parseCodeAssign(ln); ok || err != nil {
			return stmt, err
		}
		if strings.HasPrefix(text, "@") {
			return parseAtRule(ln)
		}
		if wordPrefix(text, "for") {
			return parseFor(ln)
		}
		// Block mixin call: `+name(args)` with an indented body, which is
		// passed to the mixin as its block.
		if strings.HasPrefix(text, "+") {
			if call, ok, err := parseBlockMixinCall(ln); ok || err != nil {
				return call, err
			}
		}
		// Function/mixin definition (block form): `name(params)` with a body.
		if toks, err := lexLine(text, ln.srcLine); err == nil {
			if name, inner, rest, ok := callSignature(toks); ok && onlyEOF(rest) {
				params, err := parseParams(inner, ln.srcLine)
				if err != nil {
					return nil, err
				}
				enterFunc(ln.children)
				body, err := parseBlock(ln.children)
				if err != nil {
					return nil, err
				}
				return &ast.FuncDef{Name: name, Params: params, Body: body, Line: ln.srcLine, Col: ln.srcCol}, nil
			}
		}
		// Otherwise a ruleset; selectors are kept raw (not tokenized).
		body, err := parseBlock(ln.children)
		if err != nil {
			return nil, err
		}
		return &ast.RuleSet{Selectors: splitSelectors(text), Body: body, Line: ln.srcLine, Col: ln.srcCol}, nil
	}

	// --- Leaf lines ---

	if ln.emptyBody && isControlLine(text) {
		return nil, nil // a loop over comments
	}
	if ln.emptyBody && text[0] == '@' {
		return parseAtRule(ln)
	}
	if ln.emptyBody && !isPlainWord(text) {
		return &ast.RuleSet{Selectors: splitSelectors(text), Line: ln.srcLine, Col: ln.srcCol}, nil
	}

	// A trailing `if`, `unless` or `for` applies to the whole statement, so it
	// comes off before the statement is classified.
	if head, mods := splitPostfix(text); mods != nil {
		return parsePostfix(ln, head, mods)
	}

	// @css { … }: CSS to copy as written.
	if css, ok := cssLiteral(text); ok {
		return &ast.CSSLiteral{Text: css, Line: ln.srcLine, Col: ln.srcCol}, nil
	}

	// @extend / @extends <selector-or-$placeholder>, …
	for _, kw := range []string{"@extend", "@extends"} {
		if !wordPrefix(text, kw) {
			continue
		}
		ext := &ast.Extend{Line: ln.srcLine, Col: ln.srcCol}
		for _, sel := range splitSelectors(strings.TrimSuffix(text[len(kw):], ";")) {
			t := ast.ExtendTarget{Selector: sel}
			if head, ok := strings.CutSuffix(sel, "!optional"); ok {
				t = ast.ExtendTarget{Selector: strings.TrimSpace(head), Optional: true}
			}
			if t.Selector == "" {
				return nil, diag.Errorf(ln.srcLine, ln.srcCol, "%s requires a selector", kw)
			}
			ext.Targets = append(ext.Targets, t)
		}
		if ext.Targets == nil {
			return nil, diag.Errorf(ln.srcLine, ln.srcCol, "%s requires a selector", kw)
		}
		return ext, nil
	}

	// @import / @require <string | url(...)>. @require shares @import's
	// syntax; the only difference (import once) is applied by the evaluator.
	for _, kw := range []string{"@import", "@require"} {
		if wordPrefix(text, kw) {
			return parseImport(kw, strings.TrimSpace(text[len(kw):]), ln.srcLine, ln.srcCol)
		}
	}

	// Any other leaf at-rule (@charset, @namespace, …) passes through verbatim.
	if strings.HasPrefix(text, "@") {
		// `@width * 2` as a function's result is an operation on a property.
		// (Stylus copies it to the output like an at-rule.)
		if ln.inFunc {
			if toks, err := lexLine(text, ln.srcLine); err == nil {
				if e, err := parseExpr(toks, ln.srcLine); err == nil && isOperation(e) {
					return &ast.ExprStmt{X: e, Line: ln.srcLine, Col: ln.srcCol}, nil
				}
			}
		}
		return parseAtRule(ln)
	}

	// {name}: the slot of a block, for the one a block mixin was called with
	// ({block}) or one held by a variable. It is matched as whole-line text,
	// before tokenizing, because the lexer reads a leading '{' as
	// interpolation. A trailing ';' (brace syntax) is allowed.
	if x := blockSlotExpr(strings.TrimSpace(strings.TrimSuffix(text, ";")), ln.srcLine); x != nil {
		return &ast.BlockSlot{X: x, Line: ln.srcLine, Col: ln.srcCol}, nil
	}

	// return [expr]
	if wordPrefix(text, "return") {
		rest := strings.TrimSpace(text[len("return"):])
		if rest == "" {
			return &ast.Return{Line: ln.srcLine, Col: ln.srcCol}, nil
		}
		toks, err := lexLine(rest, ln.srcLine)
		if err != nil {
			return nil, err
		}
		val, err := parseExpr(toks, ln.srcLine)
		if err != nil {
			return nil, err
		}
		return &ast.Return{Value: val, Line: ln.srcLine, Col: ln.srcCol}, nil
	}

	// `*zoom 1`: a property with the old hack that hides it from every browser
	// but Internet Explorer 7. The star touches the name, unlike the universal
	// selector's.
	if len(text) > 1 && text[0] == '*' && isIdentByte(text[1]) {
		bare := *ln
		bare.text, bare.srcCol = text[1:], ln.srcCol+1
		stmt, err := parseLine(&bare)
		if err != nil {
			return nil, err
		}
		if d, ok := stmt.(*ast.Declaration); ok {
			d.Property, d.Col = "*"+d.Property, ln.srcCol
			return d, nil
		}
		return nil, diag.Errorf(ln.srcLine, ln.srcCol, "expected a property declaration, got %q", text)
	}

	toks, err := lexLine(text, ln.srcLine)
	if err != nil {
		return nil, err
	}

	// Explicit mixin call: +name or +name(args)
	if toks[0].Kind == token.PLUS && len(toks) >= 2 && toks[1].Kind == token.IDENT {
		if name, inner, rest, ok := callSignature(toks[1:]); ok && onlyEOF(rest) {
			args, names, err := parseArgs(inner, ln.srcLine)
			if err != nil {
				return nil, err
			}
			return &ast.MixinCall{Name: name, Args: args, Names: names, Line: ln.srcLine, Col: ln.srcCol}, nil
		}
		if len(toks) == 3 && toks[2].Kind == token.EOF {
			return &ast.MixinCall{Name: toks[1].Text, Line: ln.srcLine, Col: ln.srcCol}, nil
		}
	}

	// Variable assignment: name = expr, name ?= expr, name += expr, …
	if toks[0].Kind == token.IDENT && len(toks) >= 2 && isAssignOp(toks[1].Kind) {
		val, err := parseExpr(toks[2:], ln.srcLine)
		if err != nil {
			return nil, err
		}
		op, val := expandAssign(toks[1], &ast.Ident{Name: toks[0].Text}, val)
		return &ast.Assignment{Name: toks[0].Text, Op: op, Value: val, Line: ln.srcLine, Col: ln.srcCol}, nil
	}

	// Object member assignment: obj.key = expr, obj[k] = expr, a.b[c] = expr.
	if ma, ok, err := parseMemberAssign(toks, ln); ok || err != nil {
		return ma, err
	}

	// Single-line function definition: name(params) = expr
	if name, inner, rest, ok := callSignature(toks); ok && len(rest) >= 1 && rest[0].Kind == token.ASSIGN {
		params, err := parseParams(inner, ln.srcLine)
		if err != nil {
			return nil, err
		}
		val, err := parseExpr(rest[1:], ln.srcLine)
		if err != nil {
			return nil, err
		}
		return &ast.FuncDef{Name: name, Params: params, Body: []ast.Stmt{&ast.Return{Value: val, Line: ln.srcLine, Col: ln.srcCol}}, Line: ln.srcLine, Col: ln.srcCol}, nil
	}

	// A single identifier on its own line: a literal is a value (a function's
	// implicit return), anything else a bare mixin call.
	if len(toks) == 2 && toks[0].Kind == token.IDENT && toks[1].Kind == token.EOF {
		switch name := toks[0].Text; name {
		case "true", "false", "null":
			return &ast.ExprStmt{X: &ast.Ident{Name: name}, Line: ln.srcLine, Col: ln.srcCol}, nil
		default:
			return &ast.MixinCall{Name: name, Bare: true, EmptyBody: ln.emptyBody, Line: ln.srcLine, Col: ln.srcCol}, nil
		}
	}

	// Mixin call: name(args) consuming the whole line.
	if name, inner, rest, ok := callSignature(toks); ok && onlyEOF(rest) {
		args, names, err := parseArgs(inner, ln.srcLine)
		if err != nil {
			return nil, err
		}
		return &ast.MixinCall{Name: name, Args: args, Names: names, Line: ln.srcLine, Col: ln.srcCol}, nil
	}

	// `n is 5`, `not a`, `type(x) is 'unit'`: an expression, though it starts
	// with a word the way a declaration does.
	if e := exprStatement(toks, ln); e != nil {
		return &ast.ExprStmt{X: e, Line: ln.srcLine, Col: ln.srcCol}, nil
	}

	// Declaration: `property value...`, with an optional colon after the property.
	if toks[0].Kind != token.IDENT {
		// Not declaration-shaped: a bare expression statement (`700` or
		// `(x + y) / 2` as a function body's implicit return value).
		if e, exprErr := parseExpr(toks, ln.srcLine); exprErr == nil {
			return &ast.ExprStmt{X: e, Line: ln.srcLine, Col: ln.srcCol}, nil
		}
		return nil, diag.Errorf(ln.srcLine, ln.srcCol, "expected a property declaration, got %q", text)
	}
	valToks := toks[1:]
	if valToks[0].Kind == token.COLON {
		valToks = valToks[1:]
	}
	valToks, important := stripImportant(valToks)
	val, err := parsePropExpr(valToks, ln.srcLine)
	if err != nil {
		// Not `property value` after all: lines like `n * 2` are a bare
		// expression statement when the whole line parses as one.
		if e, exprErr := parseExpr(toks, ln.srcLine); exprErr == nil {
			return &ast.ExprStmt{X: e, Line: ln.srcLine, Col: ln.srcCol}, nil
		}
		return nil, err
	}
	decl := &ast.Declaration{Property: toks[0].Text, Value: val, Important: important, Line: ln.srcLine, Col: ln.srcCol}
	// Token columns count runes from the start of ln.text, and ln.text starts
	// at ln.srcCol, so the value's source column is their sum (less the
	// double-counted 1). A value is always on the property's line: a trailing
	// comma continues a line only after a value has begun.
	if len(valToks) > 0 && valToks[0].Kind != token.EOF {
		decl.ValueLine, decl.ValueCol = ln.srcLine, ln.srcCol+valToks[0].Col-1
	}
	return decl, nil
}

// cssLiteral returns the CSS in a line that is `@css { … }`, without the
// indentation its lines share.
func cssLiteral(text string) (string, bool) {
	if !strings.HasPrefix(text, "@css") {
		return "", false
	}
	runes := []rune(text)
	open, end := lexer.CodeLiteral(runes, 0)
	if open < 0 || end != len(runes)-1 {
		return "", false
	}
	lines := strings.Split(string(runes[open+1:end]), string(lexer.CodeNewline))
	shared := -1
	for _, l := range lines {
		if body := strings.TrimLeft(l, " \t"); body != "" && l != lines[0] {
			if n := len(l) - len(body); shared < 0 || n < shared {
				shared = n
			}
		}
	}
	for i, l := range lines {
		if i > 0 && shared > 0 && len(l) >= shared {
			l = l[shared:]
		}
		lines[i] = strings.TrimRight(l, " \t\r")
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), true
}

// blockSlotExpr returns the expression of a line that is only `{expr}`, where
// expr names a value: a variable, an object key or a list item. Otherwise it
// returns nil.
func blockSlotExpr(text string, line int) ast.Expr {
	if !strings.HasPrefix(text, "{") || !strings.HasSuffix(text, "}") {
		return nil
	}
	e, err := ParseExpr(text[1:len(text)-1], line)
	if err != nil {
		return nil
	}
	switch e.(type) {
	case *ast.Ident, *ast.Member, *ast.Index:
		return e
	}
	return nil
}

// parseBlockMixinCall parses a `+name(args)` header whose indented children
// form the block passed to the mixin. ok is false when the header is not
// shaped like a call, and the line is then a ruleset. The parentheses are
// required and the name must touch the '+': a nested `+ li` or `+li` is an
// adjacent-sibling selector, not a call.
func parseBlockMixinCall(ln *line) (ast.Stmt, bool, error) {
	toks, err := lexLine(ln.text[1:], ln.srcLine)
	if err != nil || len(toks) < 3 || toks[0].SpaceBefore {
		return nil, false, nil
	}
	name, inner, rest, ok := callSignature(toks)
	if !ok || !onlyEOF(rest) {
		return nil, false, nil
	}
	args, names, err := parseArgs(inner, ln.srcLine)
	if err != nil {
		return nil, true, err
	}
	body, err := parseBlock(ln.children)
	if err != nil {
		return nil, true, err
	}
	return &ast.MixinCall{Name: name, Args: args, Names: names, Block: body, Line: ln.srcLine, Col: ln.srcCol}, true, nil
}

func isAssignOp(k token.Kind) bool {
	return k == token.ASSIGN || k == token.ASSIGNQ || k == token.OPASSIGN
}

// expandAssign returns the operator and value of an assignment to target. A
// compound one is spelled out: `x *= 1 + 2` is `x = x * (1 + 2)`. As with any
// assignment the result is bound in the current scope, so in a function or a
// rule it leaves an outer `x` alone, as in Stylus.
func expandAssign(op token.Token, target, val ast.Expr) (token.Kind, ast.Expr) {
	if op.Kind != token.OPASSIGN {
		return op.Kind, val
	}
	kinds := map[string]token.Kind{
		"+=": token.PLUS, "-=": token.MINUS, "*=": token.STAR, "/=": token.SLASH, "%=": token.PERCENT,
	}
	return token.ASSIGN, &ast.Binary{Op: kinds[op.Text], L: target, R: val}
}

// parseMemberAssign recognizes `name(.key | [expr])+ (= | ?= | +=…) expr`. ok is
// false when toks don't have that shape; err reports a malformed target or
// value once the shape matched.
func parseMemberAssign(toks []token.Token, ln *line) (ast.Stmt, bool, error) {
	if len(toks) < 4 || toks[0].Kind != token.IDENT {
		return nil, false, nil
	}
	if k := toks[1]; k.Kind != token.DOT && (k.Kind != token.LBRACKET || k.SpaceBefore) {
		return nil, false, nil
	}
	// The first assignment operator outside brackets and parentheses splits target
	// from value.
	depth := 0
	eq := -1
	for i, t := range toks {
		switch t.Kind {
		case token.LBRACKET, token.LPAREN, token.LBRACE:
			depth++
		case token.RBRACKET, token.RPAREN, token.RBRACE:
			depth--
		case token.ASSIGN, token.ASSIGNQ, token.OPASSIGN:
			if depth == 0 && eq < 0 {
				eq = i
			}
		}
	}
	if eq < 0 {
		return nil, false, nil
	}
	target, err := parseExpr(append(toks[:eq:eq], token.Token{Kind: token.EOF, Line: ln.srcLine}), ln.srcLine)
	if err != nil {
		return nil, true, err
	}
	switch target.(type) {
	case *ast.Member, *ast.Index:
	default:
		return nil, true, diag.Errorf(ln.srcLine, ln.srcCol, "invalid assignment target")
	}
	val, err := parseExpr(toks[eq+1:], ln.srcLine)
	if err != nil {
		return nil, true, err
	}
	op, val := expandAssign(toks[eq], target, val)
	return &ast.MemberAssign{Target: target, Op: op, Value: val, Line: ln.srcLine, Col: ln.srcCol}, true, nil
}

// stripImportant removes a trailing `!important` (lexed as NOT IDENT("important"))
// from a declaration's value tokens, reporting whether it was present. The
// terminating EOF token is preserved.
func stripImportant(toks []token.Token) ([]token.Token, bool) {
	n := len(toks)
	if n >= 3 && toks[n-1].Kind == token.EOF &&
		toks[n-2].Kind == token.IDENT && strings.EqualFold(toks[n-2].Text, "important") &&
		toks[n-3].Kind == token.NOT {
		trimmed := append(toks[:n-3:n-3], toks[n-1])
		return trimmed, true
	}
	return toks, false
}

// parseAtRule parses an at-rule line into an ast.AtRule, splitting the header into
// the at-keyword (without '@') and its raw parameters. Any indented children form
// the body; a childless at-rule has a nil body (rendered as a passthrough line).
func parseAtRule(ln *line) (ast.Stmt, error) {
	head := strings.TrimRight(ln.text, ";")
	// The keyword runs from '@' up to the first space (vendor hyphens included).
	i := 1
	for i < len(head) && head[i] != ' ' && head[i] != '\t' {
		i++
	}
	name := head[1:i]
	if name == "" {
		return nil, diag.Errorf(ln.srcLine, ln.srcCol, "empty at-rule")
	}
	params := collapseBlanks(strings.TrimSpace(head[i:]))

	at := &ast.AtRule{Name: name, Params: params, Line: ln.srcLine, Col: ln.srcCol}
	if len(ln.children) > 0 || ln.emptyBody {
		body, err := parseBlock(ln.children)
		if err != nil {
			return nil, err
		}
		at.Body = body
		if at.Body == nil {
			at.Body = []ast.Stmt{} // `@foo {}`, not `@foo;`
		}
	}
	return at, nil
}

// collapseBlanks turns each run of blanks outside a string into one space, or
// into none before a comma. (A comment that was taken out leaves such runs.)
func collapseBlanks(s string) string {
	if !strings.Contains(s, "  ") && !strings.Contains(s, "\t") && !strings.Contains(s, " ,") {
		return s
	}
	runes := []rune(s)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		switch c := runes[i]; {
		case c == '"' || c == '\'':
			end := skipString(runes, i)
			b.WriteString(string(runes[i:end]))
			i = end - 1
		case isSpace(c):
			next := i
			for next < len(runes) && isSpace(runes[next]) {
				next++
			}
			if next < len(runes) && runes[next] != ',' {
				b.WriteByte(' ')
			}
			i = next - 1
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// isBlockAtRule reports whether a line without children is an at-rule that may
// have a block, as opposed to one that is a statement.
func isBlockAtRule(text string) bool {
	if len(text) < 2 || text[0] != '@' || !isLetterByte(text[1]) && text[1] != '-' {
		return false
	}
	for _, kw := range []string{"@import", "@require", "@extend", "@extends", "@charset", "@namespace", "@css", "@block"} {
		if wordPrefix(text, kw) {
			return false
		}
	}
	return true
}

// parseImport parses the argument of an `@import` or `@require` line (kw names
// which, for error messages and the Once flag). The argument is a quoted
// path or a url(...). A `.css` path, an absolute URL, or a url(...) becomes a
// literal passthrough import; any other path is inlined from a .styl file.
func parseImport(kw, rest string, lineNo, col int) (ast.Stmt, error) {
	once := kw == "@require"
	rest = strings.TrimSpace(strings.TrimSuffix(rest, ";"))
	if rest == "" {
		return nil, diag.Errorf(lineNo, col, "%s requires a path", kw)
	}
	imp := &ast.Import{Path: rest, Once: once, Line: lineNo, Col: col}
	if rest[0] != '"' && rest[0] != '\'' {
		if imp.Literal = strings.HasPrefix(strings.ToLower(rest), "url("); imp.Literal {
			return imp, nil
		}
		// A variable or an expression, or a path without quotes
		// (`@import mixins/card`). Only the evaluator can tell which.
		if e, err := ParseExpr(rest, lineNo); err == nil {
			imp.Expr = e
		} else if IsLiteralImport(rest) {
			imp.Path, imp.Literal = `"`+rest+`"`, true
		}
		return imp, nil
	}

	end := len(string([]rune(rest)[:skipString([]rune(rest), 0)]))
	if end < 2 || rest[end-1] != rest[0] {
		return nil, diag.Errorf(lineNo, col, "%s: unterminated string literal", kw)
	}
	path, after := rest[1:end-1], strings.TrimSpace(rest[end:])
	switch {
	case IsLiteralImport(path) && (after == "" || isIdentByte(after[0]) || after[0] == '('):
		// `"print.css" print`, `"base.css" layer(base)`: CSS, copied as it is.
		imp.Literal = true
	case after == "":
		imp.Path = path
	default:
		e, err := ParseExpr(rest, lineNo)
		if err != nil {
			return nil, err
		}
		imp.Expr = e
	}
	return imp, nil
}

// IsLiteralImport reports whether an import path is one for the browser rather
// than a .styl file to inline.
func IsLiteralImport(path string) bool {
	low := strings.ToLower(path)
	return strings.HasSuffix(low, ".css") || strings.HasPrefix(low, "url(") ||
		strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") ||
		strings.HasPrefix(path, "//")
}

// SplitSelectors splits a selector group on its top-level commas (see
// splitSelectors); the evaluator uses it for selector() arguments.
func SplitSelectors(text string) []string { return splitSelectors(text) }

// splitSelectors splits a selector line on top-level commas, ignoring commas
// inside brackets, parentheses, or string literals (e.g. a[href$="a,b"] or
// :not(.x, .y) stay intact).
func splitSelectors(text string) []string {
	var out []string
	var cur strings.Builder
	var quote rune // 0 when not inside a string
	depth := 0     // () and [] nesting

	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			out = append(out, s)
		}
		cur.Reset()
	}

	for _, c := range text {
		switch {
		case quote != 0:
			cur.WriteRune(c)
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
			cur.WriteRune(c)
		case c == '(' || c == '[':
			depth++
			cur.WriteRune(c)
		case c == ')' || c == ']':
			if depth > 0 {
				depth--
			}
			cur.WriteRune(c)
		case c == ',' && depth == 0:
			flush()
		default:
			cur.WriteRune(c)
		}
	}
	flush()
	return out
}
