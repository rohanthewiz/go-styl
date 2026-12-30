package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// condPrelude is the scope the condition tables below run in.
const condPrelude = `x = 5
t = true
f = false
n = null
l = 1 2 3
o = {a: 1}
primary = #0af
`

// TestWordOperatorConditions pins which branch each condition takes. Before
// these operators were parsed, a condition like `x is 6` was a three-word
// list, which is always true, so every "no" row here is a regression guard
// against silently wrong CSS. Rows marked "differs" are the documented
// differences from Stylus 0.64; the rest match it.
func TestWordOperatorConditions(t *testing.T) {
	cases := []struct {
		cond string
		want bool
	}{
		{"x is 5", true},
		{"x is 6", false},
		{"x isnt 5", false},
		{"x isnt 6", true},
		{"x is not 5", false},
		{"x is not 6", true},
		{"t and f", false},
		{"t and x", true},
		{"f or n", false},
		{"f or x", true},
		{"not t", false},
		{"not f", true},
		{"not (t)", false},
		{"not(t)", false},     // differs: Stylus leaves the text not(true)
		{"not t and f", true}, // the leading not covers the whole expression
		{"!t and f", false},
		{"x is 5 and l is (1 2 3)", true},
		{"x + 1 is 6", true},
		{"x > 4 is true", true},

		{"x is defined", true},
		{"n is defined", true},
		{"zzz is defined", false},
		{"darken is defined", true},
		{"red is defined", true},
		{"not zzz is defined", true},
		{"x is not defined", false}, // differs: always true in Stylus
		{"zzz is not defined", true},

		{"x is a 'unit'", true},
		{"x is a 'color'", false},
		{"primary is a 'color'", true},
		{"primary is a 'rgba'", true},
		{"l is a 'unit'", true}, // a list is tested by its first item
		{"x is  a 'unit'", true},
		{"x is not a 'unit'", false}, // differs: always true in Stylus
		{"x is not a 'color'", true},
		{"x is a", false}, // compares with the word "a"
		{"a is a", true},

		{"2 in l", true},
		{"4 in l", false},
		{"2 not in l", false}, // differs: an error in Stylus, as is `and not`
		{"4 not in l", true},
		{"t and not f", true},
		{"t and not t or t", true}, // (t and not t) or t
		{"f and not f and f", false},

		// differs: and binds tighter than or, whatever the operands are.
		{"f and t or t", true},
		{"f && t || t", true},
		{"t or t and f", true},

		// The right side isn't evaluated once the left decides; comparing
		// the undefined zzz would be an error.
		{"zzz is defined and zzz > 5", false},
		{"t or zzz > 5", true},

		// A value with a unit is true even when zero.
		{"0px", true},
		{"0", false},
	}
	for _, c := range cases {
		src := condPrelude + ".a\n  if " + c.cond + "\n    r yes\n  else\n    r no\n"
		got, err := styl.Compile(src, styl.Options{})
		if err != nil {
			t.Errorf("if %s: %v", c.cond, err)
			continue
		}
		want := ".a{r:no}"
		if c.want {
			want = ".a{r:yes}"
		}
		if got != want {
			t.Errorf("if %s: got %s, want %s", c.cond, got, want)
		}
	}
}

// TestWordOperatorValues covers the operators as values and statements.
func TestWordOperatorValues(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"or gives a default", ".a\n  color n or red\n", ".a{color:red}"},
		{"or keeps the left operand", ".a\n  margin 0px or 5px\n", ".a{margin:0}"},
		{"and gives the deciding operand", ".a\n  r (t and 7px)\n  q (0 and 7px)\n", ".a{r:7px;q:0}"},
		{"not in a value", ".a\n  r a not t\n", ".a{r:a false}"},
		{"not() in a value is CSS text", ".a\n  r not(x)\n", ".a{r:not(5)}"},
		{"implicit return", "g(v)\n  v is 5\n.a\n  r g(5) g(6)\n", ".a{r:true false}"},
		{"implicit return of a call test", "g(v)\n  type(v) == 'unit'\n.a\n  r g(5) g(b)\n", ".a{r:true false}"},
		{"implicit return of not", "g(v)\n  not v\n.a\n  r g(t) g(f)\n", ".a{r:false true}"},
		{"default argument", "g(v, w = v or 3)\n  return w\n.a\n  r g(1) g(f)\n", ".a{r:1 3}"},
		{"brace syntax", ".a {\n  if (x is 5 and not f) {\n    r: yes;\n  }\n}\n", ".a{r:yes}"},
		{"a declaration with a colon stays one", ".a\n  r: x is 5\n", ".a{r:true}"},
		{"in keeps its CSS meaning", ".a\n  background linear-gradient(to right in oklch, red, blue)\n",
			".a{background:linear-gradient(to right in oklch,red,blue)}"},
		{"words stay names", "p = {is: 1, or: 2}\n.is .not\n  r p.is p.or\n", ".is .not{r:1 2}"},
		{"index() compares like ==", ".a\n  r index((a b), 'b')\n", ".a{r:1}"},
	}
	for _, c := range cases {
		got, err := styl.Compile(condPrelude+c.src, styl.Options{})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestWordOperatorErrors(t *testing.T) {
	cases := []struct{ cond, want string }{
		{"x and", "unexpected end of expression"},
		{"x is", "unexpected end of expression"},
		{"o.a is defined", `"is defined" needs a variable or function name`},
		{"x is a 5", `"is a" expects a type name such as 'unit', got 5`},
	}
	for _, c := range cases {
		_, err := styl.Compile(condPrelude+".a\n  if "+c.cond+"\n    r 1\n", styl.Options{Filename: "c.styl"})
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.HasPrefix(err.Error(), "c.styl:9:3:") {
			t.Errorf("if %s: got error %v, want one at c.styl:9:3 containing %q", c.cond, err, c.want)
		}
	}
}

// TestMigrateWordOperators checks that migrate, which picks branches with the
// same evaluator, no longer keeps the wrong one.
func TestMigrateWordOperators(t *testing.T) {
	src := "x = 5\n.a\n  if x is 6\n    r wrong\n  else if x is 5 and zzz is not defined\n    r right\n"
	res, err := styl.Migrate(src, styl.Options{}, styl.MigrateOptions{NoNotes: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.CSS, "wrong") || !strings.Contains(res.CSS, "r: right;") {
		t.Errorf("migrate took the wrong branch:\n%s", res.CSS)
	}
}
