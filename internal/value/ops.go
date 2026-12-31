package value

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// ParseNumber parses a numeric literal such as "10px", "1.5", or "50%" into a Number.
func ParseNumber(text string) (*Number, error) {
	i := 0
	for i < len(text) && (unicode.IsDigit(rune(text[i])) || text[i] == '.') {
		i++
	}
	num, err := strconv.ParseFloat(text[:i], 64)
	if err != nil {
		return nil, fmt.Errorf("invalid number %q: %w", text, err)
	}
	return &Number{Num: num, Unit: text[i:]}, nil
}

// ParseColor parses a hex color literal (with leading '#') into a Color.
func ParseColor(text string) (*Color, error) {
	hex := strings.TrimPrefix(text, "#")
	expand := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			b.WriteRune(r)
			b.WriteRune(r)
		}
		return b.String()
	}

	switch len(hex) {
	case 1: // #e, a gray: #eee
		hex = strings.Repeat(hex, 6)
	case 2: // #1a, also: #1a1a1a
		hex = strings.Repeat(hex, 3)
	case 3: // #rgb
		hex = expand(hex)
	case 4: // #rgba
		hex = expand(hex)
	case 6, 8:
		// already full
	default:
		return nil, fmt.Errorf("invalid hex color %q", text)
	}

	val, err := strconv.ParseUint(hex, 16, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid hex color %q: %w", text, err)
	}

	c := &Color{A: 1}
	if len(hex) == 8 {
		c.R = uint8(val >> 24)
		c.G = uint8(val >> 16)
		c.B = uint8(val >> 8)
		c.A = float64(uint8(val)) / 255
	} else {
		c.R = uint8(val >> 16)
		c.G = uint8(val >> 8)
		c.B = uint8(val)
	}
	return c, nil
}

// Arith applies a binary arithmetic operator (one of + - * ** / %) to two
// numbers, with Stylus's unit rules. The result has the left operand's unit,
// or the right one's when the left has none, and the right side is brought to
// the left one's unit first:
//
//	1s + 500ms      1.5s     related units convert (lengths other than px,
//	                         times, frequencies)
//	10px + 50%      15px     adding or subtracting a percentage takes that
//	                         part of the left side
//	10px + 1em      11px     anything else is added as it stands
func Arith(op string, a, b *Number) (*Number, error) {
	if b.Unit == "%" && a.Unit != "%" && (op == "+" || op == "-") {
		b = &Number{Num: a.Num * b.Num / 100, Unit: b.Unit}
	} else {
		b = &Number{Num: convertUnit(b, a.Unit), Unit: b.Unit}
	}
	var r float64
	switch op {
	case "+":
		r = a.Num + b.Num
	case "-":
		r = a.Num - b.Num
	case "*":
		r = a.Num * b.Num
	case "**":
		r = math.Pow(a.Num, b.Num)
	case "/":
		if b.Num == 0 {
			return nil, fmt.Errorf("division by zero")
		}
		r = a.Num / b.Num
	case "%":
		r = math.Mod(a.Num, b.Num)
	default:
		return nil, fmt.Errorf("unknown operator %q", op)
	}

	unit := a.Unit
	if unit == "" {
		unit = b.Unit
	}
	return &Number{Num: r, Unit: unit}, nil
}

// ColorArith applies + - * / channel-wise to a color, matching reference
// Stylus: color op color combines R/G/B and alpha pair-wise; color op number
// applies the op between each R/G/B channel and the number, leaving alpha.
// Channels round and clamp to [0,255] (only mix/tint/shade floor).
//
// Adding or subtracting a color made by hsl() works on hue, saturation and
// lightness instead: `red + hsl(20, 0, 10)` turns the hue by 20 degrees.
func ColorArith(op string, c *Color, rhs Value) (Value, error) {
	if r, ok := rhs.(*Color); ok && r.HSL && (op == "+" || op == "-") {
		h, s, l := c.HSLParts()
		dh, ds, dl := r.parts[0], r.parts[1], r.parts[2]
		if op == "-" {
			dh, ds, dl = -dh, -ds, -dl
		}
		return NewColorHSL(h+dh, s+ds, l+dl, c.A), nil
	}
	apply := func(a, b float64) (float64, error) {
		switch op {
		case "+":
			return a + b, nil
		case "-":
			return a - b, nil
		case "*":
			return a * b, nil
		case "/":
			if b == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			return a / b, nil
		}
		return 0, fmt.Errorf("cannot apply %q to a color", op)
	}
	channels := func(r2, g2, b2 float64) (*Color, error) {
		r, err := apply(float64(c.R), r2)
		if err != nil {
			return nil, err
		}
		g, err := apply(float64(c.G), g2)
		if err != nil {
			return nil, err
		}
		b, err := apply(float64(c.B), b2)
		if err != nil {
			return nil, err
		}
		return &Color{R: roundByte(r), G: roundByte(g), B: roundByte(b), A: c.A}, nil
	}
	switch r := rhs.(type) {
	case *Color:
		out, err := channels(float64(r.R), float64(r.G), float64(r.B))
		if err != nil {
			return nil, err
		}
		// Alpha follows stylus's RGBA.operate: + adds (clamped); - keeps the
		// left alpha when the right operand is opaque, else subtracts; * and /
		// keep the left alpha.
		switch {
		case op == "+":
			out.A = clamp01(c.A + r.A)
		case op == "-" && r.A != 1:
			out.A = clamp01(c.A - r.A)
		}
		return out, nil
	case *Number:
		return channels(r.Num, r.Num, r.Num)
	}
	return nil, fmt.Errorf("cannot apply %q to color and %s", op, rhs.TypeName())
}

// Truthy reports a value's boolean interpretation, following Stylus semantics:
// null, false, 0, "" and an empty list or object are falsy; everything else is
// truthy. One case differs: an empty word that a built-in made, as in
// substr(abc, 3), is falsy like the empty string. In Stylus it is true, so
// `substr(name, 4) or x` can't work there, and a function that calls itself with
// the rest of a word never ends.
func Truthy(v Value) bool {
	switch x := Deref(v).(type) {
	case Null:
		return false
	case *Bool:
		return x.Val
	case *Number:
		// Only a bare 0 is false. 0px and 0% are true, as in Stylus, so
		// `margin or 10px` keeps an explicit 0px.
		return x.Num != 0 || x.Unit != ""
	case *Str:
		return x.Val != ""
	case *Ident:
		return x.Ref != Absent && !(x.Computed && x.Name == "")
	case *Hash:
		// An empty object is falsy, as in Stylus (Object#toBoolean is its
		// length).
		return x.Len() > 0
	case *List:
		// An empty list is falsy, which is how a mixin asks whether it got
		// any rest arguments (`if rest`).
		return len(x.Items) > 0
	case nil:
		return false
	default:
		return true
	}
}
