package value

import "math"

// HSLParts returns the color's hue (degrees, 0 to 360), saturation and
// lightness (percent, 0 to 100).
//
// This and ColorFromHSL do Stylus's arithmetic step for step, percentages
// included. A shorter formula gives the same color in theory, but a channel that
// lands on a half (149.5) rounds by the last bit of the float, and then
// lighten(#2c2c2c, 50%) is #959595 instead of #969696.
func (c *Color) HSLParts() (h, s, l float64) {
	r := float64(c.R) / 255
	g := float64(c.G) / 255
	b := float64(c.B) / 255
	lo, hi := math.Min(r, math.Min(g, b)), math.Max(r, math.Max(g, b))
	l = (hi + lo) / 2
	d := hi - lo
	switch hi {
	case lo:
		return 0, 0, l * 100 // gray
	case r:
		h = 60 * (g - b) / d
	case g:
		h = 60*(b-r)/d + 120
	default:
		h = 60*(r-g)/d + 240
	}
	if l < .5 {
		s = d / (2 * l)
	} else {
		s = d / (2 - 2*l)
	}
	return normalizeHue(h), s * 100, l * 100
}

// AsHSL returns a copy of the color marked as one made from hue, saturation and
// lightness.
func (c *Color) AsHSL(h, s, l float64) *Color {
	out := *c
	out.HSL, out.parts = true, [3]float64{h, s, l}
	return &out
}

// normalizeHue brings an angle into 0 to 360 degrees.
func normalizeHue(h float64) float64 {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	return h
}

// NewColorHSL builds a Color from hue (degrees), saturation and lightness
// (percent, limited to 0 to 100) and alpha (0 to 1).
func NewColorHSL(h, s, l, a float64) *Color {
	limit := func(x float64) float64 { return math.Min(math.Max(x, 0), 100) }
	return ColorFromHSL(h, limit(s), limit(l), a)
}

// ColorFromHSL is NewColorHSL without limits on saturation and lightness. Out
// of range they still give a color, since each channel is clamped in the end.
func ColorFromHSL(h, s, l, a float64) *Color {
	h = normalizeHue(h) / 360
	s /= 100
	l /= 100
	m2 := l + s - l*s
	if l <= .5 {
		m2 = l * (s + 1)
	}
	m1 := l*2 - m2
	channel := func(h float64) uint8 {
		if h < 0 {
			h++
		}
		if h > 1 {
			h--
		}
		v := m1
		switch {
		case h*6 < 1:
			v = m1 + (m2-m1)*h*6
		case h*2 < 1:
			v = m2
		case h*3 < 2:
			v = m1 + (m2-m1)*(2.0/3-h)*6
		}
		return roundByte(v * 255)
	}
	return &Color{R: channel(h + 1.0/3), G: channel(h), B: channel(h - 1.0/3), A: clamp01(a)}
}

func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func roundByte(x float64) uint8 {
	if x < 0 {
		x = 0
	}
	if x > 255 {
		x = 255
	}
	return uint8(math.Round(x))
}

// LookupNamedColor resolves a CSS color keyword (e.g. "rebeccapurple") to a Color.
func LookupNamedColor(name string) (*Color, bool) {
	hex, ok := namedColors[name]
	if !ok {
		return nil, false
	}
	c, err := ParseColor(hex)
	if err != nil {
		return nil, false
	}
	return c, true
}
