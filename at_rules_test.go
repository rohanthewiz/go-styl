package styl_test

import (
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// TestAtRuleBodies covers what an at-rule can hold besides style rules (N-072):
// declarations of its own, nested at-rules, nothing at all. All rows match Stylus
// 0.64 unless marked "differs".
func TestAtRuleBodies(t *testing.T) {
	runCompileCases(t, []compileCase{
		{"declarations", "@property --c\n  syntax \"<color>\"\n  inherits false\n", `@property --c{syntax:"<color>";inherits:false}`},
		{"another descriptor at-rule", "@counter-style x\n  system cyclic\n", `@counter-style x{system:cyclic}`},
		{"declarations and an at-rule (differs: Stylus drops the semicolon)", "@page\n  margin 1cm\n  @footnote\n    float bottom\n", `@page{margin:1cm;@footnote{float:bottom}}`},
		{"margin boxes in braces", "@page :right { @top-center { content: \"a\" } }\n", `@page :right{@top-center{content:"a"}}`},
		{"inside @media", "@media print\n  @page\n    margin 0\n", `@media print{@page{margin:0}}`},
		{"inside a selector", ".a\n  @font-face\n    font-family x\n  color red\n", `.a{color:red}@font-face{font-family:x}`},
		{"empty and without a block", "@layer base {}\n@foo {}\n@foo\n@foo bar;\n", `@layer base{}@foo{}@foo;@foo bar;`},
		{"@keyframes named by a variable (differs: no prefixed copies)", "n = \"zed\"\n@keyframes n\n  from\n    top 0\n", `@keyframes zed{from{top:0}}`},
		{"without a block, in its rule", ".a\n  color red\n  @apply b c\n  top 0\n", `.a{color:red;@apply b c;top:0}`},
		{"stacked keyframe selectors (differs: no prefixed copies)", "@keyframes a\n  0%\n  50%\n    top 0\n", `@keyframes a{0%,50%{top:0}}`},
		{"@supports with a variable (differs: Stylus fails on `not c`)", "c = \"(display: grid)\"\n@supports c\n  .a\n    top 0\n@supports not c\n  .a\n    top 0\n", `@supports (display:grid){.a{top:0}}@supports not (display:grid){.a{top:0}}`},
		{"a function and && in @media", "w()\n  return 640px\n@media (min-width: w()) && (color)\n  .a\n    top 0\n", `@media (min-width:640px) and (color){.a{top:0}}`},
		{"the old @scope directive", "@scope #s\n.a\n  top 0\n  &:hover\n    top 1px\n& .b\n  top 0\n", `#s .a{top:0}#s .a:hover{top:1px}#s .b{top:0}`},
		{"a layer with no output", "@layer base\n  $x\n    top 0\n", `@layer base{}`},
	})
}

// TestAtRuleBodyPasses: the steps after evaluation that walk the rules have to
// know a rule from an at-rule that holds declarations.
func TestAtRuleBodyPasses(t *testing.T) {
	const page = "@page :left\n  margin 1px\n@page :right\n  margin 1px\n.a\n  margin 1px\n.b\n  margin 1px\n"

	got, err := styl.Compile(page, styl.Options{MergeDuplicates: true})
	if want := "@page :left{margin:1px}@page :right{margin:1px}.a,.b{margin:1px}"; err != nil || got != want {
		t.Errorf("merge: got %s (%v)\nwant %s", got, err, want)
	}

	// `cover` is the name of a page, not a tag no element has.
	got, err = styl.Prune("@page cover\n  margin 1px\n  @top-left\n    content 'x'\n@counter-style thumbs\n  system cyclic\n@layer base {}\n.a\n  margin 1px\n",
		styl.Used{Tags: []string{"p"}, Classes: []string{"b"}}, styl.Options{})
	if want := "@page cover{margin:1px;@top-left{content:'x'}}@counter-style thumbs{system:cyclic}@layer base{}"; err != nil || got != want {
		t.Errorf("prune: got %s (%v)\nwant %s", got, err, want)
	}

	got, err = styl.Compile("@page\n  margin 1px\n  @top-left\n    content none\n@layer a {}\n", styl.Options{Pretty: true})
	if want := "@page {\n\tmargin: 1px;\n\n\t@top-left {\n\t\tcontent: none;\n\t}\n}\n\n@layer a {}"; err != nil || strings.TrimSpace(got) != want {
		t.Errorf("pretty: got %s (%v)\nwant %s", got, err, want)
	}

	res, err := styl.Migrate("n = zed\n@property --a\n  syntax '*'\n@counter-style n\n  system cyclic\n@layer base {}\n@keyframes n\n  from\n    top 0\n", styl.Options{}, styl.MigrateOptions{})
	if want := "@property --a {\n  syntax: '*';\n}\n\n@counter-style n {\n  system: cyclic;\n}\n\n@layer base {}\n\n@keyframes zed {\n  from {\n    top: 0;\n  }\n}"; err != nil || !strings.HasSuffix(strings.TrimSpace(res.CSS), want) {
		t.Errorf("migrate: got %s (%v)\nwant %s", res.CSS, err, want)
	}
}

// TestDeclarationsWithoutASelector: a group rule outside any selector has nothing
// its declarations could apply to, and a mixin called for a value has none.
func TestDeclarationsWithoutASelector(t *testing.T) {
	for src, want := range map[string]string{
		"@media print\n  color red\n":         `property "color" must appear inside a selector`,
		"@layer base\n  color red\n":          `property "color" must appear inside a selector`,
		"m()\n  color red\n.a\n  width m()\n": `m() has no value: it declares "color", so call it on a line of its own`,
	} {
		if _, err := styl.Compile(src, styl.Options{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got error %v\nwant %s", src, err, want)
		}
	}
}
