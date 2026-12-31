package builtin

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/rohanthewiz/go-styl/internal/value"
)

func init() {
	register("rgb(red, green, blue) | rgb(color)", rgb)
	register("rgba(red, green, blue, alpha) | rgba(color, alpha) | rgba(color)", rgba)
	register("hsl(hue, saturation, lightness) | hsl(color)", hsl)
	register("hsla(hue, saturation, lightness, alpha) | hsla(color, alpha) | hsla(color)", hsla)
	register("red(color, value?)", channel("red", func(c *value.Color) *uint8 { return &c.R }))
	register("green(color, value?)", channel("green", func(c *value.Color) *uint8 { return &c.G }))
	register("blue(color, value?)", channel("blue", func(c *value.Color) *uint8 { return &c.B }))
	register("alpha(color, value?)", alpha)
	register("hue(color, value?)", hslPart("hue", 0))
	register("saturation(color, value?)", hslPart("saturation", 1))
	register("lightness(color, value?)", hslPart("lightness", 2))
	register("adjust(color, prop, amount)", adjust)
	register("lighten(color, amount)", lighten)
	register("darken(color, amount)", darken)
	register("spin(color, amount)", spin)
	register("saturate(color, amount)", saturate)
	register("desaturate(color, amount)", desaturate)
	register("mix(color1, color2, weight = 50%)", mix)
	register("tint(color, percent)", tint)
	register("shade(color, percent)", shade)
	register("complement(color)", complement)
	register("invert(color)", invert)
	register("fade-out(color, amount)", fade("fade-out", -1))
	register("fade-in(color, amount)", fade("fade-in", 1))
	register("grayscale(color)", grayscale)
	register("luminosity(color)", luminosity)
	register("blend(top, bottom = white)", blendOver)
	register("contrast(top, bottom = white)", contrast)
	register("transparentify(top, bottom = white, alpha?)", transparentify)
	register("component(color, name)", component)
}

// rgb(r, g, b) builds a color; rgb(color) is the color itself.
func rgb(args []value.Value) (value.Value, error) {
	if len(args) == 1 {
		c, err := argColor("rgb", args, 0)
		if err != nil {
			return nil, err
		}
		return &value.Color{R: c.R, G: c.G, B: c.B, A: c.A}, nil
	}
	if err := wantArgs("rgb", args, 3); err != nil {
		return nil, err
	}
	r, g, b, err := rgbChannels("rgb", args)
	if err != nil {
		return nil, err
	}
	return &value.Color{R: r, G: g, B: b, A: 1}, nil
}

// rgba(r, g, b, a) builds a color; rgba(color, a) sets a color's alpha.
func rgba(args []value.Value) (value.Value, error) {
	switch len(args) {
	case 1:
		return rgb(args)
	case 2:
		return withAlpha("rgba", args)
	}
	if err := wantArgs("rgba", args, 4); err != nil {
		return nil, err
	}
	r, g, b, err := rgbChannels("rgba", args)
	if err != nil {
		return nil, err
	}
	a, err := argNum("rgba", args, 3)
	if err != nil {
		return nil, err
	}
	return &value.Color{R: r, G: g, B: b, A: clampAlpha(fraction(a))}, nil
}

// withAlpha is the (color, alpha) form of rgba, hsla and alpha.
func withAlpha(fn string, args []value.Value) (*value.Color, error) {
	c, err := argColor(fn, args, 0)
	if err != nil {
		return nil, err
	}
	a, err := argNum(fn, args, 1)
	if err != nil {
		return nil, err
	}
	return &value.Color{R: c.R, G: c.G, B: c.B, A: clampAlpha(fraction(a))}, nil
}

func rgbChannels(fn string, args []value.Value) (r, g, b uint8, err error) {
	var ch [3]uint8
	for i := range ch {
		n, err := argNum(fn, args, i)
		if err != nil {
			return 0, 0, 0, err
		}
		ch[i] = channelByte(n)
	}
	return ch[0], ch[1], ch[2], nil
}

// channelByte reads a red, green or blue amount, a number or a percentage of
// 255.
func channelByte(n *value.Number) uint8 {
	if n.Unit == "%" {
		return clampByte(math.Round(n.Num * 2.55))
	}
	return clampByte(n.Num)
}

