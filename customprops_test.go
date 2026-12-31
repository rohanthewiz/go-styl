package styl_test

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// An exposed variable can be assigned from itself. Its custom property can't
// refer to itself, so the old value is written out (N-079).
func TestCustomPropertyFromItself(t *testing.T) {
	for _, c := range []struct{ name, src, root string }{
		// The variable is in the expression.
		{"list", "l = 1px\nl = l 2px", "--l:1px 2px"},
		{"comma list", "l = 1px\nl = l, 2px", "--l:1px,2px"},
		{"unknown function", "l = 1px\nl = foo(bar(l), 2px)", "--l:foo(bar(1px),2px)"},
		{"twice", "l = 1px\nl = l 2px\nl = l 3px", "--l:1px 2px 3px"},
		{"in a loop", "l = 1px\nfor i in 1 2\n  l = l i", "--l:1px 1 2"},
		{"in a ternary", "l = 1px\nl = true ? l 2px : 3px", "--l:1px 2px"},
		{"text from a built-in", "l = 1px\nl = unquote(join(' ', foo(l) 2px))", "--l:foo(1px) 2px"},
		{"in a function", "l = 1px\nf()\n  return foo(l)\nl = f()", "--l:foo(1px)"},
		{"others stay live", "l = 1px\nm = 2px\nl = l m foo(l, m)", "--l:1px var(--m) foo(1px,var(--m));--m:2px"},

		// The value was made earlier.
		{"through a variable", "l = 1px\nt = l 2px\nl = t 3px", "--l:1px 2px 3px"},
		{"through a call", "l = 1px\nt = foo(a: l, 2px)\nl = t", "--l:foo(a:1px,2px)"},
		{"through a math function", "l = 5vw\nt = clamp(1px, (l + 1px) * 2, 3rem)\nl = t", "--l:clamp(1px,(5vw + 1px) * 2,3rem)"},
		{"two old values", "l = 1px\nt = l 3px\nl = 5px\nl = t l", "--l:1px 3px 5px"},
		{"an item", "l = 1px 2px\nl[2] = foo(l)", "--l:1px 2px foo(1px 2px)"},
		{"define()", "l = 1px\ndefine('l', l 2px, true)", "--l:1px 2px"},
		{"loop variable", "l = 1px\nfor l in 2px foo(l)\n  x = 1", "--l:foo(1px)"},

		// A circle of several. Only the reference to an old value is written out.
		{"two", "l = 1px\nm = l 2px\nl = m 3px", "--l:var(--m) 3px;--m:1px 2px"},
		{"three", "l = 1px\nm = l 2px\no = foo(m)\nl = o 3px", "--l:var(--o) 3px;--m:1px 2px;--o:foo(var(--m))"},
		{"an old value that has old values", "l = 1px\nm = l 1\no = m 2\nm = o 3\nl = m 4", "--l:var(--m) 4;--m:var(--o) 3;--o:1px 1 2"},

		// Copies. One that comes from the variable itself changes nothing.
		{"a copy", "l = 1px\nm = l\nl = m 2px", "--l:var(--m) 2px;--m:1px"},
		{"a copy and back", "l = 1px\nm = l\nl = m", "--l:1px;--m:var(--l)"},
		{"back to an old value", "l = 1px\nm = l\nl = 5px\nl = m", "--l:1px;--m:var(--l)"},
		{"of itself", "l = 1px\nl = l", "--l:1px"},
		{"of itself, through a variable", "l = 1px\nt = l\nl = t", "--l:1px"},

		// Each refers to an old value of the next, so all are written out.
		{"a swap", "l = 1px\nm = 2px\nt = l\nl = m\nm = t", "--l:2px;--m:1px"},
		{"a swap in lists", "l = 1px\nm = 2px\nt = l 0\nl = m 0\nm = t", "--l:2px 0;--m:1px 0"},
		{"a rotation", "l = 1px\nm = 2px\no = 3px\nt = l\nl = m\nm = o\no = t", "--l:2px;--m:3px;--o:1px"},

		// No circle: every reference stays.
		{"a chain", "l = 1px\nm = l 2px\no = m 3px", "--l:1px;--m:var(--l) 2px;--o:var(--m) 3px"},
	} {
		got, err := styl.Compile(c.src+"\n.a\n  p l\n", styl.Options{CustomProperties: []string{"l", "m", "o"}})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if root, _, _ := strings.Cut(strings.TrimPrefix(got, ":root{"), "}"); root != c.root {
			t.Errorf("%s:\ngot  %s\nwant %s", c.name, root, c.root)
		}
	}
}

