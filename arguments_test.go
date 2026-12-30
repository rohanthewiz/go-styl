package styl_test

import (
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
