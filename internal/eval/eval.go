// Package eval walks the AST, resolving variables/expressions to values and
// flattening nested rulesets into a CSS rule tree.
package eval

import (
	"fmt"
	"io/fs"
	"math"
	"slices"
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/builtin"
	"github.com/rohanthewiz/go-styl/internal/css"
	"github.com/rohanthewiz/go-styl/internal/diag"
	"github.com/rohanthewiz/go-styl/internal/parser"
	"github.com/rohanthewiz/go-styl/internal/token"
	"github.com/rohanthewiz/go-styl/internal/value"
)

// Options controls evaluation/rendering.
type Options struct {
	Pretty          bool
	MergeDuplicates bool
	Filename        string   // source path, used to position error messages
	BaseDir         string   // directory @import paths resolve against
	IncludePaths    []string // extra directories searched for @import
	FS              fs.FS    // when set, @import resolves through it instead of the OS
	// Globals defines variables in the root scope before the stylesheet
	// executes (see the public styl.Options.Globals for value conversion).
	Globals map[string]any
	// CustomProperties lists root-level variables to expose as CSS custom
	// properties (see the public styl.Options.CustomProperties).
	CustomProperties []string
	// Warn receives warn() messages; nil writes "Warning: msg" to stderr,
	// as the stylus CLI does.
	Warn func(msg string)
	// Source-map inputs (used by EvaluateMap/EvaluateFull).
	SourceMap     bool   // build a source map (EvaluateFull)
	SourceFile    string // .styl path recorded in the map's "sources"
	SourceContent string // original source text, embedded as "sourcesContent"
	OutFile       string // generated filename recorded in the map's "file"
	MapFile       string // where the map is written; "sources" are named relative to it (see sourcemap.go)
	// Sandbox, when non-nil, confines the compile for untrusted source: no
	// OS filesystem, vetted imports, and step/time/size budgets (see
	// sandbox.go). nil leaves every check off.
	Sandbox *Sandbox
}

// maxCallDepth bounds function/mixin call nesting so runaway recursion
// (a mixin calling itself without a base case) errors instead of exhausting
// the process stack.
const maxCallDepth = 256

// maxSelectors bounds a single rule's combined selector list. Nested
// comma-separated selector groups multiply, and recursive mixins can drive
// that growth exponentially.
const maxSelectors = 16384

type evaluator struct {
	opts        Options
	out         []css.Node            // top-level output nodes in encounter order
	rules       []*css.Rule           // every rule created (any nesting), for selector-exists()
	ext         evalExtends           // the same rules as nested in the source, for @extend
	importing   map[string]bool       // absolute paths currently being imported (cycle guard)
	required    map[string]bool       // paths already pulled in by @require (import-once set)
	depth       int                   // current function/mixin call depth
	calling     []string              // names of the functions and mixins running, as called
	property    *propertyInProgress   // the declaration being evaluated (see introspect.go)
	callProps   []*propertyInProgress // property at the time of each call in calling
	maskingCall bool                  // current-property is being computed
	deps        []string              // resolved paths of every inlined @import, in order
	scopeSel    string                // the selector of the last `@scope sel` without a block
	cached      map[string]int        // what +cache() has seen, by key (see evalCache)
	caching     int                   // how many +cache() blocks are running
	importers   []string              // directories of the files whose @imports are running, outermost first
	customProps map[string]bool       // variable names exposed as CSS custom properties
	rootScope   *Scope                // the stylesheet's root scope (custom props bind here)
	inlined     string                // the custom property being assigned: written out by value (see customprops.go)
	// cur is the context of the statement executing now. Expression
	// evaluation only carries a scope, so the built-ins that read or change
	// where they are called from — selector(), current-media(),
	// add-property(), define() … (see context.go) — find it here. execStmt
	// sets and restores it around each statement.
	cur *execCtx
	// sb tallies usage against opts.Sandbox (unused when that is nil).
	sb sandboxState
	// sources holds the text of every imported file, in first-import order,
	// for the source map's sourcesContent (collected only when
	// opts.SourceMap is set; see sourcemap.go).
	sources []importedSource
	// funcNames holds every name a function or mixin was ever defined under,
	// so that evalWord can skip the scope lookup for ordinary words.
	funcNames map[string]bool
}

// execCtx captures where statements emit while a block executes: the active
// variable/function scope, the rule that declarations append to (nil when not
// inside a selector), and the selector context for nested rulesets. ret/returned
// carry a function body's return value.
type execCtx struct {
	scope    *Scope
	rule     *css.Rule
	parents  []string
	sink     *[]css.Node // where rulesets/at-rules in this block are emitted
	dir      string      // directory @import paths in this block resolve against
	file     string      // source file this block's statements came from
	ret      value.Value
	returned bool
	// mixin is the name of the mixin whose body is executing, if any. A
	// declaration matching it stays a plain property instead of a transparent
	// call, so the canonical `border-radius(n)` / `border-radius n` mixin
	// pattern does not recurse (stylus behaves the same).
	mixin string
	// pure marks the body of a function called in an expression, whose
	// result is its return value. Nothing it runs can emit CSS.
	pure bool
	// unprinted is the first property declared in such a body.
	unprinted string
	// props are the properties `@name` can refer to, and run is how far this
	// context's statements have got (see propref.go).
	props *ruleProps
	run   *blockRun

	// The fields below describe where the block sits, for the context
	// built-ins. A function or mixin body inherits them from its call site,
	// as in Stylus, where selector() inside a function reports the caller's
	// selector.
	//
	// stack holds each nesting level's own selectors, outermost first, as
	// written (after interpolation and class prefixing) rather than combined:
	//
	//	.a, .b          stack [[.a .b]]           parents [.a .b]
	//	  .c &:hover    stack [[.a .b] [.c &:hover]]
	//	                parents [.c .a:hover  .c .b:hover]
	//
	// selectors() reports it level by level; selector() uses parents.
	stack [][]string
	// media is the innermost enclosing @media header ("" outside any), for
	// current-media().
	media string
	// at says where an @media in this block prints (see media.go).
	at mediaPlace
	// prefix is the class prefix set by +prefix-classes(p): a '.' starting a
	// class name in this block's selectors gains it.
	prefix string
	// propRule is the rule add-property() appends to when rule is nil: a
	// pure function call has no rule of its own, but add-property() inside
	// it targets the rule of the declaration that called it.
	propRule *css.Rule
	// block is the block the executing mixin was called with (`+m(args)`
	// plus an indented body), run by `{block}`; nil when there is none.
	// Every nested context of the mixin body (rulesets, @media, …) carries
	// it, so a `{block}` at any depth of the body finds it.
	block *passedBlock
	// home is where the block being run was written, when it runs outside any
	// selector (see selectorSite).
	home *passedBlock
}

// passedBlock is the indented body handed to a user block mixin, together
// with the call site's lexical context. `{block}` runs the body with the
// call site's scope, file and import directory (the statements were written
// there, so their variables and @imports resolve there), but emits into the
// slot's rule and selectors (where the mixin placed it):
//
//	m()                        +m()           .wrap .a { color: red }
//	  .wrap                      .a
//	    {block}      ──►           color c    (c from the call site's scope)
//
// outer is the block of the mixin the call site itself sits in, so a
// `{block}` inside the passed body refers to that enclosing mixin's block
// rather than to itself.
type passedBlock struct {
	body  []ast.Stmt
	scope *Scope
	file  string
	dir   string
	mixin string
	outer *passedBlock
	// parents and stack are the call site's selectors, for selector() in a
	// block that is kept and run at the root.
	parents []string
	stack   [][]string
}

