package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// TestCSSMath: min(), max() and clamp() stay in the CSS when their units can't be
// compared (N-078). Stylus compares and adds the bare amounts, so every row that
// keeps a call differs from it.
func TestCSSMath(t *testing.T) {
	const vars = "w = 100%\ng = 20px\nz = 0\nsizes = 100% 500px\nf = min\n.a\n  p "
	row := func(name, in, want string) compileCase {
		return compileCase{name, vars + in + "\n", ".a{p:" + want + "}"}
	}
	runCompileCases(t, []compileCase{
		// Computed, as before.
		row("same unit", "min(3px, 1px, 2px) max(3px, 1px, 2px)", "1px 3px"),
		row("related units convert", "min(1cm, 5mm) max(1s, 1500ms)", "5mm 1500ms"),
		row("a number without a unit", "min(3, 5px) max(0, 5vw)", "3 5vw"),
		row("nested and computable", "max(10px, min(g, 30px))", "20px"),
		row("a list of operands", "min(5px 1px)", "1px"),

		// Kept.
		row("units that differ", "min(100%, 500px)", "min(100%,500px)"),
		row("px and in don't convert in Stylus", "min(1in, 50px)", "min(1in,50px)"),
		row("variables are evaluated", "min(w, g * 2)", "min(100%,40px)"),
		row("a mixed list of operands", "min(sizes)", "min(100%,500px)"),
		row("nested", "min(w, max(300px, 50vw))", "min(100%,max(300px,50vw))"),
		row("through a variable", "f(w, 500px)", "min(100%,500px)"),
		row("by name", "min(values: 100% 500px)", "min(100%,500px)"),
		row("among other values", "1px min(w, 5px) 2px", "1px min(100%,5px) 2px"),
		row("CSS calls", "min(var(--x), 10px) max(16px, env(safe-area-inset-left))", "min(var(--x),10px) max(16px,env(safe-area-inset-left))"),
		row("calc()", "min(calc(100% - 20px), 5px)", "min(calc(100% - 20px),5px)"),
		row("text written as CSS", "min(unquote('2vw + 1px'), 10px)", "min(2vw + 1px,10px)"),

		// Arithmetic in the arguments.
		row("a sum", "clamp(1rem, 2vw + 1rem, 3rem)", "clamp(1rem,2vw + 1rem,3rem)"),
		row("a sum without blanks", "clamp(1rem,2vw+1rem,3rem)", "clamp(1rem,2vw + 1rem,3rem)"),
		row("a sum that can be computed", "clamp(1px, g * 2 + 2px, 10px / 2)", "clamp(1px,42px,5px)"),
		row("a percentage is the container's", "min(500px - 10%, 300px)", "min(500px - 10%,300px)"),
		row("part of it computed", "min(w - g * 2, 500px)", "min(100% - 40px,500px)"),
		row("a var() in it", "clamp(1rem, 100% - var(--g), 3rem)", "clamp(1rem,100% - var(--g),3rem)"),
		row("parentheses where needed", "clamp(1rem, (2vw + 1rem) * 2, 3rem - (1vw + 1px))", "clamp(1rem,(2vw + 1rem) * 2,3rem - (1vw + 1px))"),
		row("a minus sign", "clamp(1px, -(2vw + 1rem), 3px)", "clamp(1px,-1 * (2vw + 1rem),3px)"),
		row("the branch of a ternary", "clamp(1px, g > 1px ? 2vw + 1rem : 3px, 4px)", "clamp(1px,2vw + 1rem,4px)"),

		// A zero needs a unit inside a math function.
		row("0 gets a unit", "max(0, 1vw, 10px)", "max(0vw,1vw,10px)"),
		row("0 gets the unit of a sum", "max(0, 100% - 20px)", "max(0%,100% - 20px)"),
		row("0 in a sum", "min(w - g - z, 5px)", "min(100% - 20px - 0%,5px)"),
		row("0px stays when compressed", "clamp(0px, 5vw, .5rem)", "clamp(0px,5vw,.5rem)"),
		row("0 as a factor", "min(var(--k) * 0, 5px)", "min(var(--k) * 0,5px)"),
		row("0 among plain numbers", "clamp(0, 1.2, 2)", "clamp(0,1.2,2)"),
		row("0 next to an unknown", "max(0, var(--x))", "max(0,var(--x))"),

		row("clamp() takes any argument", "clamp(none, 5vw, 10px)", "clamp(none,5vw,10px)"),
		{"a function of the sheet goes first", "min(a, b)\n  a + b\n.a\n  p min(1%, 2%)\n", ".a{p:3%}"},
		{"in a query", "bp = 10px\n@media (min-width: min(40em, bp * 2))\n  .a\n    p 1\n", "@media (min-width:min(40em,20px)){.a{p:1}}"},
		{"brace syntax", "$g = 20px;\n.a { p: min(100% - $g, 500px) !important; }\n", ".a{p:min(100% - 20px,500px)!important}"},
	})

	got, err := styl.Compile(".a\n  p clamp(0, 2vw + .5rem, 3rem)\n", styl.Options{Pretty: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := "p: clamp(0vw, 2vw + 0.5rem, 3rem);"; !strings.Contains(got, want) {
		t.Errorf("pretty: got %s\nwant %s", got, want)
	}
}

func TestCSSMathErrors(t *testing.T) {
	for in, want := range map[string]string{
		"min(foo, 10px)":        "min() argument 1 must be a number, got ident", // most likely a misspelled variable
		"min(var(--x), foo)":    "min() argument 2 must be a number, got ident",
		"max(100%, '2px')":      "max() argument 2 must be a number, got string",
		"min(1px, #fff)":        "min() argument 2 must be a number, got color",
		"min()":                 "min() expects at least 1 argument",
		"min(100%, 5vw) + 10px": `cannot apply "+" to ident and unit`, // as for calc()
	} {
		_, err := styl.Compile(".a\n  p "+in+"\n", styl.Options{})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %s", in, err, want)
		}
	}
}

// Exposed variables stay live in a kept call, but where var() is invalid their
// values are written out.
func TestCSSMathCustomProperties(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"live", "w = 500px\n.a\n  p min(w - 1rem, 10vw)\n",
			":root{--w:500px}.a{p:min(var(--w) - 1rem,10vw)}"},
		{"in a query", "w = 500px\n@media (min-width: max(w, 10em))\n  .a\n    p w\n",
			":root{--w:500px}@media (min-width:max(500px,10em)){.a{p:var(--w)}}"},
		{"interpolated", "w = 500px\n@media (min-width: {max(w, 10em)})\n  .a\n    p w\n",
			":root{--w:500px}@media (min-width:max(500px,10em)){.a{p:var(--w)}}"},
		{"in its own value", "w = 5vw\nw = max(w, 16px)\n.a\n  p w\n",
			":root{--w:max(5vw,16px)}.a{p:var(--w)}"},
	} {
		got, err := styl.Compile(c.src, styl.Options{CustomProperties: []string{"w"}})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
		} else if got != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.name, got, c.want)
		}
	}

	res := migrate(t, "w = 500px\n.a\n  p clamp(1rem, w - 1rem, 10vw)\n")
	if want := "p: clamp(1rem, var(--w) - 1rem, 10vw);"; !strings.Contains(res.CSS, want) {
		t.Errorf("migrate: got %s\nwant %s", res.CSS, want)
	}
	if len(res.Notes) != 0 {
		t.Errorf("migrate: nothing is frozen here, got %v", res.Notes)
	}
}

// The operands can come as a list, and that can be empty.
func TestMinMaxOfEmptyList(t *testing.T) {
	for _, call := range []string{"min(e)", "max(e)", "min(())", "min()"} {
		_, err := styl.Compile("e = ()\n.a\n  z "+call+"\n", styl.Options{})
		if err == nil || !strings.Contains(err.Error(), "expects at least 1 argument") {
			t.Errorf("%s: got %v", call, err)
		}
	}
}
