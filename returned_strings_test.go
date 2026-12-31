package styl_test

import "testing"

// TestReturnedStrings covers the quotes on strings that built-ins compute: they
// print as 'text' whatever the arguments' quotes, and everything that only
// reads the text is unaffected. Rows marked "differs" are where go-styl and
// Stylus 0.64 disagree; the rest match it.
func TestReturnedStrings(t *testing.T) {
	runCompileCases(t, []compileCase{
		{"join", ".a\n  p join('-', a b)\n  q join(', ', 'a' \"b\")\n  r join('-', '')\n", ".a{p:'a-b';q:'a, b';r:''}"},
		{"type and unit", ".a\n  p type(1px)\n  q typeof(solid)\n  r unit(5px)\n  s unit(5)\n  t unit(5, 'px')\n", ".a{p:'unit';q:'ident';r:'px';s:'';t:5px}"},

		// The parts are what was split: strings, or words of a word.
		{"split a string", ".a\n  p split(',', 'a,b')\n  q split(',', \"a,b\")\n  r split(',', 'a,b')[1]\n", ".a{p:'a' 'b';q:'a' 'b';r:'b'}"},
		{"split a word", ".a\n  p split('-', a-b)\n  q type(split('-', a-b))\n", ".a{p:a b;q:'ident'}"},
		{"split unquoted text", ".a\n  p split(' ', unquote('a b'))\n  q split('-', s('%s-%s', a, b))\n", ".a{p:'a' 'b';q:'a' 'b'}"},
		{"split gives a space list", ".a\n  p list-separator(split(',', 'a,b'))\n", ".a{p:' '}"},

		// Without quotes on purpose: unquote() and s() are literals. An empty
		// list joins to nothing.
		{"unquote", ".a\n  p unquote(join(', ', a b))\n  q s('%s', a)\n", ".a{p:a, b;q:a}"},
		{"nothing to join", ".a\n  p 1px join('-', ()) 2px\n  q join('-', ()) ? 1 : 2\n", ".a{p:1px  2px;q:2}"},
		{"nothing to join, joined", ".a\n  p 'z' + join('-', ())\n", ".a{p:'z'}"}, // differs: 'znull'

		// The quotes carry through what is built from the string.
		{"built from one", ".a\n  p join('-', a b) + x\n  q substr(join('-', a b), 0, 1)\n  r s('%s', type(1px))\n", ".a{p:'a-bx';q:'a';r:'unit'}"},

		// Where only the text counts.
		{"comparisons", ".a\n  p join('-', a b) == 'a-b'\n  q unit(3px) == px\n  r b in split(',', 'a,b')\n", ".a{p:true;q:true;r:true}"},
		{"interpolation", ".{join('-', a b)}\n  p-{unit(1px)} 1\n  {join('-', m n)} 2\nfor n in split(' ', 'c d')\n  .{n}\n    x 1\n", ".a-b{p-px:1;m-n:2}.c{x:1}.d{x:1}"},
	})
}