// newPassedBlock captures a block mixin call's body and its call-site
// context ctx; nil when the call has no block.
func newPassedBlock(body []ast.Stmt, ctx *execCtx) *passedBlock {
	if body == nil {
		return nil
	}
	parents, stack := ctx.selectorSite()
	return &passedBlock{body: body, scope: ctx.scope, file: ctx.file, dir: ctx.dir, mixin: ctx.mixin, outer: ctx.block,
		parents: parents, stack: stack}
}

// selectorSite returns the selectors that selector() reports: the enclosing
// ones or, in a block that runs outside any, those around the place where it
// was written. That is what lets a sheet collect its @media blocks and print
// them at the end:
//
//	.a
//	  +later()              keeps its block in a list
//	    {selector()}        .a, although the list is run at the root
//	      color red
func (ctx *execCtx) selectorSite() (parents []string, stack [][]string) {
	if len(ctx.stack) == 0 && ctx.home != nil {
		return ctx.home.parents, ctx.home.stack
	}
	return ctx.parents, ctx.stack
}

// Evaluate evaluates a stylesheet and returns the rendered CSS.
func Evaluate(sheet *ast.Stylesheet, opts Options) (string, error) {
	opts.SourceMap = false
	cssOut, _, _, err := EvaluateFull(sheet, opts)
	return cssOut, err
}

// EvaluateMap evaluates a stylesheet and returns the rendered CSS together with a
// Source Map v3 document (JSON) mapping output positions back to the source.
func EvaluateMap(sheet *ast.Stylesheet, opts Options) (cssOut, mapJSON string, err error) {
	opts.SourceMap = true
	cssOut, mapJSON, _, err = EvaluateFull(sheet, opts)
	return cssOut, mapJSON, err
}

// EvaluateFull evaluates a stylesheet, returning the rendered CSS, a source map
// (when opts.SourceMap is set, else ""), and the resolved paths of every
// inlined @import (for build-cache invalidation).
func EvaluateFull(sheet *ast.Stylesheet, opts Options) (cssOut, mapJSON string, deps []string, err error) {
	ev, nodes, err := evalNodes(sheet, opts)
	if err != nil {
		return "", "", nil, err
	}
	deps = ev.deps
	if !opts.SourceMap {
		cssOut = css.RenderSheet(nodes, opts.Pretty, nil)
		if err := ev.checkOutput(cssOut); err != nil {
			return "", "", nil, err
		}
		return cssOut, "", deps, nil
	}
	sm := ev.newSourceMap()
	cssOut = css.RenderSheet(nodes, opts.Pretty, sm)
	if err := ev.checkOutput(cssOut); err != nil {
		return "", "", nil, err
	}
	return cssOut, sm.JSON(), deps, nil
}

// evalNodes runs the evaluator and returns it along with the resolved
// top-level output nodes (after @extend resolution and the optional
// duplicate-merge pass). The evaluator carries the import deps and root scope.
func evalNodes(sheet *ast.Stylesheet, opts Options) (*evaluator, []css.Node, error) {
	ev := &evaluator{
		opts:        opts,
		importing:   map[string]bool{},
		required:    map[string]bool{},
		customProps: map[string]bool{},
	}
	for _, name := range opts.CustomProperties {
		ev.customProps[name] = true
	}
	ev.ext.pretty = opts.Pretty
	ev.rootScope = NewScope()
	ctx := &execCtx{scope: ev.rootScope, dir: opts.BaseDir, file: opts.Filename}
	ctx.sink = &ev.out

	if err := ev.seedGlobals(ctx.scope); err != nil {
		return nil, nil, err
	}
	if err := ev.execBlock(sheet.Statements, ctx); err != nil {
		return nil, nil, err
	}

	if err := ev.applyExtends(); err != nil {
		return nil, nil, err
	}

	if root := ev.customPropsRule(); root != nil {
		ev.out = append([]css.Node{root}, ev.out...)
	}

	nodes := ev.out
	if opts.MergeDuplicates {
		nodes = css.MergeDuplicates(nodes)
	}
	return ev, nodes, nil
}

// execBlock executes a list of statements within ctx, stopping early if a return
// fires.
func (ev *evaluator) execBlock(stmts []ast.Stmt, ctx *execCtx) error {
	run := &blockRun{stmts: stmts, outer: ctx.run}
	ctx.run = run
	defer func() { ctx.run = run.outer }()
	for i, stmt := range stmts {
		if ctx.returned {
			return nil
		}
		run.next = i + 1
		if err := ev.execStmt(stmt, ctx); err != nil {
			return err
		}
	}
	return nil
}

// execStmt executes one statement, anchoring any resulting error at the
// statement's source position (an error already positioned deeper — e.g. inside
// a mixin body — keeps its inner position).
func (ev *evaluator) execStmt(stmt ast.Stmt, ctx *execCtx) error {
	if err := ev.tick(); err != nil {
		line, col := ast.Pos(stmt)
		return diag.WrapPos(err, ctx.file, line, col)
	}
	prev := ev.cur
	ev.cur = ctx
	defer func() { ev.cur = prev }()
	if err := ev.execStmtInner(stmt, ctx); err != nil {
		line, col := ast.Pos(stmt)
		return diag.WrapPos(err, ctx.file, line, col)
	}
	return nil
}

