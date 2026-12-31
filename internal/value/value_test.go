package value

import "testing"

func TestNumberCSS(t *testing.T) {
	cases := []struct {
		num         float64
		unit        string
		pretty, min string
	}{
		{20, "px", "20px", "20px"},
		{0.5, "", "0.5", ".5"},
		{-0.25, "em", "-0.25em", "-.25em"},
		{1.5, "rem", "1.5rem", "1.5rem"},
		// Floating-point noise is rounded away at 15 decimals, as in Stylus.
		{1.7999999999999998, "rem", "1.8rem", "1.8rem"},
		{0.1 + 0.2, "", "0.3", ".3"},
		{1.0 / 3, "em", "0.333333333333333em", ".333333333333333em"},
		{-1e-17, "px", "0px", "0"},
		{123456.789, "px", "123456.789px", "123456.789px"},
	}
	for _, c := range cases {
		n := &Number{Num: c.num, Unit: c.unit}
		if got := n.CSS(true); got != c.pretty {
			t.Errorf("CSS(pretty) %v%s = %q, want %q", c.num, c.unit, got, c.pretty)
		}
		if got := n.CSS(false); got != c.min {
			t.Errorf("CSS(min) %v%s = %q, want %q", c.num, c.unit, got, c.min)
		}
	}
}

func TestArith(t *testing.T) {
	cases := []struct {
		op      string
		a, b    *Number
		wantNum float64
		wantU   string
	}{
		{"*", &Number{Num: 10, Unit: "px"}, &Number{Num: 2}, 20, "px"},
		{"+", &Number{Num: 1, Unit: "em"}, &Number{Num: 2, Unit: "em"}, 3, "em"},
		{"/", &Number{Num: 10, Unit: "px"}, &Number{Num: 4}, 2.5, "px"},
		{"-", &Number{Num: 5}, &Number{Num: 8, Unit: "pt"}, -3, "pt"},
		{"%", &Number{Num: 10}, &Number{Num: 3}, 1, ""},
	}
	for _, c := range cases {
		got, err := Arith(c.op, c.a, c.b)
		if err != nil {
			t.Fatalf("Arith(%s): %v", c.op, err)
		}
		if got.Num != c.wantNum || got.Unit != c.wantU {
			t.Errorf("Arith(%s) = %v%s, want %v%s", c.op, got.Num, got.Unit, c.wantNum, c.wantU)
		}
	}
}

func TestParseColorCSS(t *testing.T) {
	cases := []struct{ in, pretty string }{
		{"#fff", "#fff"},
		{"#ffffff", "#fff"},
		{"#abcdef", "#abcdef"},
		{"#000000", "#000"},
	}
	for _, c := range cases {
		col, err := ParseColor(c.in)
		if err != nil {
			t.Fatalf("ParseColor(%s): %v", c.in, err)
		}
		if got := col.CSS(true); got != c.pretty {
			t.Errorf("ParseColor(%s).CSS = %q, want %q", c.in, got, c.pretty)
		}
	}
}

func TestQuoteText(t *testing.T) {
	cases := []struct {
		text  string
		quote rune
		want  string
	}{
		{``, '\'', `''`},
		{`a`, '"', `"a"`},
		{`it's`, '"', `"it's"`},
		{`it's`, '\'', `"it's"`},
		{`say "hi"`, '"', `'say "hi"'`},
		{`it's "x"`, '\'', `'it\'s "x"'`},
		{`it's "x"`, '"', `"it's \"x\""`},

		// Escapes in the text are pairs: `\'` needs nothing, `\\'` is an
		// escaped backslash and then a bare quote.
		{`it\'s`, '\'', `'it\'s'`},
		{`a\\'b`, '\'', `"a\\'b"`},
		{`it\'s 'x'`, '\'', `"it\'s 'x'"`},
		{`it\'s 'x' "y"`, '\'', `'it\'s \'x\' "y"'`},
		{`it's \"x\"`, '\'', `"it's \"x\""`},
		{`•'•"•`, '\'', `'•\'•"•'`},

		// A lone last backslash would escape the closing quote. A run of an
		// even number is whole escapes and stays.
		{`ab\`, '\'', `'ab\\'`},
		{`\`, '"', `"\\"`},
		{`ab\\`, '\'', `'ab\\'`},
		{`ab\\\`, '\'', `'ab\\\\'`},
		{`a\b`, '\'', `'a\b'`},
		{`it's\`, '\'', `"it's\\"`},
		{`it\'\`, '\'', `'it\'\\'`},
		{`it's "x"\`, '\'', `'it\'s "x"\\'`},
	}
	for _, c := range cases {
		if got := QuoteText(c.text, c.quote); got != c.want {
			t.Errorf("QuoteText(%s, %c) = %s, want %s", c.text, c.quote, got, c.want)
		}
	}
}
