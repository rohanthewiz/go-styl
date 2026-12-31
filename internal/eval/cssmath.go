package eval

import (
	"fmt"
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/token"
	"github.com/rohanthewiz/go-styl/internal/value"
)

// CSS's own min(), max() and clamp().
//
// Whether 100% is less than 500px is only known in the browser, so a call whose
// units don't convert into each other stays in the CSS, and so does a sum in its
// arguments. Everything that can be computed still is:
//
//	min(10px, 5px * 3)               10px
//	min(100%, 500px)                 min(100%, 500px)
//	min(100% - pad * 2, 500px)       min(100% - 40px, 500px)     (pad = 20px)
//	clamp(1rem, 2vw + 1rem, 3rem)    clamp(1rem, 2vw + 1rem, 3rem)
//
// Stylus compares and adds the bare amounts (100%, and 3vw for the sum), which
// is never what was meant. Unlike in calc(), which the lexer takes as raw text,
// variables are evaluated: these were built-ins before CSS had them, and sheets
// pass variables to them.
//
// The way through evalCall:
//
//	arguments ── evalMathExpr ──► numbers, cssOps, CSS calls
//	                                   │
//	             clamp() ──────────────┼──► mathCall      written as CSS
//	             min(), max() ─ keepMinMax? ─ yes ──► mathCall
//	                                   └───── no ───► the built-in

// allProps is the value of evaluator.inlined that stands for every custom
// property, set in queries and interpolation. It can't be the name of one.
const allProps = "*"

// isMathFunc reports whether name is a function handled here. A function of the
// sheet with the same name goes first (see evalCall).
func isMathFunc(name string) bool {
	return name == "min" || name == "max" || name == "clamp"
}

// cssOp is an operation left for the browser, such as `100% - 20px`. It only
// exists between evalMathExpr and mathCall, which turns it into text, so no
// other code meets this type.
type cssOp struct {
	text string
	prec int    // calcPrec of its operator, to know when it needs parentheses
	unit string // the first unit in it, see mathText

	// What text was made from, for mapVars.
	op   token.Kind
	l, r value.Value
}

func (o *cssOp) TypeName() string { return "ident" }
func (o *cssOp) String() string   { return o.text }
func (o *cssOp) CSS(bool) string  { return o.text }

// evalMathExpr evaluates an argument of a math function. It differs from
// evalExpr only in the arithmetic written in the argument itself: a variable or
// a function's result was computed by Stylus's rules before it got here.
func (ev *evaluator) evalMathExpr(e ast.Expr, scope *Scope) (value.Value, error) {
	switch x := e.(type) {
	case *ast.Ternary:
		cond, err := ev.evalExpr(x.Cond, scope)
		if err != nil {
			return nil, err
		}
		if value.Truthy(cond) {
			return ev.evalMathExpr(x.Then, scope)
		}
		return ev.evalMathExpr(x.Else, scope)

	case *ast.Unary:
		if x.Op != token.MINUS {
			break
		}
		v, err := ev.evalMathExpr(x.X, scope)
		if err != nil {
			return nil, err
		}
		if isCSSMath(v) {
			// CSS has no minus sign for a call or parentheses.
			return ev.mathOp(token.STAR, &value.Number{Num: -1}, v), nil
		}
		return ev.evalExpr(&ast.Unary{Op: x.Op, X: &ast.Const{Value: v}}, scope)

	case *ast.Binary:
		if !isCalcOp(x.Op) || x.Literal {
			break
		}
		l, err := ev.evalMathExpr(x.L, scope)
		if err != nil {
			return nil, err
		}
		r, err := ev.evalMathExpr(x.R, scope)
		if err != nil {
			return nil, err
		}
		if keepOp(x.Op, l, r) {
			return ev.mathOp(x.Op, l, r), nil
		}
		// Everything else is ordinary arithmetic. The operands are passed on as
		// values, since evaluating them again could repeat a side effect.
		return ev.evalExpr(&ast.Binary{Op: x.Op, L: &ast.Const{Value: l}, R: &ast.Const{Value: r}}, scope)
	}
	return ev.evalExpr(e, scope)
}

// keepOp reports whether an operation has to be left for the browser: one side
// already is, or the two can't be added up. Multiplying and dividing numbers is
// always computed, as CSS needs a side without a unit there and that works.
func keepOp(op token.Kind, l, r value.Value) bool {
	ln, lnum := value.Deref(l).(*value.Number)
	rn, rnum := value.Deref(r).(*value.Number)
	if lnum && rnum {
		return (op == token.PLUS || op == token.MINUS) && !value.Convertible(ln.Unit, rn.Unit)
	}
	return (lnum || isCSSMath(l)) && (rnum || isCSSMath(r))
}