func (ev *evaluator) execStmtInner(stmt ast.Stmt, ctx *execCtx) error {
	switch s := stmt.(type) {
	case *ast.Assignment:
		if err := ev.evalAssignment(s, ctx.scope); err != nil {
			return err
		}
		if ctx.pure {
			// A function ending in an assignment returns the value assigned.
			ctx.ret, _ = ctx.scope.Get(s.Name)
		}
		return nil
	case *ast.MemberAssign:
		return ev.evalMemberAssign(s, ctx.scope)
	case *ast.Declaration:
		if ctx.rule == nil && ctx.pure {
			// A mixin called for its value. Its properties go nowhere, but may
			// have assignments in them.
			if ctx.unprinted == "" {
				ctx.unprinted = s.Property
			}
			_, err := ev.evalExpr(s.Value, ctx.scope)
			return err
		}
		if ctx.rule == nil {
			return fmt.Errorf("property %q must appear inside a selector", s.Property)
		}
		// Transparent mixin call: a declaration whose property names a mixin
		// in scope invokes it (`border-radius 3px`), list values becoming the
		// arguments — except one that is already running, which stays a
		// plain property.
		if !slices.Contains(ev.calling, s.Property) {
			if _, ok := ev.callee(s.Property, ctx.scope); ok {
				return ev.withProperty(&propertyInProgress{s.Property, s.Value, ctx.scope}, func() error {
					return ev.evalMixinCall(transparentCall(s), ctx)
				})
			}
		}
		prop, err := ev.interpolateName(s.Property, ctx.scope)
		if err != nil {
			return err
		}
		if prop != s.Property && !slices.Contains(ev.calling, prop) {
			// The same for a name that is put together: `{side}-pad 1px`.
			if _, ok := ev.callee(prop, ctx.scope); ok {
				d := *s
				d.Property = prop
				return ev.withProperty(&propertyInProgress{prop, s.Value, ctx.scope}, func() error {
					return ev.evalMixinCall(transparentCall(&d), ctx)
				})
			}
		}
		var v value.Value
		err = ev.withProperty(&propertyInProgress{prop, s.Value, ctx.scope}, func() (err error) {
			v, err = ev.evalExpr(s.Value, ctx.scope)
			return err
		})
		if err != nil {
			return err
		}
		// Stylus prints an object as a JSON-ish blob, which is never valid
		// CSS; an error pointing at the key syntax is more useful.
		if _, isObj := value.Deref(v).(*value.Hash); isObj {
			return fmt.Errorf("property %q: an object is not a CSS value (read a key with obj.key or obj[key])", prop)
		}
		if isCode(v) {
			return fmt.Errorf("property %q: a function or block is not a CSS value", prop)
		}
		text := strings.TrimRight(v.CSS(ev.opts.Pretty), " ") // a null at the end of a list
		ev.wrote(len(prop) + len(text))
		ctx.rule.Statements = append(ctx.rule.Statements, &css.Statement{
			Property:  prop,
			Value:     text,
			Important: s.Important,
			Pos:       css.Pos{Line: s.Line, Col: s.Col, File: ctx.file},
			ValuePos:  css.Pos{Line: s.ValueLine, Col: s.ValueCol, File: ctx.file},
		})
		ctx.noteProp(prop, v, nil)
		return nil
	case *ast.RuleSet:
		return ev.evalRuleSet(s, ctx)
	case *ast.FuncDef:
		cl := &Closure{Def: s, Scope: ctx.scope, File: ctx.file}
		ctx.scope.SetFunc(s.Name, cl)
		if ctx.pure {
			ctx.ret = funcValue(s.Name, cl) // a function that returns a function
		}
		if ev.funcNames == nil {
			ev.funcNames = map[string]bool{}
		}
		ev.funcNames[s.Name] = true
		return nil
	case *ast.MixinCall:
		return ev.evalMixinCall(s, ctx)
	case *ast.If:
		return ev.evalIf(s, ctx)
	case *ast.For:
		return ev.evalFor(s, ctx)
	case *ast.ExprStmt:
		// A bare expression: its value becomes the enclosing function's
		// implicit return (the last one evaluated wins); elsewhere it is
		// evaluated and dropped.
		v, err := ev.evalExpr(s.X, ctx.scope)
		if err != nil {
			return err
		}
		ctx.ret = v
		return nil
	case *ast.Return:
		if s.Value == nil {
			ctx.ret = value.Null{}
		} else {
			v, err := ev.evalExpr(s.Value, ctx.scope)
			if err != nil {
				return err
			}
			ctx.ret = v
		}
		ctx.returned = true
		return nil
	case *ast.Extend:
		return ev.evalExtend(s, ctx)
	case *ast.Import:
		return ev.evalImport(s, ctx)
	case *ast.AtRule:
		return ev.evalAtRule(s, ctx)
	case *ast.CSSLiteral:
		if ctx.rule != nil {
			return fmt.Errorf("@css can't be inside a selector: its text is copied to the output as it stands")
		}
		ev.wrote(len(s.Text))
		*ctx.sink = append(*ctx.sink, &css.RawNode{Text: s.Text})
		return nil
	case *ast.BlockSlot:
		if ctx.pure {
			// No output to insert a block into, so `{name}` is its value.
			v, err := ev.evalExpr(s.X, ctx.scope)
			ctx.ret = v
			return err
		}
		child, body, err := ev.blockSlot(s, ctx)
		if err != nil {
			return err
		}
		return ev.execBlock(body, child)
	case *ast.Comment:
		ev.evalComment(s, ctx)
		return nil
	default:
		return fmt.Errorf("unsupported statement %T", stmt)
	}
}

func (ev *evaluator) evalAssignment(a *ast.Assignment, scope *Scope) error {
	if a.Op == token.ASSIGNQ && scope.Has(a.Name) {
		return nil // ?= only defines when absent
	}
	prev := ev.inlined
	if scope == ev.rootScope && ev.customProps[a.Name] {
		// `pad = pad 4vw`: --pad can't refer to itself (see customprops.go).
		ev.inlined = propName(a.Name)
	}
	v, err := ev.evalExpr(a.Value, scope)
	ev.inlined = prev
	if err != nil {
		return err
	}
	scope.Set(a.Name, ev.wrapVar(a.Name, scope, v))
	return nil
}

// evalRuleSet resolves a ruleset's selectors against its parents, emits a rule
// for its own declarations, and recurses into nested rulesets. Selectors carrying
// `{...}` interpolation are resolved here; a `$name` selector marks a placeholder
// rule (emitted only when extended).
func (ev *evaluator) evalRuleSet(rs *ast.RuleSet, ctx *execCtx) error {
	selfs, err := ev.ruleSelectors(rs, ctx)
	if err != nil {
		return err
	}
	combined, err := ev.nestSelectors(ctx.stack, ctx.parents, selfs, ev.opts.Pretty)
	if err != nil {
		return err
	}
	// Nested comma groups multiply (parents × selfs); recursion can make that
	// exponential, so bail out before memory does.
	if len(combined) > maxSelectors {
		return fmt.Errorf("combined selector count exceeds %d — runaway selector nesting?", maxSelectors)
	}

	rule := &css.Rule{
		Selector:  joinSelectors(combined, ev.opts.Pretty),
		Selectors: combined,
		Pos:       css.Pos{Line: rs.Line, Col: rs.Col, File: ctx.file},
	}
	ev.wrote(2 * len(rule.Selector)) // joined, and one by one
	*ctx.sink = append(*ctx.sink, rule)
	ev.rules = append(ev.rules, rule)
	ev.ext.track(rule, combined, selfs, ev.ext.nodeOf(ctx), false)

	child := &execCtx{scope: ctx.scope.Child(), rule: rule, parents: combined, sink: ctx.sink, dir: ctx.dir, file: ctx.file, mixin: ctx.mixin,
		stack: append(ctx.stack[:len(ctx.stack):len(ctx.stack)], selfs), media: ctx.media, prefix: ctx.prefix, block: ctx.block}
	var tail []css.Node
	child.at = mediaPlace{query: ctx.at.query, out: ctx.at.out, tail: &tail}
	openRule(child, ctx)
	if err := ev.execBlock(rs.Body, child); err != nil {
		return err
	}
	*ctx.sink = append(*ctx.sink, tail...)
	// Propagate a return that fired inside the ruleset body (e.g. within a function).
	if child.returned {
		ctx.ret = child.ret
		ctx.returned = true
	}
	return nil
}

// ruleSelectors evaluates the selectors a ruleset is written with. One that is
// interpolated can come out as several:
//
//	{join(', ', '.a' '.b')}       .a and .b
//	/{'.a, .b'}                   both from the root
func (ev *evaluator) ruleSelectors(rs *ast.RuleSet, ctx *execCtx) ([]string, error) {
	selfs := make([]string, 0, len(rs.Selectors))
	added := 0 // by the prefix and the scope, for the sandbox
	for _, s := range rs.Selectors {
		r, err := ev.interpolate(s, ctx.scope)
		if err != nil {
			return nil, err
		}
		r = unescapeSelector(r)
		// Either of these can put a long text in many places.
		added += strings.Count(r, ".")*len(ctx.prefix) + strings.Count(r, "&")*len(ev.scopeSel)
		if err := ev.roomFor(added); err != nil {
			return nil, err
		}
		if ctx.prefix != "" {
			r = prefixClasses(r, ctx.prefix)
		}
		if r == s || !strings.Contains(r, ",") {
			selfs = append(selfs, ev.atScope(r, ctx))
			continue
		}
		fromRoot := strings.HasPrefix(r, "/") && !strings.HasPrefix(r, "/deep")
		for i, part := range parser.SplitSelectors(r) {
			if fromRoot && i > 0 && !hasSelectorRef(part) && !strings.Contains(part, "&") {
				part = "/" + part
			}
			selfs = append(selfs, ev.atScope(part, ctx))
		}
	}
	return selfs, nil
}

