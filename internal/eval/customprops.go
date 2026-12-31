package eval

import (
	"strings"

	"github.com/rohanthewiz/go-styl/internal/css"
	"github.com/rohanthewiz/go-styl/internal/value"
)

// Options.CustomProperties: root variables exposed as CSS custom properties.
//
// A custom property that refers to itself, directly or through others, is
// invalid, and so is every declaration that reads it. A sheet can assign a
// variable from itself, though, because each reference means the value at that
// point. Two places write such a value out:
//
//	l = l 2px       when l is evaluated (evaluator.inlined)
//
//	t = l 2px       at the end (settleProps), because t was made before it
//	l = t           was known that l would be assigned from it
//
// Any other reference to an old value is left alone, and so gets the new one:
//
//	l = #fff
//	m = 1px solid l     --m: 1px solid var(--l), which is black
//	l = #000
//
// The same goes for a plain copy: with m = l, --m is var(--l) (N-090, copied).
//
// In Stylus m stays white. This differs on purpose (N-080): a default that is
// overridden further down is the usual reason to assign a token twice, and with
// #fff written out, a theme that changes --l at runtime would no longer reach m.
// Doing it for :root alone would also leave the rules above the second assignment
// with the new value, since their declarations are text by the time it is known.
//
// So a reference stays live for as long as it is a value. Once it is text
// it can't be written out any more, and var() means nothing in a string, a
// selector or a query. So whatever computes from a value or makes text of it takes
// the compile-time value, however deep the variable is in there (concrete):
//
//	built-ins                  join(' ', 1px (l 2px)), sum(l 2px)
//	operators                  'x' + foo(l), foo(l) == foo(1px)
//	interpolation and url()    .a-{l 2px}
//	queries                    @media (min-width: foo(l))
//	keys of an object          obj[foo(l)]
//	the text of an object      'x' + {a: l}
//
// The exceptions are the built-ins that only hand a value on (handsOn), such as
// push(): what they return is still a value, and its items stay live.

// handsOnValues names the built-ins that return or store what they are given
// without computing from it. They get their arguments with the references inside
// still live, so that `box-shadow push(shadows, s)` follows a theme. For a
// built-in that is missing here the output is right but not live, so that is the
// safe default for a new one.
//
// merge(), extend() and remove() aren't here because it makes no difference to
// them: concrete doesn't look into an object. slice() is a case of its own, see
// handsOn.
var handsOnValues = map[string]bool{
	// Lists: the items end up in the result.
	"push": true, "append": true, "unshift": true, "prepend": true,
	"pop": true, "shift": true, "first": true, "last": true,
	"keys": true, "values": true, "clone": true,
	// These change a number and return anything else as it is.
	"remove-unit": true, "percent-to-decimal": true, "convert": true,
	// The value goes into a variable or a declaration.
	"define": true, "add-property": true,
	// The operator decides, as it does when it is written as one.
	"operate": true,
}

// handsOn reports whether a call of a built-in hands its arguments on. slice()
// does for a list, but of anything else it cuts the text.
func handsOn(name string, args []value.Value) bool {
	if name == "slice" && len(args) > 0 {
		_, isList := value.Deref(args[0]).(*value.List)
		return isList
	}
	return handsOnValues[name]
}

// takesObjects names the built-ins that can be given objects without printing or
// copying them. They pass an object on, change it or look only at its keys.
var takesObjects = map[string]bool{
	"push": true, "append": true, "unshift": true, "prepend": true,
	"pop": true, "shift": true, "first": true, "last": true, "slice": true,
	"keys": true, "values": true, "length": true, "list-separator": true,
	"merge": true, "extend": true, "remove": true,
	"typeof": true, "type": true, "define": true, "operate": true,
}

// concrete returns the compile-time value of v: without a reference to an
// exposed variable anywhere in it. value.Deref does that for v alone, not for
// what is inside a list or a CSS call.
//
//	v                  Deref              concrete
//	l                  1px                1px
//	l 2px              var(--l) 2px       1px 2px
//	foo(l)             foo(var(--l))      foo(1px)
//
// A value without references, nearly every one, is returned as it is and not
// copied. An object always is: it is shared by reference, so a copy would lose
// what is assigned to it later. It doesn't need one either, since an object prints
// and compares with the values of the variables in it (see value/print.go and
// value.Equal).
func (ev *evaluator) concrete(v value.Value) value.Value {
	v = value.Deref(v)
	if len(varsIn(nil, v)) == 0 {
		return v
	}
	return ev.mapVars(v, func(w *value.Var) value.Value { return ev.concrete(w.Inner) })
}

