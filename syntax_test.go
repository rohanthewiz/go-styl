package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// TestSmallSyntax covers forms that used to be errors, or to print as written.
// Rows marked "differs" are documented differences from Stylus 0.64; the rest
// match it.
func TestSmallSyntax(t *testing.T) {
	runCompileCases(t, []compileCase{
		{"star hack", ".a\n  *zoom 1\n  *height: 2px\n  _width 3px\n", ".a{*zoom:1;*height:2px;_width:3px}"},
		{"star hack in braces", ".a{*zoom:1;color:red}", ".a{*zoom:1;color:red}"},
		{"universal selector", ".a\n  *\n    x 1\n  * em\n    y 2\n", ".a *{x:1}.a * em{y:2}"},
		{"escapes in a value", ".a\n  p 14px \\+ 1.2\n  q 2px \\( 5px\n  r 1px #000 \\, 2px #111\n", ".a{p:14px + 1.2;q:2px ( 5px;r:1px #000 , 2px #111}"},
		{"\\9 stays with its value", ".a\n  w 100px\\9\n  c red\\9\n  h: 100px\\0/\n", `.a{w:100px\9;c:red\9;h:100px\0/}`}, // differs
		{"escapes in a selector", ".w-1\\/2\n  x 1\n.w-1\\\\/3\n  x 1\n", `.w-1\/2{x:1}.w-1\/3{x:1}`},                      // differs: the first loses its backslash

		{"backslash at the end of a line", "l = foo \\\n    bar \\\n    baz\n.a\n  p l\n  q 1\n", ".a{p:foo bar baz;q:1}"},
		{"value below its property", ".a\n  transition:\n    opacity 1s,\n    color 2s\n  q 1\n", ".a{transition:opacity 1s,color 2s;q:1}"},
		{"arguments over lines", ".a\n  p foo(\n    1,\n    2\n    , 3\n  )\n  q 1\n", ".a{p:foo(1,2,3);q:1}"},
		{"parameters over lines", "f(a,\n  b = 10)\n  a + b\n.a\n  p f(1)\n", ".a{p:11}"},

		{"empty list", "l = ()\n.a\n  p length(l)\n  q l == ()\n  r 1 if l\n", ".a{p:0;q:true}"},
		{"list items", "l = 1 2\nl[0] = foo\nl[4] = 'x'\n.a\n  p l[0] l[4]\n  q length(l)\n  r l[2] == null\n", ".a{p:foo 'x';q:5;r:true}"},
		{"a range of items", "l = 1 2\nl[1..3] = 9\n.a\n  p l\n", ".a{p:1 9 9 9}"},
		{"counted from the end", "l = 1, 2\nl[-1] = 5\n.a\n  p l\n", ".a{p:1,5}"},
		{"items of a list in an object", "o = {l: 1 2}\no.l[0] = 7\n.a\n  p o.l\n", ".a{p:7 2}"},
		{"an outer list from a rule", "l = 1 2\n.a\n  l[0] = 8\n.b\n  p l\n", ".b{p:8 2}"},
		{"other names keep the old list", "a = 1 2\nb = a\nb[0] = 9\n.a\n  p a\n  q b\n", ".a{p:1 2;q:9 2}"}, // differs: both change
		{"assignment in a value", ".a\n  p x = 5px\n  q x\n  r y = z = 3\n  s y z\n", ".a{p:5px;q:5px;r:3;s:3 3}"},

		{"byte order mark", "\ufeff.a\n  p 1\n", ".a{p:1}"},
		{"@css", "@css {\n  .z { a: b(c=1) }\n}\n.a\n  p 1\n", ".z { a: b(c=1) }.a{p:1}"},
		{"@css in @media", "@media print\n  @css { .z{a:b} }\n", "@media print{.z{a:b}}"},

		{"no space before the brace", ".a{color:red}.b{top:0;left:0}\n@media print{.c{top:0}}\n.d{.e{top:0}}\n", ".a{color:red}.b{top:0;left:0}@media print{.c{top:0}}.d .e{top:0}"},
		{"interpolation next to one", "n = x\n.a-{n}{top:0}\n.b-{true ? y : z} {top:0}\n.c{p-{n}:1;{n}:2}\n", ".a-x{top:0}.b-y{top:0}.c{p-x:1;x:2}"},
		{"empty blocks", ".a {}\n.b { }\n.c {\n  // nothing\n}\nif false {\n} else {\n  .d { top: 0 }\n}\n", ".d{top:0}"},
	})

	for in, want := range map[string]string{
		".a\n  @css { x: 1 }\n":      "2:3: @css can't be inside a selector",
		"l = 1 2\nl[99999999] = 1\n": "2:1: list index 99999999 is out of range",
		"zz[0] = 1\n":                `1:1: cannot assign into "zz": it is not defined`,
		".a\n  *zoom\n":              `2:3: expected a property declaration, got "*zoom"`,
	} {
		if _, err := styl.Compile(in, styl.Options{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", in, err, want)
		}
	}
}

// TestSelectorReferences: `../`, `~/`, `/` and `^[n]` used to print as
// written. All rows match Stylus 0.64.
func TestSelectorReferences(t *testing.T) {
	// Each selector goes below `.a` and `.b`.
	cases := []struct{ sel, want string }{
		{"../ .x", ".a .x"},
		{"~/ .x", ".a .x"},
		{"/ .x", ".x"},
		{"/.x", ".x"},
		{"^[0] .x", ".a .x"},
		{"^[1] .x", ".a .b .x"},
		{"^[-1] .x", ".a .x"},
		{"^[0..1] .x", ".a .b .x"},
		{"^[1..1] .x", ".b .x"},
		{"^[0]:hover &", ".a:hover .a .b"},
		{"/html.y &", "html.y .a .b"},
		{"&:hover", ".a .b:hover"},
		{`&\&`, ".a .b&"},
	}
	for _, c := range cases {
		got, err := styl.Compile(".a\n  .b\n    "+c.sel+"\n      p 1\n", styl.Options{})
		if want := c.want + "{p:1}"; err != nil || got != want {
			t.Errorf("%s: got %s, %v; want %s", c.sel, got, err, want)
		}
	}

	runCompileCases(t, []compileCase{
		{"groups", ".a, .b\n  .c\n    ^[0]:hover &\n      p 1\n", ".a:hover .a .c,.b:hover .b .c{p:1}"},
		{"joined names", ".x\n  &-y\n    &-z\n      ^[1]-k\n        p 1\n      ^[1..2] .r\n        q 1\n", ".x-y-k{p:1}-y-z .r{q:1}"},
		{"rules nested below one", ".a\n  .b\n    / .r\n      p 1\n      .s\n        q 1\n        ^[2]:hover\n          r 1\n", ".r{p:1}.r .s{q:1}.r:hover{r:1}"},
		{"in a list with others", ".a\n  .b\n    &, ../ .c\n      p 1\n", ".a .b,.a .c{p:1}"},
		{"in selector()", ".a\n  .b\n    p selector('^[0]:hover') selector('../ .c')\n", ".a .b{p:'.a:hover' '.a .c'}"},
		{"more levels up than there are", ".a\n  .b\n    ../../../ .x\n      p 1\n    q 1\n", ".a .b{q:1}"},
		{"a combinator with no parent", "& > .x\n  p 1\n", ".x{p:1}"},
		{"a level that isn't there", ".a\n  ^[5] .x\n    p 1\n  q 1\n", ".a{q:1}"},
	})

	res, err := styl.Migrate(".a\n  .b\n    ../ .x\n      p 1\n", styl.Options{}, styl.MigrateOptions{NoNotes: true})
	if err != nil || !strings.Contains(res.CSS, ".a .x {\n  p: 1;\n}") {
		t.Errorf("migrate: %v\n%s", err, res.CSS)
	}
}