// atScope puts a selector at the root below the one of the last `@scope sel`.
// Without a block that is an old directive of Stylus's, not the CSS at-rule.
func (ev *evaluator) atScope(sel string, ctx *execCtx) string {
	switch {
	case ev.scopeSel == "" || len(ctx.stack) > 0:
		return sel
	case strings.Contains(sel, "&"):
		return strings.ReplaceAll(sel, "&", ev.scopeSel)
	}
	return ev.scopeSel + " " + sel
}

// evalIf evaluates the first true branch (or the else body) in the current
// context, so its declarations/assignments take effect where the if appears.
func (ev *evaluator) evalIf(s *ast.If, ctx *execCtx) error {
	// The implicit return is the last statement's value, so when that is a
	// condition with no branch taken there is none, whatever came before.
	ctx.ret = nil
	for _, br := range s.Branches {
		cond, err := ev.evalExpr(br.Cond, ctx.scope)
		if err != nil {
			return err
		}
		if value.TruthyFirst(cond) != br.Negate {
			return ev.execBlock(br.Body, ctx)
		}
	}
	if s.Else != nil {
		return ev.execBlock(s.Else, ctx)
	}
	return nil
}

// evalFor iterates the value list, binding the loop variable(s) and running the
// body once per item in the current context.
func (ev *evaluator) evalFor(s *ast.For, ctx *execCtx) error {
	ctx.ret = nil // as in evalIf: a loop that never runs has no value
	iter, err := ev.evalExpr(s.Iterable, ctx.scope)
	if err != nil {
		return err
	}
	if h, ok := value.Deref(iter).(*value.Hash); ok {
		return ev.evalForHash(s, h, ctx)
	}
	for idx, item := range iterItems(iter) {
		if s.Index != "" {
			ctx.scope.Set(s.Index, &value.Number{Num: float64(idx)})
		}
		ctx.scope.Set(s.Value, item)
		if err := ev.execBlock(s.Body, ctx); err != nil {
			return err
		}
		if ctx.returned {
			break
		}
	}
	return nil
}

// transparentCall converts a declaration whose property names a mixin into the
// call it stands for. The items of a list value (space- or comma-separated)
// become separate arguments, as in reference Stylus: `m 1px 2px` and
// `m 1px, 2px` both call m(1px, 2px).
func transparentCall(d *ast.Declaration) *ast.MixinCall {
	call := &ast.MixinCall{Name: d.Property, Args: []ast.Expr{d.Value}, Line: d.Line, Col: d.Col}
	if l, ok := d.Value.(*ast.List); ok {
		call.Args, call.CommaArgs = l.Items, l.Comma
	}
	return call
}

// evalMixinCall invokes a function/mixin in statement position, emitting its body
// into the current rule and selector context.
func (ev *evaluator) evalMixinCall(s *ast.MixinCall, ctx *execCtx) error {
	if s.Bare && ctx.pure {
		// A lone word in a function called for its value is that value (`auto`
		// as the last line), or the variable it names. There is no output for a
		// mixin to write to.
		v, err := ev.evalExpr(&ast.Ident{Name: s.Name}, ctx.scope)
		ctx.ret = v
		return err
	}
	cl, ok := ev.callee(s.Name, ctx.scope)
	if s.Block != nil {
		return ev.evalBlockMixinCall(s, cl, ctx)
	}
	if !ok {
		// A bare identifier naming a variable is an expression statement: its
		// value becomes the implicit return (a function body ending in `n`).
		if len(s.Args) == 0 {
			if v, isVar := ctx.scope.Get(s.Name); isVar {
				ctx.ret = v
				return nil
			}
		}
		// A built-in called as a statement runs as an expression, as in
		// Stylus: its value is the implicit return (a function body ending
		// in `round(n)`), and its error stops compilation (`error('…')`
		// guarding a mixin's arguments).
		if isBuiltinName(builtinAlias(s.Name, ctx.scope)) {
			v, err := ev.evalCall(&ast.Call{Name: s.Name, Args: s.Args, Names: s.Names}, ctx.scope)
			if err != nil {
				return err
			}
			ctx.ret = v
			return nil
		}
		candidates := ctx.scope.FuncNames()
		for name := range builtin.Registry {
			candidates = append(candidates, name)
		}
		for name := range ctxBuiltins {
			candidates = append(candidates, name)
		}
		if s.EmptyBody {
			return nil // an empty rule
		}
		if hint := suggest(s.Name, candidates); hint != "" {
			return fmt.Errorf("undefined mixin %q (did you mean %q?)", s.Name, hint)
		}
		return fmt.Errorf("undefined mixin %q", s.Name)
	}
	args, err := ev.mixinArgs(s, ctx.scope)
	if err != nil {
		return err
	}
	if ctx.pure {
		// In a function called for its value, a call on a line of its own is an
		// expression like any other: its result may be the function's.
		ctx.ret, err = ev.invoke(s.Name, cl, args, nil, nil)
		return err
	}
	_, err = ev.invoke(s.Name, cl, args, ctx, nil)
	return err
}

// mixinArgs evaluates a mixin call's arguments.
func (ev *evaluator) mixinArgs(s *ast.MixinCall, scope *Scope) (callArgs, error) {
	args, err := ev.evalCallArgs(s.Args, s.Names, scope, ev.evalExpr)
	args.comma = s.CommaArgs
	return args, err
}

// invoke runs a closure's body. emit carries the caller's emission context (rule,
// selectors, sink, dir) so a mixin's declarations and nested rulesets land in the
// caller's output; pass nil for a pure function (expression) call. The return
// value is the body's `return` value, or Null if none. name is what the call
// called it. blk is the block a block mixin call passed (see passedBlock), or
// nil.
func (ev *evaluator) invoke(name string, cl *Closure, args callArgs, emit *execCtx, blk *passedBlock) (value.Value, error) {
	if ev.depth >= maxCallDepth {
		return nil, fmt.Errorf("call depth exceeds %d in %q — unbounded recursion?", maxCallDepth, cl.Def.Name)
	}
	defer ev.enterCall(name)()

	fscope := cl.Scope.Child()
	if err := ev.bindParams(fscope, cl.Def, args); err != nil {
		return nil, err
	}
	// Body statements' positions refer to the definition site, so error
	// positioning uses the closure's file rather than the caller's.
	fctx := &execCtx{scope: fscope, file: cl.File, mixin: cl.Def.Name, block: blk}
	// The body sees its call site's selector stack, media and class prefix
	// (see execCtx). ev.cur is the calling statement's context.
	if caller := ev.cur; caller != nil {
		fctx.parents = caller.parents
		fctx.stack = caller.stack
		fctx.media = caller.media
		fctx.prefix = caller.prefix
		fctx.propRule = caller.rule
		if fctx.propRule == nil {
			fctx.propRule = caller.propRule
		}
		fctx.props = caller.props
		fctx.home = caller.home
	}
	if emit != nil {
		fctx.rule = emit.rule
		fctx.parents = emit.parents
		fctx.sink = emit.sink
		fctx.at = emit.at
		fctx.dir = emit.dir
	} else {
		// Pure function call: rulesets are unexpected, but route any to a scratch
		// sink so emission never dereferences a nil pointer.
		var scratch []css.Node
		fctx.sink = &scratch
		fctx.pure = true
	}
	if err := ev.execBlock(cl.Def.Body, fctx); err != nil {
		return nil, err
	}
	if fctx.ret != nil {
		return fctx.ret, nil
	}
	if fctx.unprinted != "" {
		return nil, fmt.Errorf("%s() has no value: it declares %q, so call it on a line of its own", name, fctx.unprinted)
	}
	return value.Null{}, nil
}

