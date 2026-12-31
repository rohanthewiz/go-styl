package eval

import (
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/css"
	"github.com/rohanthewiz/go-styl/internal/value"
)

// evalAtRule dispatches an at-rule by kind:
//
//	leaf (no body)            -> verbatim passthrough line (@charset, @namespace…)
//	@font-face / @page / …    -> a body of its own, apart from any enclosing selector
//	@keyframes (+ vendored)   -> frame rules, never combined with the parent
//	@media / @supports / …    -> nested rules, bubbling the enclosing selector
//
// An at-rule that isn't known here (`@tailwind-thing`, or a new one) is taken
// for the third kind inside a selector and for the first one outside, where
// there is no selector its declarations could belong to.
func (ev *evaluator) evalAtRule(s *ast.AtRule, ctx *execCtx) error {
	params, err := ev.interpolate(s.Params, ctx.scope)
	if err != nil {
		return err
	}
	header := "@" + s.Name
	if params != "" {
		header += " " + params
	}

	ev.wrote(len(header))

	pos := css.Pos{Line: s.Line, Col: s.Col, File: ctx.file}

	if s.Body == nil {
		if s.Name == "scope" {
			ev.scopeSel = params
			return nil
		}
		if needsBody(s.Name) {
			return nil // its body is empty or all comments
		}
		if ctx.rule != nil && !rootRules[s.Name] {
			// `@apply btn` is about the rule it stands in.
			ctx.rule.Statements = append(ctx.rule.Statements, &css.Statement{Raw: header, Pos: pos})
			return nil
		}
		*ctx.sink = append(*ctx.sink, &css.RawNode{Text: header + ";"})
		return nil
	}

	switch kind := atKind(s.Name); {
	case kind == "keyframes":
		return ev.evalKeyframes("@"+s.Name+" "+ev.keyframesNameVar(params, ctx.scope), s.Body, ctx, pos)
	case ownBody[kind] || !groupRules[kind] && len(ctx.parents) == 0:
		return ev.evalAtBody(s, header, ctx, pos)
	default:
		params, err := ev.atParams(s.Name, params, ctx.scope)
		if err != nil {
			return err
		}
		return ev.evalAtNested(s.Name, params, s.Body, ctx, pos)
	}
}

// ownBody are the at-rules whose declarations describe the at-rule itself, so
// an enclosing selector has no part in them.
var ownBody = map[string]bool{
	"font-face": true, "page": true, "viewport": true, "property": true, "counter-style": true,
	"font-palette-values": true, "font-feature-values": true, "position-try": true,
	"view-transition": true, "color-profile": true,
}

// groupRules are the at-rules that hold style rules. A declaration directly in
// one belongs to the enclosing selector, and is an error without any.
var groupRules = map[string]bool{
	"media": true, "supports": true, "container": true, "layer": true,
	"scope": true, "starting-style": true, "document": true,
}

// rootRules are the at-rules without a block that only mean something at the top
// of a sheet, so one inside a selector is printed outside it.
var rootRules = map[string]bool{"charset": true, "namespace": true, "import": true, "layer": true}

// keyframesNameVar returns the name of a @keyframes, which can be a variable:
//
//	name = 'fade-' + i
//	@keyframes name
func (ev *evaluator) keyframesNameVar(name string, scope *Scope) string {
	v, ok := scope.Get(name)
	if !ok {
		return name
	}
	switch t := value.Deref(value.First(v)).(type) {
	case *value.Str:
		return t.Val
	case *value.Ident:
		return t.Name
	}
	return name
}

func isIdentLead(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '$'
}

func isIdentRune(c rune) bool {
	return isIdentLead(c) || (c >= '0' && c <= '9') || c == '-'
}

// evalAtBody renders an at-rule with a body of its own: declarations, nested
// at-rules and rules, in any mix.
//
//	@font-face                @page
//	  font-family x             counter-reset footnote
//	                            @footnote
//	                              float bottom
//
// With declarations alone the header stands in for a rule's selector.
// Otherwise the declarations go in a Bare rule, ahead of what is nested.
func (ev *evaluator) evalAtBody(s *ast.AtRule, header string, ctx *execCtx, pos css.Pos) error {
	atr := &css.AtRule{Header: header, Pos: pos, KeepEmpty: !needsBody(s.Name) && isEmptyBody(s.Body)}
	decls := &css.Rule{Pos: pos}
	child := &execCtx{scope: ctx.scope.Child(), rule: decls, sink: &atr.Nodes, dir: ctx.dir, file: ctx.file, mixin: ctx.mixin,
		prefix: ctx.prefix, block: ctx.block}
	openRule(child, ctx)
	if err := ev.execBlock(s.Body, child); err != nil {
		return err
	}

	switch {
	case len(atr.Nodes) == 0 && !atr.KeepEmpty:
		decls.Selector, decls.Selectors = header, []string{header}
		*ctx.sink = append(*ctx.sink, decls)
		ev.rules = append(ev.rules, decls)
	case len(decls.Statements) > 0:
		decls.Bare = true
		atr.Nodes = append([]css.Node{decls}, atr.Nodes...)
		fallthrough
	default:
		*ctx.sink = append(*ctx.sink, atr)
	}
	return nil
}

