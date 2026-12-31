package eval

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/builtin"
	"github.com/rohanthewiz/go-styl/internal/parser"
	"github.com/rohanthewiz/go-styl/internal/value"
)

// Functions and blocks as values, and arguments passed by name.
//
// Code is carried by value.Ident.Ref, next to the name it goes by. A word that
// names a mixin is still that word for everything that looks at its text
// (`display flex` prints flex in a sheet with a flex() mixin); only a call or a
// `{slot}` looks at what it refers to.

// Names of code literals, for error messages. They can't be written in a sheet.
const (
	anonFuncName  = "@()"
	blockLitName  = "@block"
	blockKindName = "atblock" // typeof() of a block, as in Stylus
)

// codeRef makes the value for a function or a block.
func funcValue(name string, cl *Closure) value.Value {
	return &value.Ident{Name: name, Ref: cl, Kind: "function"}
}

func blockValue(name string, blk *passedBlock) value.Value {
	return &value.Ident{Name: name, Ref: blk, Kind: blockKindName}
}

// noBlock is the value of `block` in a mixin called without one: false as a
// condition, so `if block` can ask. (In Stylus it is always true.)
func noBlock() value.Value { return &value.Ident{Name: "block", Ref: value.Absent} }

// vendors is the variable that Stylus sheets loop over to write out prefixed
// properties. (Stylus also reads it, to prefix @keyframes; go-styl doesn't
// prefix anything by itself.)
var vendors = &value.List{Items: []value.Value{
	&value.Ident{Name: "moz"}, &value.Ident{Name: "webkit"}, &value.Ident{Name: "o"}, &value.Ident{Name: "ms"}, &value.Ident{Name: "official"},
}}

// evalWord evaluates a bare word that names no variable.
func (ev *evaluator) evalWord(name string, scope *Scope) value.Value {
	if name == "block" && ev.cur != nil && ev.cur.mixin != "" {
		// The block the mixin was called with. As a property's value it still
		// prints as the CSS keyword.
		if ev.cur.block != nil {
			return blockValue(name, ev.cur.block)
		}
		return noBlock()
	}
	switch name {
	case "mixin", "called-from", "current-property":
		if v, ok := ev.introspect(name); ok {
			return v
		}
		if name != "mixin" {
			return value.Null{} // outside any body; neither is a word of CSS
		}
	}
	switch name { // the constants Stylus defines
	case "PI":
		return &value.Number{Num: math.Pi}
	case "vendors":
		return vendors
	}
	// funcNames spares the scope walk for the words that are plain CSS.
	if ev.funcNames[name] {
		if cl, ok := scope.GetFunc(name); ok {
			return funcValue(name, cl)
		}
	}
	if isBuiltinName(name) {
		return &value.Ident{Name: name, Kind: "function"} // for type(); it prints as the word
	}
	return &value.Ident{Name: name}
}

// callee finds the user function that name calls: a definition, or a variable
// or parameter holding a function. Of the two, the one in the innermost scope
// wins, so a parameter `add` hides an outer add().
func (ev *evaluator) callee(name string, scope *Scope) (*Closure, bool) {
	for sc := scope; sc != nil; sc = sc.parent {
		if f, ok := sc.funcs[name]; ok {
			return f, true
		}
		if v, ok := sc.vars[name]; ok {
			if id, ok := value.Deref(value.First(v)).(*value.Ident); ok {
				if cl, ok := id.Ref.(*Closure); ok {
					return cl, true
				}
			}
		}
	}
	return nil, false
}

// builtinAlias returns the built-in that a variable or parameter called name
// stands for (`apply(lighten, …)`), or name itself.
func builtinAlias(name string, scope *Scope) string {
	v, ok := scope.Get(name)
	if !ok {
		return name
	}
	if id, ok := value.Deref(v).(*value.Ident); ok && isBuiltinName(id.Name) {
		return id.Name
	}
	return name
}

// isCode reports whether v is, or contains, a literal function or block, which
// has no CSS form.
func isCode(v value.Value) bool {
	switch t := value.Deref(v).(type) {
	case *value.Ident:
		return t.Name == anonFuncName || t.Name == blockLitName
	case *value.List:
		return slices.ContainsFunc(t.Items, isCode)
	}
	return false
}