// bindParams binds call arguments to parameters in the call's scope, honoring
// defaults and a trailing rest parameter, and defines `arguments`: every
// argument passed, whether or not a parameter names it, followed by the default
// of each parameter that got none.
//
//	m(a, b = 2px)     m(1px)         arguments is 1px 2px
//	m()               m(1px, 2px)    arguments is 1px 2px
//
// An argument passed by name goes to that parameter, and the others fill the
// remaining parameters in order. As in Stylus it isn't among `arguments`.
//
// A parameter that gets no argument and has no default is an error, as in
// Stylus. Binding it to null instead would print a declaration without a value
// (`y: ;`), far from the call that caused it. Passing null is still allowed, so
// `b = null` in the definition is how a mixin makes b optional.
//
// `arguments` is bound last, so a default can't refer to it, and it is an
// ordinary variable: a body may push() to it or rebind it.
func (ev *evaluator) bindParams(scope *Scope, def *ast.FuncDef, args callArgs) error {
	// Unknown names are looked for before anything is bound. A misspelled name
	// also leaves its parameter without an argument, and of the two errors for
	// `pad(tpo: 1px)`, only `no parameter named "tpo"` points at the typo.
	for _, n := range args.named {
		if !slices.ContainsFunc(def.Params, func(p ast.Param) bool { return p.Name == n.name }) {
			return fmt.Errorf("no parameter named %q", n.name)
		}
	}

	ai := 0
	// Clipped, so that appending a default never writes into the caller's
	// slice.
	all := args.items[:len(args.items):len(args.items)]
	for _, p := range def.Params {
		if v, ok := args.take(p.Name); ok {
			scope.Set(p.Name, v)
			continue
		}
		switch {
		case p.Rest:
			var rest []value.Value
			if ai < len(args.items) {
				rest = args.items[ai:]
			}
			scope.Set(p.Name, argList(rest, args.comma))
			ai = len(args.items)
		case ai < len(args.items):
			scope.Set(p.Name, args.items[ai])
			ai++
		case p.Default != nil:
			dv, err := ev.evalExpr(p.Default, scope)
			if err != nil {
				return err
			}
			scope.Set(p.Name, dv)
			all = append(all, dv)
		default:
			// The name is the definition's, not the one the call used (they
			// differ for a function held by a variable), to go with the
			// definition's parameters. An anonymous function is named "@()"
			// and shows as it is written: `@(a, b)`.
			return fmt.Errorf("argument %q required for %s%s",
				p.Name, strings.TrimSuffix(def.Name, "()"), def.ParamList())
		}
	}
	// Every name has a parameter (checked above) and each parameter took one
	// argument, so what is left was passed a second time.
	if len(args.named) > 0 {
		return fmt.Errorf("argument %q passed twice", args.named[0].name)
	}
	// A single argument that is a list is all of `arguments`, as in Stylus:
	// with `m(1px 2px)`, a loop over it sees 1px and 2px.
	if len(all) == 1 {
		if l, ok := value.Deref(all[0]).(*value.List); ok {
			scope.Set("arguments", l)
			return nil
		}
	}
	scope.Set("arguments", argList(all, args.comma))
	return nil
}

// argList makes the list a rest parameter or `arguments` holds. comma is
// whether the call was `prop a, b` (ast.MixinCall.CommaArgs).
//
// The arguments of `m(1px, 2px)` print with spaces, as in Stylus, since the
// commas belong to the call: `padding args` should be `1px 2px`. Stylus does
// the same when each argument is a list of its own, which can only give broken
// CSS for the properties written that way:
//
//	shadow(0 1px red, 0 0 blue)
//	  Stylus   box-shadow: 0 1px red 0 0 blue
//	  go-styl  box-shadow: 0 1px red, 0 0 blue
//
// So there the list keeps its commas. One argument that is a single value
// (`padding(5px, 0 2px)`) is enough to rule that reading out.
func argList(items []value.Value, comma bool) *value.List {
	if !comma && len(items) > 1 {
		comma = true
		for _, it := range items {
			if l, ok := value.Deref(it).(*value.List); !ok || len(l.Items) < 2 {
				comma = false
				break
			}
		}
	}
	return &value.List{Items: items, Comma: comma}
}

func (ev *evaluator) evalArgs(exprs []ast.Expr, scope *Scope) ([]value.Value, error) {
	args := make([]value.Value, len(exprs))
	for i, e := range exprs {
		v, err := ev.evalExpr(e, scope)
		if err != nil {
			return nil, err
		}
		args[i] = v
	}
	return args, nil
}

// iterItems returns the items a for-loop should iterate: a list's elements, or
// the single value itself.
func iterItems(v value.Value) []value.Value {
	if l, ok := value.Deref(v).(*value.List); ok {
		return l.Items
	}
	return []value.Value{v}
}

// --- expression evaluation ---

func (ev *evaluator) evalExpr(e ast.Expr, scope *Scope) (value.Value, error) {
	switch x := e.(type) {
	case *ast.NumberLit:
		return value.ParseNumber(x.Text)
	case *ast.ColorLit:
		return value.ParseColor(x.Text)
	case *ast.StringLit:
		val, err := ev.interpolateString(x.Value, scope)
		if err != nil {
			return nil, err
		}
		return &value.Str{Val: val, Quote: x.Quote}, nil
	case *ast.Ident:
		// Boolean/null literals.
		switch x.Name {
		case "true":
			return &value.Bool{Val: true}, nil
		case "false":
			return &value.Bool{Val: false}, nil
		case "null":
			return value.Null{}, nil
		}
		// Interpolated identifier: a lone `{expr}` yields the value itself; a mixed
		// form like `Arial-{weight}` yields a substituted bare keyword.
		if strings.Contains(x.Name, "{") {
			if inner, ok := wholeInterp(x.Name); ok {
				e, err := parser.ParseExpr(strings.TrimSpace(inner), 0)
				if err != nil {
					return nil, err
				}
				return ev.evalExpr(e, scope)
			}
			s, err := ev.interpolate(x.Name, scope)
			if err != nil {
				return nil, err
			}
			return &value.Ident{Name: s}, nil
		}
		// url(...) arrives as one raw token (see the lexer's rawCallNames).
		if v, ok := ev.evalURL(x.Name, scope); ok {
			return v, nil
		}
		// Variable reference inlines its value; otherwise it's a bare keyword.
		if v, ok := scope.Get(x.Name); ok {
			if w, ok := v.(*value.Var); ok && w.Name == ev.inlined {
				return w.Inner, nil // the old value, in the variable's own new one
			}
			return v, nil
		}
		return ev.evalWord(x.Name, scope), nil
	case *ast.AssignExpr:
		if err := ev.evalAssignment(x.Assignment, scope); err != nil {
			return nil, err
		}
		v, _ := scope.Get(x.Name)
		return v, nil
	case *ast.MemberAssignExpr:
		if err := ev.evalMemberAssign(x.MemberAssign, scope); err != nil {
			return nil, err
		}
		return ev.evalExpr(x.Target, scope)
	case *ast.FuncLit:
		file := ev.opts.Filename
		if ev.cur != nil {
			file = ev.cur.file
		}
		return funcValue(anonFuncName, &Closure{Def: x.Def, Scope: scope, File: file}), nil
	case *ast.BlockLit:
		blk := newPassedBlock(x.Body, ev.callSite())
		if blk == nil {
			blk = &passedBlock{}
		}
		blk.scope = scope
		return blockValue(blockLitName, blk), nil
	case *ast.Const:
		return x.Value.(value.Value), nil
	case *ast.PropRef:
		return ev.evalPropRef(x)
	case *ast.Unary:
		return ev.evalUnary(x, scope)
	case *ast.Binary:
		// checkValue is a no-op outside a sandbox; inside, it bounds the
		// value-growing forms (binary ops, list literals, calls). Ranges
		// are exempt: maxRangeLen already bounds them, and a loop over
		// 1..65536 (~500 KB rendered) is legitimate — it's what the loop
		// body does per step that MaxSteps meters.
		switch x.Op {
		case token.DOTDOT, token.ELLIPSIS:
			v, err := ev.evalBinary(x, scope)
			if l, ok := v.(*value.List); ok && err == nil {
				err = ev.made(48 * len(l.Items)) // with the numbers in it
			}
			return v, err
		case token.PLUS, token.PERCENT:
			return ev.checkMade(ev.evalBinary(x, scope))
		}
		return ev.checkValue(ev.evalBinary(x, scope)) // `or` gives back an operand
	case *ast.Ternary:
		cond, err := ev.evalExpr(x.Cond, scope)
		if err != nil {
			return nil, err
		}
		if value.Truthy(cond) {
			return ev.evalExpr(x.Then, scope)
		}
		return ev.evalExpr(x.Else, scope)
	case *ast.List:
		items := make([]value.Value, len(x.Items))
		for i, it := range x.Items {
			v, err := ev.evalExpr(it, scope)
			if err != nil {
				return nil, err
			}
			items[i] = v
		}
		return ev.checkMade(&value.List{Items: items, Comma: x.Comma}, nil)
	case *ast.Call:
		return ev.checkValue(ev.evalCall(x, scope))
	case *ast.Index:
		return ev.evalIndex(x, scope)
	case *ast.Member:
		return ev.evalMember(x, scope)
	case *ast.Object:
		return ev.evalObject(x, scope)
	default:
		return nil, fmt.Errorf("cannot evaluate expression %T", e)
	}
}

