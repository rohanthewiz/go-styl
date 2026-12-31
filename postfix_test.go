package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// TestPostfix covers one-line statements followed by `if`, `unless` or `for`.
// Before they were parsed, the words went into the value: `color red if no`
// printed `color:red if false`. Rows marked "differs" are forms Stylus 0.64
// rejects or drops; the rest match it.
func TestPostfix(t *testing.T) {
	const prelude = "yes = true\nno = false\nl = 1 2 3\nm(a = 9px)\n  top a\n"
	cases := []struct{ name, in, want string }{
		{"if", ".a\n  color red if yes\n  margin 0 if no\n", ".a{color:red}"},
		{"unless", ".a\n  color red unless yes\n  margin 0 unless no\n", ".a{margin:0}"},
		{"for", ".a\n  width i for i in l\n", ".a{width:1;width:2;width:3}"},
		{"for with index", ".a\n  width i j for i, j in 5px 6px\n", ".a{width:5px 0;width:6px 1}"},
		{"stacked, the last is outermost", ".a\n  width i if i > 1 for i in l\n", ".a{width:2;width:3}"},
		{"condition with operators", ".a\n  color red if 5 + 5 == 10 and not no\n", ".a{color:red}"},
		{"parenthesized condition", ".a\n  color red if(yes)\n", ".a{color:red}"},
		{"!important stays with the value", ".a\n  color red !important if yes\n", ".a{color:red!important}"},
		{"mixin call", ".a\n  m() if no\n  m(1px) if yes\n", ".a{top:1px}"},
		{"mixin call in a loop", ".a\n  m(i) for i in l\n", ".a{top:1;top:2;top:3}"},
		{"bare mixin call", ".a\n  m if yes\n", ".a{top:9px}"}, // differs: Stylus prints nothing
		{"assignment", "x = 5 if no\nx = 6 unless x is defined\n.a\n  width x\n", ".a{width:6}"},
		{"member assignment", "o = {a: 1}\no.a = 2 if yes\n.a\n  width o.a\n", ".a{width:2}"},
		{"return", "f(n)\n  return big if n > 5\n  return small\n.a\n  width f(6) f(5)\n", ".a{width:big small}"},
		{"return without a value", "f(n)\n  return if n\n  5\n.a\n  width f(no)\n", ".a{width:5}"},
		{"implicit return", "f(n)\n  true if n > 5\n.a\n  c f(6) == true\n  d f(5) == null\n", ".a{c:true;d:true}"},
		{"single-line function", "f(n) = n if n > 5\n.a\n  c f(6)\n  d f(5) == null\n", ".a{c:6;d:true}"}, // differs
		{"literal import", "@import 'a.css' if yes\n@import 'b.css' if no\n", `@import 'a.css';`},
		{"charset", "@charset 'utf-8' if no\n.a\n  b c\n", ".a{b:c}"},
		{"extend", ".a\n  b c\n.d\n  @extend .a if yes\n.e\n  @extend .a if no\n", ".a,.d{b:c}"}, // differs
		{"brace syntax", ".a {\n  color: red if yes;\n  margin: 0 if no; width: i for i in l;\n}\n", ".a{color:red;width:1;width:2;width:3}"},

		// The words are only modifiers after a statement, outside strings and
		// brackets.
		{"inside a string", ".a\n  content \"x if y\" 'p for q in r'\n", ".a{content:\"x if y\" 'p for q in r'}"},
		{"inside parentheses", ".a\n  c foo(a if b)\n", ".a{c:foo(a if b)}"},
		{"for without in", ".a\n  c one for all\n", ".a{c:one for all}"},
		{"trailing word", ".a\n  c what if\n", ".a{c:what if}"},
		{"part of a longer word", ".a\n  c iffy format unlessy\n", ".a{c:iffy format unlessy}"},
		{"other at-rules are copied", "@foo a if b;\n", "@foo a if b;"},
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
}

// TestPostfixErrors: a mistake in the modifier is reported at the statement.
func TestPostfixErrors(t *testing.T) {
	for in, want := range map[string]string{
		".a\n  color red if 1 +\n":             "2:3: unexpected end of expression",
		".a\n  width i for i, j, k in 1 2\n":   "2:3: for-loop expects 1 or 2 variables, got 3",
		".a\n  color red if (1 2) > 'a'\n":     "2:3: cannot compare",
		"f(n)\n  return n\n.a\n  zzz() if 1\n": `4:3: undefined mixin "zzz"`,
	} {
		_, err := styl.Compile(in, styl.Options{})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", in, err, want)
		}
	}
}

// TestFunctionReturnsWord: the last line of a function can be a plain word or
// a literal. As a statement on its own the same word is still reported, since
// there it can only be a misspelled mixin.
func TestFunctionReturnsWord(t *testing.T) {
	src := "f(n)\n  if n\n    auto\n  else\n    false\n.a\n  c f(1)\n  d f(0) == false\n"
	got, err := styl.Compile(src, styl.Options{})
	if err != nil || got != ".a{c:auto;d:true}" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, in := range []string{".a\n  auto\n", "m()\n  auto\n.a\n  m()\n"} {
		if _, err := styl.Compile(in, styl.Options{}); err == nil || !strings.Contains(err.Error(), `undefined mixin "auto"`) {
			t.Errorf("%q: got %v, want an undefined-mixin error", in, err)
		}
	}
}

func TestPostfixMigrate(t *testing.T) {
	res, err := styl.Migrate(".a\n  width i if i > 1 for i in 1 2 3\n  color red if false\n", styl.Options{}, styl.MigrateOptions{NoNotes: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := ".a {\n  width: 2;\n  width: 3;\n}"; strings.TrimSpace(res.CSS) != want {
		t.Errorf("got:\n%s\nwant:\n%s", res.CSS, want)
	}
}