// hsl and hsla mark their result (value.Color.HSL), which only type() and
// adding it to a color tell apart from an rgba color.
func hsl(args []value.Value) (value.Value, error) {
	if len(args) == 1 {
		return asHSL(rgb(args))
	}
	if err := wantArgs("hsl", args, 3); err != nil {
		return nil, err
	}
	return makeHSL("hsl", args, 1)
}

func hsla(args []value.Value) (value.Value, error) {
	switch len(args) {
	case 1:
		return asHSL(rgb(args))
	case 2:
		c, err := withAlpha("hsla", args)
		if err != nil {
			return nil, err
		}
		return asHSL(c, nil)
	}
	if err := wantArgs("hsla", args, 4); err != nil {
		return nil, err
	}
	return makeHSL("hsla", args, -1)
}

func asHSL(v value.Value, err error) (value.Value, error) {
	if err != nil {
		return nil, err
	}
	c := v.(*value.Color)
	return c.AsHSL(c.HSLParts()), nil
}

// makeHSL builds a color from h,s,l arguments; if alphaIdx >= 0 it is the fixed
// alpha, otherwise the alpha is read from args[3].
func makeHSL(fn string, args []value.Value, fixedAlpha float64) (value.Value, error) {
	h, err := argNum(fn, args, 0)
	if err != nil {
		return nil, err
	}
	s, err := argNum(fn, args, 1)
	if err != nil {
		return nil, err
	}
	l, err := argNum(fn, args, 2)
	if err != nil {
		return nil, err
	}
	a := fixedAlpha
	if fixedAlpha < 0 {
		an, err := argNum(fn, args, 3)
		if err != nil {
			return nil, err
		}
		a = fraction(an)
	}
	return value.NewColorHSL(h.Num, s.Num, l.Num, clampAlpha(a)).AsHSL(h.Num, s.Num, l.Num), nil
}

// channel implements red, green and blue: red(color) reads the channel, and
// red(color, value) returns the color with it set.
func channel(fn string, at func(*value.Color) *uint8) Func {
	return func(args []value.Value) (value.Value, error) {
		if len(args) < 1 || len(args) > 2 {
			return nil, fmt.Errorf("%s() expects 1 or 2 arguments, got %d", fn, len(args))
		}
		c, err := argColor(fn, args, 0)
		if err != nil {
			return nil, err
		}
		if len(args) == 1 {
			return &value.Number{Num: float64(*at(c))}, nil
		}
		n, err := argNum(fn, args, 1)
		if err != nil {
			return nil, err
		}
		out := &value.Color{R: c.R, G: c.G, B: c.B, A: c.A}
		*at(out) = channelByte(n)
		return out, nil
	}
}

// alpha(color) returns the alpha; alpha(color, n) sets it.
func alpha(args []value.Value) (value.Value, error) {
	if len(args) == 2 {
		return withAlpha("alpha", args)
	}
	c, err := getColorArg("alpha", args)
	if err != nil {
		return nil, err
	}
	return &value.Number{Num: c.A}, nil
}

// hslPart implements hue, saturation and lightness, each with a form that sets
// the component. i is its place in (h, s, l).
func hslPart(fn string, i int) Func {
	return func(args []value.Value) (value.Value, error) {
		if len(args) < 1 || len(args) > 2 {
			return nil, fmt.Errorf("%s() expects 1 or 2 arguments, got %d", fn, len(args))
		}
		c, err := argColor(fn, args, 0)
		if err != nil {
			return nil, err
		}
		h, s, l := c.HSLParts()
		if len(args) == 1 {
			return [...]*value.Number{{Num: h, Unit: "deg"}, {Num: s, Unit: "%"}, {Num: l, Unit: "%"}}[i], nil
		}
		n, err := argNum(fn, args, 1)
		if err != nil {
			return nil, err
		}
		switch i {
		case 0:
			h = n.Num
		case 1:
			s = n.Num
		default:
			l = n.Num
		}
		return asHSL(value.NewColorHSL(h, s, l, c.A), nil)
	}
}

