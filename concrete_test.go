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
		got, err := exposed(t, ".a\n  z "+c.expr+"\n", true)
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

// A reference inside text can't be written out later, so text made of a variable
// that is then assigned from it would make its custom property circular.
func TestCustomPropertyFromItselfAsText(t *testing.T) {
	for expr, want := range map[string]string{
		"unquote(foo(l))":    "foo(1px)",
		"s('%s 2px', l 3px)": "1px 3px 2px",
		"foo(l) + 'x'":       "foo(1px)x",
		"'%s' % foo(l)":      "foo(1px)",
		"calc({foo(l)})":     "calc(foo(1px))",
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
