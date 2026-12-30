package value

import "testing"

func TestEqual(t *testing.T) {
	num := func(n float64, u string) Value { return &Number{Num: n, Unit: u} }
	str := func(s string, q rune) Value { return &Str{Val: s, Quote: q} }
	id := func(s string) Value { return &Ident{Name: s} }
	list := func(comma bool, vs ...Value) Value { return &List{Items: vs, Comma: comma} }
	white := &Color{R: 255, G: 255, B: 255, A: 1}

	cases := []struct {
		name string
		l, r Value
		want bool
	}{
		{"quote style", str("a", '"'), str("a", '\''), true},
		{"unquoted string", str("unit", 0), str("unit", '\''), true},
		{"ident and string", id("foo"), str("foo", '\''), true},
		{"different text", id("foo"), id("bar"), false},
		{"unitless and unit", num(5, ""), num(5, "px"), true},
		{"unrelated units", num(5, "px"), num(5, "em"), true},
		{"converted length", num(10, "mm"), num(1, "cm"), true},
		{"converted with rounding", num(1, "in"), num(72, "pt"), true},
		{"same amount, convertible units", num(1, "mm"), num(1, "cm"), false},
		{"px is not physical", num(96, "px"), num(1, "in"), false},
		{"float noise", num(0.1+0.2, ""), num(0.3, ""), true},
		{"number and its string", num(5, ""), str("5px", '\''), true},
		{"signed decimal string", num(-0.5, ""), str("-.5em", '\''), true},
		{"number and text", num(5, ""), str("px", '\''), false},
		{"string and its number", str("5", '\''), num(5, "px"), true},
		{"color keyword", id("white"), white, true},
		{"color text", white, str("#fff", '\''), true},
		{"keyword is not its name", id("white"), str("white", '\''), false},
		{"lists ignore the separator", list(true, num(1, ""), num(2, "")), list(false, num(1, ""), num(2, "")), true},
		{"list items compare loosely", list(false, id("a")), list(false, str("a", '"')), true},
		{"list length", list(false, num(1, ""), num(2, "")), list(false, num(1, "")), false},
		{"one-item list is its item", list(false, num(5, "")), num(5, ""), true},
		{"value and longer list", num(5, ""), list(false, num(5, ""), num(6, "")), false},
		{"null", Null{}, Null{}, true},
		{"null and false", Null{}, &Bool{}, false},
		{"zero and false", num(0, ""), &Bool{}, false},
		{"true and its text", &Bool{Val: true}, str("true", '\''), false},
	}
	for _, c := range cases {
		if got := Equal(c.l, c.r); got != c.want {
			t.Errorf("%s: Equal(%s, %s) = %v, want %v", c.name, c.l.CSS(true), c.r.CSS(true), got, c.want)
		}
	}
}
