package styl_test

import "testing"

// TestUpstreamBuiltins covers built-ins and calls from the upstream suite (N-072).
// All rows match Stylus 0.64 unless marked "differs".
func TestUpstreamBuiltins(t *testing.T) {
	runCompileCases(t, []compileCase{
		{"unshift order", "n = 4 5\nunshift(n, 3, 2)\n.a\n  b n\n", `.a{b:2 3 4 5}`},
		{"push into a key", "o = {k: ()}\npush(o.k, 1, 2)\n.a\n  b o.k\n", `.a{b:1 2}`},
		{"a list as the only argument", "m()\n  for x in arguments\n    y x\n.a\n  m(1 2 3)\n", `.a{y:1;y:2;y:3}`},
		{"a mixin called by an interpolated name", "top-pad()\n  top 1px\n.a\n  {\"top\"}-pad 5px\n", `.a{top:1px}`},
		{"a list as a property name", ".a\n  for p in (top 1px) (left 2px)\n    {p}: p[1]\n", `.a{top:1px;left:2px}`},
		{"selector-exists() and a placeholder", "$p\n  a\n    top 0\n.x\n  if selector-exists(\"$p a\")\n    top 1px\n", `.x{top:1px}`},
		{"prefixed calc(), match() and vendors", ".a\n  w -webkit-calc(100% - 20px)\n  m match(\"(b)(x)?\", \"abc\") match(\"B\", \"abab\", \"gi\")\n  v vendors\n", `.a{w:-webkit-calc(100% - 20px);m:'b' 'b'  'b' 'b';v:moz webkit o ms official}`},
		{"selector() in a block run later (differs: Stylus prints nothing here)", "q = ()\nlate()\n  push(q, block)\n.a\n  +late()\n    {selector()}\n      top 0\n@media print\n  {q[0]}\n", `@media print{.a{top:0}}`},
		{"+cache()", "size(w)\n  +cache(w)\n    width w\n    b\n      top w\n.a\n  size(1px)\n.b\n  size(1px)\n.c\n  size(2px)\n", `.a,.b{width:1px}.a b,.b b{top:1px}.c{width:2px}.c b{top:2px}`},
		{"a null at the end", "p(a, b = null)\n  margin a b\n.a\n  p(5px)\n", `.a{margin:5px}`},
	})
}
