package styl_test

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// exposed compiles body, a rule's contents, with the variables below exposed as
// custom properties, or not. It returns the output without the :root rule.
func exposed(t *testing.T, body string, expose bool) (string, error) {
	t.Helper()
	src := "l = 1px\nw = a\np = top\nc = #123\npair = k 5px\n" + body
	var opts styl.Options
	if expose {
		opts.CustomProperties = []string{"l", "w", "p", "c", "pair"}
	}
	got, err := styl.Compile(src, opts)
	if err == nil && expose {
		_, got, _ = strings.Cut(got, "}")
	}
	return got, err
}

// What computes from a value, or makes text of it, takes the compile-time value
// of an exposed variable, also inside a list or a CSS call (N-081).
func TestExposedVariableInsideValue(t *testing.T) {
	for _, c := range []struct{ expr, want string }{
		// Built-ins that compute.
		{"min(l 2px)", "1px"},
		{"max(l 2px)", "2px"},
		{"sum(l 2px)", "3px"},
		{"avg(l 2px)", "1.5px"},
		{"index(foo(l) 2px, foo(1px))", "0"},
		{"mix(c 20%, #000)", "#03060a"},
		{"opposite-position(p left)", "bottom right"},
		{"match('var', foo(l)) ? yes : no", "no"},

		// Built-ins that make text.
		{"join(', ', 1px (l 2px))", "'1px, 1px 2px'"},
		{"join(' ', 1px, foo(l))", "'1px foo(1px)'"},
		{"quote(l 2px)", `"1px 2px"`},
		{"unquote(foo(l 2px))", "foo(1px 2px)"},
		{"s('%s %s', foo(l), l 2px)", "foo(1px) 1px 2px"},
		{"replace('1', '9', foo(l))", "foo(9px)"},
		{"substr(foo(l), 4, 3)", "1px"},
		{"slice(foo(l), 4, 7)", "1px"},
		{"split(' ', l 2px)", "'1px' '2px'"},
		{"basename(foo(l))", "'foo(1px)'"},
		{"selector('.x' w)", "'.a .x a'"},

		// Operators.
		{"'x' + foo(l)", "'xfoo(1px)'"},
		{"'x' + (1px (l 2px))", "'x1px 1px 2px'"},
		{"foo(l) + 'x'", "foo(1px)x"},
		{"'%s %d' % (foo(l) l)", "foo(1px) 1"},
		{"(foo(l) == foo(1px)) ? yes : no", "yes"},
		{"(foo(1px) in (foo(l) 2px)) ? yes : no", "yes"},
		{"operate('+', 'x', foo(l))", "'xfoo(1px)'"},

		// Text in a value.
		{"'{l 2px}'", "'1px 2px'"},
		{"calc(1px + {foo(l)})", "calc(1px + foo(1px))"},
		{"url(foo(l))", `url("foo(1px)")`},

		// A variable that has another one in it, and one level deeper.
		{"join(' ', pair foo(bar(l), 1px (l w)))", "'k 5px foo(bar(1px),1px 1px a)'"},

		// An object prints and compares with the values. It stays the same object,
		// and what is read from it is live (N-085).
		{"'x' + first({a: l, b: foo(l) 2px})", "'x{a: 1px, b: foo(1px) 2px}'"},
		{"'x' + first({a: {b: pair}})", "'x{a: {b: k 5px}}'"},
		{"join(' ', l, {a: l})", "'1px {a: 1px}'"},
		{"'{o}'", "'{a: 1px, b: foo(1px), c: {d: 1px 2px}}'"},
		{"foo({a: l}, l)", "foo({a: 1px},var(--l))"},
		{"({a: l} == {a: 1px}) ? yes : no", "yes"},
		{"({a: 1px} == {a: l}) ? yes : no", "yes"},
		{"({a: foo(l)} == {a: foo(1px)}) ? yes : no", "yes"},
		{"({a: (b (c foo(l)))} == {a: (b (c foo(2px)))}) ? yes : no", "no"},
		{"index(push(1, {a: 1px, b: foo(1px), c: {d: 1px 2px}}), o)", "1"},
		{"o.a o.b o.c.d", "var(--l) foo(var(--l)) var(--l) 2px"},
		{"clone(o).c.d", "var(--l) 2px"},
		{"merge({c: {e: 1}}, o, true).c.d", "var(--l) 2px"},

		// Handing a value on keeps it live.
		{"push(l 2px, foo(l))", "var(--l) 2px foo(var(--l))"},
		{"append(l 2px, 3px)", "var(--l) 2px 3px"},
		{"unshift(l 2px, foo(l))", "foo(var(--l)) var(--l) 2px"},
		{"prepend(l 2px, 3px)", "3px var(--l) 2px"},
		{"first(l 2px)", "var(--l)"},
		{"last(2px foo(l))", "foo(var(--l))"},
		{"pop(2px l)", "var(--l)"},
		{"shift(l 2px)", "var(--l)"},
		{"slice(1px l 2px, 1)", "var(--l) 2px"},
		{"clone(l 2px)", "var(--l) 2px"},
		{"keys((l 2px) (w 3px))", "var(--l) var(--w)"},
		{"values((w l) (w 3px))", "var(--l) 3px"},
		{"values({a: l, b: foo(l)})", "var(--l) foo(var(--l))"},
		{"values(merge({a: 1px}, {a: foo(l)}))", "foo(var(--l))"},
		{"remove-unit(foo(l))", "foo(var(--l))"},
		{"percent-to-decimal(foo(l))", "foo(var(--l))"},
		{"convert(foo(l))", "foo(var(--l))"},
		{"operate('[]', 2px foo(l), 1)", "foo(var(--l))"},
		{"operate('||', false, foo(l))", "foo(var(--l))"},
		{"(l 2px)[0]", "var(--l)"},
		{"{foo(l)}", "foo(var(--l))"},
		{"min(foo(l), 2px)", "min(foo(var(--l)),2px)"},
		{"min(l 100%)", "min(var(--l),100%)"},

		// A pair that is a variable is still a pair.
		{"values(pair (b 2px))", "5px 2px"},
	} {
		got, err := exposed(t, "o = {a: l, b: foo(l), c: {d: l 2px}}\n.a\n  z "+c.expr+"\n", true)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if want := ".a{z:" + c.want + "}"; got != want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.expr, got, want)
		}
	}
}