// evalURL evaluates variables inside a raw `url(...)` token, as Stylus does:
// with p = "a.png", url(p) is url("a.png") and url(base + p) joins the two.
//
// Stylus parses every url() argument as an expression and always prints the
// result quoted. go-styl keeps url() contents verbatim (so url(/a.png),
// url(data:…) and url(a/b) pass through untouched, with no quoting churn)
// and only evaluates when the contents parse as an expression that
// references a defined variable. The output then follows Stylus's compiler:
// strings contribute their unquoted text, list items are joined with no
// separator, and the whole is wrapped in double quotes (single ones when the
// text has a double quote in it).
//
// ok is false when the token is not a url() call, or when it stays verbatim:
// no variable is referenced, the contents don't parse, or evaluating them
// fails (the verbatim text is the safer output for odd URLs).
func (ev *evaluator) evalURL(name string, scope *Scope) (value.Value, bool) {
	if len(name) < 5 || !strings.EqualFold(name[:4], "url(") || !strings.HasSuffix(name, ")") {
		return nil, false
	}
	inner := strings.TrimSpace(name[4 : len(name)-1])
	e, err := parser.ParseExpr(inner, 0)
	if err != nil || !refsVariable(e, scope) {
		return nil, false
	}
	v, err := ev.evalExpr(e, scope)
	if err != nil || ev.checkOperands(true, v) != nil {
		return nil, false
	}
	return &value.Ident{Name: "url(" + value.QuoteText(urlText(ev.concrete(v)), '"') + ")"}, true
}

// refsVariable reports whether e mentions an identifier that names a
// variable in scope.
func refsVariable(e ast.Expr, scope *Scope) bool {
	switch x := e.(type) {
	case *ast.Ident:
		_, ok := scope.Get(x.Name)
		return ok
	case *ast.Unary:
		return refsVariable(x.X, scope)
	case *ast.Binary:
		return refsVariable(x.L, scope) || refsVariable(x.R, scope)
	case *ast.Ternary:
		return refsVariable(x.Cond, scope) || refsVariable(x.Then, scope) || refsVariable(x.Else, scope)
	case *ast.List:
		for _, it := range x.Items {
			if refsVariable(it, scope) {
				return true
			}
		}
	case *ast.Call:
		for _, a := range x.Args {
			if refsVariable(a, scope) {
				return true
			}
		}
	case *ast.Index:
		return refsVariable(x.X, scope) || refsVariable(x.Index, scope)
	case *ast.Member:
		// `theme.bg` only refers to theme when that is an object. In
		// url(logo.png) the name is a file, whatever `logo` is.
		if id, ok := x.X.(*ast.Ident); ok {
			v, _ := scope.Get(id.Name)
			_, isObj := value.Deref(v).(*value.Hash)
			return isObj
		}
		return refsVariable(x.X, scope)
	}
	return false
}

// urlText is a value's text inside url("…"): a string without its quotes,
// a list's items run together (Stylus prints url() arguments with no
// spaces), anything else its CSS form.
func urlText(v value.Value) string {
	switch t := v.(type) {
	case *value.Str:
		return t.Val
	case *value.List:
		var b strings.Builder
		for _, it := range t.Items {
			b.WriteString(urlText(value.Deref(it)))
		}
		return b.String()
	}
	return v.CSS(true)
}

// evalIndex evaluates a subscript the way Stylus does (visitMember/
// visitIndex): indexes are 0-based and a negative one counts from the end
// (r[-1] is the last item). A single value indexes as a one-item list, so
// 5px[0] is 5px. An index past either end gives null, which prints as
// nothing. A list or range index (r[0 1], r[0..1]) selects each item in turn
// and returns them as a space-separated list.
func (ev *evaluator) evalIndex(ix *ast.Index, scope *Scope) (value.Value, error) {
	v, err := ev.evalExpr(ix.X, scope)
	if err != nil {
		return nil, err
	}
	idx, err := ev.evalExpr(ix.Index, scope)
	if err != nil {
		return nil, err
	}
	v, idx = value.Deref(v), ev.concrete(idx) // an item stays live, a key is text

	// obj[key]: a missing key is null, like obj.key.
	if h, ok := v.(*value.Hash); ok {
		if got, found := h.Get(value.KeyString(idx)); found {
			return got, nil
		}
		return value.Null{}, nil
	}

	var items []value.Value
	switch t := v.(type) {
	case *value.List:
		items = t.Items
	case value.Null, *value.Null:
		items = nil
	default:
		items = []value.Value{v}
	}

	pick := func(n value.Value) (value.Value, error) {
		num, ok := value.Deref(n).(*value.Number)
		switch key := value.Deref(n).(type) {
		case *value.Str:
			return value.Null{}, nil // a key, which only an object can have
		case *value.Ident:
			if key.Computed { // likewise; any other word may be a misspelled index
				return value.Null{}, nil
			}
		}
		if !ok {
			return nil, fmt.Errorf("list index must be a number, got %s", n.TypeName())
		}
		i := int(num.Num)
		if i < 0 {
			i += len(items)
		}
		if i < 0 || i >= len(items) {
			return value.Null{}, nil
		}
		return items[i], nil
	}

	if list, ok := idx.(*value.List); ok {
		out := make([]value.Value, 0, len(list.Items))
		for _, n := range list.Items {
			it, err := pick(n)
			if err != nil {
				return nil, err
			}
			out = append(out, it)
		}
		if len(out) == 1 {
			return out[0], nil
		}
		return &value.List{Items: out}, ev.made(16 * len(out))
	}
	return pick(idx)
}

