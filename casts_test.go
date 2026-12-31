package styl_test

import "testing"

// TestOperatorsAndCasts covers small expression syntax from the upstream suite
// (N-072). All rows match Stylus 0.64 unless marked "differs".
func TestOperatorsAndCasts(t *testing.T) {
	runCompileCases(t, []compileCase{
		{"units after parentheses (differs: `(n) % 3` is a modulo)", "n = 5\n.a\n  b (n)px (n * 2)% 1\n  c (n) em\n  d -(n)px\n  e (n) % 3\n", `.a{b:5px 10% 1;c:5em;d:-5px;e:2}`},
		{"unicode ranges", "@font-face\n  unicode-range U+0025-00FF, U+4??\n", `@font-face{unicode-range:U+0025-00FF,U+4??}`},
		{":= and short hex colors", "x := 1\nx := 2\n.a\n  b x\n  c #e #1a\n", `.a{b:1;c:#eee #1a1a1a}`},
		{"missing keys and colors as hsl()", ".a\n  b (1 2)[\"k\"] == null\n  c red + hsl(120, 0%, 0%)\n  d ()[]\n", `.a{b:true;c:#0f0;d:}`},
		{"assignment to a key in a value", "o = {}\n.a\n  b o.k = 5px\n  c o.k\n", `.a{b:5px;c:5px}`},
		{"a mixin with a value", "f(n)\n  color red\n  n + 1\n.a\n  b f(1)\n", `.a{b:2}`},
		{"adding hsl() colors", ".a\n  a red + hsl(120, 0%, 0%)\n  b red + hsl(20, 0, 10)\n  c hsl(10, 50%, 50%) - hsl(10, 10, 10)\n  d blue - hsl(#333)\n  e type(hsl(1,2,3)) hsl(1,2,3) == hsl(1,2,3)\n", `.a{a:#0f0;b:#f73;c:#8f3d3e;d:#009;e:'hsla' true}`},
	})
}
