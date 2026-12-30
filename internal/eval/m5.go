package eval

import (
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/css"
)

// evalAtRule dispatches an at-rule by kind:
//
//	leaf (no body)            -> verbatim passthrough line (@charset, @namespace…)
//	@font-face / @page        -> a declaration block keyed by the at-rule header
//	@keyframes (+ vendored)   -> frame rules, never combined with the parent
//	@media / @supports / …    -> nested rules, bubbling the enclosing selector
func (ev *evaluator) evalAtRule(s *ast.AtRule, ctx *execCtx) error {
	params, err := ev.interpolate(s.Params, ctx.scope)
	if err != nil {
		return err
	}
	header := "@" + s.Name
	if params != "" {
		header += " " + params
	}

	pos := css.Pos{Line: s.Line, Col: s.Col, File: ctx.file}

	if s.Body == nil {
		if needsBody(s.Name) {
			return nil // its body is empty or all comments
		}
		*ctx.sink = append(*ctx.sink, &css.RawNode{Text: header + ";"})
		return nil
	}

	switch atKind(s.Name) {
	case "font-face", "page", "viewport":
		return ev.evalAtDeclBlock(header, s.Body, ctx, pos)
	case "keyframes":
		return ev.evalKeyframes(header, s.Body, ctx, pos)
	default:
		params, err := ev.atParams(s.Name, params, ctx.scope)
		if err != nil {
			return err
		}
		return ev.evalAtNested(s.Name, params, s.Body, ctx, pos)
	}
}

func isIdentLead(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '$'
}

func isIdentRune(c rune) bool {
	return isIdentLead(c) || (c >= '0' && c <= '9') || c == '-'
}

// evalAtDeclBlock renders an at-rule whose body is a set of declarations, e.g.
// @font-face. The header itself stands in for the selector.
func (ev *evaluator) evalAtDeclBlock(header string, body []ast.Stmt, ctx *execCtx, pos css.Pos) error {
	rule := &css.Rule{Selector: header, Selectors: []string{header}, Pos: pos}
	*ctx.sink = append(*ctx.sink, rule)
	ev.rules = append(ev.rules, rule)

	child := &execCtx{scope: ctx.scope.Child(), rule: rule, sink: ctx.sink, dir: ctx.dir, block: ctx.block}
	openRule(child, ctx)
	return ev.execBlock(body, child)
}

// evalKeyframes renders @keyframes: its frame selectors (0%, from, to, …) are
// emitted as-is, never combined with an enclosing selector.
func (ev *evaluator) evalKeyframes(header string, body []ast.Stmt, ctx *execCtx, pos css.Pos) error {
	atr := &css.AtRule{Header: header, Pos: pos}
	*ctx.sink = append(*ctx.sink, atr)

	child := &execCtx{scope: ctx.scope.Child(), sink: &atr.Nodes, dir: ctx.dir, block: ctx.block}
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
	atr := &css.AtRule{Pos: pos}
	child := &execCtx{scope: ctx.scope.Child(), parents: ctx.parents, sink: &atr.Nodes, dir: ctx.dir,
		file: ctx.file, mixin: ctx.mixin, stack: ctx.stack, media: ctx.media, prefix: ctx.prefix, block: ctx.block}
	openRule(child, ctx)
	if name == "media" {
		query, out, never := ctx.at.placeMedia(params, ctx.sink)
		if !never {
			atr.Header = ev.compactAtHeader(header(query))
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