// wrapVar wraps a value bound to a CustomProperties-listed name in the root
// scope, so direct references render var(--name). Bindings in nested scopes
// (rule-local variables, function parameters) stay concrete — only root-level
// tokens become custom properties.
func (ev *evaluator) wrapVar(name string, scope *Scope, v value.Value) value.Value {
	if scope != ev.rootScope || !ev.customProps[name] {
		return v
	}
	return &value.Var{Name: propName(name), Inner: copied(propName(name), v)}
}

// copied returns the value for the custom property prop when v is assigned to it.
// That is v itself, so a copy of another exposed variable refers to it and follows
// a theme that changes it (N-090):
//
//	accent = #00f
//	link = accent     --link: var(--accent)
//
// The exception is a copy that comes from prop's own value. It would refer to
// itself, so it gets the value that is behind that:
//
//	l = 1px
//	m = l             m ──► l ──► 1px
//	l = m             l ──► 1px, and not l ──► m ──► l ──► 1px
//
// settleProps would break that circle too. Doing it here also means that no name is
// in a chain of copies twice. So a chain is never longer than the number of exposed
// variables, however often a loop copies them back and forth, and Deref stays cheap.
func copied(prop string, v value.Value) value.Value {
	for next := v; ; {
		w, ok := next.(*value.Var)
		if !ok {
			return v
		}
		if w.Name == prop {
			return w.Inner // prop isn't in there again, see above
		}
		next = w.Inner
	}
}

// propName is the custom property name of a variable, without the leading
// `--`. A `$` prefix is dropped (`$brand` is --brand): it isn't allowed in a
// CSS identifier.
func propName(name string) string { return strings.TrimPrefix(name, "$") }

// customPropsRule builds the :root rule declaring each exposed variable as a
// CSS custom property, in Options.CustomProperties order. Returns nil when
// none of the listed names ended up defined.
func (ev *evaluator) customPropsRule() *css.Rule {
	rule := &css.Rule{
		Selector:  ":root",
		Selectors: []string{":root"},
		Pos:       css.Pos{Line: 1, Col: 1},
	}
	for _, w := range ev.settleProps() {
		rule.Statements = append(rule.Statements, &css.Statement{
			Property: "--" + w.Name,
			Value:    w.Inner.CSS(ev.opts.Pretty),
			Pos:      css.Pos{Line: 1, Col: 1},
		})
	}
	if len(rule.Statements) == 0 {
		return nil
	}
	return rule
}

// settleProps returns the final binding of each exposed variable, without
// references that go around in a circle. It runs after the sheet.
//
// Every assignment makes a new Var, so a reference is stale when its Var isn't
// the final one of that name. Some reference in each circle is stale: a value
// only refers to Vars that were there before it, so final ones alone can't lead
// back to where they started. Writing out the stale ones is therefore enough,
// and it gives the value the variable had at that point. Stale references
// outside a circle stay as they are, see the top of this file:
//
//	l = 1px
//	m = l 2px     --m: var(--l) 2px   ──►  --m: 1px 2px
//	l = m 3px     --l: var(--m) 3px        --l: var(--m) 3px
//
// All properties in a circle are written out, and not just enough of them to break
// it. After a swap each one refers to an old value of the other. With only the
// first written out, the second would follow it, and both would have one value:
//
//	t = l         --l: var(--m)   ──►  --l: 2px, the old m
//	l = m         --m: var(--l)        --m: 1px, the old l
//	m = t
//
// Written-out text can refer to other variables and close another circle, hence
// the outer loop. It ends because a property is written out once: after that it
// has no stale references left.
func (ev *evaluator) settleProps() []*value.Var {
	var props []*value.Var
	final := map[string]*value.Var{}
	for _, name := range ev.opts.CustomProperties {
		v, ok := ev.rootScope.Get(name)
		if !ok {
			continue
		}
		w, ok := v.(*value.Var)
		if !ok || w.Name != propName(name) {
			// A loop variable of that name, which is bound without wrapVar.
			w = &value.Var{Name: propName(name), Inner: copied(propName(name), v)}
			ev.rootScope.Set(name, w)
		}
		props = append(props, w)
		final[w.Name] = w
	}

	var writeOut func(w *value.Var) value.Value
	writeOut = func(w *value.Var) value.Value {
		if final[w.Name] == w {
			return w
		}
		return ev.mapVars(w.Inner, writeOut)
	}
	settled := map[*value.Var]bool{}
	for {
		// Find them all before writing any out, as that breaks the circle.
		var circular []*value.Var
		for _, w := range props {
			if !settled[w] && refersToItself(w, final) {
				circular = append(circular, w)
			}
		}
		if len(circular) == 0 {
			return props
		}
		for _, w := range circular {
			// In place, so that what holds this Var sees it too.
			w.Inner = ev.mapVars(w.Inner, writeOut)
			settled[w] = true
		}
	}
}

