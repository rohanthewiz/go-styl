package difftest

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/rohanthewiz/go-styl/internal/value"
)

// normalize maps formatting-only variations in the two compilers' compressed
// output onto one canonical form, so the differential test compares semantics.
// Every rewrite is applied identically to both outputs, so equality is
// preserved; keep the rules conservative — anything erased here is invisible
// to the test forever. Quoted string contents are left untouched.
//
// Rules (all outside quoted strings):
//   - newlines removed (stylus keeps one after @charset/@import even compressed)
//   - blanks: a run becomes one, and none are left after a comma or a colon
//     (stylus keeps `a, b` in selectors, and at-rule params held by a string)
//   - blanks in comments removed
//   - url() arguments quoted alike: url(a.png) → url("a.png")
//   - ";}" → "}"
//   - spaces around the > and ~ combinators removed (stylus keeps them)
//   - "!important" gets exactly one leading space
//   - decimals get a leading zero (.5 → 0.5)
//   - named colors → hex (stylus rewrites them in compressed mode)
//   - hex colors → lowercase 6/8-digit long form (#FfF → #ffffff)
func normalize(css string) string {
	css = reURL.ReplaceAllString(css, `url("$1$2$3")`)
	return mapOutsideStrings(strings.TrimSpace(css), func(s string) string {
		s = strings.ReplaceAll(s, "\n", "")
		s = reBlanks.ReplaceAllString(s, " ")
		s = strings.ReplaceAll(s, ", ", ",")
		s = strings.ReplaceAll(s, ": ", ":")
		s = strings.ReplaceAll(s, ";}", "}")
		s = strings.ReplaceAll(s, " > ", ">")
		s = strings.ReplaceAll(s, " ~ ", "~")
		s = collapseSiblingCombinator(s)
		s = reImportant.ReplaceAllString(s, " !important")
		s = reBareDecimal.ReplaceAllString(s, "${1}0.$2")
		s = reWord.ReplaceAllStringFunc(s, func(m string) string {
			c, ok := value.LookupNamedColor(m[1:])
			if !ok || c.A != 1 {
				return m
			}
			return fmt.Sprintf("%s#%02x%02x%02x", m[:1], c.R, c.G, c.B)
		})
		s = reHexColor.ReplaceAllStringFunc(s, longHex)
		return s
	})
}

var (
	reImportant = regexp.MustCompile(`\s*!important\b`)
	// A decimal with no integer part, in value position (after : , ( or space).
	reBareDecimal = regexp.MustCompile(`([:,( ])\.([0-9])`)
	// Hex tokens; longHex leaves lengths other than 3/4/6/8 alone. Also matches
	// all-hex-letter id selectors (#cafe) — mangled identically on both sides,
	// so comparisons still hold.
	reHexColor = regexp.MustCompile(`#[0-9a-fA-F]+\b`)
	// A word in value position (after : , ( or space), where it may name a
	// color — never after . or # where it would be a class/id selector.
	reWord   = regexp.MustCompile(`[:,( ][a-z]+\b`)
	reBlanks = regexp.MustCompile(` {2,}`)
	// A url() whose text needs no quotes, with or without them.
	reURL = regexp.MustCompile(`url\((?:"([^"'()\\]*)"|'([^"'()\\]*)'|([^"'()\\]*))\)`)
)

// collapseSiblingCombinator removes the spaces around a ' + ' outside any
// parentheses. At paren depth 0, + is the adjacent-sibling combinator (stylus
// keeps the spaces even compressed); inside parens it is arithmetic — think
// calc(100% + 10px) — where spacing is significant and must survive.
func collapseSiblingCombinator(s string) string {
	var out strings.Builder
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ' ':
			if depth == 0 && i+2 < len(s) && s[i+1] == '+' && s[i+2] == ' ' {
				out.WriteByte('+')
				i += 2
				continue
			}
		}
		out.WriteByte(s[i])
	}
	return out.String()
}

