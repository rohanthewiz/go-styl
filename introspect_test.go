package styl_test

import "testing"

// TestIntrospection: the variables a function or mixin has besides
// `arguments`. All rows match Stylus 0.64 unless marked "differs".
func TestIntrospection(t *testing.T) {
	runCompileCases(t, []compileCase{
		{"mixin", "m()\n  if mixin == 'root'\n    .r\n      p 1\n  else if mixin\n    p mixin\n  else\n    'none'\nm()\n.a\n  m()\n  q m()\n", ".r{p:1}.a{p:'block';q:'none'}"},
		{"called-from", "f()\n  called-from\ng()\n  f()\nh()\n  return g()\n.a\n  p f() == ()\n  q g()\n  r h()\n  s h()[0]\n", ".a{p:true;q:g;r:g h;s:g}"},
		{"current-property in a function", "f()\n  current-property[0]\n.a\n  width f()\n", ".a{width:'width'}"},
		{"its value", "f()\n  current-property[1]\n.a\n  p a f() b\n", ".a{p:a a __CALL__ b b}"},
		{"in a mixin called as a property", "pad(n)\n  {current-property[0]}-left n\n.a\n  pad 1px\n", ".a{pad-left:1px}"},
		{"passed through a mixin", "outer(n)\n  inner()\ninner()\n  p current-property\n.a\n  outer 5\n", ".a{p:'outer' 5}"},
		{"two functions in one value", "f()\n  current-property\n  1\ng()\n  length(current-property)\n.a\n  p f() g()\n", ".a{p:1 2}"},
		{"none", "m()\n  p current-property == null\nf()\n  current-property ? 1 : 2\nx = f()\n.a\n  q x\n", ".a{q:2}"},
		{"adding a vendor version", "grad(a)\n  add-property(current-property[0], s('-moz-grad(%s)', a))\n  s('grad(%s)', a)\n.a\n  background grad(red)\n", ".a{background:-moz-grad(red);background:grad(red)}"},
		{"!important handed on", "m()\n  push(arguments, !important)\n  box-shadow arguments\n.a\n  m(1px)\n", ".a{box-shadow:1px !important}"},
		{"plain words outside a body", ".a\n  p mixin called-from\n", ".a{p:mixin called-from}"},
		{"a parameter hides them", "m(mixin)\n  p mixin\n.a\n  m(5)\n", ".a{p:5}"},
	})
}
