package eval

import (
	"fmt"
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/builtin"
	"github.com/rohanthewiz/go-styl/internal/value"
)

// isDefined evaluates `name is defined`: whether name is a variable
// (including one set to null), a user mixin or function, a built-in, or a
// color keyword. That is Stylus's lookup, where all four share a namespace.
//
// Anything but a plain name is an error, as in Stylus. Evaluating
// `obj.key is defined` to a constant would hide the mistake; `'key' in obj`
// is the test for that.
func (ev *evaluator) isDefined(x ast.Expr, scope *Scope) (value.Value, error) {
	id, ok := x.(*ast.Ident)
	if !ok || strings.ContainsAny(id.Name, "({") { // url(…) and {interp} arrive as idents
		return nil, fmt.Errorf(`"is defined" needs a variable or function name on its left`)
	}
	if scope.Has(id.Name) || isFuncName(id.Name, scope) {
		return &value.Bool{Val: true}, nil
	}
	_, isColor := value.LookupNamedColor(id.Name)
	return &value.Bool{Val: isColor}, nil
}

// isA evaluates `v is a 'type'`. The type name is a string or a bare word;
// Stylus requires the string. Type names are those of typeof(), with three
// cases of their own:
//
//   - a list is tested by its first item, so `1px 2px is a 'unit'` holds
//   - a color is a 'color' and an 'rgba', and a color keyword is a color
//     rather than an 'ident'
//   - a word naming a mixin, function or built-in is a 'function'
func (ev *evaluator) isA(v, typ value.Value, scope *Scope) (value.Value, error) {
	var want string
	switch t := typ.(type) {
	case *value.Str:
		want = t.Val
	case *value.Ident:
		want = t.Name
	default:
		return nil, fmt.Errorf(`"is a" expects a type name such as 'unit', got %s`, typ.CSS(true))
	}

	if list, ok := v.(*value.List); ok && len(list.Items) > 0 {
		v = value.Deref(list.Items[0])
	}
	got := v.TypeName()
	if id, ok := v.(*value.Ident); ok {
		if _, isColor := value.LookupNamedColor(id.Name); isColor {
			got = "color"
		} else if isFuncName(id.Name, scope) {
			got = "function"
		}
	}
	return &value.Bool{Val: got == want || got == "color" && want == "rgba"}, nil
}

// isFuncName reports whether name can be called: a user mixin or function in
// scope, or a built-in.
func isFuncName(name string, scope *Scope) bool {
	if _, ok := scope.GetFunc(name); ok {
		return true
	}
	if _, ok := ctxBuiltins[name]; ok {
		return true
	}
	_, ok := builtin.Lookup(name)
	return ok
}
