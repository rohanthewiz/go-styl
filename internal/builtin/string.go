package builtin

import (
	"fmt"
	"path"
	"strings"

	"github.com/rohanthewiz/go-styl/internal/value"
)

func init() {
	register("unquote(string)", unquote)
	register("quote(str)", quote)
	register("s(fmt, args...)", sprintf)
	register("uppercase(str)", caseFn("uppercase", strings.ToUpper))
	register("lowercase(str)", caseFn("lowercase", strings.ToLower))
	register("substr(val, start, length?)", substr)
	register("replace(pattern, replacement, val)", replace)
	register("split(delim, val)", split)
	register("basename(p, ext?)", basename)
	register("dirname(p)", dirname)
	register("extname(p)", extname)
	register("pathjoin(parts...)", pathjoin)
	register("slice(val, start, end?)", slice)
}

// strVal returns the textual content of a value (a Str's raw text, or any value's
// CSS form).
func strVal(v value.Value) string {
	if s, ok := v.(*value.Str); ok {
		return s.Val
	}
	return v.CSS(true)
}

// plainWord returns v as a bare word. The text of a CSS call, foo(a), is an
// Ident too, but it isn't a word: Stylus rejects a call where these functions
// want text, and go-styl handles it as unquoted text.
func plainWord(v value.Value) (*value.Ident, bool) {
	id, ok := v.(*value.Ident)
	return id, ok && !strings.Contains(id.Name, "(")
}

// sameKind returns text computed from v as the kind of value v is, as in
// Stylus: a word gives a word, a string gives a string with its quotes, and
// anything else gives unquoted text. The two unquoted forms print alike, but
// type() tells them apart, and so does split(), whose parts are what it split.
func sameKind(v value.Value, text string) value.Value {
	if _, ok := plainWord(v); ok {
		return computedWord(text)
	}
	return &value.Str{Val: text, Quote: quoteOf(v)}
}

// computedWord is a word that a built-in made (see value.Ident.Computed).
func computedWord(text string) *value.Ident {
	return &value.Ident{Name: text, Computed: true}
}

func unquote(args []value.Value) (value.Value, error) {
	if err := wantArgs("unquote", args, 1); err != nil {
		return nil, err
	}
	return &value.Str{Val: strVal(args[0]), Quote: 0}, nil
}

func quote(args []value.Value) (value.Value, error) {
	if err := wantArgs("quote", args, 1); err != nil {
		return nil, err
	}
	return &value.Str{Val: strVal(args[0]), Quote: '"'}, nil
}

// sprintf implements Stylus's s() (and the string `%` operator, which calls
// it): placeholders are filled from the remaining arguments in order. %s
// takes an argument's CSS form, strings keeping their quotes; %d takes a
// number's bare value, unit dropped (`%d` of 3px is 3). A placeholder with no
// argument left becomes empty (Stylus fills it with null). `%%` is not an
// escape in Stylus and stays as is.
func sprintf(args []value.Value) (value.Value, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("s() expects at least 1 argument")
	}
	format := strVal(args[0])
	rest := args[1:]
	var b strings.Builder
	ai := 0
	for i := 0; i < len(format); i++ {
		if format[i] == '%' && i+1 < len(format) && (format[i+1] == 's' || format[i+1] == 'd') {
			if ai < len(rest) {
				arg := rest[ai]
				ai++
				if format[i+1] == 'd' {
					n, ok := arg.(*value.Number)
					if !ok {
						return nil, fmt.Errorf("%%d requires a unit, got %s", arg.TypeName())
					}
					arg = &value.Number{Num: n.Num}
				}
				b.WriteString(arg.CSS(true))
			}
			i++
			continue
		}
		b.WriteByte(format[i])
	}
	return &value.Str{Val: b.String(), Quote: 0}, nil
}

// caseFn makes uppercase() and lowercase(), which Stylus doesn't have. They take
// a word as well as a string, so that the parts of a word can be capitalized:
// uppercase(substr(w, 0, 1)) + substr(w, 1).
func caseFn(fn string, f func(string) string) Func {
	return func(args []value.Value) (value.Value, error) {
		if err := wantArgs(fn, args, 1); err != nil {
			return nil, err
		}
		_, isStr := args[0].(*value.Str)
		_, isWord := plainWord(args[0])
		if !isStr && !isWord {
			return nil, fmt.Errorf("%s() argument must be a string, got %s", fn, args[0].TypeName())
		}
		return sameKind(args[0], f(strVal(args[0]))), nil
	}
}

// substr(val, start, [length]) returns a substring (runes), Stylus-style. Part of
// a word is a word.
func substr(args []value.Value) (value.Value, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, fmt.Errorf("substr() expects 2 or 3 arguments, got %d", len(args))
	}
	runes := []rune(strVal(args[0]))
	startN, err := argNum("substr", args, 1)
	if err != nil {
		return nil, err
	}
	start := int(startN.Num)
	if start < 0 {
		start += len(runes)
	}
	if start < 0 {
		start = 0
	}
	if start > len(runes) {
		start = len(runes)
	}
	end := len(runes)
	if len(args) == 3 {
		lenN, err := argNum("substr", args, 2)
		if err != nil {
			return nil, err
		}
		end = start + int(lenN.Num)
		if end > len(runes) {
			end = len(runes)
		}
		if end < start {
			end = start
		}
	}
	return sameKind(args[0], string(runes[start:end])), nil
}

