package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

type compileCase struct{ name, in, want string }

func runCompileCases(t *testing.T, cases []compileCase) {
	t.Helper()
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

// TestKeywordArguments: `f(name: value)`. All rows match Stylus 0.64 unless
// marked "differs".
func TestKeywordArguments(t *testing.T) {
	const m = "m(a, b = 9)\n  p a b\n"
	runCompileCases(t, []compileCase{
		{"any order", m + ".a\n  m(b: 2, a: 1)\n", ".a{p:1 2}"},
		{"the rest fill in", m + ".a\n  m(b: 2, 1)\n  m(3, a: 4)\n", ".a{p:1 2;p:4 3}"},
		{"defaults still apply", m + ".a\n  m(a: 1)\n", ".a{p:1 9}"},
		{"list value", m + ".a\n  m(a: 1 2, b: x)\n", ".a{p:1 2 x}"},
		{"explicit call and block call", "m(a, b)\n  p a b\n  {block}\n.a\n  +m(b: 2, a: 1)\n    q 1\n", ".a{p:1 2;q:1}"},
		{"function", "f(x, y)\n  x - y\n.a\n  p f(y: 1, x: 5)\n", ".a{p:4}"},
		{"not among arguments", "m(a, b)\n  p arguments\n.a\n  m(1, b: 2)\n", ".a{p:1}"},
		{"rest parameter gets the others", "m(a, r...)\n  p a\n  q r\n.a\n  m(1, 2, a: 3)\n", ".a{p:3;q:1 2}"},
		{"built-ins", ".a\n  p lighten(amount: 10%, color: #333)\n  q rgba(alpha: 0.5, 1, 2, 3)\n  r rgba(alpha: 0.5, #fff)\n  s join(1, 2, delim: '-')\n",
			".a{p:#474747;q:rgba(1,2,3,.5);r:rgba(255,255,255,.5);s:'1-2'}"},
		{"ternary is not a name", m + ".a\n  m(true ? 1 : 2, 3)\n", ".a{p:1 3}"},
		{"unknown function keeps the names", ".a\n  p foo(a: 1, 2)\n", ".a{p:foo(a:1,2)}"}, // differs: foo(2)
	})
	for in, want := range map[string]string{ // differs: Stylus ignores the argument
		"m(a)\n  p a\n.a\n  m(1, z: 2)\n": `4:3: no parameter named "z"`,
		".a\n  p round(x: 2)\n":           `2:3: round() has no parameter "x"`,
		".a\n  p mix(color2: red)\n":      `2:3: mix() is missing its argument "color1"`,
	} {
		if _, err := styl.Compile(in, styl.Options{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", in, err, want)
		}
	}
}

// TestFunctionValues: functions held by variables, passed as arguments, and
// written in place.
func TestFunctionValues(t *testing.T) {
	const lib = "add(a, b)\n  a + b\napply(fn, x, y)\n  fn(x, y)\n"
	runCompileCases(t, []compileCase{
		{"passed by name", lib + ".a\n  p apply(add, 1, 2)\n", ".a{p:3}"},
		{"in a variable", lib + "sum = add\n.a\n  p sum(1, 2)\n", ".a{p:3}"},
		{"a built-in", lib + ".a\n  p apply(lighten, #333, 10%)\n", ".a{p:#474747}"},
		{"a parameter hides an outer function", lib + "f(add)\n  add(3, 4)\nmul(a, b)\n  a * b\n.a\n  p f(mul)\n", ".a{p:12}"},
		{"anonymous, in braces", lib + ".a\n  p apply(@(a, b) { a * b }, 3, 4)\n", ".a{p:12}"},
		{"anonymous, several lines", lib + ".a\n  p apply(@(a, b) {\n    c = a * b\n    return c + 1\n  }, 3, 4)\n  q 1\n", ".a{p:13;q:1}"},
		{"anonymous, indented", "mul = @(a, b = 2)\n  a * b\n.a\n  p mul(3)\n", ".a{p:6}"},
		{"brace file", "mul = @(a, b) {\n  a * b;\n}\n.a {\n  p: mul(2, 3);\n}\n", ".a{p:6}"},
		{"keeps the scope it was made in", "make(n)\n  return @(x) { x + n }\nf = make(10)\n.a\n  p f(1)\n", ".a{p:11}"},
		{"a definition as the result", "make()\n  inner(x)\n    x * 2\nf = make()\n.a\n  p f(4)\n", ".a{p:8}"},
		{"as a mixin", "red-it()\n  color red\nm(f)\n  f()\n.a\n  m(red-it)\n  m(@() { top 1px })\n", ".a{color:red;top:1px}"},
		{"a mixin under another name", "imp(n)\n  box-shadow n\nbox-shadow = imp\n.a\n  box-shadow 1px\n", ".a{box-shadow:1px}"},
		{"type", lib + ".a\n  p typeof(add) == 'function'\n  q add is a 'function'\n  r typeof(@() { 1 }) == 'function'\n", ".a{p:true;q:true;r:true}"},
		{"a word that names a mixin is still a word", "flex()\n  x 1\n.a\n  display flex\n  p flex == 'flex'\n", ".a{display:flex;p:true}"},
		{"a call on the last line is the result", lib + "f(n)\n  add(n, 1)\n.a\n  p f(1)\n", ".a{p:2}"},
	})
	if _, err := styl.Compile(".a\n  p @(a) { a }\n", styl.Options{}); err == nil || !strings.Contains(err.Error(), "a function or block is not a CSS value") {
		t.Errorf("got %v", err)
	}
}

// TestBlockValues: `@block`, `name =` over an indented body, and `{name}`.
func TestBlockValues(t *testing.T) {
	runCompileCases(t, []compileCase{
		{"@block in braces", "b = @block {\n  x: 1\n  .c { y: 2 }\n}\n.a\n  {b}\n", ".a{x:1}.a .c{y:2}"},
		{"@block indented", "b = @block\n  x 1\n.a\n  {b}\n", ".a{x:1}"},
		{"just an indented body", "b =\n  x 1\n  .c\n    y 2\n.a\n  {b}\n.d\n  {b}\n", ".a{x:1}.a .c{y:2}.d{x:1}.d .c{y:2}"},
		{"at the root", "b =\n  .c\n    y 2\n{b}\n", ".c{y:2}"},
		{"in @media", "b =\n  x 1\n.a\n  @media print\n    {b}\n", "@media print{.a{x:1}}"},
		{"as an argument", "m(b)\n  .in\n    {b}\n.a\n  m(@block { x: 1 })\n", ".a .in{x:1}"},
		{"several arguments over lines", "m(a, b)\n  {a}\n  .in\n    {b}\n.a {\n  m(@block {\n    x: 1\n  }, @block {\n    y: 2\n  })\n}\n", ".a{x:1}.a .in{y:2}"},
		{"returned", "f()\n  return @block { x 1 }\nb = f()\n.a\n  {b}\n", ".a{x:1}"},
		{"in an object", "o = {}\no.b =\n  x 1\n.a\n  {o.b}\n", ".a{x:1}"},
		{"its own scope", "v = 1\nb = @block { x v }\n.a\n  v = 2\n  {b}\n", ".a{x:1}"},
		{"reads the properties around the slot", "b =\n  h @w\n.a\n  w 5\n  {b}\n", ".a{w:5;h:5}"},
		{"brace file slot", "b = @block { x: 1 }\n.a {\n  {b}\n  y: 2;\n}\n", ".a{x:1;y:2}"},

		{"block as a value", "m()\n  b = block\n  .in\n    {b}\n.a\n  +m()\n    x 1\n", ".a .in{x:1}"},
		{"passed on", "in(b)\n  .in\n    {b}\nm()\n  in(block)\n.a\n  +m()\n    x 1\n", ".a .in{x:1}"},
		{"if block", "m()\n  if block\n    has 1\n  else\n    none 1\n.a\n  +m()\n    x 1\n.b\n  m()\n", ".a{has:1}.b{none:1}"}, // differs: always true in Stylus
		{"display block in a mixin", "m(d = block)\n  display block\n  e d\n  f d == block\n.a\n  m()\n", ".a{display:block;e:block;f:true}"},
		{"default for a missing block", "m(block = {x: 1})\n  {block}\n.a\n  m()\n.b\n  +m()\n    y 2\n", ".a{x:1}.b{y:2}"},

		{"object", "o = {\n  w: 1px\n  '&:hover': {\n    c: red\n  }\n  '@media print': {\n    t: 0\n  }\n  'em, i': {\n    l: 2px 3px\n  }\n}\n.a\n  {o}\n",
			".a{w:1px}.a:hover{c:red}@media print{.a{t:0}}.a em,.a i{l:2px 3px}"},
		{"object argument", "m(c)\n  @media print\n    {c}\n.a\n  m({w: 1px})\n", "@media print{.a{w:1px}}"},
		{"null slot", "m(b = null)\n  x 1\n  {b}\n.a\n  m()\n", ".a{x:1}"},
	})
	for in, want := range map[string]string{
		"b = 5px\n.a\n  {b}\n":              "3:3: {b} is not a block (got unit 5px)",
		".a\n  {nope}\n":                    "2:3: {nope} is not a block (got ident nope)",
		"b =\n  x 1\n.a\n  p b\n":           "4:3: property \"p\": a function or block is not a CSS value",
		"b =\n  x 1 +\n.a\n  {b}\n":         "2:3: unexpected end of expression",
		"f = @(a) {\n  zz()\n}\nx = f(1)\n": `2:3: undefined mixin "zz"`,
	} {
		if _, err := styl.Compile(in, styl.Options{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", in, err, want)
		}
	}
}

// TestCodeMigrate: blocks and functions are resolved in place, and none of them
// becomes a custom property.
func TestCodeMigrate(t *testing.T) {
	src := "card =\n  padding 1px\n  em\n    top 0\nmul = @(a) { a * 2 }\n.a\n  {card}\n  w mul(4px)\n"
	res, err := styl.Migrate(src, styl.Options{}, styl.MigrateOptions{NoNotes: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := ".a {\n  padding: 1px;\n\n  em {\n    top: 0;\n  }\n\n  w: 8px;\n}"; strings.TrimSpace(res.CSS) != want {
		t.Errorf("got:\n%s\nwant:\n%s", res.CSS, want)
	}
}