// adjust(color, prop, amount) changes hue, saturation or lightness by a signed
// amount; lighten, saturate and the rest are this with the names filled in.
func adjust(args []value.Value) (value.Value, error) {
	if err := wantArgs("adjust", args, 3); err != nil {
		return nil, err
	}
	prop := strVal(args[1])
	switch prop {
	case "hue", "saturation", "lightness":
	default:
		return nil, fmt.Errorf("adjust(): invalid property %q (hue, saturation or lightness)", prop)
	}
	return adjustHSL("adjust", []value.Value{args[0], args[2]}, func(h, s, l float64, amt *value.Number) (float64, float64, float64) {
		switch prop {
		case "hue":
			if amt.Unit == "%" {
				return h + h*amt.Num/100, s, l
			}
			return h + amt.Num, s, l
		case "saturation":
			return h, s + hslDelta(prop, s, amt, 1), l
		}
		return h, s, l + hslDelta(prop, l, amt, 1)
	})
}

func getColorArg(fn string, args []value.Value) (*value.Color, error) {
	if err := wantArgs(fn, args, 1); err != nil {
		return nil, err
	}
	return argColor(fn, args, 0)
}

// adjustHSL applies a change to one HSL component and returns the new color.
func adjustHSL(fn string, args []value.Value, apply func(h, s, l float64, amt *value.Number) (float64, float64, float64)) (value.Value, error) {
	if err := wantArgs(fn, args, 2); err != nil {
		return nil, err
	}
	c, err := argColor(fn, args, 0)
	if err != nil {
		return nil, err
	}
	amt, err := argNum(fn, args, 1)
	if err != nil {
		return nil, err
	}
	h, s, l := c.HSLParts()
	h, s, l = apply(h, s, l, amt)
	// Not clamped, as in Stylus: a saturation pushed past 100% goes on
	// spreading the channels until they reach 0 and 255.
	return value.ColorFromHSL(h, s, l, c.A), nil
}

// hslDelta is the change reference Stylus's adjust() applies to a saturation or
// lightness (cur, in percent) for a signed amount: a `%` amount is relative —
// increasing lightness scales into its remaining headroom, everything else
// scales the component itself — while a unitless amount adds absolute
// percentage points.
func hslDelta(component string, cur float64, amt *value.Number, sign float64) float64 {
	v := sign * amt.Num
	switch {
	case amt.Unit != "%":
		return v
	case component == "lightness" && v > 0:
		return (100 - cur) * v / 100
	}
	return cur * (v / 100)
}

func lighten(args []value.Value) (value.Value, error) {
	return adjustHSL("lighten", args, func(h, s, l float64, amt *value.Number) (float64, float64, float64) {
		return h, s, l + hslDelta("lightness", l, amt, +1)
	})
}

func darken(args []value.Value) (value.Value, error) {
	return adjustHSL("darken", args, func(h, s, l float64, amt *value.Number) (float64, float64, float64) {
		return h, s, l + hslDelta("lightness", l, amt, -1)
	})
}

// spin rotates the hue by amount degrees.
func spin(args []value.Value) (value.Value, error) {
	return adjustHSL("spin", args, func(h, s, l float64, amt *value.Number) (float64, float64, float64) {
		return h + amt.Num, s, l
	})
}

// saturate(color, amount) raises saturation. With anything but a color
// first it is the CSS filter function and passes through (filter:
// saturate(2)), as in Stylus's index.styl.
func saturate(args []value.Value) (value.Value, error) {
	if len(args) == 0 || !isColor(args[0]) {
		return literalCall("saturate", args), nil
	}
	return adjustHSL("saturate", args, func(h, s, l float64, amt *value.Number) (float64, float64, float64) {
		return h, s + hslDelta("saturation", s, amt, +1), l
	})
}

func desaturate(args []value.Value) (value.Value, error) {
	return adjustHSL("desaturate", args, func(h, s, l float64, amt *value.Number) (float64, float64, float64) {
		return h, s + hslDelta("saturation", s, amt, -1), l
	})
}