// isCSSMath reports whether v is an amount only the browser knows: a kept
// operation, or a call (`var(--x)`, `calc(…)`, `env(…)`, a kept min()). A plain
// word is not, because it is most likely a misspelled variable.
func isCSSMath(v value.Value) bool {
	switch t := value.Deref(v).(type) {
	case *cssOp:
		return true
	case *value.Ident:
		return t.Ref == nil && strings.HasSuffix(t.Name, ")") && strings.IndexByte(t.Name, '(') > 0
	}
	return false
}

// mathOp writes an operation as CSS.
func (ev *evaluator) mathOp(op token.Kind, l, r value.Value) *cssOp {
	unit := firstUnit(l, r)
	zeroUnit := ""
	if op == token.PLUS || op == token.MINUS {
		zeroUnit = unit // a factor of 0 has no unit
	}
	return &cssOp{
		text: calcJoin(op, ev.mathText(l, zeroUnit), mathPrec(l), ev.mathText(r, zeroUnit), mathPrec(r)),
		prec: calcPrec(op),
		unit: unit,
		op:   op, l: l, r: r,
	}
}

func mathPrec(v value.Value) int {
	if o, ok := v.(*cssOp); ok {
		return o.prec
	}
	return calcAtom
}

// firstUnit is the first unit found among vals, or "".
func firstUnit(vals ...value.Value) string {
	for _, v := range vals {
		unit := ""
		switch t := value.Deref(v).(type) {
		case *value.Number:
			unit = t.Unit
		case *cssOp:
			unit = t.unit
		}
		if unit != "" {
			return unit
		}
	}
	return ""
}

// mathText is v's text inside a math function. A zero needs its unit there:
// `max(0, 1vw)` and `100% - 0` are invalid, and the browser drops the whole
// declaration. So a 0 without a unit gets the given one (0 is the same amount in
// any), and compressing doesn't shorten 0px to 0. Other numbers without a unit
// stay as they are, since the unit would be a guess.
func (ev *evaluator) mathText(v value.Value, unit string) string {
	if n, ok := v.(*value.Number); ok && (&value.Number{Num: n.Num}).CSS(true) == "0" {
		if n.Unit != "" {
			unit = n.Unit
		}
		return "0" + unit
	}
	return v.CSS(ev.opts.Pretty)
}

// mathCall writes a call of a math function as CSS. An exposed variable
// (Options.CustomProperties) prints as var(--name), but that is invalid in a
// query and in a selector, so there its value is written out.
func (ev *evaluator) mathCall(name string, args []value.Value) value.Value {
	if ev.inlined == allProps {
		var byValue func(w *value.Var) value.Value
		byValue = func(w *value.Var) value.Value { return ev.mapVars(w.Inner, byValue) }
		args = ev.mapEach(args, byValue)
	}
	sep := ","
	if ev.opts.Pretty {
		sep = ", "
	}
	return cssCall(args, func(args []value.Value) string {
		unit := firstUnit(args...)
		parts := make([]string, len(args))
		for i, a := range args {
			parts[i] = ev.mathText(a, unit)
		}
		return name + "(" + strings.Join(parts, sep) + ")"
	})
}

// keepMinMax decides whether a min() or max() has to stay in the CSS, and
// returns its operands: the arguments, or the items of a list that is the only
// one, as for the built-in.
func keepMinMax(name string, args []value.Value) (operands []value.Value, keep bool, err error) {
	if len(args) == 1 {
		if l, ok := value.Deref(args[0]).(*value.List); ok {
			args = l.Items
		}
	}
	// Units either convert into each other or don't, so comparing all of them
	// with the first one is enough.
	unit := firstUnit(args...)
	for i, a := range args {
		switch t := value.Deref(a).(type) {
		case *value.Number:
			keep = keep || !value.Convertible(unit, t.Unit)
		case *value.Str:
			// Text the author wrote as CSS: unquote("2vw + 1rem"), s(…).
			if t.Quote != 0 {
				return nil, false, notANumber(name, i, a)
			}
			keep = true
		case *value.Ident:
			// A word is most likely a misspelled variable, unless a built-in
			// computed it: then it is text, like the unquoted string above.
			if !t.Computed && !isCSSMath(a) {
				return nil, false, notANumber(name, i, a)
			}
			keep = true
		default:
			if !isCSSMath(a) {
				return nil, false, notANumber(name, i, a)
			}
			keep = true
		}
	}
	return args, keep, nil
}

// notANumber is the error the built-in gives. It is made here because the
// built-in would blame the first argument that isn't a number, which can be a
// valid var().
func notANumber(name string, i int, v value.Value) error {
	return fmt.Errorf("%s() argument %d must be a number, got %s", name, i+1, v.TypeName())
}
