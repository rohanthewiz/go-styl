package eval

import (
	"strings"

	"github.com/rohanthewiz/go-styl/internal/ast"
	"github.com/rohanthewiz/go-styl/internal/css"
	"github.com/rohanthewiz/go-styl/internal/parser"
	"github.com/rohanthewiz/go-styl/internal/token"
	"github.com/rohanthewiz/go-styl/internal/value"
)

// The params of @media and the other conditional at-rules, and what happens
// when one @media sits inside another.

// --- evaluating params ---

// atParams evaluates the variables in a conditional at-rule's params, which
// have already been interpolated:
//
//	mq = "screen and (min-width: bp)"    bp = 10px
//
//	@media mq                      a whole query      → screen and (min-width: 10px)
//	@media (min-width: bp * 2)     a feature's value  → (min-width: 20px)
//	@media (bp <= width)           a range's bound    → (10px <= width)
//
// A feature's name is never a variable, so `(width: 5px)` is safe in a sheet
// that has a variable called `width`.
//
// @media takes whole queries. An @supports condition only starts with a word
// when that is `not` or `selector(…)`, so any other word is a variable, but the
// params of the other at-rules (@layer, @container) start with names.
func (ev *evaluator) atParams(name, params string, scope *Scope) (string, error) {
	switch name {
	case "media":
		var err error
		if params, err = ev.expandQueryVars(strings.ReplaceAll(params, "&&", "and"), scope); err != nil {
			return "", err
		}
	case "supports":
		pre, cond := "", params
		if rest, ok := strings.CutPrefix(cond, "not "); ok {
			pre, cond = "not ", strings.TrimSpace(rest)
		}
		if firstWord(cond) == cond {
			if text, ok := ev.queryText(cond, scope); ok {
				params = pre + text
			}
		}
	}
	// The text of a variable can be anything, and evalFeatures calls itself for
	// parentheses in parentheses.
	if err := parser.CheckNesting(params); err != nil {
		return "", err
	}
	return ev.evalFeatures(params, scope)
}

// queryWords are the words of a query that are never replaced by a variable
// of the same name, except where the word is the whole query. (`print = …` and
// `@media print` can only mean the variable; `@media print and (color)` more
// likely means the media type.)
var queryWords = map[string]bool{
	"not": true, "only": true, "and": true, "or": true,
	"all": true, "screen": true, "print": true, "speech": true,
}

// expandQueryVars replaces variables that hold a query, or a media type:
// `mq`, `obj.small`, `list[1]`, `not mq`, `mq and (color)`. As in Stylus the
// variable's text is a query of its own, so variables inside it still evaluate.
//
// Stylus only does this for a lone query. go-styl also does it for each query
// of a comma list and in front of `and`, where Stylus prints the variable's
// name.
func (ev *evaluator) expandQueryVars(params string, scope *Scope) (string, error) {
	parts := parser.SplitSelectors(params)
	changed, size := false, 0
	for i, part := range parts {
		// The word that can be a type: the first, or the one after not/only.
		pre, rest := "", part
		word := firstWord(rest)
		if word == "not" || word == "only" {
			after := strings.TrimLeft(rest[len(word):], " \t")
			pre, rest = word+" ", after
			word = firstWord(rest)
		}
		if word == "" || (queryWords[word] && word != part) {
			continue
		}
		if text, ok := ev.queryText(word, scope); ok {
			parts[i] = pre + text + rest[len(word):]
			changed = true
			size += len(text)
			if err := ev.checkText(size); err != nil {
				return "", err
			}
		}
	}
	if !changed {
		return params, nil
	}
	return strings.Join(parts, ", "), nil
}

// firstWord returns the leading run of s up to a blank outside brackets, or ""
// when s starts with a parenthesis (a feature, not a word).
func firstWord(s string) string {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			if i == 0 {
				return ""
			}
			depth++
		case '[':
			depth++
		case ')', ']':
			depth--
		case ' ', '\t':
			if depth == 0 {
				return s[:i]
			}
		}
	}
	return s
}

