package value

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Compare implements `<`, `>`, `<=` and `>=`. As in Stylus the left operand
// decides how:
//
//	number     the right side is converted to its unit (1cm > 5mm), or read as
//	           a number when it is a string ('3px' is 3); anything else is an
//	           error
//	the rest   two texts compare alphabetically ('b' > 'a', also words and
//	           colors), and a text next to a number is read as one, giving
//	           false when it isn't ('10' > 5, but not 'a' > 5)
//
// Of a list only the first item is compared.
func Compare(op string, l, r Value) (bool, error) {
	l, r = firstItem(l), firstItem(r)
	if a, ok := l.(*Number); ok {
		b, ok := AsNumber(r, a.Unit)
		if !ok {
			return false, fmt.Errorf("cannot compare %s and %s", l.TypeName(), r.TypeName())
		}
		return compareFloats(op, a.Num, b), nil
	}

	lt, ln, lIsText, lok := compareKey(l)
	rt, rn, rIsText, rok := compareKey(r)
	if !lok || !rok {
		return false, fmt.Errorf("cannot compare %s and %s", l.TypeName(), r.TypeName())
	}
	if lIsText && rIsText {
		return ordered(op, strings.Compare(lt, rt)), nil
	}
	if lIsText {
		ln = textNumber(lt)
	}
	if rIsText {
		rn = textNumber(rt)
	}
	return compareFloats(op, ln, rn), nil
}

// AsNumber reads v as an amount in unit: a number is converted when the units
// are related, and a string gives the number it starts with.
func AsNumber(v Value, unit string) (float64, bool) {
	switch t := Deref(v).(type) {
	case *Number:
		return convertUnit(t, unit), true
	case *Str:
		return leadingNumber(t.Val)
	}
	return 0, false
}

// compareFloats orders two amounts by their printed form, as Equal does, so
// arithmetic noise can't make `x <= 0.3` false for an x that is == 0.3.
func compareFloats(op string, a, b float64) bool {
	if math.IsNaN(a) || math.IsNaN(b) {
		return false
	}
	switch {
	case formatNum(a) == formatNum(b):
		return ordered(op, 0)
	case a < b:
		return ordered(op, -1)
	}
	return ordered(op, 1)
}

// ordered applies op to the sign of a comparison.
func ordered(op string, cmp int) bool {
	switch op {
	case "<":
		return cmp < 0
	case ">":
		return cmp > 0
	case "<=":
		return cmp <= 0
	case ">=":
		return cmp >= 0
	}
	return false
}

// compareKey is what a value that isn't on the left as a number is ordered by:
// its text, or a number (null is 0, true is 1).
func compareKey(v Value) (text string, num float64, isText, ok bool) {
	switch t := v.(type) {
	case nil, Null, *Null:
		return "", 0, false, true
	case *Bool:
		if t.Val {
			return "", 1, false, true
		}
		return "", 0, false, true
	case *Number:
		return "", t.Num, false, true
	case *Hash, *List:
		return "", 0, false, false
	case *Ident:
		if c, isColor := LookupNamedColor(t.Name); isColor {
			return c.CSS(true), 0, true, true
		}
	}
	text, ok = compareText(v)
	return text, 0, true, ok
}

// textNumber reads a whole string as a number, NaN when it isn't one.
func textNumber(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return n
}

// firstItem returns a list's first item, looking into nested lists, or v
// itself when it is no list. An empty list has none and gives null.
func firstItem(v Value) Value {
	for {
		v = Deref(v)
		l, ok := v.(*List)
		if !ok {
			return v
		}
		if len(l.Items) == 0 {
			return Null{}
		}
		v = l.Items[0]
	}
}

// TruthyFirst is Truthy for the condition of an `if` or `unless`, and for the
// left side of `and`: a list is judged by its first item, so `if f 1` with f
// false takes the else branch. Everywhere else (`!`, `or`, `?`) a list that
// isn't empty is true.
func TruthyFirst(v Value) bool { return Truthy(firstItem(v)) }

// First is the item TruthyFirst judges.
func First(v Value) Value { return firstItem(v) }
