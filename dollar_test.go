package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// TestDollarNames: `$name` is an ordinary name for a variable, parameter,
// function, mixin or object key, and stays a placeholder as a selector. Rows
// marked "differs" are documented differences from Stylus 0.64; the rest match
// it.
func TestDollarNames(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"variable", "$c = red\n$w ?= 5px\n.a\n  color $c\n  width $w * 2\n", ".a{color:red;width:10px}"},
		{"distinct from the plain name", "$a = 1\na = 2\n.a\n  x $a a\n", ".a{x:1 2}"},
		{"inside a name", "a$b = 3\n.a\n  x a$b\n", ".a{x:3}"},
		{"local variable", ".a\n  $w = 1px\n  .b\n    top $w\n", ".a .b{top:1px}"},
		{"parameters and function", "$f($x, $y = 2)\n  $x * $y\n.a\n  p $f(3) $f(3, 4)\n", ".a{p:6 12}"},
		{"mixin with a rest parameter", "$m($r...)\n  p $r\n.a\n  $m(1, 2)\n  $m 3 4\n", ".a{p:1 2;p:3 4}"},
		{"single-line function", "$d($n) = $n * 2\n.a\n  p $d(2)\n", ".a{p:4}"},
		{"loop variables", "for $v, $i in 5px 6px\n  .c{$i}\n    w $v\n", ".c0{w:5px}.c1{w:6px}"},
		{"condition", "$on = true\n.a\n  p 1 if $on\nif $on is defined\n  .b\n    q 2\n", ".a{p:1}.b{q:2}"},
		{"index and object", "$l = 1 2\n$o = {a: 1, $k: 2}\n.a\n  p $l[1] $o.a $o.$k\n", ".a{p:2 1 2}"},
		{"member assignment", "$o = {}\n$o.a = 4\n.a\n  p $o.a\n", ".a{p:4}"},
		{"interpolation", "$s = left\n.x-{$s}\n  margin-{$s} 1px\n  c \"{$s}\"\n", `.x-left{margin-left:1px;c:"left"}`},
		{"url", "$p = '/img/'\n.a\n  b url($p + 'x.png')\n", `.a{b:url("/img/x.png")}`},
		{"media query", "$mq = 'screen'\n$w = 5px\n@media $mq and (min-width: $w)\n  .a\n    x 1\n", "@media screen and (min-width:5px){.a{x:1}}"},
		{"brace syntax", ".a {\n  $x = 2px;\n  top: $x;\n}\n", ".a{top:2px}"},
		{"negation", "$n = 5px\n.a\n  p -$n\n  q 1px -$n\n  r 1px - $n\n  s 1px-$n\n", ".a{p:-5px;q:1px -5px;r:-4px;s:-4px}"}, // differs

		{"placeholder", "$p\n  x 1\n.a\n  @extend $p\n", ".a{x:1}"},
		{"placeholder and variable of one name", "$p = 2\n$p\n  x $p\n.a\n  @extend $p\n", ".a{x:2}"},
		{"stacked placeholders", "$p\n$q\n  x 1\n.a\n  @extend $q\n", ".a{x:1}"},
		{"nested placeholder in braces", ".a { $p { x: 1 } }\n.b { @extend .a $p }\n", ".b{x:1}"},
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

// TestDollarCustomProperty: a `$` can't be in a CSS identifier, so it isn't in
// the custom property a variable is exposed as.
func TestDollarCustomProperty(t *testing.T) {
	src := "$brand = #0af\n.a\n  color $brand\n"
	got, err := styl.Compile(src, styl.Options{CustomProperties: []string{"$brand"}})
	if want := ":root{--brand:#0af}.a{color:var(--brand)}"; err != nil || got != want {
		t.Errorf("got  %s, %v\nwant %s", got, err, want)
	}
	got, err = styl.Compile(src, styl.Options{Globals: map[string]any{"$x": "1px"}, CustomProperties: []string{"$x"}})
	if want := ":root{--x:1px}.a{color:#0af}"; err != nil || got != want {
		t.Errorf("global: got  %s, %v\nwant %s", got, err, want)
	}
	res, err := styl.Migrate(src, styl.Options{}, styl.MigrateOptions{NoNotes: true})
	if err != nil || !strings.Contains(res.CSS, "--brand: #0af;") || !strings.Contains(res.CSS, "color: var(--brand);") {
		t.Errorf("migrate: %v\n%s", err, res.CSS)
	}
}