// isEmptyBody reports whether a body has no statements but comments.
func isEmptyBody(body []ast.Stmt) bool {
	for _, s := range body {
		if _, ok := s.(*ast.Comment); !ok {
			return false
		}
	}
	return true
}

// evalKeyframes renders @keyframes: its frame selectors (0%, from, to, …) are
// emitted as-is, never combined with an enclosing selector.
func (ev *evaluator) evalKeyframes(header string, body []ast.Stmt, ctx *execCtx, pos css.Pos) error {
	atr := &css.AtRule{Header: header, Pos: pos}
	*ctx.sink = append(*ctx.sink, atr)

	child := &execCtx{scope: ctx.scope.Child(), sink: &atr.Nodes, dir: ctx.dir, file: ctx.file, mixin: ctx.mixin, block: ctx.block}
	return ev.execBlock(body, child)
}

// evalAtNested renders @media/@supports-style blocks. When nested inside a
// selector, the enclosing selectors bubble inward so bare declarations attach to
// them (Stylus media bubbling). An @media nested in another one joins it (see
// media.go).
func (ev *evaluator) evalAtNested(name, params string, body []ast.Stmt, ctx *execCtx, pos css.Pos) error {
	header := func(params string) string {
		if params == "" {
			return "@" + name
		}
		return "@" + name + " " + params
	}
	// An empty layer still takes its place in the order of the layers.
	atr := &css.AtRule{Pos: pos, KeepEmpty: name == "layer"}
	child := &execCtx{scope: ctx.scope.Child(), parents: ctx.parents, sink: &atr.Nodes, dir: ctx.dir,
		file: ctx.file, mixin: ctx.mixin, stack: ctx.stack, media: ctx.media, prefix: ctx.prefix, block: ctx.block, home: ctx.home}
	openRule(child, ctx)
	if name == "media" {
		query, out, never := ctx.at.placeMedia(params, ctx.sink)
		if !never {
			atr.Header = ev.compactAtHeader(header(query))
			ev.wrote(len(atr.Header))
			*out = append(*out, atr)
		}
		// A body that no medium matches still runs, for the variables and
		// placeholders it may define; it just isn't printed.
		child.at = ctx.at.inside(query, ctx.sink, out != ctx.sink)
		child.media = header(params)
	} else {
		atr.Header = ev.compactAtHeader(header(params))
		*ctx.sink = append(*ctx.sink, atr)
	}
	if len(ctx.parents) > 0 {
		rule := &css.Rule{Selector: joinSelectors(ctx.parents, ev.opts.Pretty), Selectors: ctx.parents, Pos: pos}
		ev.wrote(len(rule.Selector))
		*child.sink = append(*child.sink, rule)
		ev.rules = append(ev.rules, rule)
		parent := ev.ext.nodeOf(ctx)
		ev.ext.track(rule, ctx.parents, nil, parent, parent != nil)
		child.rule = rule
	}
	return ev.execBlock(body, child)
}

// needsBody reports whether an at-rule only means something with a block.
// Without one it would print as `@media screen;`, which is invalid. (@layer and
// unknown at-rules can stand alone.)
func needsBody(name string) bool {
	switch atKind(name) {
	case "media", "supports", "keyframes", "font-face", "page", "container", "document":
		return true
	}
	return false
}

// atKind strips a vendor prefix (e.g. -webkit-keyframes -> keyframes) so at-rules
// dispatch on their canonical name.
func atKind(name string) string {
	if strings.HasPrefix(name, "-") {
		if i := strings.IndexByte(name[1:], '-'); i >= 0 {
			return name[i+2:]
		}
	}
	return name
}

// compactAtHeader compresses whitespace inside the parenthesised parts of an
// at-rule header for compressed output (e.g. "@media (min-width: 768px)" ->
// "@media (min-width:768px)"). Pretty output is returned unchanged.
func (ev *evaluator) compactAtHeader(header string) string {
	if ev.opts.Pretty {
		return header
	}
	var b strings.Builder
	depth := 0
	for _, c := range header {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		case ' ':
			// Drop a space after ',' (query-list separator) anywhere, and after
			// ':' inside parentheses (a feature test); keep spaces around media
			// operators like `and`.
			if b.Len() > 0 {
				switch b.String()[b.Len()-1] {
				case ',':
					continue
				case ':':
					if depth > 0 {
						continue
					}
				}
			}
		}
		b.WriteRune(c)
	}
	return b.String()
}
