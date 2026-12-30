package parser

import (
	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/token"
)

// Word operators: `is`, `isnt`, `and`, `or`, `not`, `in` and their
// multi-word forms.
//
// The lexer emits them as plain IDENTs and only the expression parser gives
// them meaning, by position: a word is an operator where an operator can
// stand (after an operand) and a name everywhere else. Reserving them in the
// lexer instead would break object keys ({is: 1}), member names (obj.or) and
// anything else that reads an IDENT.

// wordOp describes a word operator found in infix position.
type wordOp struct {
	op      token.Kind // the ast op it stands for
	words   int        // how many IDENT tokens spell it
	bp      int        // binding power, on infixBP's scale
	negate  bool       // wrap the result in NOT (`is not a`, `not in`)
	postfix bool       // takes no right operand (`is defined`)
}

// Binding powers of the operators that have no symbol. The rest take their
// symbol's from infixBP. From Stylus's grammar:
//
//	and/or  <  is a  <  ==  <  in  <  comparisons  <  …  <  * /  <  is defined
const (
	bpIsA     = 25
	bpIn      = 35
	bpDefined = 70
)

// wordOpAt returns the word operator starting at token i, taken to be in
// infix position (an operand came before it).
//
//	is, isnt, is not     ==, !=, !=
//	and, or              &&, ||
//	in, not in           membership
//	is a, is not a       type test
//	is defined, is not defined
//
// `is not defined`, `is not a` and `not in` go beyond Stylus. It rejects the
// last, and reads the first two as `!=` against the word "defined" or "a",
// which is always true; here they mean what they say.
func (p *exprParser) wordOpAt(i int) (wordOp, bool) {
	word := func(n int) string {
		if i+n < len(p.toks) && p.toks[i+n].Kind == token.IDENT {
			return p.toks[i+n].Text
		}
		return ""
	}
	switch word(0) {
	case "and":
		return wordOp{op: token.AND, words: 1, bp: infixBP(token.AND)}, true
	case "or":
		return wordOp{op: token.OR, words: 1, bp: infixBP(token.OR)}, true
	case "isnt":
		return wordOp{op: token.NEQ, words: 1, bp: infixBP(token.NEQ)}, true
	case "in":
		return wordOp{op: token.IN, words: 1, bp: bpIn}, true
	case "not":
		if word(1) == "in" {
			return wordOp{op: token.IN, words: 2, bp: bpIn, negate: true}, true
		}
	case "is":
		n, negate := 1, false
		if word(1) == "not" {
			n, negate = 2, true
		}
		switch word(n) {
		case "defined":
			return wordOp{op: token.DEFINED, words: n + 1, bp: bpDefined, negate: negate, postfix: true}, true
		case "a":
			// Only with a type name after it. In `tag is a` the "a" is the
			// value being compared.
			if p.operandAt(i + n + 1) {
				return wordOp{op: token.ISA, words: n + 1, bp: bpIsA, negate: negate}, true
			}
		}
		if negate {
			return wordOp{op: token.NEQ, words: 2, bp: infixBP(token.NEQ)}, true
		}
		return wordOp{op: token.EQ, words: 1, bp: infixBP(token.EQ)}, true
	}
	return wordOp{}, false
}

// operandAt reports whether token i starts an operand: a term that isn't
// itself a word operator.
func (p *exprParser) operandAt(i int) bool {
	if i >= len(p.toks) || !startsTerm(p.toks[i].Kind) {
		return false
	}
	_, isOp := p.wordOpAt(i)
	return !isOp
}

// notPrefixAt reports whether token i is the prefix operator `not`. It needs
// something to negate, so a lone or trailing `not` stays a word.
//
// Glued to a parenthesis, `not(x)` is a negation in a condition or an
// assignment, but in a property value or a call's arguments it stays the CSS
// text it is in Stylus, the same line `in` draws (ast.Binary.InText).
func (p *exprParser) notPrefixAt(i int) bool {
	if t := p.toks[i]; t.Kind != token.IDENT || t.Text != "not" || i+1 >= len(p.toks) {
		return false
	}
	switch next := p.toks[i+1]; next.Kind {
	case token.NOT, token.MINUS, token.PLUS:
		return true
	case token.LPAREN:
		if !next.SpaceBefore && (p.propValue || p.callDepth > 0) {
			return false
		}
	}
	return p.operandAt(i + 1)
}

// exprStatement parses a line that could be read as `property value` but is
// an expression, typically a function's implicit return value:
//
//	n is 5          not the property "n" with the value "is 5"
//	not a
//	type(x) is 'unit'
//	a + b            in a function's body
//
// The line qualifies when it parses as one operation, not a list
// (`color x or red` is a list, so a declaration), and either a word operator
// joins its first operand or it starts with a call, since a property name is
// never glued to a '('. An explicit colon always makes a declaration.
//
// In a function's body a `+` or `-` after the first name also makes one,
// unless it is a sign: `margin -5px` is a declaration anywhere. (The other
// operators can't start a value, so those lines never read as declarations.)
//
// nil means the line is not such an expression.
func exprStatement(toks []token.Token, ln *line) ast.Expr {
	if len(toks) < 3 || toks[0].Kind != token.IDENT || toks[1].Kind == token.COLON {
		return nil
	}
	// Cheap tests first: nearly every line is a declaration, and parsing
	// each one twice would show in compile times.
	call := toks[1].Kind == token.LPAREN && !toks[1].SpaceBefore
	if !call {
		scan := &exprParser{toks: toks}
		found := scan.notPrefixAt(0) || ln.inFunc && infixBP(toks[1].Kind) > 0 && !scan.unaryPos(1)
		for i := 1; i < len(toks) && !found; i++ {
			_, found = scan.wordOpAt(i)
		}
		if !found {
			return nil
		}
	}
	e, err := parseExpr(toks, ln.srcLine)
	if err != nil {
		return nil
	}
	if !isOperation(e) {
		return nil
	}
	return e
}

// isOperation reports whether e is one operation rather than a value or list.
func isOperation(e ast.Expr) bool {
	switch e.(type) {
	case *ast.Unary, *ast.Binary, *ast.Ternary:
		return true
	}
	return false
}
