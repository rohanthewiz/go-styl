// Package value defines the runtime values produced by evaluating expressions,
// together with their CSS rendering and arithmetic.
package value

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Value is an evaluated Stylus value.
type Value interface {
	// CSS returns the value's CSS output form. pretty=false applies minification
	// niceties such as stripping a leading zero from "0.5".
	CSS(pretty bool) string
	// String returns a debug representation (used in error messages).
	String() string
	// TypeName returns the Stylus type name (number, color, string, ...).
	TypeName() string
}

// Number is a numeric value with an optional unit (e.g. 10px, 1.5, 50%).
type Number struct {
	Num  float64
	Unit string
}

// Color is an RGBA color. A is in the range [0,1].
type Color struct {
	R, G, B uint8
	A       float64
	// HSL marks a color made by hsl() or a function that sets an HSL
	// component. type() reads it ('hsla' rather than 'rgba'), and ColorArith.
	HSL bool
	// parts are the hue, saturation and lightness an HSL color was made with.
	// The channels can't give them back: hsl(20, 0, 10) is a gray.
	parts [3]float64
}

// Str is a string value. Quote is the original quote rune, or 0 if unquoted.
// It is the quote the string prints with, unless Val contains it (QuoteText).
type Str struct {
	Val   string
	Quote rune
}

// Ident is a bare keyword such as `blue`, `solid`, or `flex`.
//
// Ref is set when the word stands for code: the name of a mixin or function,
// or a block. It belongs to the evaluator, and Kind is the type name it gives
// the value. Everything else treats such a word like any other.
//
// Call is set when Name is the text of a CSS call that refers to exposed
// variables, such as foo(var(--x)).
//
// Computed is set when a built-in made the word from other text, as substr()
// and replace() do. An author can misspell a name but not a computed word, so
// the checks that catch a misspelled variable leave it alone: `gpa + 10px` is an
// error, `substr(abc, 1) + 10px` is bc10px.
type Ident struct {
	Name     string
	Ref      any
	Kind     string
	Call     *CSSCall
	Computed bool
}

// CSSCall is what the text of a CSS call was made from. A list still has its Var
// items when it is printed, but a call is text from the start, and this allows
// writing it again with other arguments: foo(var(--x)) as foo(1px).
type CSSCall struct {
	Args  []Value
	Write func(args []Value) *Ident
}

// Absent is the Ref of a word for a block that wasn't passed. It is false as a
// condition.
var Absent = new(struct{ _ byte })

// Bool is a boolean value.
type Bool struct{ Val bool }

// Null is the absence of a value.
type Null struct{}

// List is a space- or comma-separated sequence of values.
type List struct {
	Items []Value
	Comma bool
}

// SlashList is a literal slash join — a property-value `/` whose operands are
// evaluated but not divided, e.g. the 14px/1.5 in `font: 14px/1.5 Arial`.
type SlashList struct{ L, R Value }

func (s *SlashList) TypeName() string { return "literal" }
func (s *SlashList) String() string   { return s.CSS(true) }
func (s *SlashList) CSS(pretty bool) string {
	return s.L.CSS(pretty) + "/" + s.R.CSS(pretty)
}

// --- Number ---

func (n *Number) TypeName() string { return "unit" }
func (n *Number) String() string   { return n.CSS(true) }
func (n *Number) CSS(pretty bool) string {
	// Format first, so a value that only rounds to zero counts as zero below.
	s := formatNum(n.Num)
	if !pretty && s == "0" && n.Unit != "" && !zeroKeepUnits[strings.ToLower(n.Unit)] {
		return "0" // compressed zero lengths drop the unit, as in stylus
	}
	if !pretty {
		switch {
		case strings.HasPrefix(s, "0."):
			s = s[1:]
		case strings.HasPrefix(s, "-0."):
			s = "-" + s[2:]
		}
	}
	return s + n.Unit
}