// maxReplaced bounds the text that one replace() puts in.
const maxReplaced = 64 << 20

// replace(pattern, replacement, val) replaces every occurrence of pattern in
// val. The result is what val was, whatever the other two are: a word stays a
// word.
func replace(args []value.Value) (value.Value, error) {
	if err := wantArgs("replace", args, 3); err != nil {
		return nil, err
	}
	s := strVal(args[2])
	old := strVal(args[0])
	with := strVal(args[1])
	// A long text in many places can be more than fits in memory, and it is made
	// in one step, before a Sandbox can look at the result.
	if n := strings.Count(s, old); len(with) > 0 && n > maxReplaced/len(with) {
		return nil, fmt.Errorf("replace() would put in more than %d bytes", maxReplaced)
	}
	return sameKind(args[2], strings.ReplaceAll(s, old, with)), nil
}

// split(delim, val) cuts val at each delim into a space list, as in Stylus. The
// parts are what val was: a word gives bare words, and any other text, including
// an unquoted string (unquote(), s()), gives quoted strings:
//
//	split('-', a-b)    a b
//	split('-', 'a-b')  'a' 'b'
func split(args []value.Value) (value.Value, error) {
	if err := wantArgs("split", args, 2); err != nil {
		return nil, err
	}
	delim := strVal(args[0])
	parts := strings.Split(strVal(args[1]), delim)
	_, isWord := args[1].(*value.Ident)
	items := make([]value.Value, len(parts))
	for i, p := range parts {
		if isWord {
			items[i] = computedWord(p)
		} else {
			items[i] = quoted(p)
		}
	}
	return &value.List{Items: items}, nil
}

// quoted returns text that a built-in computed as a string value. Stylus gives
// every string node it creates single quotes, whatever quotes the arguments
// had, so the result prints as 'text', and so does what `+` appends to it.
// Comparisons and {…} interpolation use the text alone. Results that Stylus
// makes a Literal, unquote() and s(), have no quotes and don't go through here.
func quoted(s string) value.Value { return &value.Str{Val: s, Quote: '\''} }

func quoteOf(v value.Value) rune {
	if s, ok := v.(*value.Str); ok {
		return s.Quote
	}
	return 0
}

// The path functions work on slash-separated paths (URLs and asset paths
// in a stylesheet) and return single-quoted strings, as Stylus does.

// basename(path, [ext]) is the last path element, without ext when it ends
// the name: basename("a/b/c.png", ".png") is 'c'.
func basename(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, fmt.Errorf("basename() expects 1 or 2 arguments, got %d", len(args))
	}
	base := path.Base(strVal(args[0]))
	if len(args) == 2 {
		base = strings.TrimSuffix(base, strVal(args[1]))
	}
	return quoted(base), nil
}

// dirname(path) is everything before the last element: 'a/b'.
func dirname(args []value.Value) (value.Value, error) {
	if err := wantArgs("dirname", args, 1); err != nil {
		return nil, err
	}
	return quoted(path.Dir(strVal(args[0]))), nil
}

// extname(path) is the extension, dot included: '.png'.
func extname(args []value.Value) (value.Value, error) {
	if err := wantArgs("extname", args, 1); err != nil {
		return nil, err
	}
	return quoted(path.Ext(strVal(args[0]))), nil
}

// pathjoin(parts...) joins and cleans path parts: 'a/b/c.png'.
func pathjoin(args []value.Value) (value.Value, error) {
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = strVal(a)
	}
	return quoted(path.Join(parts...)), nil
}

// slice(val, start, [end]) is the part of a list or a text from start up to but
// not including end; negative positions count from the end, as in JavaScript.
func slice(args []value.Value) (value.Value, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, fmt.Errorf("slice() expects 2 or 3 arguments, got %d", len(args))
	}
	list, isList := args[0].(*value.List)
	runes := []rune(strVal(args[0]))
	n := len(runes)
	if isList {
		n = len(list.Items)
	}
	bound := func(i int) (int, error) {
		num, err := argNum("slice", args, i)
		if err != nil {
			return 0, err
		}
		at := int(num.Num)
		if at < 0 {
			at += n
		}
		return min(max(at, 0), n), nil
	}
	start, err := bound(1)
	if err != nil {
		return nil, err
	}
	end := n
	if len(args) == 3 {
		if end, err = bound(2); err != nil {
			return nil, err
		}
	}
	end = max(end, start)
	if isList {
		return &value.List{Items: list.Items[start:end:end], Comma: list.Comma}, nil
	}
	if _, isStr := args[0].(*value.Str); isStr {
		return &value.Str{Val: string(runes[start:end]), Quote: quoteOf(args[0])}, nil
	}
	return computedWord(string(runes[start:end])), nil
}
