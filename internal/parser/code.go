package parser

import (
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/diag"
	"github.com/rohanthewiz/go-styl/internal/lexer"
	"github.com/rohanthewiz/go-styl/internal/token"
)

// Code literals: values whose text is statements.
//
//	mul = @(a, b) { a * b }        an anonymous function
//	card = @block { padding 1px }  a block of declarations and rules
//
// They put statements inside an expression, which the line-based stages can't
// see into. So a literal travels through them as text, like an object literal
// (see objects.go), and is parsed when the expression around it is:
//
//  1. foldCode moves a multi-line literal onto its first line. Unlike an
//     object's, its newlines and indentation mean something, so each newline
//     becomes lexer.CodeNewline and is put back in step 3.
//  2. The brace scanner copies its braces as text (isCodeBrace), and the lexer
//     makes one CODE token of the whole literal.
//  3. parseCode parses the text between the braces as a sheet of its own, with
//     positions counted from where the literal starts.
//
// The body can also be indented below an assignment, with no braces:
//
//	mul = @(a, b)        card = @block        card =
//	  a * b                padding 1px          padding 1px
//
// Those are block lines, handled by parseCodeAssign.

// foldCode moves each multi-line code literal in runes (comments removed) onto
// one line, re-emitting the newlines after that line so later line numbers
// hold. ok is false when there was nothing to fold.
func foldCode(runes []rune) (out []rune, ok bool) {
	var b strings.Builder
	pending := 0
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch {
		case c == '"' || c == '\'':
			j := skipString(runes, i)
			b.WriteString(string(runes[i:j]))
			i = j - 1
			continue
		case c == '\n':
			b.WriteString(strings.Repeat("\n", pending+1))
			pending = 0
			continue
		case c == '@':
			open, end := lexer.CodeLiteral(runes, i)
			if open < 0 || end < 0 {
				break
			}
			for ; i <= end; i++ {
				if runes[i] == '\n' {
					b.WriteRune(lexer.CodeNewline)
					pending++
					ok = true
					continue
				}
				b.WriteRune(runes[i])
			}
			i = end
			continue
		}
		b.WriteRune(c)
	}
	if !ok {
		return runes, false
	}
	b.WriteString(strings.Repeat("\n", pending))
	return []rune(b.String()), true
}

// isCodeBrace reports whether the `{` at open begins the body of a code
// literal, looking back over its head on the same line.
func isCodeBrace(runes []rune, open int) bool {
	i := open - 1
	for i >= 0 && (runes[i] == ' ' || runes[i] == '\t') {
		i--
	}
	if i >= 0 && runes[i] == ')' {
		depth := 0
		for ; i >= 0 && runes[i] != '\n'; i-- {
			switch runes[i] {
			case ')':
				depth++
			case '(':
				depth--
			}
			if depth == 0 {
				return i > 0 && runes[i-1] == '@'
			}
		}
		return false
	}
	for _, word := range []string{"@block", "@css"} {
		if i+1 >= len(word) && string(runes[i+1-len(word):i+1]) == word {
			return true
		}
	}
	return false
}

// parseCode parses a CODE token into a function or block literal. line is the
// source line the token is on. A literal without braces has a nil body, which
// only parseCodeAssign can fill in.
func parseCode(t token.Token, line int) (ast.Expr, error) {
	runes := []rune(t.Text)
	head, body := string(runes), ""
	at := srcPos{line: line, col: t.Col}
	open, end := lexer.CodeLiteral(runes, 0)
	if open >= 0 && end >= 0 {
		head, body = string(runes[:open]), string(runes[open+1:end])
		at.col += open + 1
	}
	head = strings.TrimSpace(head)
	if open >= 0 && end < 0 {
		return nil, diag.Errorf(line, 0, "missing '}' after %s", head)
	}

	var stmts []ast.Stmt
	if open >= 0 {
		var err error
		if stmts, err = parseCodeBody(body, at); err != nil {
			return nil, err
		}
		if stmts == nil {
			stmts = []ast.Stmt{} // `{}`: empty, but not missing
		}
	}
	if head == "@block" {
		return &ast.BlockLit{Body: stmts, Line: line, Col: t.Col}, nil
	}
	params, err := parseParamText(head[len("@(") : len(head)-1])
	if err != nil {
		return nil, err
	}
	return &ast.FuncLit{Def: &ast.FuncDef{Name: "@()", Params: params, Body: stmts, Line: line, Col: t.Col}}, nil
}

func parseParamText(text string) ([]ast.Param, error) {
	toks, err := lexLine(strings.ReplaceAll(text, string(lexer.CodeNewline), " "), 0)
	if err != nil {
		return nil, err
	}
	return parseParams(toks[:len(toks)-1], 0)
}

// parseCodeBody parses the text between a literal's braces. at is the source
// position of its first character.
func parseCodeBody(text string, at srcPos) ([]ast.Stmt, error) {
	src := strings.ReplaceAll(text, string(lexer.CodeNewline), "\n")
	// Statements after the opening brace and on the lines below it are
	// siblings, though the first one's indentation is whatever follows the
	// brace. Give it a line of its own at the level of the next one.
	shift := 0
	first, rest, multi := strings.Cut(src, "\n")
	if multi && strings.TrimSpace(first) != "" {
		indent := ""
		for _, l := range strings.Split(rest, "\n") {
			if body := strings.TrimLeft(l, " \t"); body != "" {
				indent = l[:len(l)-len(body)]
				break
			}
		}
		trimmed := strings.TrimLeft(first, " \t")
		shift = len(first) - len(trimmed) - len(indent)
		src = indent + trimmed + "\n" + rest
	}
	root, err := parseTree(src, nil)
	if err != nil {
		return nil, err
	}
	moveLines(root.children, at, shift)
	enterFunc(root.children)
	return parseBlock(root.children)
}

// moveLines turns positions relative to a literal's body into source
// positions. Only the body's first line shares its source line with text in
// front of it, so only there does the column move.
func moveLines(lines []*line, at srcPos, shift int) {
	for _, ln := range lines {
		if ln.srcLine == 1 {
			ln.srcCol += at.col - 1 + shift
		}
		ln.srcLine += at.line - 1
		moveLines(ln.children, at, shift)
	}
}

// parseCodeAssign parses an assignment whose value is the indented body below
// it. ok is false when the line isn't one.
func parseCodeAssign(ln *line) (stmt ast.Stmt, ok bool, err error) {
	text := strings.TrimRight(ln.text, " \t")
	if !hasTopLevelAssign(text) {
		return nil, false, nil
	}
	bare := *ln
	bare.children = nil
	switch {
	case strings.HasSuffix(text, "="):
		bare.text = text + " @block"
	case strings.HasSuffix(text, "@block") || strings.HasSuffix(text, ")") && strings.Contains(text, "@("):
	default:
		return nil, false, nil
	}
	if stmt, err = parseLine(&bare); err != nil {
		return nil, true, err
	}
	var val ast.Expr
	switch s := stmt.(type) {
	case *ast.Assignment:
		val = s.Value
	case *ast.MemberAssign:
		val = s.Value
	}
	switch v := val.(type) {
	case *ast.BlockLit:
		if v.Body == nil {
			v.Body, err = parseBlock(ln.children)
			return stmt, true, err
		}
	case *ast.FuncLit:
		if v.Def.Body == nil {
			enterFunc(ln.children)
			v.Def.Body, err = parseBlock(ln.children)
			return stmt, true, err
		}
	}
	return nil, false, nil
}
