package eval

import (
	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/value"
)

// The variables Stylus defines in the body of every function and mixin,
// besides `arguments` and `block`:
//
//	mixin             false in a function called for its value; otherwise
//	                  'root' or 'block', where the mixin was called
//	called-from       the names of the functions and mixins that led here,
//	                  nearest first
//	current-property  the property whose value is being computed, as a list of
//	                  its name and value, or null. In the value the call to this
//	                  function reads __CALL__
//
// They are looked up when a body uses one, rather than bound on every call. A
// variable or parameter of the same name hides them.

// propertyInProgress is a declaration whose value is being evaluated.
type propertyInProgress struct {
	name  string
	expr  ast.Expr
	scope *Scope
}

// enterCall notes that a function or mixin is running, for the names in
// ev.calling and what this file does with them. Call the result when it is done.
func (ev *evaluator) enterCall(name string) (leave func()) {
	ev.depth++
	ev.calling = append(ev.calling, name)
	ev.callProps = append(ev.callProps, ev.property)
	return func() {
		ev.depth--
		ev.calling = ev.calling[:len(ev.calling)-1]
		ev.callProps = ev.callProps[:len(ev.callProps)-1]
	}
}

// withProperty runs f with p as the current property.
func (ev *evaluator) withProperty(p *propertyInProgress, f func() error) error {
	prev := ev.property
	ev.property = p
	defer func() { ev.property = prev }()
	return f()
}

// introspect returns the value of one of these variables in the body running
// now. ok is false for any other name, and outside a body.
func (ev *evaluator) introspect(name string) (v value.Value, ok bool) {
	if len(ev.calling) == 0 || ev.cur == nil {
		return nil, false
	}
	switch name {
	case "mixin":
		if ev.cur.pure {
			return &value.Bool{}, true
		}
		if ev.cur.rule == nil {
			return &value.Str{Val: "root", Quote: '\''}, true
		}
		return &value.Str{Val: "block", Quote: '\''}, true

	case "called-from":
		list := &value.List{}
		for i := len(ev.calling) - 2; i >= 0; i-- {
			list.Items = append(list.Items, &value.Ident{Name: ev.calling[i]})
		}
		return list, true

	case "current-property":
		// The property at the time of the call, not one the body is setting.
		p := ev.callProps[len(ev.callProps)-1]
		if p == nil {
			return value.Null{}, true
		}
		out := []value.Value{&value.Str{Val: p.name, Quote: '\''}}
		// Another function in the value may ask for the property too. It gets the
		// name only, or the two would go on computing each other.
		if ev.maskingCall {
			return &value.List{Items: out}, true
		}
		ev.maskingCall = true
		defer func() { ev.maskingCall = false }()
		// The rest of the value may not be computable; then only the name is
		// known.
		if v, err := ev.evalExpr(maskCall(p.expr, ev.calling[len(ev.calling)-1]), p.scope); err == nil {
			out = append(out, v)
		}
		return &value.List{Items: out}, true
	}
	return nil, false
}

// maskCall returns e with every call of name, at any depth of its lists,
// replaced by the word __CALL__. e itself is left alone.
func maskCall(e ast.Expr, name string) ast.Expr {
	switch x := e.(type) {
	case *ast.Call:
		if x.Name == name {
			return &ast.Const{Value: value.Value(&value.Ident{Name: "__CALL__"})}
		}
	case *ast.List:
		items := make([]ast.Expr, len(x.Items))
		for i, it := range x.Items {
			items[i] = maskCall(it, name)
		}
		return &ast.List{Items: items, Comma: x.Comma}
	}
	return e
}
