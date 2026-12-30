package parser

import (
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/diag"
	"github.com/rohanthewiz/go-styl/internal/token"
)

// wordPrefix reports whether text is exactly word or begins with "word ".
func wordPrefix(text, word string) bool {
	return text == word || strings.HasPrefix(text, word+" ")
}

// isCondStart reports whether a line begins an if/unless chain.
func isCondStart(text string) bool {
	return wordPrefix(text, "if") || wordPrefix(text, "unless")
}

// isControlLine reports whether a line opens a condition or a loop.
func isControlLine(text string) bool {
	return isCondStart(text) || wordPrefix(text, "else") || wordPrefix(text, "for")
}

// parseConds consumes an if/unless line at lines[i] together with any following
// `else if` / `else` sibling lines, returning the If statement and the index of
// the next unconsumed line.
func parseConds(lines []*line, i int) (ast.Stmt, int, error) {
	head := lines[i]
	if len(head.children) == 0 && !head.emptyBody {
		return nil, 0, diag.Errorf(head.srcLine, head.srcCol, "%q requires an indented block", head.text)
	}

	ifStmt := &ast.If{Line: head.srcLine, Col: head.srcCol}

	// Leading if / unless.
	switch {
	case wordPrefix(head.text, "if"):
		cond, err := condExpr(head.text[len("if"):], head.srcLine)
		if err != nil {
			return nil, 0, err
		}
		body, err := parseBlock(head.children)
		if err != nil {
			return nil, 0, err
		}
		ifStmt.Branches = append(ifStmt.Branches, ast.CondBranch{Cond: cond, Body: body})
	case wordPrefix(head.text, "unless"):
		cond, err := condExpr(head.text[len("unless"):], head.srcLine)
		if err != nil {
			return nil, 0, err
		}
		body, err := parseBlock(head.children)
		if err != nil {
			return nil, 0, err
		}
		ifStmt.Branches = append(ifStmt.Branches, ast.CondBranch{Cond: cond, Negate: true, Body: body})
	}

	i++
	for i < len(lines) {
		ln := lines[i]
		switch {
		case wordPrefix(ln.text, "else if"):
			cond, err := condExpr(ln.text[len("else if"):], ln.srcLine)
			if err != nil {
				return nil, 0, err
			}
			body, err := parseBlock(ln.children)
			if err != nil {
				return nil, 0, err
			}
			ifStmt.Branches = append(ifStmt.Branches, ast.CondBranch{Cond: cond, Body: body})
			i++
		case ln.text == "else":
			body, err := parseBlock(ln.children)
			if err != nil {
				return nil, 0, err
			}
			ifStmt.Else = body
			i++
			return ifStmt, i, nil // else is terminal
		default:
			return ifStmt, i, nil
		}
	}
	return ifStmt, i, nil
}

// condExpr parses a control-flow condition expression from raw text.
func condExpr(text string, line int) (ast.Expr, error) {
	toks, err := lexLine(text, line)
	if err != nil {
		return nil, err
	}
	return parseExpr(toks, line)
}

// parseFor parses a `for val in expr` or `for val, index in expr` line and its
// indented body.
func parseFor(ln *line) (ast.Stmt, error) {
	f, err := forHeader(ln.text[len("for"):], ln)
	if err != nil {
		return nil, err
	}
	if f.Body, err = parseBlock(ln.children); err != nil {
		return nil, err
	}
	return f, nil
}

// forHeader parses what follows the word `for`, in a block or a postfix loop,
// into a For without a body. As in reference Stylus, the first variable is the
// element and the optional second is its index.
func forHeader(text string, ln *line) (*ast.For, error) {
	toks, err := lexLine(text, ln.srcLine)
	if err != nil {
		return nil, err
	}

	// Collect variable names up to the `in` keyword.
	var vars []string
	pos := 0
	for pos < len(toks) {
		t := toks[pos]
		if t.Kind == token.IDENT && t.Text == "in" {
			break
		}
		if t.Kind == token.IDENT {
			vars = append(vars, t.Text)
			pos++
			if pos < len(toks) && toks[pos].Kind == token.COMMA {
				pos++
			}
			continue
		}
		return nil, diag.Errorf(ln.srcLine, ln.srcCol, "malformed for-loop header")
	}
	if pos >= len(toks) || toks[pos].Text != "in" {
		return nil, diag.Errorf(ln.srcLine, ln.srcCol, "for-loop missing 'in'")
	}
	pos++ // consume 'in'

	iter, err := parseExpr(toks[pos:], ln.srcLine)
	if err != nil {
		return nil, err
	}

	f := &ast.For{Iterable: iter, Line: ln.srcLine, Col: ln.srcCol}
	switch len(vars) {
	case 1:
		f.Value = vars[0]
	case 2:
		f.Value, f.Index = vars[0], vars[1]
	default:
		return nil, diag.Errorf(ln.srcLine, ln.srcCol, "for-loop expects 1 or 2 variables, got %d", len(vars))
	}
	return f, nil
}

