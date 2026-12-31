package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// TestTernaryAndCompoundAssign covers `cond ? a : b` and `+=` and its
// siblings. Rows marked "differs" are documented differences from Stylus 0.64;
// the rest match it.
func TestTernaryAndCompoundAssign(t *testing.T) {
	const prelude = "on = true\noff = false\n"
	cases := []struct{ name, in, want string }{
		{"chooses", ".a\n  p on ? 1px : 2px\n  q off ? 1px : 2px\n", ".a{p:1px;q:2px}"},
		{"no spaces", ".a\n  p on?1:2\n", ".a{p:1}"},
		{"branches are lists", ".a\n  p off ? 1px 2px : 3px 4px\n", ".a{p:3px 4px}"},
		{"after other values", ".a\n  p 0 on ? 1px : 2px\n", ".a{p:0 1px}"},
		{"ends at a comma", ".a\n  p on ? a : b, c\n", ".a{p:a,c}"},
		{"nested on either side", ".a\n  p on ? off ? 1 : 2 : 3\n  q off ? 1 : on ? 2 : 3\n", ".a{p:2;q:2}"},
		{"condition with operators", "x = 5\n.a\n  p x > 4 and x is 5 ? 1 : 2\n", ".a{p:1}"},
		{"leading not negates the result", ".a\n  p not on ? 1 : 0\n", ".a{p:false}"},
		{"call argument", ".a\n  p foo(on ? 1 : 2, 3)\n", ".a{p:foo(1,3)}"},
		{"only the chosen branch runs", "x = 1\n.a\n  p on ? x : error('no')\n", ".a{p:1}"},
		{"objects as branches", "o = on ? {a: 1} : {a: 2}\n.a\n  p o.a\n", ".a{p:1}"},
		{"in an object value", "o = {a: off ? 1 : 2, b: 3}\n.a\n  p o.a o.b\n", ".a{p:2 3}"},
		{"interpolated", ".a-{on ? x : y}\n  p 1\n", ".a-x{p:1}"},
		{"!important covers both branches", ".a\n  p on ? 1 : 2 !important\n", ".a{p:1!important}"}, // differs
		{"function result", "f(n)\n  n == 0 ? zero : more\n.a\n  p f(0) f(1)\n", ".a{p:zero more}"},
		{"function result after a call", "f(n)\n  unit(n) == 'px' ? 1 : 2\n.a\n  p f(1px) f(1)\n", ".a{p:1 2}"},

		{"compound operators", "x = 5\nx += 3\nx -= 2\nx *= 4\nx /= 3\nx %= 5\n.a\n  p x\n", ".a{p:3}"},
		{"the right side is one operand", "x = 2\nx *= 2 + 3\n.a\n  p x\n", ".a{p:10}"},
		{"without spaces", "x=5\nx-=1\nx+=2\n.a\n  p x\n", ".a{p:6}"}, // differs: Stylus assigns `x-`
		{"strings", "s = 'a'\ns += 'b'\n.a\n  p s\n", ".a{p:'ab'}"},
		{"binds in the current scope", "x = 1\n.a\n  x += 1\n  p x\n.b\n  p x\n", ".a{p:2}.b{p:1}"},
		{"object keys", "o = {a: 1, b: {c: 2}}\no.a += 4\no.b['c'] *= 3\n.a\n  p o.a o.b.c\n", ".a{p:5 6}"}, // differs
		{":= is ?=", "x := 4\nx := 5\n.a\n  p x\n", ".a{p:4}"},

		{"a function returns its last assignment", "f(n)\n  x = n * 2\n.a\n  p f(2)\n", ".a{p:4}"},
		{"or the last one of a loop", "f(l)\n  t = 0\n  t += n for n in l\n.a\n  p f(1 2 3)\n", ".a{p:6}"},
		{"nothing when the last condition fails", "f(n)\n  x = 1\n  x if n\n.a\n  p f(true) f(false) == null\n", ".a{p:1 true}"},
		{"a + b and a - b in a function", "f(a, b)\n  a + b\ng(a, b)\n  if on\n    a - b\n.a\n  p f(1, 2) g(5, 2)\n", ".a{p:3 3}"},
		{"a sign in a mixin is still a value", "$n = 1px\nm(n)\n  margin -5px\n  top -$n\n.a\n  m(1)\n", ".a{margin:-5px;top:-1px}"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := styl.Compile(prelude+c.in, styl.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}

	for in, want := range map[string]string{
		".a\n  p 1 ? 2\n":     "2:3: expected ':' after the first value of '?'",
		".a\n  p 1 ? 2 :\n":   "2:3: unexpected end of expression",
		"x += 1\n.a\n  p x\n": `1:1: cannot apply "+" to ident and unit`,
	} {
		if _, err := styl.Compile(in, styl.Options{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", in, err, want)
		}
	}
}
