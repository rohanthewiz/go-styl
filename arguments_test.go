package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// TestArguments covers the `arguments` variable of a mixin or function and how
// it and a rest parameter print. Before, `arguments` was printed as a word and
// a rest parameter always with commas. Rows marked "differs" are documented
// differences from Stylus 0.64; the rest match it.
func TestArguments(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"spaces after a call", "m()\n  p arguments\n.a\n  m(1px, 2px)\n", ".a{p:1px 2px}"},
		{"commas after a transparent comma list", "m()\n  p arguments\n.a\n  m 1px, 2px\n", ".a{p:1px,2px}"},
		{"one argument holding a list", "m()\n  p arguments\n.a\n  m(1px 2px)\n", ".a{p:1px 2px}"},
		{"named and extra arguments", "m(a)\n  p arguments\n  q a\n.a\n  m(1, 2, 3)\n", ".a{p:1 2 3;q:1}"},
		{"defaults that filled in", "m(a, b = a, c = 9)\n  p arguments\n.a\n  m(1)\n  m(1, 2)\n", ".a{p:1 1 9;p:1 2 9}"},
		{"rest arguments are included", "m(a, r...)\n  p arguments\n.a\n  m(1, 2, 3 4)\n", ".a{p:1 2 3 4}"},
		{"function", "n()\n  length(arguments)\ns()\n  arguments[1]\n.a\n  p n(1, 2, 3)\n  q s(1, 2 3)\n  r n()\n", ".a{p:3;q:2 3;r:0}"},
		{"loop", "sum()\n  t = 0\n  for n in arguments\n    t = t + n\n  t\n.a\n  p sum(1, 2, 3)\n", ".a{p:6}"},
		{"inner call has its own", "i()\n  p arguments\no()\n  i(9)\n  q arguments\n.a\n  o(1)\n", ".a{p:9;q:1}"},
		{"list passed on to a color function", "c()\n  rgba(arguments)\nh()\n  rgba(arguments, 0.5)\n.a\n  p c(0, 0, 0, 1)\n  q h(0, 0, 0)\n", ".a{p:#000;q:rgba(0,0,0,.5)}"},
		{"push", "m()\n  push(arguments, 3)\n  p arguments\n.a\n  m(1, 2)\n", ".a{p:1 2 3}"},
		{"outside a mixin it is a word", ".a\n  p arguments\n", ".a{p:arguments}"},

		{"rest, call", "m(r...)\n  p r\n.a\n  m(1px, 2px)\n", ".a{p:1px 2px}"},
		{"rest, transparent call", "m(r...)\n  p r\n.a\n  m 1px 2px\n  m 1px, 2px\n", ".a{p:1px 2px;p:1px,2px}"},
		{"rest, one argument with parts", "m(r...)\n  p r\n.a\n  m(5px, 10px, 0 2px)\n", ".a{p:5px 10px 0 2px}"},
		{"rest, every argument with parts", "m(r...)\n  p r\n.a\n  m(0 1px red, 0 0 blue)\n", ".a{p:0 1px red,0 0 blue}"}, // differs
		{"empty rest is false", "m(a, r...)\n  p a\n  q r if r\n.a\n  m(1)\n  m(1, 2)\n", ".a{p:1;p:1;q:2}"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := styl.Compile(c.in, styl.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

// TestRequiredArguments: a parameter with neither an argument nor a default
// stops compilation, as in Stylus 0.64. Before, it was null, and a declaration
// using it printed without a value (`y: ;`).
func TestRequiredArguments(t *testing.T) {
	// What still counts as having an argument.
	runCompileCases(t, []compileCase{
		{"null passed", "m(a)\n  p 1 if a == null\n.a\n  m(null)\n", ".a{p:1}"},
		{"null default", "m(a, b = null)\n  p a\n  q b if b\n.a\n  m(1)\n  m(1, 2)\n", ".a{p:1;p:1;q:2}"},
		{"empty list passed", "none = ()\nm(a)\n  p length(a)\n.a\n  m(none)\n", ".a{p:0}"},
		{"empty rest", "m(r...)\n  p length(r)\n.a\n  m()\n", ".a{p:0}"},
	})

	cases := []struct{ name, in, want string }{
		{"mixin", "m(a, b)\n  x a\n  y b\n.a\n  m(1)\n", `5:3: argument "b" required for m(a, b)`},
		{"mixin, no parentheses", "m(a, b)\n  x a\n  y b\n.a\n  m 1\n", `5:3: argument "b" required for m(a, b)`},
		{"block mixin", "m(a)\n  {block}\n.a\n  +m()\n    x 1\n", `4:3: argument "a" required for m(a)`},
		{"function", "f(a, b)\n  a\n.a\n  x f(1)\n", `4:3: argument "b" required for f(a, b)`},
		{"even when the body doesn't use it", "m(a)\n  x 1\n.a\n  m()\n", `4:3: argument "a" required for m(a)`},
		{"the first one missing", "m(a, b)\n  x 1\n.a\n  m()\n", `argument "a" required for m(a, b)`},
		{"others passed by name", "m(a, b)\n  x 1\n.a\n  m(b: 1)\n", `argument "a" required for m(a, b)`},
		{"after a default", "m(a = 1, b)\n  x 1\n.a\n  m()\n", `argument "b" required for m(a, b)`},
		{"before a rest parameter", "m(a, r...)\n  x a\n.a\n  m()\n", `argument "a" required for m(a, r...)`}, // Stylus shows m(a, r)
		{"$name", "$m($a)\n  x $a\n.a\n  $m()\n", `argument "$a" required for $m($a)`},
		{"under another name", "add(a, b)\n  a + b\nsum = add\n.a\n  x sum(1)\n", `argument "b" required for add(a, b)`},
		{"anonymous", "f = @(a, b) { a }\n.a\n  x f(1)\n", `argument "b" required for @(a, b)`}, // Stylus: anonymous(a, b)

		// The misspelled name is the mistake, not the parameter it left empty.
		{"misspelled name", "pad(top)\n  x top\n.a\n  pad(tpo: 1px)\n", `4:3: no parameter named "tpo"`},
		{"name passed twice", "m(a)\n  x a\n.a\n  m(a: 1, a: 2)\n", `4:3: argument "a" passed twice`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := styl.Compile(c.in, styl.Options{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %q, %v; want the error %q", got, err, c.want)
			}
		})
	}

	// Migrate walks mixin bodies itself, so it binds parameters separately.
	_, err := styl.Migrate("m(a, b)\n  x a\n.a\n  m(1)\n", styl.Options{}, styl.MigrateOptions{})
	if want := `4:3: argument "b" required for m(a, b)`; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("Migrate: got %v, want the error %q", err, want)
	}
}