// callSignature checks whether toks start with `IDENT ( ... )` and, if so,
// returns the name, the tokens inside the parentheses, and the tokens following
// the closing parenthesis (excluding the trailing EOF).
func callSignature(toks []token.Token) (name string, inner, rest []token.Token, ok bool) {
	// The '(' must be glued to the identifier (CSS function-token rule), so a
	// declaration like `margin (10px)` is not mistaken for a mixin call.
	if len(toks) < 3 || toks[0].Kind != token.IDENT || toks[1].Kind != token.LPAREN ||
		toks[1].SpaceBefore {
		return "", nil, nil, false
	}
	depth := 0
	for i := 1; i < len(toks); i++ {
		switch toks[i].Kind {
		case token.LPAREN:
			depth++
		case token.RPAREN:
			depth--
			if depth == 0 {
				return toks[0].Text, toks[2:i], toks[i+1:], true
			}
		}
	}
	return "", nil, nil, false
}

// parseParams parses a parameter list from the tokens between the signature
// parentheses (defaults and a trailing rest parameter are supported).
func parseParams(inner []token.Token, line int) ([]ast.Param, error) {
	segments := splitTopLevel(inner, token.COMMA)
	var params []ast.Param
	for _, seg := range segments {
		if len(seg) == 0 {
			continue
		}
		if seg[0].Kind != token.IDENT {
			return nil, diag.Errorf(line, 0, "invalid parameter")
		}
		p := ast.Param{Name: seg[0].Text}
		switch {
		case len(seg) == 1:
			// bare name
		case seg[1].Kind == token.ELLIPSIS:
			p.Rest = true
		case seg[1].Kind == token.ASSIGN:
			def, err := parseExpr(seg[2:], line)
			if err != nil {
				return nil, err
			}
			p.Default = def
		default:
			return nil, diag.Errorf(line, 0, "invalid parameter %q", seg[0].Text)
		}
		params = append(params, p)
	}
	return params, nil
}

// parseArgs parses a comma-separated argument list from the tokens between call
// parentheses. Each argument may itself be a space-separated list, and may be
// passed by name (`top: 1px`); names is nil when none is (see ast.Call).
func parseArgs(inner []token.Token, line int) (args []ast.Expr, names []string, err error) {
	for _, seg := range splitTopLevel(inner, token.COMMA) {
		if len(seg) == 0 {
			continue
		}
		name := ""
		if len(seg) > 1 && seg[0].Kind == token.IDENT && seg[1].Kind == token.COLON {
			name, seg = seg[0].Text, seg[2:]
		}
		e, err := parseExpr(seg, line)
		if err != nil {
			return nil, nil, err
		}
		names = addArgName(names, len(args), name)
		args = append(args, e)
	}
	return args, names, nil
}

// addArgName records the name of argument n, making the list only once there is
// a name to put in it.
func addArgName(names []string, n int, name string) []string {
	if name == "" && names == nil {
		return nil
	}
	for len(names) < n {
		names = append(names, "")
	}
	return append(names, name)
}

// splitTopLevel splits tokens on sep at paren/bracket/brace depth zero (an
// object literal's commas separate its pairs, not arguments).
func splitTopLevel(toks []token.Token, sep token.Kind) [][]token.Token {
	var out [][]token.Token
	var cur []token.Token
	depth := 0
	for _, t := range toks {
		switch t.Kind {
		case token.LPAREN, token.LBRACKET, token.LBRACE:
			depth++
		case token.RPAREN, token.RBRACKET, token.RBRACE:
			depth--
		}
		if depth == 0 && t.Kind == sep {
			out = append(out, cur)
			cur = nil
			continue
		}
		cur = append(cur, t)
	}
	out = append(out, cur)
	return out
}