// Outside a value, var() is invalid.
func TestExposedVariableOutsideValue(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"selector", ".a-{join('-', w l)}\n  z 1\n", ".a-a-1px{z:1}"},
		{"selector, list", ".a {w b}\n  z 1\n", ".a a b{z:1}"},
		{"quoted selector", ".a[b='{foo(l)}']\n  z 1\n", ".a[b='foo(1px)']{z:1}"},
		{"query", "@media (min-width: foo(l))\n  .a\n    z 1\n", "@media (min-width:foo(1px)){.a{z:1}}"},
		{"query, interpolated", "@media (min-width: {foo(l)})\n  .a\n    z 1\n", "@media (min-width:foo(1px)){.a{z:1}}"},
		{"query, math", "@media (min-width: min(l, 2vw))\n  .a\n    z 1\n", "@media (min-width:min(1px,2vw)){.a{z:1}}"},
		{"selector, math", ".a[b='{min(l, 2vw)}']\n  z 1\n", ".a[b='min(1px,2vw)']{z:1}"},
		{"define()", "define('d', 2px foo(l))\n.a\n  z d\n", ".a{z:2px foo(var(--l))}"},
		{"add-property()", ".a\n  add-property('z', 2px foo(l))\n", ".a{z:2px foo(var(--l))}"},

		// An object's key is text. It is the same one however it is written.
		{"key", "o = {}\no[foo(l)] = 1\n.a\n  z o[foo(l)] o['foo(1px)'] (foo(l) in o) keys(o)\n", ".a{z:1 1 true 'foo(1px)'}"},
		{"removed key", "o = {}\no[foo(l)] = 1\nremove(o, foo(l))\n.a\n  z length(o)\n", ".a{z:0}"},
	} {
		got, err := exposed(t, c.body, true)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.name, got, c.want)
		}
	}

	_, err := exposed(t, ".a\n  error(foo(l))\n", true)
	if err == nil || !strings.Contains(err.Error(), "foo(1px)") {
		t.Errorf("error(): got %v", err)
	}
	var warned string
	_, err = styl.Compile("l = 1px\nwarn(foo(l))\n", styl.Options{CustomProperties: []string{"l"}, Warn: func(msg string) { warned = msg }})
	if err != nil || warned != "foo(1px)" {
		t.Errorf("warn(): got %q, %v", warned, err)
	}
	m, err := styl.Extract("l = 1px\nm = 2px foo(l)\n", styl.Options{CustomProperties: []string{"l"}})
	if err != nil || len(m.Vars) != 2 || m.Vars[1].Value != "2px foo(1px)" {
		t.Errorf("Extract(): got %+v, %v", m, err)
	}
}