// An exposed copy of an exposed variable refers to it, so that a theme that changes
// the one reaches the other (N-090).
func TestCustomPropertyCopy(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"copy", "l = #00f\nm = l\n.a\n  color m", ":root{--l:#00f;--m:var(--l)}.a{color:var(--m)}"},
		{"copy of a copy", "l = #00f\nm = l\n$o = m", ":root{--l:#00f;--m:var(--l);--o:var(--m)}"},
		{"through a variable that isn't exposed", "l = #00f\nt = l\nm = t", ":root{--l:#00f;--m:var(--l)}"},
		{"through a function", "l = #00f\nf(x)\n  return x\nm = f(l)", ":root{--l:#00f;--m:var(--l)}"},
		{"an item", "l = #00f\nm = (1px l)[1]", ":root{--l:#00f;--m:var(--l)}"},
		{"loop variable", "l = #00f\nfor m in 1px l\n  x = 1", ":root{--l:#00f;--m:var(--l)}"},

		// Whatever computes has the value behind all the copies.
		{"computed", "l = 2px\nm = l\n$o = m\n.a-{$o}\n  width $o * 2\n  p ($o == 2px) typeof($o) 'x' + foo($o)",
			":root{--l:2px;--m:var(--l);--o:var(--m)}.a-2px{width:4px;p:true 'unit' 'xfoo(2px)'}"},
		{"changed", "l = 1px 2px\nm = l\npush(m, 3px)", ":root{--l:1px 2px;--m:1px 2px 3px}"},
	} {
		got, err := styl.Compile(c.src+"\n", styl.Options{CustomProperties: []string{"l", "m", "$o"}})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.name, got, c.want)
		}
	}

	got, err := styl.Compile("", styl.Options{
		Globals:          map[string]any{"accent": "#00f", "link": "accent"},
		CustomProperties: []string{"accent", "link"},
	})
	if want := ":root{--accent:#00f;--link:var(--accent)}"; err != nil || got != want {
		t.Errorf("globals:\ngot  %s, %v\nwant %s", got, err, want)
	}
}

// A reference to an exposed variable follows a later assignment, unlike in
// Stylus. This is on purpose, so that a theme reaches everything made from a
// token (N-080).
func TestCustomPropertyAssignedAgain(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"in another property", "l = #fff\nm = 1px solid l\nl = #000\n.a\n  border m",
			":root{--l:#000;--m:1px solid var(--l)}.a{border:var(--m)}"},
		{"in a copy", "l = #fff\nm = l\nl = #000\n.a\n  color m",
			":root{--l:#000;--m:var(--l)}.a{color:var(--m)}"},
		{"through a variable that isn't exposed", "l = #fff\nt = 1px solid l\nl = #000\n.a\n  border t",
			":root{--l:#000}.a{border:1px solid var(--l)}"},
		{"in a call", "l = #fff\nm = foo(l, 1px)\nl = #000\n.a\n  p m",
			":root{--l:#000;--m:foo(var(--l),1px)}.a{p:var(--m)}"},
		{"in a rule above", "l = #fff\n.a\n  color l\nl = #000\n.b\n  color l",
			":root{--l:#000}.a{color:var(--l)}.b{color:var(--l)}"},

		// What isn't a reference any more has the value at that point.
		{"computed", "l = 2px\nm = l * 2\nl = 9px\n.a\n  width m",
			":root{--l:9px;--m:4px}.a{width:var(--m)}"},
		{"in a selector", "l = 2px\n.a-{l}\n  width l\nl = 9px",
			":root{--l:9px}.a-2px{width:var(--l)}"},
	} {
		got, err := styl.Compile(c.src+"\n", styl.Options{CustomProperties: []string{"l", "m"}})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.name, got, c.want)
		}
	}
}

// Whatever the order of assignments, no custom property may lead back to itself.
func TestCustomPropertiesNeverCircular(t *testing.T) {
	names := []string{"l", "m", "o", "q"} // exposed
	all := append([]string{"t", "u"}, names...)
	ref := regexp.MustCompile(`var\(--(\w)\)`)
	rnd := rand.New(rand.NewSource(1))
	pick := func() string { return all[rnd.Intn(len(all))] }

	for range 3000 {
		var src strings.Builder
		for _, n := range all {
			fmt.Fprintf(&src, "%s = 1vw\n", n)
		}
		for i := range 3 + rnd.Intn(8) {
			form := []string{"%s = %s %s\n", "%s = foo(%s, %s)\n", "%s = foo(%s) %s\n", "%s = %s, foo(bar(%s))\n"}[rnd.Intn(4)]
			fmt.Fprintf(&src, form, pick(), pick(), pick())
			fmt.Fprintf(&src, "%s = %s %d\n", pick(), pick(), i)
			fmt.Fprintf(&src, "%s = %s\n", pick(), pick())
		}
		got, err := styl.Compile(src.String(), styl.Options{CustomProperties: names})
		if err != nil {
			t.Fatalf("%v\n%s", err, src.String())
		}

		refs := map[string][]string{}
		for _, decl := range strings.Split(strings.Trim(got, ":rot{}"), ";") {
			name, val, _ := strings.Cut(strings.TrimPrefix(decl, "--"), ":")
			for _, m := range ref.FindAllStringSubmatch(val, -1) {
				refs[name] = append(refs[name], m[1])
			}
		}
		// Following references more often than there are names means a circle.
		var depth func(name string, n int) bool
		depth = func(name string, n int) bool {
			if n > len(names) {
				return false
			}
			for _, r := range refs[name] {
				if !depth(r, n+1) {
					return false
				}
			}
			return true
		}
		for _, n := range names {
			if !depth(n, 0) {
				t.Fatalf("--%s refers to itself\n%s\n%s", n, src.String(), got)
			}
		}
	}
}

// Writing values out can double a value with every assignment, although its
// text stays short until then. The sandbox has to see that coming.
func TestCustomPropertyFromItselfSandbox(t *testing.T) {
	for name, body := range map[string]string{
		"list":     "t = l l\n  l = t",
		"call":     "t = foo(l, l)\n  l = t",
		"math":     "t = clamp(l + 1px, l + 1px, 1px)\n  l = t",
		"own name": "l = foo(l, l)",
	} {
		src := "l = 1vw\nfor i in 1..60\n  " + body + "\n"
		_, err := styl.Compile(src, styl.Options{CustomProperties: []string{"l"}, Sandbox: &styl.Sandbox{MaxValueBytes: 4096}})
		if err == nil || !strings.Contains(err.Error(), "value exceeds 4096 bytes") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