// mix(c1, c2, [weight=50%]) blends two colors; weight is the proportion of c1.
// The weight can also come with either color, as in color-mix():
// mix(#fff 20%, #000) or mix(red, blue 25%).
func mix(args []value.Value) (value.Value, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, fmt.Errorf("mix() expects 2 or 3 arguments, got %d", len(args))
	}
	w := 0.5
	if len(args) == 3 {
		wn, err := argNum("mix", args, 2)
		if err != nil {
			return nil, err
		}
		w = fraction(wn)
	}
	args = slices.Clone(args)
	for i := range 2 {
		pair, ok := args[i].(*value.List)
		if !ok || len(pair.Items) != 2 {
			continue
		}
		// Stylus wants the weight first; CSS writes it last.
		part, c := pair.Items[0], pair.Items[1]
		if _, isNum := part.(*value.Number); !isNum {
			part, c = c, part
		}
		n, ok := part.(*value.Number)
		if !ok {
			continue
		}
		if w = fraction(n); i == 1 {
			w = 1 - w
		}
		args[i] = c
		break
	}
	c1, err := argColor("mix", args, 0)
	if err != nil {
		return nil, err
	}
	c2, err := argColor("mix", args, 1)
	if err != nil {
		return nil, err
	}
	return blend(c1, c2, w), nil
}

func tint(args []value.Value) (value.Value, error) {
	return mixWith("tint", args, &value.Color{R: 255, G: 255, B: 255, A: 1})
}

func shade(args []value.Value) (value.Value, error) {
	return mixWith("shade", args, &value.Color{R: 0, G: 0, B: 0, A: 1})
}

// mixWith blends a color toward base by the given amount (proportion of base).
func mixWith(fn string, args []value.Value, base *value.Color) (value.Value, error) {
	if err := wantArgs(fn, args, 2); err != nil {
		return nil, err
	}
	c, err := argColor(fn, args, 0)
	if err != nil {
		return nil, err
	}
	amt, err := argNum(fn, args, 1)
	if err != nil {
		return nil, err
	}
	return blend(base, c, fraction(amt)), nil
}

// blend mixes two colors; p is the weight of c1. The channels are weighted by
// the colors' alphas too, so a translucent color counts for less (Sass and
// Stylus share the formula). They are floored, not rounded, as in Stylus:
// mix(#fff, #000) is #7f7f7f there, while #fff * 0.5 rounds to #808080.
func blend(c1, c2 *value.Color, p float64) *value.Color {
	p = clampAlpha(p)
	w, a := p*2-1, c1.A-c2.A
	w1 := w
	if w*a != -1 {
		w1 = (w + a) / (1 + w*a)
	}
	w1 = (w1 + 1) / 2
	mixCh := func(a, b uint8) uint8 {
		// The epsilon undoes noise such as 254.99999999999997.
		return uint8(math.Floor(float64(a)*w1 + float64(b)*(1-w1) + 1e-9))
	}
	return &value.Color{
		R: mixCh(c1.R, c2.R),
		G: mixCh(c1.G, c2.G),
		B: mixCh(c1.B, c2.B),
		A: c1.A*p + c2.A*(1-p),
	}
}

func complement(args []value.Value) (value.Value, error) {
	c, err := getColorArg("complement", args)
	if err != nil {
		return nil, err
	}
	h, s, l := c.HSLParts()
	return value.NewColorHSL(h+180, s, l, c.A), nil
}

// invert(color) is the RGB negative. With anything but a color it is the
// CSS filter function and passes through (filter: invert(1)).
func invert(args []value.Value) (value.Value, error) {
	if len(args) != 1 || !isColor(args[0]) {
		return literalCall("invert", args), nil
	}
	c, err := getColorArg("invert", args)
	if err != nil {
		return nil, err
	}
	return &value.Color{R: 255 - c.R, G: 255 - c.G, B: 255 - c.B, A: c.A}, nil
}

// fade implements fade-in/fade-out(color, amount): alpha moves by amount (a
// fraction: 20% or 0.2), clamped to [0, 1]. Stylus defines these as
// color ± rgba(black, percent-to-decimal(amount)).
func fade(fn string, sign float64) Func {
	return func(args []value.Value) (value.Value, error) {
		if err := wantArgs(fn, args, 2); err != nil {
			return nil, err
		}
		c, err := argColor(fn, args, 0)
		if err != nil {
			return nil, err
		}
		amt, err := argNum(fn, args, 1)
		if err != nil {
			return nil, err
		}
		return &value.Color{R: c.R, G: c.G, B: c.B, A: clampAlpha(c.A + sign*fraction(amt))}, nil
	}
}

// grayscale(color) is desaturate(color, 100%). Anything else is the CSS
// filter function and passes through: filter: grayscale(100%).
func grayscale(args []value.Value) (value.Value, error) {
	if len(args) == 1 {
		if c, ok := toColor(args[0]); ok {
			h, _, l := c.HSLParts()
			return value.NewColorHSL(h, 0, l, c.A), nil
		}
	}
	return literalCall("grayscale", args), nil
}

