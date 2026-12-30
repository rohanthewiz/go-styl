package eval

import (
	"slices"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/value"
)

// Property lookup: `@width` in a value is the value of the `width` declared
// before it in the same rule, or in the nearest enclosing rule that has one.
//
//	.a
//	  width 10px
//	  margin-left -(@width / 2)     -5px
//	  .b
//	    height @width               20px: in an enclosing rule, the last
//	  width 20px                    `width` wins, even one further down
//
// A property found nowhere is null. A mixin's body belongs to the rule it is
// called from, so it reads and adds that rule's properties.

// ruleProps holds the properties a rule has declared so far.
type ruleProps struct {
	set   []propValue
	outer *ruleProps // the enclosing rule's; nil at the root
	ctx   *execCtx   // the context the rule's own body runs in
}

type propValue struct {
	name string
	val  value.Value
	// refs are the custom properties the declaration read (migration only),
	// so that a value taken from it can be reported as frozen.
	refs []string
}

// blockRun is how far execBlock (or the migration's walk) has got in a list of
// statements. Runs link outward through the blocks of one context: a
// condition's body, then the rule's body around it.
type blockRun struct {
	stmts []ast.Stmt
	next  int // index of the first statement not started yet
	outer *blockRun
}

// openRule gives child, the context of a new rule or at-rule body inside ctx,
// its own properties.
func openRule(child, ctx *execCtx) {
	child.props = &ruleProps{outer: ctx.props, ctx: child}
}

// noteProp records a declaration for later lookups.
func (ctx *execCtx) noteProp(name string, v value.Value, refs []string) {
	if ctx.props != nil {
		ctx.props.set = append(ctx.props.set, propValue{name: name, val: v, refs: refs})
	}
}

// lookupProp finds the property that `@name` refers to at the statement
// executing now. ok is false when there is none.
func (ev *evaluator) lookupProp(name string) (p propValue, ok bool, err error) {
	if ev.cur == nil {
		return propValue{}, false, nil
	}
	for rp := ev.cur.props; rp != nil; rp = rp.outer {
		// In the rule itself only what is above counts. An enclosing rule
		// counts as a whole, as in Stylus, so its later declarations are
		// evaluated early.
		if rp != ev.cur.props {
			if p, ok, err = ev.laterProp(rp, name); ok || err != nil {
				return p, ok, err
			}
		}
		for i := len(rp.set) - 1; i >= 0; i-- {
			if rp.set[i].name == name {
				return rp.set[i], true, nil
			}
		}
	}
	return propValue{}, false, nil
}

// laterProp evaluates the last declaration of name that the rule has not
// reached yet. Only declarations written directly in the rule's body are seen:
// those of a mixin called further down don't exist yet.
func (ev *evaluator) laterProp(rp *ruleProps, name string) (propValue, bool, error) {
	var found *ast.Declaration
	for run := rp.ctx.run; run != nil; run = run.outer {
		// The outermost block's rest comes last in the source, so a match in
		// it replaces one from a block inside it.
		for _, s := range run.stmts[run.next:] {
			if d, ok := s.(*ast.Declaration); ok && d.Property == name {
				found = d
			}
		}
	}
	if found == nil {
		return propValue{}, false, nil
	}
	if _, isMixin := ev.callee(name, rp.ctx.scope); isMixin && !slices.Contains(ev.calling, name) {
		return propValue{}, false, nil // a mixin call, not a property
	}
	prev := ev.cur
	ev.cur = rp.ctx
	defer func() { ev.cur = prev }()
	v, err := ev.evalExpr(found.Value, rp.ctx.scope)
	return propValue{name: name, val: v, refs: ev.varRefs(found.Value, rp.ctx.scope)}, err == nil, err
}

// evalPropRef evaluates `@name`.
func (ev *evaluator) evalPropRef(r *ast.PropRef) (value.Value, error) {
	p, ok, err := ev.lookupProp(r.Name)
	if err != nil {
		return nil, err
	}
	if !ok {
		return value.Null{}, nil
	}
	return p.val, nil
}
