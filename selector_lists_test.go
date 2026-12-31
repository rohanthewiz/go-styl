package styl_test

import "testing"

// TestSelectorLines covers selectors that come out of interpolation or stand on
// lines of their own (N-072). All rows match Stylus 0.64.
func TestSelectorLines(t *testing.T) {
	runCompileCases(t, []compileCase{
		{"interpolated list", ".a, .b\n  {\".x, .y\"}\n    top 0\n", `.a .x,.b .x,.a .y,.b .y{top:0}`},
		{"interpolated list from the root", ".a\n  /{\".x, .y\"}\n    top 0\n", `.x,.y{top:0}`},
		{"a class inside a stacked line", "body\n  form .c\n  &:hover\n    top 0\n", `body form .c,body:hover{top:0}`},
		{"stacked parent references", ".t\n  div&\n  p&\n    top 0\n", `div.t,p.t{top:0}`},
		{"an escaped comma in a string", "[a='\\,']\n  top 0\n.b\n  @extend [a=',']\n", `[a=','],.b{top:0}`},
		{"a type selector over a comment", "body\n  // color red\n.a\n  top 0\n", `.a{top:0}`},
	})
}