// queryText evaluates a word of a query to the text it stands for. ok is false
// when the word refers to no variable or its value isn't text.
func (ev *evaluator) queryText(word string, scope *Scope) (string, bool) {
	e, err := parser.ParseExpr(word, 0)
	if err != nil {
		return "", false
	}
	switch e.(type) {
	case *ast.Ident, *ast.Member, *ast.Index:
	default:
		return "", false
	}
	if !refsVariable(e, scope) {
		return "", false
	}
	v, err := ev.evalExpr(e, scope)
	if err != nil {
		return "", false
	}
	switch t := ev.concrete(v).(type) {
	case *value.Str:
		return t.Val, true
	case *value.Ident:
		return t.Name, true
	}
	return "", false
}

// evalFeatures evaluates the parenthesized parts of params and copies the
// rest.
func (ev *evaluator) evalFeatures(params string, scope *Scope) (string, error) {
	if !strings.Contains(params, "(") {
		return params, nil
	}
	runes := []rune(params)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		if runes[i] != '(' {
			b.WriteRune(runes[i])
			continue
		}
		end := matchParenRune(runes, i)
		if end < 0 {
			b.WriteString(string(runes[i:])) // unbalanced: keep as written
			break
		}
		inner := string(runes[i+1 : end])
		// selector(a > b) in @supports holds a selector, not a feature.
		if !strings.HasSuffix(strings.ToLower(b.String()), "selector") {
			var err error
			if inner, err = ev.evalFeature(inner, scope); err != nil {
				return "", err
			}
		}
		b.WriteString("(" + strings.TrimSpace(inner) + ")")
		if err := ev.checkText(b.Len()); err != nil {
			return "", err
		}
		i = end
	}
	return b.String(), nil
}

