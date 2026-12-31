package parser

import (
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/diag"
	"github.com/rohanthewiz/go-styl/internal/lexer"
	"github.com/rohanthewiz/go-styl/internal/token"
)

// exprParser is a Pratt parser over a token slice (terminated by EOF).
//
// Grammar (low to high precedence):
//
//	value      := spaceList ("," spaceList)*          // comma list
//	spaceList  := ternary (ternary)*                  // juxtaposition (space list)
//	ternary    := binary ["?" spaceList ":" spaceList]
//	             | "not" ternary                      // negates all of it
//	binary     := unary (op unary)*                   // precedence-climbing
//	             | "not" binary                       // negates all of it
//	unary      := ("-" | "!" | "+") unary | primary
//	primary    := operand ("[" [value] "]" | "." IDENT)*   // subscripts, members
//	             [assignOp value]                      // after one of those
//	             | "(" value ")" (UNIT | "%")          // (n)px
//	operand    := NUMBER | COLOR | STRING | "@" name | IDENT assignOp value | IDENT ["(" args ")"] | "(" value ")"
//	            | "@(" params ")" "{" … "}" | "@block" "{" … "}"   // code literals
//	            | "{" [pair ((","|";") pair)*] "}"      // object literal
//	pair       := (IDENT | STRING) ":" spaceList
//
// op includes the word operators (is, and, or, in, is a, …); see wordops.go.
type exprParser struct {
	toks []token.Token
	pos  int
	line int
	// propValue marks a declaration-value expression, where a `/` outside
	// parentheses is a literal slash (font: 14px/1.5), not division.
	propValue bool
	depth     int // current parenthesis nesting
	callDepth int // current call-argument nesting (f(…))
	nesting   int // operands inside operands, of any kind (see enter)
}

// ParseExpr lexes and parses a single value expression from raw source text. It
// is the entry point used by the evaluator to resolve `{...}` interpolation.
func ParseExpr(src string, line int) (ast.Expr, error) {
	if deep, _ := tooDeep(src); deep > 0 {
		return nil, nestingError(line, 0)
	}
	toks, err := lexer.Lex(src, line)
	if err != nil {
		return nil, err
	}
	return parseExpr(toks, line)
}

// ParsePropExpr is ParseExpr for text in a property value's position, where an
// unparenthesized `/` is not division (see parsePropExpr).
func ParsePropExpr(src string, line int) (ast.Expr, error) {
	toks, err := lexer.Lex(src, line)
	if err != nil {
		return nil, err
	}
	return parsePropExpr(toks, line)
}

// parseExpr parses a value expression from toks (which must end with EOF).
func parseExpr(toks []token.Token, line int) (ast.Expr, error) {
	return parseExprMode(toks, line, false)
}

// parsePropExpr parses a declaration value. It differs from parseExpr in one
// way, matching reference Stylus: an unparenthesized `/` is not division — its
// operands still evaluate, but the slash renders literally (font: 14px/1.5).
func parsePropExpr(toks []token.Token, line int) (ast.Expr, error) {
	return parseExprMode(toks, line, true)
}

func parseExprMode(toks []token.Token, line int, propValue bool) (ast.Expr, error) {
	if len(toks) == 0 || toks[len(toks)-1].Kind != token.EOF {
		toks = append(toks, token.Token{Kind: token.EOF, Line: line})
	}
	p := &exprParser{toks: toks, line: line, propValue: propValue}
	e, err := p.parseValue()
	if err != nil {
		return nil, err
	}
	if p.cur().Kind != token.EOF {
		return nil, diag.Errorf(line, 0, "unexpected %q in expression", p.cur().Text)
	}
	return e, nil
}

func (p *exprParser) cur() token.Token { return p.toks[p.pos] }
func (p *exprParser) next() token.Token {
	t := p.toks[p.pos]
	if p.pos < len(p.toks)-1 {
		p.pos++
	}
	return t
}

