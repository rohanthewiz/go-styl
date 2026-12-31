package styl_test

import "testing"

// TestStringWithItsOwnQuote covers computed strings whose text contains the
// quote they would print with (N-075). They print with the other quote, or
// escaped when the text has both, so the output is always one CSS string.
// Stylus 0.64 prints broken CSS such as 'it'sx' for them.
func TestStringWithItsOwnQuote(t *testing.T) {
	const vars = "s = \"it's\"\nd = 'say \"hi\"'\n"
	runCompileCases(t, []compileCase{
		{"concatenation", vars + ".a\n  p s + 'x'\n  q 'x' + s\n  r d + 'x'\n", `.a{p:"it'sx";q:"xit's";r:'say "hi"x'}`},
		{"both quotes", vars + ".a\n  p s + d\n  q quote(s + d)\n", `.a{p:'it\'ssay "hi"';q:"it'ssay \"hi\""}`},
		{"join and split", vars + ".a\n  p join('-', s 'x')\n  q split(',', \"it's,x\")\n", `.a{p:"it's-x";q:"it's" 'x'}`},
		{"path functions", ".a\n  p basename(\"/a/it's.png\")\n  q dirname(\"/it's/b.png\")\n", `.a{p:"it's.png";q:"/it's"}`},
		{"replace and quote", vars + ".a\n  p replace('a', s, 'xay')\n  q quote(d)\n", `.a{p:"xit'sy";q:'say "hi"'}`},
		{"interpolated into a string", vars + ".a\n  p 'x {s} y'\n  q \"x {d} y\"\n", `.a{p:"x it's y";q:'x say "hi" y'}`},
		{"selector()", ".b[type='x']\n  p selector()\n", `.b[type='x']{p:".b[type='x']"}`},
		{"url", vars + ".a\n  p url(d)\n  q url(s + '.png')\n  r embedurl(d)\n", `.a{p:url('say "hi"');q:url("it's.png");r:url('say "hi"')}`},

		// An escaped quote is no problem, so the string stays as written.
		{"already escaped", ".a\n  p join('', 'it\\'s')\n  q 'it\\'s' + \" it's\"\n", `.a{p:'it\'s';q:"it\'s it's"}`},

		// Only the printed form changes. The text has no added backslash.
		{"the text is unchanged", vars + "b = s + d\n.a\n  p length(b)\n  q unquote(b)\n  r s + 'x' == \"it'sx\"\n", `.a{p:12;q:it'ssay "hi";r:true}`},
	})
}

// TestStringCutInsideAnEscape covers computed strings that end in half of an
// escape (N-076). Printed as is, the last backslash would escape the closing
// quote and the string would run on into the rest of the sheet, as in Stylus.
func TestStringCutInsideAnEscape(t *testing.T) {
	const vars = "s = substr('ab\\2022', 0, 3)\n"
	runCompileCases(t, []compileCase{
		{"substr and split", vars + ".a\n  p s\n  q split('2', 'a\\2')\n", `.a{p:'ab\\';q:'a\\' ''}`},
		{"both quote marks", vars + ".a\n  p quote(s)\n  q \"{s}\"\n  r 'x' + s\n", `.a{p:"ab\\";q:"ab\\";r:'xab\\'}`},
		{"url", vars + ".a\n  p url(s)\n  q embedurl(s)\n", `.a{p:url("ab\\");q:url("ab\\")}`},

		// A whole escape at the end needs nothing.
		{"escaped backslash", ".a\n  p 'ab\\\\'\n  q 'a' + 'b\\\\'\n", `.a{p:'ab\\';q:'ab\\'}`},

		// Only the printed form changes. More text after the cut completes the
		// escape again, which a doubled backslash in the text would prevent.
		{"the text is unchanged", vars + ".a\n  p length(s)\n  q unquote(s)\n  r s + '2022'\n", `.a{p:3;q:ab\;r:'ab\2022'}`},
	})
}
