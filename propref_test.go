package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// TestPropertyLookup covers which declaration `@name` finds. Rows marked
// "differs" are documented differences from Stylus 0.64; the rest match it.
func TestPropertyLookup(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"same rule", ".a\n  width 10px\n  height @width\n", ".a{width:10px;height:10px}"},
		{"arithmetic and negation", ".a\n  w 10px\n  x -(@w / 2)\n  y -@w\n  z 1px -@w\n", ".a{w:10px;x:-5px;y:-10px;z:1px -10px}"},
		{"the last one above, not one below", ".a\n  w 1\n  w 2\n  x @w\n  w 3\n", ".a{w:1;w:2;x:2;w:3}"},
		{"not itself", ".a\n  w @w == null\n", ".a{w:true}"},
		{"enclosing rule", ".a\n  w 1\n  .b\n    .c\n      x @w\n", ".a{w:1}.a .b .c{x:1}"},
		{"nearest enclosing rule", ".a\n  w 1\n  .b\n    w 2\n    .c\n      x @w\n", ".a{w:1}.a .b{w:2}.a .b .c{x:2}"},
		{"an enclosing rule counts as a whole", ".a\n  w 1\n  .b\n    x @w @v\n  v 3\n  w 2\n", ".a{w:1;v:3;w:2}.a .b{x:2 3}"},
		{"past the condition around the inner rule", ".a\n  if true\n    .b\n      x @w\n    w 1\n  w 2\n", ".a{w:1;w:2}.a .b{x:2}"},
		{"nowhere", ".a\n  x @w\n  y 1 unless @w\n", ".a{x:;y:1}"},
		{"not a rule beside it", ".a\n  w 1\n.b\n  x @w == null\n", ".a{w:1}.b{x:true}"},
		{"from a mixin", "m()\n  x @w\n  v 2\n.a\n  w 1\n  m()\n  y @v\n", ".a{w:1;x:1;v:2;y:2}"},
		{"from a function", "f()\n  @w * 2\ng()\n  return @w\n.a\n  w 2px\n  x f() g()\n", ".a{w:2px;x:4px 2px}"}, // differs: f() is an at-rule in Stylus
		{"from a block", "m()\n  .b\n    {block}\n.a\n  w 1\n  +m()\n    x @w\n", ".a{w:1}.a .b{x:1}"},
		{"set in a condition or loop", ".a\n  if true\n    w 1\n  x @w\n  v i for i in 1 2\n  y @v\n", ".a{w:1;x:1;v:1;v:2;y:2}"},
		{"in @media", ".a\n  w 1\n  @media print\n    x @w\n    w 2\n    y @w\n", ".a{w:1}@media print{.a{x:1;w:2;y:2}}"},
		{"in @font-face", "@font-face\n  w 1\n  x @w\n", "@font-face{w:1;x:1}"},
		{"list item", ".a\n  m 1px 2px\n  x @m[1]\n", ".a{m:1px 2px;x:2px}"},
		{"interpolated names", "s = left\n.a\n  m-{s} 1\n  x-{@m-left} 2\n", ".a{m-left:1;x-1:2}"},
		{"add-property", ".a\n  add-property(w, 3)\n  x @w\n", ".a{w:3;x:3}"},
		{"condition and argument", ".a\n  w 1\n  x 2 if @w is 1\n  y foo(@w, 2)\n", ".a{w:1;x:2;y:foo(1,2)}"},
		{"without !important", ".a\n  w 1 !important\n  x @w\n", ".a{w:1!important;x:1}"}, // differs
		{"at-rules still pass through", "@charset 'utf-8'\n@namespace svg url(x)\n", "@charset 'utf-8';@namespace svg url(x);"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := styl.Compile(c.in, styl.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

// TestPropertyLookupMigrate: a value taken from another property stays live
// where that one did, and is reported when it can't.
func TestPropertyLookupMigrate(t *testing.T) {
	src := "pad = 8px\n.a\n  width pad\n  height @width\n  margin (@width / 2)\n  top pad * 2\n  bottom @top\n"
	res, err := styl.Migrate(src, styl.Options{}, styl.MigrateOptions{NoNotes: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"height: var(--pad);", "margin: calc(var(--pad) / 2);", "bottom: 16px;"} {
		if !strings.Contains(res.CSS, want) {
			t.Errorf("missing %q in:\n%s", want, res.CSS)
		}
	}
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0].Msg, "bottom computed at migrate time from --pad") {
		t.Errorf("notes: %v", res.Notes)
	}
}
