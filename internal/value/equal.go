package value

import (
	"strconv"
	"strings"
)

// Equal implements Stylus's `==` (spelled `is` too), which also decides
// membership for `in` and index().
//
// It compares what values mean, not how they print. Comparing printed CSS
// would make type(x) == 'unit' false (an unquoted string against a quoted
// one), as well as "a" == 'a', foo == 'foo' and white == #fff, all of which
// are true in Stylus.
//
// Stylus coerces the right operand to the left one's type, and the same
// order applies here:
//
//	left             right            equal when
//	number           number           same amount after unit conversion; a
//	                                  unit with no conversion is ignored, so
//	                                  5 == 5px and 5px == 5em
//	number           string           the string starts with that number
//	string/ident/    any of these,    same text (a number's text is its bare
//	color            or a number      amount, a color's its shortest CSS)
//	list             list             same length and equal items; the
//	                                  separator doesn't matter
//	bool/null/object same type        same value
//
// A color keyword is a color, so white == #fff, but white == 'white' is
// false: the string is not a color. A one-item list is its item.
//
// Two JavaScript accidents in Stylus are not reproduced: true == 1 (though
// 1 == true is false), and 5 == (5 6), which looks at the first item only.
func Equal(l, r Value) bool {
	l, r = comparand(l), comparand(r)

	ll, lIsList := l.(*List)
	rl, rIsList := r.(*List)
	if lIsList || rIsList {
		if !lIsList || !rIsList || len(ll.Items) != len(rl.Items) {
			return false
		}
		for i := range ll.Items {
			if !Equal(ll.Items[i], rl.Items[i]) {
				return false
			}
		}
		return true
	}

	switch a := l.(type) {
	case nil, Null, *Null:
		return isNull(r)
	case *Bool:
		b, ok := r.(*Bool)
		return ok && a.Val == b.Val
	case *Hash:
		// Printed form compares keys, values and order in one go.
		b, ok := r.(*Hash)
		return ok && a.CSS(true) == b.CSS(true)
	case *Number:
		switch b := r.(type) {
		case *Number:
			// Compare as printed (15 decimals), so arithmetic noise that
			// never shows in the output can't make 0.1 + 0.2 differ from 0.3.
			return formatNum(a.Num) == formatNum(convertUnit(b, a.Unit))
		case *Str:
			n, ok := leadingNumber(b.Val)
			return ok && formatNum(a.Num) == formatNum(n)
		}
		return false
	}

	lt, lok := compareText(l)
	rt, rok := compareText(r)
	return lok && rok && lt == rt
}

// comparand reduces a value to the form Equal compares: custom-property
// wrappers and one-item lists give their content, and a color keyword gives
// its color.
func comparand(v Value) Value {
	v = Deref(v)
	switch t := v.(type) {
	case *List:
		if len(t.Items) == 1 {
			return comparand(t.Items[0])
		}
	case *Ident:
		if c, ok := LookupNamedColor(t.Name); ok {
			return c
		}
	}
	return v
}

func isNull(v Value) bool {
	switch v.(type) {
	case nil, Null, *Null:
		return true
	}
	return false
}

// compareText is the text a value is compared by when the left operand is
// textual. ok is false for types that never equal text.
func compareText(v Value) (text string, ok bool) {
	switch t := v.(type) {
	case *Str:
		return t.Val, true
	case *Ident:
		return t.Name, true
	case *Number:
		return formatNum(t.Num), true
	case *Color, *SlashList:
		return t.CSS(true), true
	}
	return "", false
}

// unitScale gives the units Stylus converts between: each unit's size in its
// group's base unit. px is absent because Stylus doesn't relate it to
// physical lengths (96px == 1in is false).
var unitScale = map[string]struct {
	group string
	size  float64
}{
	"mm": {"length", 1}, "cm": {"length", 10}, "in": {"length", 25.4}, "pt": {"length", 25.4 / 72},
	"ms": {"time", 1}, "s": {"time", 1000},
	"Hz": {"freq", 1}, "kHz": {"freq", 1000},
}

// convertUnit returns n's amount expressed in unit when the two are
// convertible, and its amount unchanged otherwise.
func convertUnit(n *Number, unit string) float64 {
	from, okFrom := unitScale[n.Unit]
	to, okTo := unitScale[unit]
	if okFrom && okTo && from.group == to.group {
		return n.Num * (from.size / to.size)
	}
	return n.Num
}

// Convertible reports whether amounts in the units a and b can be compared and
// added up at compile time: the units are the same or related, or one is missing
// (`8px + 2` is 10px in Stylus). px and in are not, see unitScale.
func Convertible(a, b string) bool {
	if a == b || a == "" || b == "" {
		return true
	}
	from, okFrom := unitScale[a]
	to, okTo := unitScale[b]
	return okFrom && okTo && from.group == to.group
}

// leadingNumber parses the number a string starts with, ignoring what
// follows it, like JavaScript's parseFloat: "5px" is 5, "px" is not a number.
func leadingNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	end, digits, dot := 0, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			digits = true
			end = i + 1
			continue
		case c == '.' && !dot:
			dot = true
			continue
		case (c == '-' || c == '+') && i == 0:
			continue
		}
		break
	}
	if !digits {
		return 0, false
	}
	n, err := strconv.ParseFloat(s[:end], 64)
	return n, err == nil
}
