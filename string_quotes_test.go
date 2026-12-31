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

// TestInterpolatedIntoQuotedCSS covers `{…}` between quotes in text that isn't
// an expression: selectors, at-rule preludes, calc() and url() (N-077). The
// value may hold the author's quote, or end in half of an escape, and the
// result must still be one CSS string. Stylus doesn't interpolate there.
func TestInterpolatedIntoQuotedCSS(t *testing.T) {
	const vars = "s = \"it's\"\nd = 'say \"hi\"'\nc = substr('ab\\2022', 0, 3)\nx = foo\n"
	runCompileCases(t, []compileCase{
		{"attribute, single quotes", vars + ".c[a='{s}']\n  top 0\n", `.c[a="it's"]{top:0}`},
		{"attribute, double quotes", vars + ".c[a=\"{d}\"]\n  top 0\n", `.c[a='say "hi"']{top:0}`},
		{"both quotes", vars + ".c[a='{s} {d}']\n  top 0\n", `.c[a='it\'s say "hi"']{top:0}`},
		{"cut inside an escape", vars + ".c[a='{c}']\n  top 0\n", `.c[a='ab\\']{top:0}`},
		{"escape completed by the text after it", vars + ".c[a='{c}2022']\n  top 0\n", `.c[a='ab\2022']{top:0}`},
		{"several strings", vars + ".c[a='{s}'][b=\"{x}\"] > [e=\"{d}\"]\n  top 0\n", `.c[a="it's"][b="foo"] > [e='say "hi"']{top:0}`},
		{"in :not()", vars + ".c:not([a='{s}'])\n  top 0\n", `.c:not([a="it's"]){top:0}`},

		// The new quotes must hold for whatever reads the selector next.
		{"comma in the value", vars + "k = s + ' \"a, .b\"'\n.c[a='{k}'], .d\n  top 0\n", `.c[a='it\'s "a, .b"'],.d{top:0}`},
		{"nested", vars + ".p\n  .c[a='{s}']\n    top 0\n    &:hover\n      top 1\n", `.p .c[a="it's"]{top:0}.p .c[a="it's"]:hover{top:1}`},
		{"extend", vars + ".c[a=\"it's\"]\n  top 0\n.z\n  @extend .c[a='{s}']\n", `.c[a="it's"],.z{top:0}`},

		{"supports", vars + "@supports (content: '{s}')\n  .a\n    top 0\n", `@supports (content:"it's"){.a{top:0}}`},
		{"media", vars + "@media screen and (y: '{s}')\n  .a\n    top 0\n", `@media screen and (y:"it's"){.a{top:0}}`},
		{"calc and url", vars + ".a\n  top calc('{s}')\n  left url('{s}.png')\n  right url(\"{d}.png\")\n", `.a{top:calc("it's");left:url("it's.png");right:url('say "hi".png')}`},

		// Nothing else changes.
		{"quotes as written", vars + ".c[a='{x}'][b=\"{x}\"]\n  top 0\n", `.c[a='foo'][b="foo"]{top:0}`},
		{"escaped by the author", vars + ".c[a='it\\'s {x}'][b='\\\\']\n  top 0\n", `.c[a='it\'s foo'][b='\\']{top:0}`},
		{"value brings its own quotes", vars + "q = '\"it\"'\n.c[a={q}][b='{x}']\n  top 0\n", `.c[a="it"][b='foo']{top:0}`},
		{"escaped quote outside a string", vars + ".it\\'s-{x}[a='{s}']\n  top 0\n", `.it\'s-foo[a="it's"]{top:0}`},
		{"lone brace in a string", vars + ".c[a='{']\n  top 0\n", `.c[a='{']{top:0}`},
		{"no group after a lone brace", vars + ".c[a='{'][b='{x}']\n  top 0\n", `.c[a='{'][b='{x}']{top:0}`},
		{"lone brace after a group", vars + ".c[a='{s}{']\n  top 0\n", `.c[a="it's{"]{top:0}`},
	})
}

// TestEscapedBrace: `\{` is a brace and no interpolation, wherever a group can be
// (N-082). It stays as written, which is what Stylus prints inside quotes. Outside
// them Stylus drops the backslash and prints a broken selector.
func TestEscapedBrace(t *testing.T) {
	const vars = "x = foo\n"
	runCompileCases(t, []compileCase{
		{"attribute", vars + "[a='\\{x}']\n  top 0\n", `[a='\{x}']{top:0}`},
		{"next to a group", vars + "[a='{x}\\{x}{x}']\n  top 0\n", `[a='foo\{x}foo']{top:0}`},
		{"after an escaped backslash", vars + "[a='\\\\{x}']\n  top 0\n", `[a='\\foo']{top:0}`},
		{"class", vars + ".a-\\{x\\}\n  top 0\n  &-{x}\n    top 1\n", `.a-\{x\}{top:0}.a-\{x\}-foo{top:1}`},
		{"class, with braces", vars + ".a-\\{x\\} { top: 0 }\n", `.a-\{x\}{top:0}`},
		{"extend", vars + ".b[a='\\{x}']\n  top 0\n.c\n  @extend .b[a='\\{x}']\n", `.b[a='\{x}'],.c{top:0}`},
		{"media", vars + "@media (a: '\\{x}')\n  .a\n    top 0\n", `@media (a:'\{x}'){.a{top:0}}`},
		{"supports", vars + "@supports (content: '\\{x}')\n  .a\n    top 0\n", `@supports (content:'\{x}'){.a{top:0}}`},
		{"other at-rule", vars + "@foo '\\{x}'\n", `@foo '\{x}';`},
		{"calc", vars + ".a\n  width calc(1px + '\\{x}')\n", `.a{width:calc(1px + '\{x}')}`},
		{"url", vars + ".a\n  top url('a\\{x}.png')\n", `.a{top:url('a\{x}.png')}`},
		{"string", vars + ".a\n  content '\\{x}'\n", `.a{content:'\{x}'}`},
	})
}