// --- arguments ---

// callArgs are the evaluated arguments of a call.
type callArgs struct {
	items []value.Value // passed by position
	comma bool          // see ast.MixinCall.CommaArgs
	named []namedArg    // passed by name (`pad(top: 1px)`), in source order
}

type namedArg struct {
	name string
	val  value.Value
	expr ast.Expr
}

// take removes and returns the argument passed by name.
func (a *callArgs) take(name string) (value.Value, bool) {
	for i, n := range a.named {
		if n.name == name {
			a.named = slices.Delete(slices.Clone(a.named), i, i+1)
			return n.val, true
		}
	}
	return nil, false
}

// evalCallArgs evaluates arguments in source order. names is parallel to exprs,
// "" for one passed by position, or nil when all are. eval evaluates one
// argument: evalExpr, but for the math functions of CSS (see cssmath.go).
func (ev *evaluator) evalCallArgs(exprs []ast.Expr, names []string, scope *Scope,
	eval func(ast.Expr, *Scope) (value.Value, error)) (callArgs, error) {

	var out callArgs
	vals := make([]value.Value, len(exprs))
	for i, e := range exprs {
		v, err := eval(e, scope)
		if err != nil {
			return out, err
		}
		vals[i] = v
	}
	if names == nil {
		out.items = vals
		return out, nil
	}
	for i, v := range vals {
		if names[i] == "" {
			out.items = append(out.items, v)
		} else {
			out.named = append(out.named, namedArg{name: names[i], val: v, expr: exprs[i]})
		}
	}
	return out, nil
}

// placeNamed puts a built-in's arguments in the order of its parameters.
// Built-ins take their arguments by position, so the names come from the
// signature. A function with several forms uses the one that has every name
// and as many parameters as there are arguments. The call returned has its
// argument expressions in the same order.
func placeNamed(c *ast.Call, args callArgs) (*ast.Call, []value.Value, error) {
	if args.named == nil {
		return c, args.items, nil
	}
	sigs := builtin.Signatures(c.Name)
	if sig, ok := ctxBuiltinSigs[c.Name]; ok {
		sigs = []string{sig}
	}
	total := len(args.items) + len(args.named)
	var params []string
	unknown := args.named[0].name
	for _, sig := range sigs {
		ps := builtin.ParamNames(sig)
		bad := slices.IndexFunc(args.named, func(n namedArg) bool { return !slices.Contains(ps, n.name) })
		if bad >= 0 {
			unknown = args.named[bad].name
			continue
		}
		if params == nil || len(ps) == total {
			params = ps
		}
	}
	if params == nil {
		return nil, nil, fmt.Errorf("%s() has no parameter %q", c.Name, unknown)
	}

	byPos := make([]ast.Expr, 0, len(args.items))
	for i, e := range c.Args {
		if c.Names[i] == "" {
			byPos = append(byPos, e)
		}
	}
	out := &ast.Call{Name: c.Name}
	var vals []value.Value
	next := 0
	placed := 0
	for i, p := range params {
		if k := slices.IndexFunc(args.named, func(n namedArg) bool { return n.name == p }); k >= 0 {
			vals, out.Args = append(vals, args.named[k].val), append(out.Args, args.named[k].expr)
			placed++
			continue
		}
		if next < len(args.items) {
			vals, out.Args = append(vals, args.items[next]), append(out.Args, byPos[next])
			next++
			continue
		}
		if placed < len(args.named) {
			return nil, nil, fmt.Errorf("%s() is missing its argument %q", c.Name, params[i])
		}
	}
	// What is left goes to a rest parameter, or is reported by the function.
	return &ast.Call{Name: out.Name, Args: append(out.Args, byPos[next:]...)}, append(vals, args.items[next:]...), nil
}

// --- block slots ---