// refersToItself reports whether following the references in w's value leads
// back to its name. They are followed by name, as the browser does.
func refersToItself(w *value.Var, final map[string]*value.Var) bool {
	seen := map[string]bool{}
	todo := varsIn(nil, w.Inner)
	for len(todo) > 0 {
		name := todo[len(todo)-1].Name
		todo = todo[:len(todo)-1]
		if name == w.Name {
			return true
		}
		if next := final[name]; next != nil && !seen[name] {
			seen[name] = true
			todo = varsIn(todo, next.Inner)
		}
	}
	return false
}

// cssCall makes the text of a CSS call. When the arguments refer to exposed
// variables, it keeps them, so that mapVars can write the call again.
func (ev *evaluator) cssCall(args []value.Value, write func([]value.Value) string) *value.Ident {
	id := &value.Ident{Name: write(args)}
	if len(varsIn(nil, args...)) > 0 {
		// An object can change after this, but the call is the text it had now.
		kept := make([]value.Value, len(args))
		for i, a := range args {
			kept[i] = ev.objectsAsText(a)
		}
		id.Call = &value.CSSCall{
			Args:  kept,
			Write: func(args []value.Value) *value.Ident { return ev.cssCall(args, write) },
			Plain: func() *value.Ident { return ev.concrete(id).(*value.Ident) },
		}
	}
	return id
}

// objectsAsText returns v with the text of each object in place of the object.
func (ev *evaluator) objectsAsText(v value.Value) value.Value {
	if !holdsObject(v) {
		return v
	}
	switch t := v.(type) {
	case *value.Hash:
		return &value.Ident{Name: t.CSS(ev.opts.Pretty)}
	case *value.List:
		items := make([]value.Value, len(t.Items))
		for i, it := range t.Items {
			items[i] = ev.objectsAsText(it)
		}
		return &value.List{Items: items, Comma: t.Comma}
	case *value.SlashList:
		return &value.SlashList{L: ev.objectsAsText(t.L), R: ev.objectsAsText(t.R)}
	case *value.Var:
		return &value.Var{Name: t.Name, Inner: ev.objectsAsText(t.Inner)}
	}
	return v
}

// varsIn appends the exposed variables that the text of vals refers to. There are
// none in the text of an object, which has their values.
func varsIn(out []*value.Var, vals ...value.Value) []*value.Var {
	for _, v := range vals {
		switch t := v.(type) {
		case *value.Var:
			out = append(out, t)
		case *value.List:
			out = varsIn(out, t.Items...)
		case *value.SlashList:
			out = varsIn(out, t.L, t.R)
		case *value.Ident:
			if t.Call != nil {
				out = varsIn(out, t.Call.Args...)
			}
		case *cssOp:
			out = varsIn(out, t.l, t.r)
		}
	}
	return out
}

// mapVars returns v with f applied to each exposed variable that varsIn finds.
// v itself doesn't change, as other variables can share it.
func (ev *evaluator) mapVars(v value.Value, f func(*value.Var) value.Value) value.Value {
	switch t := v.(type) {
	case *value.Var:
		return f(t)
	case *value.List:
		return &value.List{Items: ev.mapEach(t.Items, f), Comma: t.Comma}
	case *value.SlashList:
		return &value.SlashList{L: ev.mapVars(t.L, f), R: ev.mapVars(t.R, f)}
	case *value.Ident:
		if t.Call != nil {
			return t.Call.Write(ev.mapEach(t.Call.Args, f))
		}
	case *cssOp:
		return ev.mathOp(t.op, ev.mapVars(t.l, f), ev.mapVars(t.r, f))
	}
	return v
}

func (ev *evaluator) mapEach(vals []value.Value, f func(*value.Var) value.Value) []value.Value {
	out := make([]value.Value, len(vals))
	for i, v := range vals {
		out[i] = ev.mapVars(v, f)
	}
	return out
}