// An exposed variable can hold an object. It is the object for whatever changes,
// copies or walks through it, and a CSS call keeps the text it had when the call was
// made.
func TestExposedObject(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"assigned to", "o.n = 2\nq.p.n = 3\n.a\n  z o.n q.p.n\n", "3 3"},
		{"contains itself", "o.self = o\n.a\n  z 'x' + o\n", "'x{n: 1, self: {...}}'"},
		{"contains itself, ==", "o.self = o\nr = {n: 1}\nr.self = r\n.a\n  z (o == r)\n", "true"},
		{"deep merge() into one", "merge(q, {p: {m: 2}}, true)\n.a\n  z 'x' + o\n", "'x{n: 1, m: 2}'"},
		{"deep merge() from one", "r = {p: {m: 2}}\nmerge(r, q, true)\n.a\n  z 'x' + r\n", "'x{p: {m: 2, n: 1}}'"},
		{"clone()", "r = clone(q)\nr.p.n = 2\n.a\n  z o.n r.p.n\n", "1 2"},
		{"clone() in a list", "r = clone(1 o)\nr[1].n = 2\n.a\n  z o.n r[1].n\n", "1 2"},
		{"changed after a call", "c = foo(l, o)\no.n = 2\n.a\n  z 'x' + c 'x' + o\n", "'xfoo(1px,{n: 1})' 'x{n: 2}'"},
	} {
		src := "l = 1px\no = {n: 1}\nq = {p: o}\n" + c.src
		for _, names := range [][]string{nil, {"l", "o", "q", "r", "c"}} {
			got, err := styl.Compile(src, styl.Options{CustomProperties: names})
			if i := strings.Index(got, ".a{"); i >= 0 {
				got = got[i:]
			}
			if want := ".a{z:" + c.want + "}"; err != nil || got != want {
				t.Errorf("%s, exposed %v:\ngot  %s, %v\nwant %s", c.name, names, got, err, want)
			}
		}
	}
}

// +cache() reuses a block when its key is the same. For an exposed variable that
// takes the reference and the value: the block prints one and computes from the
// other (N-084).
func TestCacheKeyOfExposedVariable(t *testing.T) {
	const mixin = "size(w)\n  +cache(w)\n    width w\n    height sum(w) * 2\n"
	for _, c := range []struct{ name, body, want string }{
		{"same value", ".a\n  size(l)\n.b\n  size(l)\n", ".a,.b{width:var(--l);height:2px}"},
		{"assigned again", ".a\n  size(l)\nl = 2px\n.b\n  size(l)\n.c\n  size(l)\n",
			".a{width:var(--l);height:2px}.b,.c{width:var(--l);height:4px}"},
		{"and back", ".a\n  size(l)\nl = 2px\n.b\n  size(l)\nl = 1px\n.c\n  size(l)\n",
			".a,.c{width:var(--l);height:2px}.b{width:var(--l);height:4px}"},
		{"not the plain value", ".a\n  size(l)\n.b\n  size(1px)\n", ".a{width:var(--l);height:2px}.b{width:1px;height:2px}"},
		{"in a list", ".a\n  size(l 1px)\nl = 2px\n.b\n  size(l 1px)\n",
			".a{width:var(--l) 1px;height:4px}.b{width:var(--l) 1px;height:6px}"},
	} {
		got, err := exposed(t, mixin+c.body, true)
		if err != nil || got != c.want {
			t.Errorf("%s:\ngot  %s, %v\nwant %s", c.name, got, err, c.want)
		}
	}

	const inside = "size(o)\n  +cache(o)\n    width o.w\n    height o.w + 1\n    top 'x' + o.c\n"
	got, err := exposed(t, inside+".a\n  size({w: l, c: foo(l)})\n.b\n  size({w: l, c: foo(l)})\n.c\n  size({w: 1px, c: foo(1px)})\nl = 2px\n.d\n  size({w: l, c: foo(l)})\n", true)
	want := ".a,.b{width:var(--l);height:2px;top:'xfoo(1px)'}.c{width:1px;height:2px;top:'xfoo(1px)'}.d{width:var(--l);height:3px;top:'xfoo(2px)'}"
	if err != nil || got != want {
		t.Errorf("object:\ngot  %s, %v\nwant %s", got, err, want)
	}
}

// A reference inside text can't be written out later, so text made of a variable
// that is then assigned from it would make its custom property circular.
func TestCustomPropertyFromItselfAsText(t *testing.T) {
	for expr, want := range map[string]string{
		"unquote(foo(l))":     "foo(1px)",
		"s('%s 2px', l 3px)":  "1px 3px 2px",
		"foo(l) + 'x'":        "foo(1px)x",
		"'%s' % foo(l)":       "foo(1px)",
		"calc({foo(l)})":      "calc(foo(1px))",
		"'x' + first({a: l})": "'x{a: 1px}'",
	} {
		got, err := styl.Compile("l = 1px\nt = "+expr+"\nl = t\n", styl.Options{CustomProperties: []string{"l"}})
		if want := ":root{--l:" + want + "}"; err != nil || got != want {
			t.Errorf("%s:\ngot  %s, %v\nwant %s", expr, got, err, want)
		}
	}
}

