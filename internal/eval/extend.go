package eval

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/css"
	"github.com/rohanthewiz/go-styl/internal/diag"
)

// @extend resolution.
//
// `@extend .t` in a rule means: wherever `.t` is styled, style this rule's
// selectors too. That reaches further than adding a selector to the rules
// named `.t`:
//
//	.t                    .e
//	  color red             @extend .t
//	  em                  .f
//	    top 0               @extend .e
//
//	.t, .e, .f { color: red }          .f through .e's own @extend (a chain)
//	.t em, .e em, .f em { top: 0 }     rules nested in the target follow
//
// So resolution works on the tree of rules as nested in the source, not on the
// flat output. While the sheet runs, each rule becomes an extNode that keeps
// its own selectors as written (selfs) next to the compiled ones (sels), and
// each @extend is queued as an extReq. When the sheet is done:
//
//  1. resolve finds each request's target rules and hands them the extending
//     selectors (gain). A rule that gains selectors passes them on in two
//     directions: to the targets of its own @extends, and, combined with their
//     own selectors, to the @extends of the rules nested in it.
//  2. The evaluator recompiles the selectors of every rule that gained some,
//     and of the rules nested in it (writeRules). The migration only needs
//     step 1: its output nests, so nested rules follow by themselves.
//
// As in Stylus, a request reaches the rules above it: a later rule for the same
// selector is not extended. Only when there is none above does it take the ones
// below, where Stylus fails (see extReq.above).

// extNode is a rule taking part in @extend resolution.
type extNode struct {
	index  int      // position in extGraph.nodes, which is source order
	sels   []string // compiled selectors, without anything gained
	selfs  []string // own selectors as written, to recompile below a parent
	parent *extNode
	kids   []*extNode
	reqs   []*extReq // the @extends in the rule's body
	ext    []string  // selectors gained
	gained map[string]bool

	// copyOf marks the copy of its parent that a nested @media makes to hold
	// the parent's declarations. It always has its parent's selectors, so it
	// gains through the parent and is not a target itself.
	copyOf bool

	rule *css.Rule // the output rule (evaluator only)
	eff  []string  // all selectors, gained ones included (set by writeRules)
}

// extReq is one target of one executed @extend.
type extReq struct {
	node     *extNode
	target   string
	optional bool
	file     string
	pos      [2]int // line, col
	seen     int    // how many rules existed when the @extend ran
	targets  []*extNode
}

// above returns the targets that existed when the @extend ran, or all of them
// when none did.
func (r *extReq) above(targets []*extNode) []*extNode {
	n := 0
	for n < len(targets) && targets[n].index < r.seen {
		n++
	}
	if n == 0 {
		return targets
	}
	return targets[:n]
}

// extGraph collects the rules and requests of a compile.
type extGraph struct {
	nodes  []*extNode
	reqs   []*extReq
	pretty bool // how combineSelectors spaces combinators

	// charge is told the size of each selector gained, so a sandbox can stop
	// a sheet whose @extends would build a huge tree out of few statements
	// before the output check ever sees it. It may be nil.
	charge func(bytes int) error
}

// add registers a rule. parent is the rule it is nested in, nil at the root.
func (g *extGraph) add(n *extNode) *extNode {
	n.index = len(g.nodes)
	g.nodes = append(g.nodes, n)
	if n.parent != nil {
		n.parent.kids = append(n.parent.kids, n)
	}
	return n
}

// request queues the targets of an @extend executed in node.
func (g *extGraph) request(node *extNode, targets []ast.ExtendTarget, file string, line, col int) {
	for _, t := range targets {
		r := &extReq{node: node, target: t.Selector, optional: t.Optional, file: file, pos: [2]int{line, col}, seen: len(g.nodes)}
		node.reqs = append(node.reqs, r)
		g.reqs = append(g.reqs, r)
	}
}

// resolve finds every request's targets and spreads the selectors. missing is
// called for a request that matches no rule and isn't `!optional`; its error,
// if any, stops the resolution.
func (g *extGraph) resolve(missing func(*extReq) error) error {
	if len(g.reqs) == 0 {
		return nil
	}
	index := map[string][]*extNode{}
	for _, n := range g.nodes {
		if n.copyOf {
			continue
		}
		for _, s := range n.sels {
			// Normalized, so `.a > .b` finds `.a` over `> .b` whatever the
			// output style does to the spaces.
			key := normalizeSelector(s)
			if at := index[key]; len(at) == 0 || at[len(at)-1] != n {
				index[key] = append(at, n)
			}
		}
	}
	// All targets first: gain follows the requests of the rules it reaches.
	for _, r := range g.reqs {
		r.targets = index[normalizeSelector(r.target)]
		if r.targets == nil {
			r.targets = nearbyTargets(index, r)
		}
		r.targets = r.above(r.targets)
		if r.targets == nil && !r.optional {
			if err := missing(r); err != nil {
				return err
			}
		}
	}
	for _, r := range g.reqs {
		if err := g.follow(r, r.node.sels, nil); err != nil {
			return err
		}
	}
	return nil
}