// parseValue handles the lowest precedence: comma-separated lists.
func (p *exprParser) parseValue() (ast.Expr, error) {
	first, err := p.parseSpaceList()
	if err != nil {
		return nil, err
	}
	if p.cur().Kind != token.COMMA {
		return first, nil
	}

	items := []ast.Expr{first}
	for p.cur().Kind == token.COMMA {
		p.next()
		it, err := p.parseSpaceList()
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return &ast.List{Items: items, Comma: true}, nil
}

// parseSpaceList handles juxtaposition: adjacent terms form a space-separated list.
func (p *exprParser) parseSpaceList() (ast.Expr, error) {
	first, err := p.parseTernary()
	if err != nil {
		return nil, err
	}
	if !startsTerm(p.cur().Kind) && !p.unaryPos(p.pos) {
		return first, nil
	}

	items := []ast.Expr{first}
	for startsTerm(p.cur().Kind) || p.unaryPos(p.pos) {
		it, err := p.parseTernary()
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return &ast.List{Items: items, Comma: false}, nil
}

// parseTernary parses `cond ? a : b`, or just an operation. As in Stylus each
// branch is a whole space list, so the last one takes everything up to a comma
// or a closing bracket:
//
//	margin wide ? 1px 2px : 0 auto     margin: 1px 2px   or   margin: 0 auto
//	margin (wide ? 1px : 0) auto       margin: 1px auto  or   margin: 0 auto
//
// A leading `not` negates the result, not the condition; use `!` or
// parentheses for that.
func (p *exprParser) parseTernary() (ast.Expr, error) {
	// Whatever holds other values comes through here for each of them: parentheses,
	// arguments, subscripts, objects, assignments and the branches of a ternary.
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()

	if p.notPrefixAt(p.pos) {
		p.next()
		x, err := p.parseTernary()
		if err != nil {
			return nil, err
		}
		return &ast.Unary{Op: token.NOT, X: x}, nil
	}
	cond, err := p.parseBinary(0)
	if err != nil || p.cur().Kind != token.QUESTION {
		return cond, err
	}
	p.next()
	then, err := p.parseSpaceList()
	if err != nil {
		return nil, err
	}
	if p.cur().Kind != token.COLON {
		return nil, diag.Errorf(p.line, 0, "expected ':' after the first value of '?'")
	}
	p.next()
	els, err := p.parseSpaceList()
	if err != nil {
		return nil, err
	}
	return &ast.Ternary{Cond: cond, Then: then, Else: els}, nil
}

// unaryPos reports whether the operator at index i is a sign-prefix that begins a
// new space-list term rather than a binary operator. Stylus distinguishes these
// by whitespace: `10px -5px` (space before, none after) is a two-item list, while
// `10px - 5px` (space both sides) and `10px-5px` (none) are subtraction.
func (p *exprParser) unaryPos(i int) bool {
	k := p.toks[i].Kind
	if k != token.MINUS && k != token.PLUS {
		return false
	}
	if !p.toks[i].SpaceBefore || i+1 >= len(p.toks) {
		return false
	}
	nxt := p.toks[i+1]
	return !nxt.SpaceBefore && startsTerm(nxt.Kind)
}

// parseBinary is precedence-climbing over infix operators.
//
// The prefix `not` is handled here rather than in parseUnary because, unlike
// `!`, it negates everything it can reach at the current level. At the start
// of an expression that is the whole expression, as in Stylus: `not a and b`
// is !(a && b). After an operator it is that operator's right operand:
// `a and not b is c or d` is (a && !(b == c)) || d. (Stylus rejects a `not`
// in that position, so there is no other reading to match.)
func (p *exprParser) parseBinary(minBP int) (ast.Expr, error) {
	var left ast.Expr
	var err error
	if p.notPrefixAt(p.pos) {
		p.next()
		var x ast.Expr
		if x, err = p.under(func(p *exprParser) (ast.Expr, error) { return p.parseBinary(minBP) }); err == nil {
			left = &ast.Unary{Op: token.NOT, X: x}
		}
	} else {
		left, err = p.parseUnary()
	}
	if err != nil {
		return nil, err
	}

	for n := 0; ; {
		// A sign-prefixed term (e.g. the `-5px` in `10px -5px`) ends this binary
		// expression so the space-list loop can pick it up as a new item.
		if p.unaryPos(p.pos) {
			break
		}
		// An operator is a symbol token or one or more words.
		word, isWord := p.wordOpAt(p.pos)
		bp := word.bp
		if !isWord {
			bp = infixBP(p.cur().Kind)
		}
		if bp == 0 || bp < minBP {
			break
		}
		if err := p.chained(&n); err != nil {
			return nil, err
		}
		op := word.op
		if isWord {
			for range word.words {
				p.next()
			}
		} else {
			op = p.next().Kind
		}
		if word.postfix {
			left = negateIf(word.negate, &ast.Unary{Op: op, X: left})
			continue
		}
		right, err := p.parseBinary(bp + 1) // +1 => left-associative
		if err != nil {
			return nil, err
		}
		literal := op == token.SLASH && p.propValue && p.depth == 0
		// CSS itself uses the word `in` (color interpolation:
		// linear-gradient(to right in oklch, …)). In a property value or a
		// call's arguments, an `in` whose right side turns out to be a bare
		// word stays text; see ast.Binary.InText.
		inText := op == token.IN && !word.negate && (p.propValue || p.callDepth > 0)
		left = negateIf(word.negate, &ast.Binary{Op: op, L: left, R: right, Literal: literal, InText: inText})
	}
	return left, nil
}

// negateIf wraps e in a logical NOT when negate is set.
func negateIf(negate bool, e ast.Expr) ast.Expr {
	if !negate {
		return e
	}
	return &ast.Unary{Op: token.NOT, X: e}
}

func (p *exprParser) parseUnary() (ast.Expr, error) {
	if p.notPrefixAt(p.pos) { // only after another prefix: `!not x`
		p.next()
		x, err := p.under((*exprParser).parseUnary)
		if err != nil {
			return nil, err
		}
		return &ast.Unary{Op: token.NOT, X: x}, nil
	}
	// `push(arguments, !important)`: the priority as a value to hand on. (At the
	// end of a declaration stripImportant has already taken it off.)
	if next := p.toks[min(p.pos+1, len(p.toks)-1)]; p.cur().Kind == token.NOT && next.Kind == token.IDENT &&
		next.Text == "important" && !next.SpaceBefore {
		p.next()
		p.next()
		return &ast.Ident{Name: "!important"}, nil
	}
	switch p.cur().Kind {
	case token.MINUS, token.NOT, token.PLUS:
		op := p.next().Kind
		x, err := p.under((*exprParser).parseUnary)
		if err != nil {
			return nil, err
		}
		return &ast.Unary{Op: op, X: x}, nil
	default:
		return p.parsePrimary()
	}
}

// parsePrimary parses one operand and any subscripts or member accesses glued
// to it: `r[1]`, `f(x)[0]`, `(1 2 3)[-1]`, `r[0][1]`, `obj.key`,
// `theme.colors[mode]`. The `[` must touch the operand; with whitespace before
// it (`1fr [main-start]`) it is not a subscript, which leaves room for CSS
// grid line names. The lexer only produces DOT when the '.' is glued to the
// operand and followed by a name.
func (p *exprParser) parsePrimary() (ast.Expr, error) {
	start := p.pos
	x, err := p.parseOperand()
	if err != nil {
		return nil, err
	}
	if p.toks[start].Kind == token.LPAREN && p.castUnit(start == 0) {
		// The cast is the built-in unit() by another name.
		x = &ast.Call{Name: "unit", Args: []ast.Expr{x, &ast.StringLit{Value: p.next().Text, Quote: '\''}}}
	}
	for n := 0; ; {
		if p.cur().Kind == token.DOT {
			if err := p.chained(&n); err != nil {
				return nil, err
			}
			p.next()
			if p.cur().Kind != token.IDENT {
				return nil, diag.Errorf(p.line, 0, "expected a key name after '.'")
			}
			x = &ast.Member{X: x, Name: p.next().Text}
			continue
		}
		if p.cur().Kind != token.LBRACKET || p.cur().SpaceBefore {
			break
		}
		if err := p.chained(&n); err != nil {
			return nil, err
		}
		p.next()
		if p.cur().Kind == token.RBRACKET { // `list[]` selects nothing
			p.next()
			x = &ast.Index{X: x, Index: &ast.List{}}
			continue
		}
		p.depth++
		idx, err := p.parseValue()
		p.depth--
		if err != nil {
			return nil, err
		}
		if p.cur().Kind != token.RBRACKET {
			return nil, diag.Errorf(p.line, 0, "expected ']'")
		}
		p.next()
		x = &ast.Index{X: x, Index: idx}
	}
	switch x.(type) {
	case *ast.Member, *ast.Index:
		// `height size.h = 5px`, like the assignment to a name in parseOperand.
		if op := p.cur(); isAssignOp(op.Kind) {
			p.next()
			val, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			kind, val := expandAssign(op, x, val)
			return &ast.MemberAssignExpr{MemberAssign: &ast.MemberAssign{Target: x, Op: kind, Value: val, Line: p.line}}, nil
		}
	}
	return x, nil
}

// castUnit reports whether the current token is a unit for the parenthesized
// value before it: `(n)px`, `(n + 5)%`. It has to touch the parenthesis, unless
// the two are the whole expression (`foo: (n) em`), as in Stylus. A `%` with a
// value right after it is the operator: `(n)%3`, `(n) % 3`.
func (p *exprParser) castUnit(first bool) bool {
	t := p.cur()
	next := p.toks[min(p.pos+1, len(p.toks)-1)]
	if t.SpaceBefore && !(first && next.Kind == token.EOF) {
		return false
	}
	switch t.Kind {
	case token.IDENT:
		return castUnits[t.Text] && !(next.Kind == token.LPAREN && !next.SpaceBefore)
	case token.PERCENT:
		return next.SpaceBefore || !startsTerm(next.Kind)
	}
	return false
}

// castUnits are the units a parenthesized number can be given. `in` is missing:
// `(a)in list` has the operator.
var castUnits = func() map[string]bool {
	units := map[string]bool{}
	for _, u := range strings.Fields(`em ex ch cap ic lh rem rex rch rcap ric rlh
		vw svw lvw dvw vh svh lvh dvh vi svi lvi dvi vb svb lvb dvb
		vmin svmin lvmin dvmin vmax svmax lvmax dvmax
		cqw cqh cqi cqb cqmin cqmax
		cm mm Q pt pc px deg grad rad turn s ms Hz kHz dpi dpcm dppx x fr`) {
		units[u] = true
	}
	return units
}()

// parseObject parses an object literal; the current token is its '{'. Pairs
// are separated by commas or semicolons, and empty entries are skipped, so
// the multi-line form (which the parser folds onto one line with commas, see
// joinObjectLiterals) may also end its lines with commas: `{, a: 1,, b: 2, }`.
// A key is a bare name or a quoted string; a value is a space list (a comma
// would end the pair).
func (p *exprParser) parseObject() (ast.Expr, error) {
	p.next() // consume '{'
	p.depth++
	defer func() { p.depth-- }()
	obj := &ast.Object{}
	for {
		switch p.cur().Kind {
		case token.COMMA, token.SEMI:
			p.next()
			continue
		case token.RBRACE:
			p.next()
			return obj, nil
		case token.IDENT, token.STRING:
		default:
			return nil, diag.Errorf(p.line, 0, "expected an object key or '}', got %q", p.cur().Text)
		}
		key := p.next().Text
		if p.cur().Kind != token.COLON {
			return nil, diag.Errorf(p.line, 0, "expected ':' after object key %q", key)
		}
		p.next()
		val, err := p.parseSpaceList()
		if err != nil {
			return nil, err
		}
		obj.Pairs = append(obj.Pairs, ast.ObjectPair{Key: key, Value: val})
	}
}

// parseOperand parses a single literal, identifier, call or parenthesized
// expression.
func (p *exprParser) parseOperand() (ast.Expr, error) {
	t := p.cur()
	switch t.Kind {
	case token.NUMBER:
		p.next()
		return &ast.NumberLit{Text: t.Text}, nil
	case token.COLOR:
		p.next()
		return &ast.ColorLit{Text: t.Text}, nil
	case token.STRING:
		p.next()
		return &ast.StringLit{Value: t.Text, Quote: t.Quote}, nil
	case token.IDENT:
		p.next()
		// A call requires the '(' glued to the identifier (CSS function-token
		// rule): `gutter (x)` is a space list, `gutter(x)` is a call.
		if p.cur().Kind == token.LPAREN && !p.cur().SpaceBefore {
			args, names, err := p.parseArgs()
			if err != nil {
				return nil, err
			}
			return &ast.Call{Name: t.Text, Args: args, Names: names}, nil
		}
		// `padding pad = 5px`: the assignment takes the rest of the list.
		if op := p.cur(); isAssignOp(op.Kind) {
			p.next()
			val, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			kind, val := expandAssign(op, &ast.Ident{Name: t.Text}, val)
			return &ast.AssignExpr{Assignment: &ast.Assignment{Name: t.Text, Op: kind, Value: val, Line: p.line}}, nil
		}
		return &ast.Ident{Name: t.Text}, nil
	case token.AMP:
		p.next()
		return &ast.Ident{Name: "&"}, nil
	case token.CODE:
		p.next()
		return parseCode(t, p.line)
	case token.AT:
		p.next()
		return &ast.PropRef{Name: t.Text[1:]}, nil
	case token.LBRACE:
		return p.parseObject()
	case token.LPAREN:
		p.next()
		if p.cur().Kind == token.RPAREN { // `()`: an empty list
			p.next()
			return &ast.List{}, nil
		}
		p.depth++
		e, err := p.parseValue()
		p.depth--
		if err != nil {
			return nil, err
		}
		if p.cur().Kind != token.RPAREN {
			return nil, diag.Errorf(p.line, 0, "expected ')'")
		}
		p.next()
		return e, nil
	case token.EOF:
		// The line ended where an operand was due (`width 1px +`).
		return nil, diag.Errorf(p.line, 0, "unexpected end of expression")
	default:
		return nil, diag.Errorf(p.line, 0, "unexpected %q in expression", t.Text)
	}
}

// parseArgs parses a parenthesized, comma-separated argument list. The opening
// '(' is the current token. Each argument may itself be a space-separated list,
// and may be passed by name (`alpha: 0.5`); names is nil when none is.
func (p *exprParser) parseArgs() (args []ast.Expr, names []string, err error) {
	p.next() // consume '('
	p.depth++
	p.callDepth++
	defer func() { p.depth--; p.callDepth-- }()
	if p.cur().Kind == token.RPAREN {
		p.next()
		return nil, nil, nil
	}
	for {
		name := ""
		if p.cur().Kind == token.IDENT && p.toks[p.pos+1].Kind == token.COLON {
			name = p.next().Text
			p.next()
		}
		arg, err := p.parseSpaceList()
		if err != nil {
			return nil, nil, err
		}
		names = addArgName(names, len(args), name)
		args = append(args, arg)
		if p.cur().Kind == token.COMMA {
			p.next()
			continue
		}
		break
	}
	if p.cur().Kind != token.RPAREN {
		return nil, nil, diag.Errorf(p.line, 0, "expected ')' or ',' in argument list")
	}
	p.next()
	return args, names, nil
}

// startsTerm reports whether a token can begin a primary expression (used to
// detect juxtaposition for space-separated lists).
func startsTerm(k token.Kind) bool {
	switch k {
	case token.NUMBER, token.COLOR, token.STRING, token.IDENT, token.LPAREN, token.AMP, token.LBRACE, token.AT, token.CODE:
		return true
	}
	return false
}

// infixBP returns the binding power of an infix operator, or 0 if not infix.
func infixBP(k token.Kind) int {
	switch k {
	// `**` shares the multiplicative level and associates left, as in
	// reference Stylus: 2 * 3 ** 2 is 36 and 2 ** 3 ** 2 is 64.
	case token.STAR, token.POW, token.SLASH, token.PERCENT:
		return 60
	case token.PLUS, token.MINUS:
		return 50
	// Ranges bind below arithmetic (1..n + 1 is 1..(n+1)) but above
	// comparisons.
	case token.DOTDOT, token.ELLIPSIS:
		return 45
	case token.LT, token.GT, token.LE, token.GE:
		return 40
	case token.EQ, token.NEQ:
		return 30
	case token.AND:
		return 20
	case token.OR:
		return 10
	}
	return 0
}