// blockSlot resolves a `{expr}` line executed in ctx to the statements it runs
// and the context to run them in. That context joins the lexical side of where
// the block was written (scope, file, import dir, enclosing mixin and its
// block) with the emission side of the slot (rule, selectors, sink, media,
// class prefix). The block gets a child scope, as a ruleset body does, so its
// assignments stay local.
//
// `{block}` in a mixin called without one is an empty slot, as in Stylus, so a
// mixin can take an optional block: nothing runs. Outside any mixin Stylus
// ignores it too, but there it can only be a mistake, so it is reported.
func (ev *evaluator) blockSlot(s *ast.BlockSlot, ctx *execCtx) (*execCtx, []ast.Stmt, error) {
	blk := ctx.block
	if id, ok := s.X.(*ast.Ident); !ok || id.Name != "block" || blk == nil {
		if ok && id.Name == "block" && !ctx.scope.Has("block") {
			if ctx.mixin == "" {
				return nil, nil, fmt.Errorf("{block} is only valid inside a mixin body")
			}
			return ctx, nil, nil
		}
		v, err := ev.evalExpr(s.X, ctx.scope)
		if err != nil {
			return nil, nil, err
		}
		v = value.Deref(value.First(v))
		switch t := v.(type) {
		case *value.Hash:
			// An object's keys are properties and selectors, written where the
			// slot is, so they run in its own context.
			stmts, err := ev.objectStmts(t, s, 0)
			return ctx, stmts, err
		case value.Null, *value.Null:
			return ctx, nil, nil
		case *value.Ident:
			if t.Ref == value.Absent {
				return ctx, nil, nil
			}
			blk, _ = t.Ref.(*passedBlock)
		default:
			blk = nil
		}
		if blk == nil {
			return nil, nil, fmt.Errorf("{%s} is not a block (got %s %s)", slotText(s.X), v.TypeName(), v.CSS(true))
		}
	}
	child := &execCtx{scope: blk.scope.Child(), file: blk.file, dir: blk.dir, mixin: blk.mixin, block: blk.outer,
		rule: ctx.rule, parents: ctx.parents, sink: ctx.sink, stack: ctx.stack, media: ctx.media, at: ctx.at, props: ctx.props,
		prefix: ctx.prefix, propRule: ctx.propRule, home: blk}
	return child, blk.body, nil
}

// slotText names a slot's expression in an error.
func slotText(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.Member:
		return slotText(x.X) + "." + x.Name
	case *ast.Index:
		return slotText(x.X) + "[…]"
	}
	return "…"
}

// maxObjectDepth bounds how deep objectStmts nests, since an object can contain
// itself.
const maxObjectDepth = 64

// objectStmts turns an object into the statements it stands for in a `{slot}`:
//
//	{width: 10px, '&:hover': {color: red}, '@media print': {top: 0}}
//
//	width 10px
//	&:hover
//	  color red
//	@media print
//	  top 0
//
// In a sandbox each of them counts as a statement here already: an object that is
// in many places stands for its statements in every one of them.
func (ev *evaluator) objectStmts(h *value.Hash, at *ast.BlockSlot, depth int) ([]ast.Stmt, error) {
	if depth > maxObjectDepth {
		return nil, fmt.Errorf("object nested more than %d levels deep", maxObjectDepth)
	}
	var out []ast.Stmt
	for _, key := range h.Keys() {
		if err := ev.tick(); err != nil {
			return nil, err
		}
		v, _ := h.Get(key)
		inner, ok := value.Deref(v).(*value.Hash)
		if !ok {
			out = append(out, &ast.Declaration{Property: key, Value: &ast.Const{Value: v}, Line: at.Line, Col: at.Col})
			continue
		}
		body, err := ev.objectStmts(inner, at, depth+1)
		if err != nil {
			return nil, err
		}
		if name, ok := strings.CutPrefix(key, "@"); ok {
			name, params, _ := strings.Cut(name, " ")
			out = append(out, &ast.AtRule{Name: name, Params: strings.TrimSpace(params), Body: body, Line: at.Line, Col: at.Col})
			continue
		}
		out = append(out, &ast.RuleSet{Selectors: parser.SplitSelectors(key), Body: body, Line: at.Line, Col: at.Col})
	}
	return out, nil
}
