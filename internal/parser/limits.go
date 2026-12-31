package parser

import (
	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/diag"
)

// Limits on the shape of a source. The parser and the evaluator call themselves for
// what is nested, and Go can't recover from a stack that overflows: it ends the
// program. A megabyte of `(` is enough for that. No sheet that someone wrote comes
// near these limits, so they always apply, not just in a sandbox.
const (
	// maxNesting is how deep blocks, brackets and operands may nest.
	maxNesting = 256
	// maxChain is how many operators or subscripts may follow each other in one
	// expression: 1 + 1 + 1 + …. The loop that reads them takes no stack, but the
	// tree it makes leans to the left and is as deep as the chain is long.
	maxChain = 10_000
)

func nestingError(line, col int) error {
	return diag.Errorf(line, col, "nested more than %d levels deep", maxNesting)
}

// CheckNesting reports an error for text that nests too deep, without a position.
// It is for text that a sheet computes, which the check of the source hasn't seen.
func CheckNesting(text string) error {
	if line, _ := tooDeep(text); line > 0 {
		return nestingError(0, 0)
	}
	return nil
}

// tooDeep returns where brackets in src nest too deep, or 0, 0. It runs before
// anything else looks at the source, because the steps that come before the parser,
// such as the brace scan, take a time that grows with the depth as well.
//
// `(` and `[` count for one line, like in the brace scan, as one that is never
// closed would otherwise count for the rest of the file. (An expression that goes on
// over many lines still has the parser's own limit.) In a string only `{` counts,
// as that can be interpolation.
func tooDeep(src string) (line, col int) {
	var quote byte
	braces, outside, brackets := 0, 0, 0 // outside is braces where the string began
	line = 1
	lineStart := 0
	for i := 0; i < len(src); i++ {
		switch c := src[i]; c {
		case '\n':
			if quote != 0 { // strings end with their line
				quote, braces = 0, outside
			}
			brackets = 0
			line, lineStart = line+1, i+1
		case '\\':
			if i+1 < len(src) && src[i+1] != '\n' {
				i++
			}
		case '"', '\'':
			switch quote {
			case 0:
				quote, outside = c, braces
			case c:
				quote, braces = 0, outside
			}
		case '/':
			if quote != 0 || i+1 >= len(src) {
				break
			}
			switch {
			case src[i+1] == '*':
				for i += 2; i < len(src) && !(src[i] == '/' && src[i-1] == '*'); i++ {
					if src[i] == '\n' {
						line, lineStart, brackets = line+1, i+1, 0
					}
				}
			case src[i+1] == '/' && (i == lineStart || src[i-1] == ' ' || src[i-1] == '\t'):
				for i+1 < len(src) && src[i+1] != '\n' {
					i++
				}
			}
		case '{':
			braces++
		case '}':
			braces = max(braces-1, 0)
			if quote == 0 {
				brackets = 0
			}
		case '(', '[':
			if quote == 0 {
				brackets++
			}
		case ')', ']':
			if quote == 0 {
				brackets = max(brackets-1, 0)
			}
		}
		if braces > maxNesting || brackets > maxNesting {
			return line, i - lineStart + 1
		}
	}
	return 0, 0
}

// enter counts one level of operands inside operands, until leave.
func (p *exprParser) enter() error {
	if p.nesting >= maxNesting {
		return nestingError(p.line, 0)
	}
	p.nesting++
	return nil
}

func (p *exprParser) leave() { p.nesting-- }

// under parses the operand of a prefix operator, which can have another one:
// `!!x`, `not not x`, `- - x`.
func (p *exprParser) under(parse func(*exprParser) (ast.Expr, error)) (ast.Expr, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer p.leave()
	return parse(p)
}

// chained counts one more operator or subscript of a chain in n.
func (p *exprParser) chained(n *int) error {
	if *n++; *n > maxChain {
		return diag.Errorf(p.line, 0, "more than %d operators in one expression", maxChain)
	}
	return nil
}