func (ev *evaluator) evalUnary(u *ast.Unary, scope *Scope) (value.Value, error) {
	if u.Op == token.DEFINED {
		// Tests the name itself, so the operand is not evaluated.
		return ev.isDefined(u.X, scope)
	}
	v, err := ev.evalExpr(u.X, scope)
	if err != nil {
		return nil, err
	}
	v = value.Deref(v)
	switch u.Op {
	case token.MINUS:
		n, ok := v.(*value.Number)
		if !ok {
			return nil, fmt.Errorf("cannot negate %s", v.TypeName())
		}
		return &value.Number{Num: -n.Num, Unit: n.Unit}, nil
	case token.PLUS:
		return v, nil
	case token.NOT:
		return &value.Bool{Val: !value.Truthy(v)}, nil
	default:
		return nil, fmt.Errorf("unknown unary operator")
	}
}

func (ev *evaluator) evalBinary(b *ast.Binary, scope *Scope) (value.Value, error) {
	if b.InText {
		if v, ok, err := ev.inAsText(b, scope); ok || err != nil {
			return v, err
		}
	}
	l, err := ev.evalExpr(b.L, scope)
	if err != nil {
		return nil, err
	}

	// `and`/`or` give back the operand that decided the result, not a
	// boolean (`x or 10px` is a default value), and skip the right one when
	// the left already decides. The skip is what makes guards work:
	// `x is defined and x > 5` would otherwise fail comparing an undefined x.
	if b.Op == token.AND || b.Op == token.OR {
		l = value.Deref(l)
		if b.Op == token.AND && !value.TruthyFirst(l) {
			return value.First(l), nil
		}
		if b.Op == token.OR && value.Truthy(l) {
			return l, nil
		}
		r, err := ev.evalExpr(b.R, scope)
		if err != nil {
			return nil, err
		}
		return value.Deref(r), nil
	}

	r, err := ev.evalExpr(b.R, scope)
	if err != nil {
		return nil, err
	}

	if b.Literal {
		// Unparenthesized `/` in a property value: operands evaluate, the
		// division does not (font: 14px/1.5). Custom-property refs stay
		// wrapped — font: 14px/var(--lh) is valid CSS.
		return &value.SlashList{L: l, R: r}, nil
	}
	// Operations below compute from concrete values or join them as text, so
	// references to custom properties resolve to their compile-time value here,
	// also those inside a list or a CSS call.
	l, r = ev.concrete(l), ev.concrete(r)

	// `+` and `%` print an object. `in` compares each item of a list, but only
	// looks for the key in an object. The others look at an object once or not at
	// all.
	_, keyTest := r.(*value.Hash)
	text := b.Op == token.PLUS || b.Op == token.PERCENT || b.Op == token.IN && !keyTest
	if err := ev.checkOperands(text, l, r); err != nil {
		return nil, err
	}

	// Stylus's sprintf operator: `"calc(100vh - %s)" % x` is s(fmt, x), and a
	// list on the right spreads into one argument per item, so
	// `"%s and %s" % (1px 2px)` fills both placeholders. `%` binds like `*`,
	// so `"%s" % 1px 3px` formats only 1px, as in Stylus.
	if b.Op == token.PERCENT {
		if _, isStr := l.(*value.Str); isStr {
			args := []value.Value{l}
			if list, isList := r.(*value.List); isList {
				args = append(args, list.Items...)
			} else {
				args = append(args, r)
			}
			sprintf, _ := builtin.Lookup("s")
			return sprintf(args)
		}
	}

	// String concatenation: a string on the left of `+` joins the right
	// side's text into a new string, as in Stylus's String#operate:
	// "x" + "y" and "x" + y (an ident) both give 'xy'. Stylus quotes the
	// result with ' whatever the operands' quotes. An unquoted left side
	// (unquote(), s(), `%`) is a Literal in Stylus and stays unquoted:
	// s("%s", 1) + "px" gives 1px.
	if b.Op == token.PLUS {
		if ls, isStr := l.(*value.Str); isStr {
			quote := '\''
			if ls.Quote == 0 {
				quote = 0
			}
			return &value.Str{Val: ls.Val + concatText(r), Quote: quote}, nil
		}
	}

	switch b.Op {
	case token.PLUS, token.MINUS, token.STAR, token.POW, token.SLASH, token.PERCENT:
		return arith(opText(b.Op), l, r)
	case token.DOTDOT, token.ELLIPSIS:
		return evalRange(b.Op, l, r)
	case token.IN:
		return &value.Bool{Val: contains(r, l)}, nil
	case token.EQ:
		return &value.Bool{Val: value.Equal(l, r)}, nil
	case token.NEQ:
		return &value.Bool{Val: !value.Equal(l, r)}, nil
	case token.LT, token.GT, token.LE, token.GE:
		res, err := value.Compare(opText(b.Op), l, r)
		return &value.Bool{Val: res}, err
	case token.ISA:
		return ev.isA(l, r, scope)
	default:
		return nil, fmt.Errorf("unknown binary operator")
	}
}

// arith applies an arithmetic operator to two values. The left one decides, as
// in Stylus:
//
//	number   a number; a string that starts with one ("3px" is 3, and "%" makes
//	         a percentage: 5 + "%"); a color, with the sides swapped
//	color    see colorArith
//	word     `+` joins a word or string to it: icon- + name
//
// (A string on the left has been handled by evalBinary.) Stylus also joins a
// number to a word, so a misspelled variable in `gpa + 10px` gives gpa10px;
// here that is an error. A word that a built-in computed can't be a misspelled
// name, so it joins anything: substr(abc, 1) + 10px is bc10px, as in Stylus.
func arith(op string, l, r value.Value) (value.Value, error) {
	if id, ok := l.(*value.Ident); ok && op == "+" && id.Computed && !addsAsColor(id, r) {
		// The result is computed too, so a chain keeps joining: w + x + 10px.
		return &value.Ident{Name: id.Name + concatText(r), Computed: true}, nil
	}
	switch a := l.(type) {
	case *value.Number:
		switch b := r.(type) {
		case *value.Number:
			return value.Arith(op, a, b)
		case *value.Str:
			if b.Val == "%" {
				return value.Arith(op, a, &value.Number{Unit: "%"})
			}
			if n, ok := value.AsNumber(b, ""); ok {
				return value.Arith(op, a, &value.Number{Num: n})
			}
		}
		if c, ok := asColor(r); ok {
			return colorArith(op, c, a)
		}
	default:
		if c, ok := asColor(l); ok {
			return colorArith(op, c, r)
		}
		if id, ok := l.(*value.Ident); ok && op == "+" {
			switch r.(type) {
			case *value.Ident, *value.Str:
				return &value.Ident{Name: id.Name + concatText(r)}, nil
			}
		}
	}
	return nil, fmt.Errorf("cannot apply %q to %s and %s", op, l.TypeName(), r.TypeName())
}

// addsAsColor reports whether l + r is a sum of colors, for a word l. A computed
// word that spells a color is one, as in Stylus: substr(xred, 1) + 5 is #ff0505.
// That only makes sense with a number or a color on the right; with any other
// text the two are joined (red-dark), where Stylus reports an error.
func addsAsColor(l *value.Ident, r value.Value) bool {
	if _, ok := asColor(l); !ok {
		return false
	}
	if _, ok := r.(*value.Number); ok {
		return true
	}
	_, ok := asColor(r)
	return ok
}

// asColor returns v as a color when it is one or names one (`red`).
func asColor(v value.Value) (*value.Color, bool) {
	switch t := v.(type) {
	case *value.Color:
		return t, true
	case *value.Ident:
		return value.LookupNamedColor(t.Name)
	}
	return nil, false
}