// isColor reports whether v is a color or a color keyword.
func isColor(v value.Value) bool {
	_, ok := toColor(v)
	return ok
}

// literalCall renders a call as plain CSS text, for a builtin that shares
// its name with a CSS function and got non-Stylus arguments.
func literalCall(name string, args []value.Value) value.Value {
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = a.CSS(true)
	}
	return &value.Ident{Name: name + "(" + strings.Join(parts, ", ") + ")"}
}

// relLuminance is WCAG 2.0 relative luminance
// (https://www.w3.org/TR/WCAG20/#relativeluminancedef), with Stylus's
// 0.03928 threshold.
func relLuminance(c *value.Color) float64 {
	ch := func(v uint8) float64 {
		x := float64(v) / 255
		if x < 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}

// luminosity(color) is the color's relative luminance, 0 (black) to 1
// (white): luminosity(red) is 0.2126.
func luminosity(args []value.Value) (value.Value, error) {
	c, err := getColorArg("luminosity", args)
	if err != nil {
		return nil, err
	}
	return &value.Number{Num: relLuminance(c)}, nil
}

// blendOver(top, [bottom = white]) composites top over bottom by top's alpha
// (Stylus's blend()): blend(rgba(#fff, .5), #000) is #808080.
func blendOver(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, fmt.Errorf("blend() expects 1 or 2 arguments, got %d", len(args))
	}
	top, err := argColor("blend", args, 0)
	if err != nil {
		return nil, err
	}
	bottom := &value.Color{R: 255, G: 255, B: 255, A: 1}
	if len(args) == 2 {
		if bottom, err = argColor("blend", args, 1); err != nil {
			return nil, err
		}
	}
	a := top.A
	mixCh := func(t, b uint8) uint8 { return clampByte(float64(t)*a + float64(b)*(1-a)) }
	return &value.Color{
		R: mixCh(top.R, bottom.R),
		G: mixCh(top.G, bottom.G),
		B: mixCh(top.B, bottom.B),
		A: clampAlpha(a + bottom.A - a*bottom.A),
	}, nil
}

// contrast(top, [bottom = white]) is the WCAG contrast ratio of text colored
// top over a bottom background, as an object (Stylus's contrast):
//
//	contrast(#000, #fff) → {ratio: 21, error: 0, min: 21, max: 21}
//
// A translucent top is first blended over bottom. With a translucent bottom
// the real background is unknown (it depends on what lies under it), so the
// result is a range: max is the better of the ratios over black and over
// white backings, min is the ratio over the backing that makes bottom look
// most like top, ratio is their midpoint and error half their spread. Ratios
// round to one decimal place; ratio and error to two.
//
// With anything but a color it is the CSS filter function and passes through
// (filter: contrast(1.5)).
func contrast(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 || !isColor(args[0]) {
		return literalCall("contrast", args), nil
	}
	top, err := argColor("contrast", args, 0)
	if err != nil {
		return nil, err
	}
	bottom := &value.Color{R: 255, G: 255, B: 255, A: 1}
	if len(args) == 2 {
		if bottom, err = argColor("contrast", args, 1); err != nil {
			return nil, err
		}
	}
	// over composites a over b with a's alpha, rounding channels the way
	// Stylus's RGBA constructor does (blendOver's math).
	over := func(a, b *value.Color) *value.Color {
		v, _ := blendOver([]value.Value{a, b})
		return v.(*value.Color)
	}
	ratioOf := func(t, b *value.Color) float64 {
		if t.A < 1 {
			t = over(t, b)
		}
		l1 := relLuminance(b) + 0.05
		l2 := relLuminance(t) + 0.05
		r := l1 / l2
		if l2 > l1 {
			r = 1 / r
		}
		return math.Round(r*10) / 10
	}

	out := value.NewHash()
	num := func(f float64) value.Value { return &value.Number{Num: f} }
	if bottom.A >= 1 {
		r := ratioOf(top, bottom)
		out.Set("ratio", num(r))
		out.Set("error", num(0))
		out.Set("min", num(r))
		out.Set("max", num(r))
		return out, nil
	}
	black := &value.Color{A: 1}
	white := &value.Color{R: 255, G: 255, B: 255, A: 1}
	onBlack := ratioOf(top, over(bottom, black))
	onWhite := ratioOf(top, over(bottom, white))
	maxR := math.Max(onBlack, onWhite)
	// closest is the opaque backing under which bottom comes out nearest to
	// top: solve top = bottom·a + backing·(1-a) per channel, clamped.
	ch := func(t, b uint8) uint8 {
		x := (float64(t) - float64(b)*bottom.A) / (1 - bottom.A)
		return clampByte(math.Min(math.Max(0, x), 255))
	}
	closest := &value.Color{R: ch(top.R, bottom.R), G: ch(top.G, bottom.G), B: ch(top.B, bottom.B), A: 1}
	minR := ratioOf(top, over(bottom, closest))
	out.Set("ratio", num(math.Round((minR+maxR)*50)/100))
	out.Set("error", num(math.Round((maxR-minR)*50)/100))
	out.Set("min", num(minR))
	out.Set("max", num(maxR))
	return out, nil
}