// Exposing a variable must not change what a sheet means: with every var(--x)
// replaced by the value of x, the output is that of the same sheet without
// custom properties. An error is the same one too, and no reference ends up in a
// string. This holds for whatever is nested in what.
func TestExposedVariableRandom(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	fill := strings.NewReplacer("var(--l)", "1px", "var(--w)", "a", "var(--p)", "top", "var(--c)", "#123", "var(--pair)", "k 5px")
	atoms := []string{"l", "l", "w", "p", "c", "pair", "1px", "3em", "b", "'s'", "0", "5px"}
	forms := []string{
		// %s is any expression. The lists come first, to be picked more often.
		// push() and the like get a list of their own, since they would assign to
		// a variable, and what refers to it then follows (N-080).
		"(%s %s)", "(%s, %s)", "foo(%s)", "foo(%s, %s)", "(%s %s %s)", "min(%s, %s)", "min(%s)", "clamp(%s, %s, 9px)",
		"sum(%s)", "avg(%s)", "join('-', %s)", "join('-', %s, %s)", "quote(%s)", "unquote(%s)", "s('%%s|%%s', %s, %s)",
		"replace('1', '7', %s)", "substr(%s, 1)", "slice(%s, 1)", "split('x', %s)", "match('a', %s)", "length(%s)",
		"typeof(%s)", "push((%s b), %s)", "unshift((%s b), %s)", "first(%s)", "last(%s)", "pop((b %s))", "shift((%s b))", "index(%s, %s)",
		"keys(%s)", "values(%s)", "clone(%s)", "remove-unit(%s)", "percent-to-decimal(%s)", "convert(%s)", "mix(%s, %s)",
		"operate('+', %s, %s)", "operate('==', %s, %s)", "opposite-position(%s)", "uppercase(%s)", "list-separator(%s)",
		"('x' + %s)", "(%s + %s)", "(%s == %s)", "(%s in %s)", "(%s < %s)", "(%s || %s)", "(%s && %s)", "%s[0]", "('%%s' %% %s)",
		"(%s ? %s : 1px)", "(!%s)",
		"('x' + first({k: %s}))", "({k: %s} == {k: %s})", "({k: %s, n: 1} == {n: 1, k: %s})", "foo({k: %s}, %s)", "join('-', %s, {k: %s})",
		"values({k: %s, n: %s})", "values(clone({k: %s}))", "values(merge({k: {n: %s}}, {k: {m: %s}}, true))", "({k: %s}).k",
	}
	var expr func(depth int) string
	expr = func(depth int) string {
		if depth == 0 || rnd.Intn(5) == 0 {
			return atoms[rnd.Intn(len(atoms))]
		}
		n := rnd.Intn(len(forms))
		if rnd.Intn(3) == 0 {
			n = rnd.Intn(5)
		}
		form := forms[n]
		args := make([]any, strings.Count(strings.ReplaceAll(form, "%%", ""), "%s"))
		for i := range args {
			args[i] = expr(depth - 1)
		}
		return fmt.Sprintf(form, args...)
	}

	compiled, live := 0, 0
	for range 20000 {
		body := ".a\n  z " + expr(1+rnd.Intn(4)) + "\n"
		plain, plainErr := exposed(t, body, false)
		got, err := exposed(t, body, true)
		if (err == nil) != (plainErr == nil) || err != nil && fill.Replace(err.Error()) != plainErr.Error() {
			t.Fatalf("%s\nexposed:     %v\nnot exposed: %v", body, err, plainErr)
		}
		if err != nil {
			continue
		}
		compiled++
		if strings.Contains(got, "var(") {
			live++
		}
		if fill.Replace(got) != plain {
			t.Fatalf("%s\nexposed:     %s\nnot exposed: %s", body, got, plain)
		}
		if strings.Contains(body, "substr(") || strings.Contains(body, "slice(") {
			continue // these can cut a string in half, and then the quotes don't pair up
		}
		for i, part := range strings.Split(got, "'") {
			if i%2 == 1 && strings.Contains(part, "var(") {
				t.Fatalf("%s\na reference in a string: %s", body, got)
			}
		}
	}
	// Guards the test itself: most expressions must get as far as the comparison.
	if compiled < 5000 || live < 1000 {
		t.Errorf("only %d of 20000 compiled, %d with a reference", compiled, live)
	}
}