// matchParenRune returns the index of the ')' closing the '(' at open, or -1.
func matchParenRune(runes []rune, open int) int {
	depth := 0
	var quote rune
	for i := open; i < len(runes); i++ {
		switch c := runes[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// evalFeature evaluates the inside of one parenthesized part:
//
//	min-width: bp * 2       name and value
//	min-width bp            the same without the colon, as Stylus allows
//	bp <= width < 900px     a range
//	(a) and (b)             a nested condition
//	color, bp               a lone word
func (ev *evaluator) evalFeature(inner string, scope *Scope) (string, error) {
	text := strings.TrimSpace(inner)
	n := 0
	for n < len(text) && isIdentRune(rune(text[n])) {
		n++
	}
	name, rest := text[:n], strings.TrimLeft(text[n:], " \t")
	switch {
	case name != "" && strings.HasPrefix(rest, ":"):
		v, err := ev.evalFeatureValue(strings.TrimSpace(rest[1:]), scope)
		return name + ": " + v, err

	case strings.ContainsAny(text, "<>="):
		return ev.evalRange(text, scope)

	case name != "" && rest != "" && len(rest) < len(text)-n && !queryWords[name] && !strings.Contains(rest, " and ") && !strings.Contains(rest, " or "):
		v, err := ev.evalFeatureValue(rest, scope)
		return name + ": " + v, err

	case strings.HasPrefix(text, "(") || strings.Contains(text, " ("):
		return ev.evalFeatures(inner, scope)

	case name == text && !featureNames[name]:
		return ev.evalFeatureValue(text, scope)
	}
	return inner, nil
}

// featureNames are the features that can stand without a value or in a range,
// where they are told apart from variables only by name.
var featureNames = map[string]bool{
	"width": true, "height": true, "device-width": true, "device-height": true,
	"inline-size": true, "block-size": true, "aspect-ratio": true, "device-aspect-ratio": true,
	"orientation": true, "resolution": true, "color": true, "color-index": true, "color-gamut": true,
	"monochrome": true, "grid": true, "hover": true, "any-hover": true, "pointer": true, "any-pointer": true,
	"scan": true, "update": true, "scripting": true, "inverted-colors": true,
}

// evalRange evaluates the bounds of a range such as `lo <= width < hi`.
func (ev *evaluator) evalRange(text string, scope *Scope) (string, error) {
	var b strings.Builder
	for start := 0; ; {
		i := strings.IndexAny(text[start:], "<>=")
		stop := len(text)
		if i >= 0 {
			stop = start + i
		}
		bound := strings.TrimSpace(text[start:stop])
		if !featureNames[bound] {
			v, err := ev.evalFeatureValue(bound, scope)
			if err != nil {
				return "", err
			}
			bound = v
		}
		b.WriteString(bound)
		if i < 0 {
			return b.String(), nil
		}
		end := stop + 1
		if end < len(text) && text[end] == '=' {
			end++
		}
		b.WriteString(" " + text[stop:end] + " ")
		start = end
	}
}

// evalFeatureValue evaluates a feature's value when there is something to
// evaluate, and keeps the text otherwise: params hold CSS that is not a Stylus
// expression (`@supports (width: calc(1px + 1em))`).
func (ev *evaluator) evalFeatureValue(text string, scope *Scope) (string, error) {
	e, err := parser.ParsePropExpr(text, 0)
	if err != nil || !(refsVariable(e, scope) || computes(e) || ev.callsUser(e, scope)) {
		return text, nil
	}
	v, err := ev.evalExpr(e, scope)
	if err != nil {
		return "", err
	}
	// var(--x) is invalid in a query, so a custom property gives its value.
	return ev.concrete(v).CSS(ev.opts.Pretty), nil
}

// callsUser reports whether e is a call of one of the sheet's functions.
func (ev *evaluator) callsUser(e ast.Expr, scope *Scope) bool {
	c, ok := e.(*ast.Call)
	if ok {
		_, ok = ev.callee(c.Name, scope)
	}
	return ok
}

// computes reports whether e has arithmetic or a choice in it. A bare `16/9` is a ratio.
func computes(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Binary:
		if x.Literal {
			return computes(x.L) || computes(x.R)
		}
		switch x.Op {
		case token.PLUS, token.MINUS, token.STAR, token.POW, token.SLASH, token.PERCENT:
			return true
		}
	case *ast.Ternary, *ast.PropRef:
		return true
	case *ast.Unary:
		return computes(x.X)
	case *ast.List:
		for _, it := range x.Items {
			if computes(it) {
				return true
			}
		}
	}
	return false
}

// --- nesting ---

// Nested @media rules are printed after the outer one, with both conditions,
// as Stylus prints them:
//
//	@media screen                  @media screen { .a { … } .c { … } }
//	  .a …                         @media screen and (color) { .b { … } }
//	  @media (color)          →
//	    .b …
//	  .c …
//
// CSS can nest @media too, and that is what a pair is left as when its
// conditions can't be written as one query (see mergeQueries).

// mediaPlace says where a nested @media goes. It is part of execCtx.
type mediaPlace struct {
	// query is the condition of the enclosing @media rules, "" outside any.
	query string
	// out receives a nested @media: tail as it was at the outermost @media,
	// or the node list holding that rule when it isn't in a ruleset.
	out *[]css.Node
	// tail collects the nested @media rules to print at the end of the
	// enclosing ruleset, after its nested rules, where Stylus has them. nil
	// outside any ruleset.
	tail *[]css.Node
}

// placeMedia decides how an @media with these params prints inside at. The
// result is its own params and the list to add it to; never means that no
// medium can match it.
//
// An at-rule of another kind in between (`@supports`) resets the place, so the
// inner @media stays inside it.
func (at mediaPlace) placeMedia(params string, sink *[]css.Node) (query string, out *[]css.Node, never bool) {
	if at.query == "" {
		return params, sink, false
	}
	merged, ok := mergeQueries(at.query, params)
	switch {
	case !ok:
		return params, sink, false
	case merged == "":
		return "", nil, true
	}
	return merged, at.out, false
}

// inside returns the place for the body of an @media printed in sink with the
// given condition. nested tells whether it was merged with an outer one.
func (at mediaPlace) inside(query string, sink *[]css.Node, nested bool) mediaPlace {
	switch {
	case nested:
		// Joined the outer @media, so its own nested ones go there too.
	case at.query != "" || at.tail == nil:
		// Left inside an @media it couldn't join, or in no ruleset.
		at.out = sink
	default:
		at.out = at.tail
	}
	at.query = query
	return at
}

// mediaQuery is one query of a list: `[not|only] type and (f1) and (f2)`.
type mediaQuery struct {
	pred, typ string
	features  []string // with their parentheses
}

// parseQueryList reads a query list. ok is false for a query with other parts
// (`or`, `not (…)`), which can't be merged by joining features.
func parseQueryList(s string) ([]mediaQuery, bool) {
	var out []mediaQuery
	for _, part := range parser.SplitSelectors(s) {
		var q mediaQuery
		runes := []rune(part)
		wantAnd := false
		for i := 0; i < len(runes); {
			switch c := runes[i]; {
			case c == ' ' || c == '\t':
				i++
			case c == '(':
				end := matchParenRune(runes, i)
				if end < 0 || wantAnd || (q.pred != "" && q.typ == "") {
					return nil, false
				}
				q.features = append(q.features, string(runes[i:end+1]))
				i, wantAnd = end+1, true
			default:
				j := i
				for j < len(runes) && runes[j] != ' ' && runes[j] != '\t' && runes[j] != '(' {
					j++
				}
				word := strings.ToLower(string(runes[i:j]))
				switch {
				case wantAnd && word == "and":
					wantAnd = false
				case wantAnd || len(q.features) > 0 || word == "and" || word == "or":
					return nil, false
				case (word == "not" || word == "only") && q.pred == "":
					q.pred = word
				default:
					q.typ, wantAnd = string(runes[i:j]), true
				}
				i = j
			}
		}
		if !wantAnd {
			return nil, false // ended after `and`, `not`, or nothing at all
		}
		out = append(out, q)
	}
	return out, len(out) > 0
}

func (q mediaQuery) String() string {
	parts := q.features
	if q.typ != "" {
		head := q.typ
		if q.pred != "" {
			head = q.pred + " " + head
		}
		parts = append([]string{head}, parts...)
	}
	return strings.Join(parts, " and ")
}

// mergeQueries joins the conditions of an @media and one nested in it: each
// outer query with each inner one. merged is "" when none of the pairs can
// match. ok is false when some pair has no single query to express it.
func mergeQueries(outer, inner string) (merged string, ok bool) {
	os, ok1 := parseQueryList(outer)
	is, ok2 := parseQueryList(inner)
	if !ok1 || !ok2 || len(os)*len(is) > maxSelectors {
		return "", false
	}
	var out []string
	for _, o := range os {
		for _, i := range is {
			q, never, ok := mergeQuery(o, i)
			if !ok {
				return "", false
			}
			if !never {
				out = append(out, q.String())
			}
		}
	}
	return strings.Join(out, ", "), true
}

// mergeQuery joins two queries.
//
// Stylus's rules also drop pairs that can match (`all` with `screen`,
// `not print` with `(color)`) and turn two `not` queries into one with a
// different meaning. Those are merged correctly here or reported as !ok.
func mergeQuery(a, b mediaQuery) (q mediaQuery, never, ok bool) {
	anyType := func(q mediaQuery) bool { return q.typ == "" || strings.EqualFold(q.typ, "all") }
	same := strings.EqualFold(a.typ, b.typ)
	aNot, bNot := a.pred == "not", b.pred == "not"
	switch {
	case aNot && bNot:
		// not X and not X is not X; any other two need both.
		if a.String() == b.String() {
			return a, false, true
		}
		return q, false, false
	case aNot || bNot:
		n, o := a, b
		if bNot {
			n, o = b, a
		}
		switch {
		case anyType(n) || anyType(o):
			return q, false, false
		case !same:
			return o, false, true // `not print` adds nothing to `screen`
		case len(n.features) == 0:
			return q, true, true
		}
		return q, false, false
	}

	q.features = append(a.features[:len(a.features):len(a.features)], b.features...)
	q.typ, q.pred = a.typ, a.pred
	switch {
	case a.typ == "" || (anyType(a) && b.typ != ""):
		q.typ = b.typ
		if b.pred != "" {
			q.pred = b.pred
		}
	case anyType(b):
	case !same:
		return q, true, true
	}
	if q.pred == "" {
		q.pred = b.pred
	}
	return q, false, true
}
