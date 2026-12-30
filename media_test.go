package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// TestMediaQueries covers variables in a query and nested @media rules. Rows
// marked "differs" are documented differences from Stylus 0.64; the rest match
// it.
func TestMediaQueries(t *testing.T) {
	const prelude = "mq = 'screen and (min-width: bp)'\nbp = 10px\nkind = print\no = {small: 'print', n: 5px}\nwidth = 3px\n"
	// rule is the body of every query row.
	const rule = "\n  .a\n    x 1\n"
	queries := []struct{ name, in, want string }{
		{"whole query", "@media mq", "@media screen and (min-width:10px)"},
		{"media type", "@media kind", "@media print"},
		{"object key", "@media o.small", "@media print"},
		{"in a list", "@media mq, print", "@media screen and (min-width:10px),print"},                  // differs
		{"in front of and", "@media mq and (color)", "@media screen and (min-width:10px) and (color)"}, // differs
		{"after not", "@media not kind", "@media not print"},                                           // differs
		{"arithmetic", "@media (min-width: bp * 2)", "@media (min-width:20px)"},
		{"arithmetic without a variable", "@media (max-width: 20px - 1)", "@media (max-width:19px)"},
		{"object value", "@media (min-width: o.n + 1)", "@media (min-width:6px)"},
		{"no colon", "@media (min-width bp)", "@media (min-width:10px)"},
		{"ratio", "@media (min-aspect-ratio: 16/9)", "@media (min-aspect-ratio:16/9)"},
		{"range", "@media (bp <= width < bp * 3)", "@media (10px <= width < 30px)"},
		{"a feature name is not a variable", "@media (width: 5px) and (width)", "@media (width:5px) and (width)"},
		{"a media type is not a variable next to a feature", "print = 1\n@media print and (color)", "@media print and (color)"},
		{"level 4 conditions are kept", "@media not ((color) or (hover))", "@media not ((color) or (hover))"},
		{"@supports", "@supports (display: grid) and (width: bp)", "@supports (display:grid) and (width:10px)"},
		{"@supports selector()", "a = 1\n@supports selector(a > b)", "@supports selector(a > b)"},
	}
	for _, c := range queries {
		t.Run(c.name, func(t *testing.T) {
			got, err := styl.Compile(prelude+c.in+rule, styl.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if want := c.want + "{.a{x:1}}"; got != want {
				t.Errorf("got  %s\nwant %s", got, want)
			}
		})
	}

	nested := []struct{ name, in, want string }{
		{"joined, after the outer one", "@media screen\n  .a\n    x 1\n  @media (color)\n    .b\n      y 1\n  .c\n    z 1\n",
			"@media screen{.a{x:1}.c{z:1}}@media screen and (color){.b{y:1}}"},
		{"lists multiply", "@media screen, print\n  @media (color), (hover)\n    .a\n      x 1\n",
			"@media screen and (color),screen and (hover),print and (color),print and (hover){.a{x:1}}"},
		{"three deep", "@media screen\n  @media (color)\n    @media (hover)\n      .a\n        x 1\n", "@media screen and (color) and (hover){.a{x:1}}"},
		{"in a rule, after its nested rules", ".a\n  @media screen\n    x 1\n    @media (color)\n      y 1\n  .b\n    z 1\n",
			"@media screen{.a{x:1}}.a .b{z:1}@media screen and (color){.a{y:1}}"},
		{"through a rule", "@media only screen\n  .a\n    @media (color)\n      x 1\n", "@media only screen and (color){.a{x:1}}"},
		{"from a mixin's block", "m()\n  @media (color)\n    {block}\n.a\n  @media print\n    +m()\n      x 1\n", "@media print and (color){.a{x:1}}"},
		{"no medium matches both", "@media screen\n  @media print\n    .a\n      x 1\n.b\n  y 1\n", ".b{y:1}"},
		{"implied by the inner one", "@media not print\n  @media screen and (color)\n    .a\n      x 1\n", "@media screen and (color){.a{x:1}}"},
		{"all joins anything", "@media all\n  @media screen\n    .a\n      x 1\n", "@media screen{.a{x:1}}"},                                                                          // differs
		{"no single query: stays nested", "@media not print\n  @media (color)\n    .a\n      x 1\n", "@media not print{@media (color){.a{x:1}}}"},                                     // differs
		{"level 4: stays nested", "@media (color) or (hover)\n  @media print\n    .a\n      x 1\n", "@media (color) or (hover){@media print{.a{x:1}}}"},                               // differs
		{"@supports in between is kept", "@media screen\n  @supports (a: b)\n    @media (color)\n      .a\n        x 1\n", "@media screen{@supports (a:b){@media (color){.a{x:1}}}}"}, // differs
		{"inside @supports", "@supports (a: b)\n  @media screen\n    @media (color)\n      .a\n        x 1\n", "@supports (a:b){@media screen and (color){.a{x:1}}}"},                 // differs
		{"a dropped body still defines", "@media screen\n  @media print\n    $p\n      x 1\n.a\n  @extend $p\n  y 1\n", ".a{y:1}"},
	}
	for _, c := range nested {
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

	_, err := styl.Compile("bp = 10px\n@media (min-width: bp + foo)\n  .a\n    x 1\n", styl.Options{})
	if err == nil || !strings.Contains(err.Error(), "2:1: cannot apply") {
		t.Errorf("bad arithmetic: got %v", err)
	}
}

// TestObjectKeyInString: `{obj.key}` in a string is a reference like any
// other, but url(logo.png) is a file even when `logo` is a variable.
func TestObjectKeyInString(t *testing.T) {
	src := "o = {n: 5px}\nlogo = 1\n.a\n  content 'w {o.n}'\n  background url(logo.png)\n"
	got, err := styl.Compile(src, styl.Options{})
	if want := ".a{content:'w 5px';background:url(logo.png)}"; err != nil || got != want {
		t.Errorf("got  %s, %v\nwant %s", got, err, want)
	}
}
