package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// TestComputedWords covers the words that substr(), replace(), slice() and
// split() make of a word (N-074): they are words, as in Stylus, but not names an
// author could have misspelled. Rows marked "differs" are where go-styl and
// Stylus 0.64 disagree; the rest match it.
func TestComputedWords(t *testing.T) {
	const vars = "w = substr(abc, 1)\nr = replace('x', 'y', x-b)\nred1 = substr(xred, 1)\n"
	runCompileCases(t, []compileCase{
		// The result is what the argument was.
		{"a word gives a word", vars + ".a\n  p w r\n  q type(w)\n  s type(r)\n  t split('-', r)\n", ".a{p:bc y-b;q:'ident';s:'ident';t:y b}"},
		{"a string gives a string", ".a\n  p substr('abc', 1) replace('a', 'b', \"abc\")\n  q type(substr('abc', 1))\n", ".a{p:'bc' \"bbc\";q:'string'}"},
		{"unquoted text gives a string", ".a\n  p substr(unquote('abc'), 1)\n  q type(replace('a', 'b', unquote('abc')))\n", ".a{p:bc;q:'string'}"},
		{"only the text replaced in counts", ".a\n  p type(replace(a, b, 'abc')) type(replace('a', 'b', abc))\n", ".a{p:'string' 'ident'}"},
		// differs: Stylus accepts neither a number nor a call.
		{"other values", ".a\n  p substr(10px, 0, 2) replace('a', 'b', foo(a))\n  q type(substr(10px, 0, 2)) type(replace('a', 'b', foo(a)))\n", ".a{p:10 foo(b);q:'string' 'string'}"},
		{"length counts items", vars + ".a\n  p length(w) length(abc) length(substr('abc', 1))\n", ".a{p:1 1 2}"},

		// A misspelled name can't be joined to a number (TestOperands); these can.
		{"word + number", vars + ".a\n  p w + 10px\n  q r + 1 + z + 2\n  s slice(abc, 1) + 10px\n  t split('-', a-b)[0] + 10px\n", ".a{p:bc10px;q:y-b1z2;s:bc10px;t:a10px}"},
		{"word + text", vars + ".a\n  p w + 'x'\n  q w + x\n  s 'x' + w\n  t x + w\n", ".a{p:bcx;q:bcx;s:'xbc';t:xbc}"},
		{"word + anything else", vars + ".a\n  p w + #fff\n  q w + null\n", ".a{p:bc#fff;q:bcnull}"}, // differs: errors

		// One that spells a color is a color.
		{"a color's name", vars + ".a\n  p type(red1) red1 + 5\n  q darken(red1, 10%)\n  s red1 == red\n  t red1 == 'red'\n", ".a{p:'rgba' #ff0505;q:#e60000;s:true;t:false}"},
		{"a color's name + text", vars + ".a\n  p red1 + -dark\n  q red1 + '-dark'\n", ".a{p:red-dark;q:red-dark}"}, // differs: errors

		// differs: an empty word is true in Stylus, which makes a default
		// impossible and the recursion below endless.
		{"an empty word is false", ".a\n  p substr(abc, 3) or z\n  q replace('abc', '', abc) ? 1 : 2\n  s slice(abc, 3) ? 1 : 2\n", ".a{p:z;q:2;s:2}"},
		{"walking a word", "f(v)\n  if v\n    return substr(v, 0, 1) f(substr(v, 1))\n  return end\n.a\n  p f(abc)\n", ".a{p:a b c end}"},

		// Built-ins that want text take a word.
		{"convert", ".a\n  p convert(substr(x10px, 1)) + 5\n  q convert(slice(x10px, 1)) + 5\n", ".a{p:15px;q:15px}"},
		{"selector", vars + ".a\n  p selector(w)\n  q selector(w, 'b')\n  s selector(x w)\n", ".a{p:'bc';q:'.a bc b';s:'.a x bc'}"},
		{"json", ".a\n  p json(substr(xnone, 1) + '.json', {hash: true, optional: true}) or z\n", ".a{p:z}"},
		// differs: Stylus has no uppercase() and prints the call.
		{"uppercase and lowercase", vars + ".a\n  p uppercase(substr(abc, 0, 1)) + w\n  q lowercase(ABC) uppercase('a')\n  s type(uppercase(w))\n", ".a{p:Abc;q:abc 'A';s:'ident'}"},
		// differs: Stylus compares the 5 and gives 5px.
		{"max", ".a\n  p max(substr(x5px, 1), 3px)\n", ".a{p:max(5px,3px)}"},
		// As a key, it finds nothing in a list; an uncomputed word is an error.
		{"index", vars + "o = {bc: 1}\n.a\n  p o[w]\n  q (1 2)[w]\n", ".a{p:1;q:}"},
	})

	for expr, want := range map[string]string{
		// A name that the author wrote is still checked.
		"gpa + 10px":     `cannot apply "+" to ident and unit`,
		"(1 2)[gpa]":     "list index must be a number, got ident",
		"max(gpa, 3px)":  "must be a number, got ident",
		"uppercase(5px)": "must be a string, got unit",
		// A call is text for the browser, where case matters: var(--x).
		"uppercase(var(--x))": "must be a string, got ident",
		// As in Stylus: a word isn't read as a number, convert() does that.
		"5 + substr(x10px, 1)": `cannot apply "+" to unit and ident`,
	} {
		if _, err := styl.Compile(".a\n  p "+expr+"\n", styl.Options{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", expr, err, want)
		}
	}
}