// transparentify(top, [bottom = white], [alpha]) finds the most transparent
// color that looks like top when laid over bottom (Stylus's
// transparentify): transparentify(#808080) is rgba(0,0,0,0.5). An explicit
// alpha (0.5 or 50%) fixes the opacity instead. A lone second argument that
// is a number, not a color, is the alpha.
func transparentify(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 3 {
		return nil, fmt.Errorf("transparentify() expects 1 to 3 arguments, got %d", len(args))
	}
	top, err := argColor("transparentify", args, 0)
	if err != nil {
		return nil, err
	}
	bottom := &value.Color{R: 255, G: 255, B: 255, A: 1}
	var alphaArg value.Value
	switch {
	case len(args) == 3:
		if bottom, err = argColor("transparentify", args, 1); err != nil {
			return nil, err
		}
		alphaArg = args[2]
	case len(args) == 2:
		if c, ok := toColor(args[1]); ok {
			bottom = c
		} else {
			alphaArg = args[1]
		}
	}

	t := [3]float64{float64(top.R), float64(top.G), float64(top.B)}
	b := [3]float64{float64(bottom.R), float64(bottom.G), float64(bottom.B)}
	// The alpha each channel needs, toward 255 when the top channel is
	// above the bottom and toward 0 otherwise; the largest wins. A channel
	// that doesn't differ needs none (0/0 counts as 0).
	best := math.Inf(-1)
	for i := range t {
		d := t[i] - b[i]
		target := 0.0
		if d > 0 {
			target = 255
		}
		a := d / (target - b[i])
		if math.IsNaN(a) {
			a = 0
		}
		best = math.Max(best, a)
	}
	if alphaArg != nil {
		n, ok := alphaArg.(*value.Number)
		if !ok {
			return nil, fmt.Errorf("transparentify() alpha must be a number, got %s", alphaArg.TypeName())
		}
		best = fraction(n)
	}
	best = math.Max(math.Min(best, 1), 0)
	ch := func(i int) uint8 {
		if best == 0 {
			return clampByte(b[i])
		}
		return clampByte(b[i] + (t[i]-b[i])/best)
	}
	return &value.Color{R: ch(0), G: ch(1), B: ch(2), A: math.Round(best*100) / 100}, nil
}

// component(color, name) returns one component: red, green, blue (0-255),
// alpha (0-1), hue (deg), saturation or lightness (%).
func component(args []value.Value) (value.Value, error) {
	if err := wantArgs("component", args, 2); err != nil {
		return nil, err
	}
	c, err := argColor("component", args, 0)
	if err != nil {
		return nil, err
	}
	h, sat, l := c.HSLParts()
	switch name := strVal(args[1]); name {
	case "red":
		return &value.Number{Num: float64(c.R)}, nil
	case "green":
		return &value.Number{Num: float64(c.G)}, nil
	case "blue":
		return &value.Number{Num: float64(c.B)}, nil
	case "alpha":
		return &value.Number{Num: c.A}, nil
	case "hue":
		return &value.Number{Num: h, Unit: "deg"}, nil
	case "saturation":
		return &value.Number{Num: sat, Unit: "%"}, nil
	case "lightness":
		return &value.Number{Num: l, Unit: "%"}, nil
	default:
		return nil, fmt.Errorf("invalid color component %q", name)
	}
}