// longHex canonicalizes a #rgb/#rgba/#rrggbb/#rrggbbaa token to lowercase long
// form; other lengths pass through unchanged.
func longHex(tok string) string {
	tok = strings.ToLower(tok)
	digits := tok[1:]
	switch len(digits) {
	case 3, 4:
		var b strings.Builder
		b.WriteByte('#')
		for i := 0; i < len(digits); i++ {
			b.WriteByte(digits[i])
			b.WriteByte(digits[i])
		}
		return b.String()
	case 6, 8:
		return tok
	}
	return tok
}

// mapOutsideStrings applies f to the chunks of css that are not inside single-
// or double-quoted strings, leaving quoted contents (and their quotes) as-is.
// Comments aren't given to f either, and lose their blanks.
func mapOutsideStrings(css string, f func(string) string) string {
	var out strings.Builder
	chunkStart := 0
	for i := 0; i < len(css); i++ {
		q := css[i]
		if strings.HasPrefix(css[i:], "/*") {
			end := len(css)
			if n := strings.Index(css[i+2:], "*/"); n >= 0 {
				end = i + 2 + n + 2
			}
			out.WriteString(f(css[chunkStart:i]))
			out.WriteString(strings.Join(strings.Fields(css[i:end]), ""))
			chunkStart = end
			i = end - 1
			continue
		}
		if q != '"' && q != '\'' {
			continue
		}
		out.WriteString(f(css[chunkStart:i]))
		j := i + 1
		for j < len(css) && css[j] != q {
			if css[j] == '\\' {
				j++
			}
			j++
		}
		if j < len(css) {
			j++ // include the closing quote
		}
		out.WriteString(css[i:j])
		chunkStart = j
		i = j - 1
	}
	out.WriteString(f(css[chunkStart:]))
	return out.String()
}

func TestNormalize(t *testing.T) {
	cases := []struct{ a, b string }{
		{`a{color:white}`, `a{color:#fff}`},
		{`a{color:#fff !important}`, "a{color:white!important}"},
		{`@charset "utf-8";` + "\n" + `a{b:c}`, `@charset "utf-8";a{b:c}`},
		{`nav > .brand{x:y}`, `nav>.brand{x:y}`},
		{`a{c:rgba(0,0,0,.5)}`, `a{c:rgba(0,0,0,0.5)}`},
		{`a{m:0 .25em}`, `a{m:0 0.25em}`},
		{`a{b:c;}`, `a{b:c}`},
		{`a{c:#ABC}`, `a{c:#aabbcc}`},
		{`nav + .sidebar{x:y}`, `nav+.sidebar{x:y}`},
		{`a{c:rebeccapurple}`, `a{c:#663399}`},
		{`a, b{c:d,  e}`, `a,b{c:d,e}`},
		{`@media (min-width: 1px){a{b:c}}`, `@media (min-width:1px){a{b:c}}`},
		{`a{b:url(x.png),url('y.png')}`, `a{b:url("x.png"),url("y.png")}`},
		{"/*\n * it's */a{b:c}", "/* * it's*/a{b:c}"},
	}
	for _, c := range cases {
		if na, nb := normalize(c.a), normalize(c.b); na != nb {
			t.Errorf("normalize(%q)=%q but normalize(%q)=%q — want equal", c.a, na, c.b, nb)
		}
	}
	// Quoted contents must survive untouched.
	in := `a{content:"white > .5\"x"}`
	if got := normalize(in); got != in {
		t.Errorf("quoted content changed: %q -> %q", in, got)
	}
	// Arithmetic + inside parens must keep its spaces.
	in = `a{width:calc(100% + 10px)}`
	if got := normalize(in); got != in {
		t.Errorf("calc + collapsed: %q -> %q", in, got)
	}
	// Only whole words name colors.
	if got := normalize(`a{c:whitewash}`); got != `a{c:whitewash}` {
		t.Errorf("whitewash mangled: %q", got)
	}
	// Quotes that a url() needs are not dropped or changed.
	in = `a{b:url('a(1).png')}`
	if got := normalize(in); got != in {
		t.Errorf("url changed: %q -> %q", in, got)
	}
}
