package styl_test

import "testing"

// TestLoneInterpolationInBraces covers `{…}` that blanks set apart in brace
// syntax, where it could be a block (N-072). All rows match Stylus 0.64.
func TestLoneInterpolationInBraces(t *testing.T) {
	runCompileCases(t, []compileCase{
		{"selectors", "{a} {b} {\n  c: d;\n}\n", `a b{c:d}`},
		{"alone on its line", ".x {\n  y: z;\n}\nfor i in 1 2\n  {i * 10 + \"%\"}\n    top i\n", `.x{y:z}10%{top:1}20%{top:2}`},
		{"a function on one line", "big(n){ n > 10 }\n.a\n  b big(5) big(50)\n", `.a{b:false true}`},
		{"a string in a selector", ".x { y: z }\nbody {\"form\"} li {\n  top: 0;\n}\n", `.x{y:z}body form li{top:0}`},
		{"a colon in a string is no brace syntax", ".a\n  &{\", /x::y\"}\n    top 0\n", `.a,x::y{top:0}`},
	})
}
