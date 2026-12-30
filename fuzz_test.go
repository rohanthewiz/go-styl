package styl

import (
	"os"
	"path/filepath"
	"testing"
)

// FuzzCompile asserts the compiler never panics on arbitrary input: any source
// must either compile or return an error. Run with:
//
//	go test -fuzz=FuzzCompile -fuzztime=60s
func FuzzCompile(f *testing.F) {
	// Seed with every example and testdata stylesheet plus targeted snippets
	// covering both syntaxes and the trickier constructs.
	for _, dir := range []string{"examples", filepath.Join("examples", "imports"), "testdata"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if filepath.Ext(e.Name()) != ".styl" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err == nil {
				f.Add(string(data))
			}
		}
	}
	for _, s := range []string{
		"a\n  b: c\n",
		"f()\n  p mixin called-from\n  current-property\ng()\n  q current-property[1] !important\n  f()\n.a\n  r f() g()\n  g f()\n",
		"/*! x */\n.a /* b */\n  /* c\n d */\n  e f /*! g */, h\n  /* i */\n  .j\n    // k\n  .l\n    m n /* o */\n/* p */\n@media q\n  /* r */\n",
		".a, .b\n  &-c\n    ../ .d, ^[0]:e &, ~/ f, /g, ^[-1..1]\n      h i\n      ^[1]\n        j k\n",
		"l = ()\nl[2] = 1\nl[0..1] = l\n.a{*b:c\\9;d:e \\, f}\n.g{}\n@css { h{i:j} }\nm(n,\n  o)\n  p:\n    q \\\n    r = s\n",
		"f = @(a, b = 1) {\n  a + b\n}\ng(h, x)\n  h(x, b: 2)\n.a\n  w g(f, 1) g(@(y){ return y }, 2)\n  g(x: 1, h: f)\n",
		"k = @block {\n  c: d\n  .e { f: g }\n}\nl =\n  h i\n.j\n  {k}\n  {l}\nm(n)\n  {n}\n  {block}\n.o\n  m({p: q, '&:r': {s: t}})\n  +m(k)\n    u v\n",
		"m()\n  w @w\n  @w * 2\n.a\n  w 1px\n  h -(@w / 2) @q\n  .b\n    x @y @w\n    @media (a: @x)\n      m()\n  y @y\n  y @w[0]\n",
		"x = 1\nx += 2 ? 3 : 4 5\no = {a: x ? 1 : 2}\no.a *= 3\nf(n)\n  n - 1\n  y-=n ? {b: 1} : 2\n.c-{x ? 1 : 2}\n  d e ? : f\n  g not x ? 1:2, 3\n",
		"$x = 1\n$f($y, $z...)\n  -$y * $x\n$p\n  a b\n.c\n  $l = $x\n  d $f($l) \"{$x}\"\n  $p\n    e f\n  @extend .c $p\n",
		"a { b: c }",
		"x = {y}\n",
		"a\n  width calc(100% - {g})\n",
		"@media (min-width: bp)\n  a\n    b c\n",
		"m = 'screen and (a: b)'\n@media m, not print\n  .a\n    @media (1px < width <= 2 * 3) or (c d)\n      e f\n      @media only m and (g)\n        h i\n",
		"if x\n  y z\nelse\n  p q\n",
		"for i in 1 2 3\n  w i\n",
		"f(a, b = 1, rest...)\n  return a + b\n",
		"a\n  margin 10px -5px\n",
		"$ph\n  c d\n.e\n  @extend $ph\n",
		"a\n  b \"unterminated\n",
		"a\n  b: 1 +\n",
		"{{{}}}",
		"a{b:c;;}}}",
		"x = 5\na\n  if x is defined and not x is a 'unit' or x not in (1 2)\n    b not(x) or c\n",
		"f(n)\n  n is not a 'unit'\na\n  b f(1) is\n",
		".a\n  b c\n  .d\n    @extend .a, .e !optional\n    &-f\n      g h\n.e\n  @extend .a .d\n$p\n  .q\n    r s\n.t\n  @extend $p\n",
		"f(a)\n  return a if a > 1\n  no\nb\n  c f(i) if i for i, j in 1 2 unless x\n  @import 'a' if\n",
		"\t \ta\n\t\t\tb c\n",
	} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, src string) {
		// Both output modes and the merge pass; errors are fine, panics are not.
		_, _ = Compile(src, Options{Pretty: true})
		_, _ = Compile(src, Options{MergeDuplicates: true})
		_, _, _ = CompileMap(src, Options{Filename: "fuzz.styl"})
		_, _ = Migrate(src, Options{}, MigrateOptions{})
	})
}