// nearbyTargets looks a target up below the rules enclosing the @extend, as
// Stylus does when nothing has the selector itself:
//
//	.nav
//	  .item
//	    …
//	  .home
//	    @extend .item     finds `.nav .item`
func nearbyTargets(index map[string][]*extNode, r *extReq) []*extNode {
	var chain []*extNode
	for n := r.node; n != nil; n = n.parent {
		if !n.copyOf && len(n.sels) > 0 {
			chain = append(chain, n)
		}
	}
	slices.Reverse(chain) // outermost first
	for _, n := range chain {
		if t := index[normalizeSelector(n.sels[0]+" "+r.target)]; t != nil {
			return t
		}
	}
	return nil
}

// follow gives sels to every target of r. path lists the requests already
// followed to get here; none is followed twice, which is what ends a cycle
// (`.a` and `.b` extending each other, a rule extending its own parent).
func (g *extGraph) follow(r *extReq, sels []string, path []*extReq) error {
	if slices.Contains(path, r) {
		return nil
	}
	path = append(path[:len(path):len(path)], r)
	for _, t := range r.targets {
		if err := g.gain(t, sels, path); err != nil {
			return err
		}
	}
	return nil
}

// gain adds sels to n and passes the ones n didn't have on.
func (g *extGraph) gain(n *extNode, sels []string, path []*extReq) error {
	var fresh []string
	for _, s := range sels {
		if n.gained[s] || slices.Contains(n.sels, s) {
			continue
		}
		if n.gained == nil {
			n.gained = map[string]bool{}
		}
		n.gained[s] = true
		fresh = append(fresh, s)
		if g.charge != nil {
			if err := g.charge(len(s) + 1); err != nil {
				return err
			}
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	n.ext = append(n.ext, fresh...)
	if len(n.ext) > maxSelectors {
		return fmt.Errorf("@extend adds more than %d selectors to one rule", maxSelectors)
	}
	return g.passOn(n, fresh, path)
}

// passOn follows the @extends of n, which now also has sels, and of the rules
// nested in it.
func (g *extGraph) passOn(n *extNode, sels []string, path []*extReq) error {
	for _, r := range n.reqs {
		if err := g.follow(r, sels, path); err != nil {
			return err
		}
	}
	for _, kid := range n.kids {
		if !kid.extends() {
			continue // nothing below here to follow, so don't combine
		}
		below := sels
		if !kid.copyOf {
			if anySelectorRef(kid.selfs) {
				continue // see writeRules
			}
			below = combineSelectors(sels, kid.selfs, g.pretty)
			if len(below) > maxSelectors {
				return fmt.Errorf("@extend adds more than %d selectors to one rule", maxSelectors)
			}
		}
		if err := g.passOn(kid, below, path); err != nil {
			return err
		}
	}
	return nil
}

// extends reports whether n or a rule nested in it has an @extend.
func (n *extNode) extends() bool {
	return len(n.reqs) > 0 || slices.ContainsFunc(n.kids, (*extNode).extends)
}

// writeRules rewrites the output rules of the nodes that gained selectors and
// of the rules nested in them. Parents come before their children in g.nodes.
//
// In a nested rule the gained selectors are parents like any other, so they
// interleave as Stylus orders them (`.t a, .e a, .t b, .e b`), and all of them
// go in Rule.Selectors. Rule.Extenders holds what the rule gained itself.
func (g *extGraph) writeRules() error {
	for _, n := range g.nodes {
		n.eff = n.sels
		below := n.parent != nil && n.parent.eff != nil && len(n.parent.eff) != len(n.parent.sels)
		if !below && len(n.ext) == 0 {
			continue
		}
		own := n.sels
		if below && anySelectorRef(n.selfs) {
			// A selector that names a level (`../ .x`) was compiled from the
			// levels around it, which an extending selector doesn't have.
			below = false
		}
		if below {
			own = n.parent.eff
			if !n.copyOf {
				own = combineSelectors(own, n.selfs, g.pretty)
			}
			if len(own) > maxSelectors {
				return fmt.Errorf("@extend gives one rule more than %d selectors", maxSelectors)
			}
			own = uniqueStrings(own)
			if g.charge != nil {
				size := 0
				for _, s := range own {
					size += len(s) + 1
				}
				if err := g.charge(size); err != nil {
					return err
				}
			}
		}
		var ext []string
		for _, s := range n.ext {
			if !slices.Contains(own, s) {
				ext = append(ext, s)
			}
		}
		n.eff = append(own[:len(own):len(own)], ext...)
		if n.rule != nil {
			setRuleSelectors(n.rule, own, ext, g.pretty)
		}
	}
	return nil
}

// setRuleSelectors gives rule its selectors for output, leaving out the ones
// that mention a `$placeholder`: those exist only to be extended.
func setRuleSelectors(rule *css.Rule, own, ext []string, pretty bool) {
	rule.Selectors = visibleSelectors(own)
	rule.Extenders = visibleSelectors(ext)
	rule.Selector = joinSelectors(rule.Selectors, pretty)
	rule.Placeholder = len(rule.Selectors) == 0
}

// visibleSelectors returns the selectors without a placeholder in them, as a
// new slice (later passes edit a rule's selectors in place).
func visibleSelectors(sels []string) []string {
	var out []string
	for _, s := range sels {
		if !hasPlaceholder(s) {
			out = append(out, s)
		}
	}
	return out
}

// hasPlaceholder reports whether a selector mentions a `$placeholder`
// anywhere, so a rule nested in a placeholder (`$box em`) is hidden too. A `$`
// in an attribute test (`[href$=".png"]`) or a string is not one.
func hasPlaceholder(sel string) bool {
	if !strings.Contains(sel, "$") {
		return false
	}
	var quote byte
	depth := 0
	for i := 0; i < len(sel); i++ {
		switch c := sel[i]; {
		case c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '[':
			depth++
		case c == ']':
			depth--
		case c == '$' && depth == 0:
			return true
		}
	}
	return false
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// noTarget is the compile error for a request that matches no rule.
func noTarget(r *extReq) error {
	return diag.WrapPos(fmt.Errorf("cannot @extend %q: no rule has that selector (add !optional if it may be missing)", r.target),
		r.file, r.pos[0], r.pos[1])
}

// extendTargets evaluates the interpolation in an @extend's targets.
func (ev *evaluator) extendTargets(s *ast.Extend, scope *Scope) ([]ast.ExtendTarget, error) {
	out := make([]ast.ExtendTarget, len(s.Targets))
	for i, t := range s.Targets {
		sel, err := ev.interpolate(t.Selector, scope)
		if err != nil {
			return nil, err
		}
		out[i] = ast.ExtendTarget{Selector: strings.TrimSpace(sel), Optional: t.Optional}
	}
	return out, nil
}

// evalExtend queues an @extend for the end of the compile.
func (ev *evaluator) evalExtend(s *ast.Extend, ctx *execCtx) error {
	node := ev.ext.nodeOf(ctx)
	if node == nil {
		return fmt.Errorf("@extend %s must appear inside a selector", s.Targets[0].Selector)
	}
	targets, err := ev.extendTargets(s, ctx.scope)
	if err != nil {
		return err
	}
	ev.ext.request(node, targets, ctx.file, s.Line, s.Col)
	return nil
}

// evalExtends is the evaluator's extGraph, with a way from the rule a context
// emits into to its node. The lookup goes through the rule because every
// context that nests, calls a mixin or runs a {block} already carries it.
type evalExtends struct {
	extGraph
	byRule map[*css.Rule]*extNode
}

// track registers an output rule and hides its placeholder selectors.
func (x *evalExtends) track(rule *css.Rule, sels, selfs []string, parent *extNode, copyOf bool) {
	if x.byRule == nil {
		x.byRule = map[*css.Rule]*extNode{}
	}
	x.byRule[rule] = x.add(&extNode{sels: sels, selfs: selfs, parent: parent, copyOf: copyOf, rule: rule})
	if slices.ContainsFunc(sels, hasPlaceholder) {
		setRuleSelectors(rule, sels, nil, x.pretty)
	}
}

// nodeOf returns the node of the rule ctx emits into. It is nil outside a
// selector, which includes the at-rules that hold declarations directly
// (@font-face), as they have no selector to extend with.
func (x *evalExtends) nodeOf(ctx *execCtx) *extNode {
	if ctx.rule == nil || len(ctx.parents) == 0 {
		return nil
	}
	return x.byRule[ctx.rule]
}

// applyExtends resolves the compile's @extends and rewrites the rules they
// reach.
func (ev *evaluator) applyExtends() error {
	if sb := ev.opts.Sandbox; sb != nil && sb.MaxOutputBytes > 0 {
		grafted := 0
		ev.ext.charge = func(n int) error {
			if grafted += n; grafted > sb.MaxOutputBytes {
				return limitErr("@extend output exceeds %d bytes", sb.MaxOutputBytes)
			}
			return ev.tick()
		}
	}
	if err := ev.ext.resolve(noTarget); err != nil {
		return err
	}
	return ev.ext.writeRules()
}