// formatNum prints a number the way Stylus does: rounded to 15 decimal
// places, then in its shortest form (parseFloat(n.toFixed(15)) in Stylus's
// compiler). This hides binary floating-point noise from arithmetic, so
// 1rem * 1.8 prints 1.8rem rather than 1.7999999999999998rem.
//
// Stylus skips the rounding for a compressed number between -1 and 1, and
// would print .30000000000000004 for 0.1 + 0.2. go-styl rounds every
// number, since the noise is never intended.
func formatNum(f float64) string {
	if f == 0 {
		return "0" // also for -0
	}
	if f == math.Trunc(f) {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	rounded, err := strconv.ParseFloat(strconv.FormatFloat(f, 'f', 15, 64), 64)
	if err != nil {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	if rounded == 0 {
		rounded = 0 // a tiny negative rounds to -0; print it as 0
	}
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

// zeroKeepUnits are units that stay on a zero value even compressed: unlike
// lengths, 0% / 0s / 0deg / 0fr are not interchangeable with plain 0.
var zeroKeepUnits = map[string]bool{
	"%": true, "s": true, "ms": true, "deg": true, "rad": true, "grad": true,
	"turn": true, "fr": true, "dpi": true, "dpcm": true, "dppx": true,
	"hz": true, "khz": true, "x": true, "db": true,
}

// --- Color ---

func (c *Color) TypeName() string { return "color" }
func (c *Color) String() string   { return c.CSS(true) }
func (c *Color) CSS(pretty bool) string {
	if c.A >= 1 {
		// Use #rgb shorthand when each channel is a doubled nibble.
		if c.R>>4 == c.R&0xf && c.G>>4 == c.G&0xf && c.B>>4 == c.B&0xf {
			return fmt.Sprintf("#%x%x%x", c.R&0xf, c.G&0xf, c.B&0xf)
		}
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	// Three decimals, as in Stylus: one alpha step is 1/255.
	alpha := (&Number{Num: math.Round(c.A*1000) / 1000}).CSS(pretty)
	return fmt.Sprintf("rgba(%d,%d,%d,%s)", c.R, c.G, c.B, alpha)
}

// --- Str ---

func (s *Str) TypeName() string { return "string" }
func (s *Str) String() string   { return s.Val }
func (s *Str) CSS(pretty bool) string {
	if s.Quote == 0 {
		return s.Val
	}
	return QuoteText(s.Val, s.Quote)
}

// QuoteText puts quotes around a string's text so that the result is one CSS
// string. quote is the preferred mark, either ' or ".
//
// A literal can't contain its own quote unescaped, but computed text can:
// "it's" + "x" has ' as its quote and as part of its text. Stylus prints
// 'it'sx', which is broken CSS. Here the text decides, for quote = ':
//
//	text       printed      why
//	itsx       'itsx'       nothing to protect
//	it\'s      'it\'s'      the ' is already escaped
//	it's       "it's"       the other quote needs no escaping
//	it's "x"   'it\'s "x"'  both are in the text, so ' is escaped
//	ab\        'ab\\'       a lone last \ would escape the closing quote
//
// The last row comes from cutting a string inside an escape, as in
// substr('ab\2022', 0, 3). The backslash is doubled and not dropped, so that
// what prints is the text the value has: it has a backslash there, and length()
// counts it.
//
// Changing the quote comes before escaping because it leaves the text as it
// was written. The fix belongs here, where the value is printed, and not where
// strings are built: the value keeps its plain text, so length(), comparisons,
// unquote() and {…} interpolation never see an added backslash.
func QuoteText(text string, quote rune) string {
	// This comes first because no choice of quote helps a lone last backslash.
	// Backslashes pair up from the left, so the last one is alone exactly when
	// the run of them at the end is odd: `a\` is cut, `a\\` is a whole escape.
	if run := len(text) - len(strings.TrimRight(text, `\`)); run%2 == 1 {
		text += `\`
	}
	mark := string(quote)
	if !strings.Contains(text, mark) {
		return mark + text + mark // nearly every string
	}
	other := `"`
	if quote == '"' {
		other = `'`
	}

	// One pass finds which quotes are unescaped and builds the escaped form,
	// in case both are. Bytes are enough: a backslash or a quote is never part
	// of a multi-byte rune.
	var hasMark, hasOther bool
	var escaped strings.Builder
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '\\' && i+1 < len(text):
			// A backslash and what follows it are a pair, as in the lexer.
			escaped.WriteByte(c)
			i++
		case c == mark[0]:
			hasMark = true
			escaped.WriteByte('\\')
		case c == other[0]:
			hasOther = true
		}
		escaped.WriteByte(text[i])
	}
	switch {
	case !hasMark:
		return mark + text + mark
	case !hasOther:
		return other + text + other
	}
	return mark + escaped.String() + mark
}

// --- Ident ---

func (i *Ident) TypeName() string {
	if i.Kind != "" {
		return i.Kind
	}
	return "ident"
}
func (i *Ident) String() string         { return i.Name }
func (i *Ident) CSS(pretty bool) string { return i.Name }

// --- Bool ---

func (b *Bool) TypeName() string       { return "boolean" }
func (b *Bool) String() string         { return strconv.FormatBool(b.Val) }
func (b *Bool) CSS(pretty bool) string { return strconv.FormatBool(b.Val) }

// --- Null ---

func (Null) TypeName() string       { return "null" }
func (Null) String() string         { return "null" }
func (Null) CSS(pretty bool) string { return "" }

// --- List ---

func (l *List) TypeName() string { return "list" }
func (l *List) String() string   { return l.CSS(true) }
func (l *List) CSS(pretty bool) string {
	sep := " "
	if l.Comma {
		if pretty {
			sep = ", "
		} else {
			sep = ","
		}
	}
	parts := make([]string, len(l.Items))
	for i, it := range l.Items {
		parts[i] = it.CSS(pretty)
	}
	return strings.Join(parts, sep)
}