// colorArith applies an operator to a color. Adding or subtracting a
// percentage changes the lightness, and an angle the hue; everything else
// works channel by channel (value.ColorArith).
func colorArith(op string, c *value.Color, r value.Value) (value.Value, error) {
	if n, ok := r.(*value.Number); ok && (op == "+" || op == "-") {
		name := ""
		switch n.Unit {
		case "%":
			name = "lighten"
		case "deg":
			name = "spin"
		}
		if name != "" {
			if op == "-" {
				n = &value.Number{Num: -n.Num, Unit: n.Unit}
			}
			fn, _ := builtin.Lookup(name)
			return fn([]value.Value{c, n})
		}
	}
	if rc, ok := asColor(r); ok {
		r = rc
	}
	return value.ColorArith(op, c, r)
}

func (ev *evaluator) evalCall(c *ast.Call, scope *Scope) (value.Value, error) {
	// User-defined function takes precedence (it can shadow a built-in).
	if cl, ok := ev.callee(c.Name, scope); ok {
		passed, err := ev.evalCallArgs(c.Args, c.Names, scope, ev.evalExpr)
		if err != nil {
			return nil, err
		}
		return ev.invoke(c.Name, cl, passed, nil, nil)
	}
	if name := builtinAlias(c.Name, scope); name != c.Name {
		c = &ast.Call{Name: name, Args: c.Args, Names: c.Names}
	}

	// What is called decides how the arguments are evaluated: min(), max() and
	// clamp() keep sums that only the browser can work out (see cssmath.go).
	evalArg := ev.evalExpr
	if isMathFunc(c.Name) {
		evalArg = ev.evalMathExpr
	}
	passed, err := ev.evalCallArgs(c.Args, c.Names, scope, evalArg)
	if err != nil {
		return nil, err
	}
	if !isBuiltinName(c.Name) {
		if isMathFunc(c.Name) && passed.named == nil { // clamp()
			return ev.mathCall(c.Name, passed.items)
		}
		return ev.literalCall(c, passed)
	}
	c, args, err := placeNamed(c, passed)
	if err != nil {
		return nil, err
	}
	if isMathFunc(c.Name) { // min() and max()
		operands, keep, err := keepMinMax(c.Name, args)
		if err != nil {
			return nil, err
		}
		if keep {
			return ev.mathCall(c.Name, operands)
		}
	}

	// Built-ins type-switch on concrete values, so custom-property wrappers
	// resolve to their compile-time value. Those that only hand a value on keep
	// the ones inside it. (User-defined functions above receive the wrapper: uses
	// inside their bodies deref lazily, so emitted declarations keep var(--name).)
	resolve := ev.concrete
	if handsOn(c.Name, args) {
		resolve = value.Deref
	}
	for i, a := range args {
		args[i] = resolve(a)
	}
	if err := ev.checkOperands(!takesObjects[c.Name], args...); err != nil {
		return nil, err
	}

	// Built-ins that need the evaluator (the call site's selector, scope or
	// rule; files; options) rather than just their argument values.
	if fn, ok := ctxBuiltins[c.Name]; ok {
		v, err := fn(ev, c, args, scope)
		return ev.checkBuiltin(c.Name, v, err)
	}
	if builtin.SpreadsLists[c.Name] {
		args = spreadLists(args)
	}
	fn, _ := builtin.Lookup(c.Name)
	v, err := fn(args)
	if v, err = ev.checkBuiltin(c.Name, v, err); err != nil {
		return nil, err
	}
	// push/pop/shift/unshift also update the list variable they were given, as
	// in Stylus (see mutateListVar).
	return v, ev.mutateListVar(c, args, v, scope)
}

// literalCall writes a call of an unknown function as CSS, e.g.
// translateX(10px). An argument with a name keeps it.
func (ev *evaluator) literalCall(c *ast.Call, args callArgs) (value.Value, error) {
	sep, colon := ",", ":"
	if ev.opts.Pretty {
		sep, colon = ", ", ": "
	}
	vals, labels := make([]value.Value, len(c.Args)), make([]string, len(c.Args))
	pos, named := 0, 0
	for i := range c.Args {
		if c.Names != nil && c.Names[i] != "" {
			vals[i], labels[i] = args.named[named].val, c.Names[i]+colon
			named++
			continue
		}
		vals[i] = args.items[pos]
		pos++
	}
	if err := ev.checkOperands(true, vals...); err != nil {
		return nil, err
	}
	return ev.checkMade(ev.cssCall(vals, func(vals []value.Value) string {
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = labels[i] + v.CSS(ev.opts.Pretty)
		}
		return c.Name + "(" + strings.Join(parts, sep) + ")"
	}), nil)
}

// spreadLists replaces each list among args with its items, so that
// `rgba(arguments)` and `rgba(rgb-list, 0.5)` pass the values one by one.
func spreadLists(args []value.Value) []value.Value {
	var out []value.Value
	for i, a := range args {
		l, ok := a.(*value.List)
		if !ok {
			if out != nil {
				out = append(out, a)
			}
			continue
		}
		if out == nil {
			out = append(out, args[:i]...)
		}
		for _, it := range l.Items {
			out = append(out, value.Deref(it))
		}
	}
	if out == nil {
		return args
	}
	return out
}

// concatText is the text a value contributes to a string concatenation,
// following Stylus's String#coerce: a string gives its raw value (no quotes),
// a list joins its items' text with spaces (comma lists too), null is the
// word "null", and anything else is its CSS form.
func concatText(v value.Value) string {
	switch t := v.(type) {
	case *value.Str:
		return t.Val
	case *value.List:
		parts := make([]string, len(t.Items))
		for i, it := range t.Items {
			parts[i] = concatText(it)
		}
		return strings.Join(parts, " ")
	case value.Null, *value.Null:
		return "null"
	}
	return v.CSS(true)
}

func opText(k token.Kind) string {
	switch k {
	case token.PLUS:
		return "+"
	case token.MINUS:
		return "-"
	case token.STAR:
		return "*"
	case token.POW:
		return "**"
	case token.SLASH:
		return "/"
	case token.PERCENT:
		return "%"
	case token.LT:
		return "<"
	case token.GT:
		return ">"
	case token.LE:
		return "<="
	case token.GE:
		return ">="
	}
	return "?"
}

// maxRangeLen bounds materialized ranges so a fuzzer's 1..1e9 errors out
// instead of exhausting memory.
const maxRangeLen = 65536

// evalRange materializes `a..b` (inclusive) or `a...b` (excludes b) as a list
// stepping by 1, descending when a > b. The left operand's unit wins.
func evalRange(op token.Kind, l, r value.Value) (value.Value, error) {
	ln, lok := l.(*value.Number)
	rn, rok := r.(*value.Number)
	if !lok || !rok {
		return nil, fmt.Errorf("range bounds must be numbers, got %s and %s", l.TypeName(), r.TypeName())
	}
	if math.Abs(rn.Num-ln.Num) > maxRangeLen {
		return nil, fmt.Errorf("range %v..%v exceeds %d elements", ln.Num, rn.Num, maxRangeLen)
	}
	unit := ln.Unit
	if unit == "" {
		unit = rn.Unit
	}
	step := 1.0
	if rn.Num < ln.Num {
		step = -1
	}
	var items []value.Value
	for n := ln.Num; (step > 0 && n <= rn.Num) || (step < 0 && n >= rn.Num); n += step {
		if op == token.ELLIPSIS && n == rn.Num {
			break
		}
		items = append(items, &value.Number{Num: n, Unit: unit})
		if n+step == n {
			break // too large for a step of 1 to change it, so n would never arrive
		}
	}
	return &value.List{Items: items}, nil
}
