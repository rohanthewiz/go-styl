package styl_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	styl "github.com/rohanthewiz/go-styl"
)

// TestExtend covers which rules an @extend reaches. Rows marked "differs" are
// documented differences from Stylus 0.64; the rest match it.
func TestExtend(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"chain", ".a\n  x 1\n.b\n  @extend .a\n.c\n  @extend .b\n", ".a,.b,.c{x:1}"},
		{"list of targets", ".a\n  x 1\n.b\n  y 1\n.c\n  @extend .a, .b\n", ".a,.c{x:1}.b,.c{y:1}"},
		{"rules nested in the target follow", "form\n  x 1\n  button\n    y 1\n    &:hover\n      z 1\n.c\n  @extend form\n",
			"form,.c{x:1}form button,.c button{y:1}form button:hover,.c button:hover{z:1}"},
		{"an @extend nested in the target follows", ".a\n  x 1\n.b\n  &:hover\n    @extend .a\n.c\n  @extend .b\n", ".a,.b:hover,.c:hover{x:1}"},
		{"gained selectors interleave", ".a\n  .p, .q\n    x 1\n.b\n  @extend .a\n", ".a .p,.b .p,.a .q,.b .q{x:1}"},
		{"nested @media in the target", ".a\n  x 1\n  @media print\n    y 1\n.b\n  @extend .a\n", ".a,.b{x:1}@media print{.a,.b{y:1}}"},
		{"@extend from inside @media", ".a\n  x 1\n@media print\n  .b\n    y 1\n    @extend .a\n", ".a,.b{x:1}@media print{.b{y:1}}"},
		{"sibling below the same parent", ".n\n  .i\n    x 1\n  .h\n    @extend .i\n", ".n .i,.n .h{x:1}"},
		{"spacing of a combinator", ".a\n  > .b\n    x 1\n.c\n  @extend .a > .b\n", ".a>.b,.c{x:1}"},
		{"each selector once", ".a\n  x 1\n.b\n  @extend .a\n.c\n  @extend .a\n  @extend .b\n", ".a,.b,.c{x:1}"},
		{"only the rules above", ".a\n  x 1\n.b\n  @extend .a\n.a\n  y 1\n", ".a,.b{x:1}.a{y:1}"},
		{"a target defined below", ".b\n  @extend .a\n.a\n  x 1\n", ".a,.b{x:1}"}, // differs: an error in Stylus
		{"!optional", ".a\n  x 1\n.b\n  @extend .no !optional, .a !optional\n", ".a,.b{x:1}"},
		{"interpolated target", "n = 2\n.a-2\n  x 1\n.b\n  @extend .a-{n}\n", ".a-2,.b{x:1}"},

		{"placeholder with nested rules", "$p\n  x 1\n  em\n    y 1\n  &:hover\n    z 1\n.b\n  @extend $p\n", ".b{x:1}.b em{y:1}.b:hover{z:1}"},
		{"placeholder defined twice", "$p\n  x 1\n$p\n  y 1\n.b\n  @extend $p\n", ".b{x:1}.b{y:1}"},
		{"placeholder extending a placeholder", "$p\n  x 1\n$q\n  @extend $p\n  y 1\n.b\n  @extend $q\n", ".b{x:1}.b{y:1}"},
		{"placeholder below a selector", ".a\n  $in\n    x 1\n.b\n  @extend .a $in\n", ".b{x:1}"},
		{"placeholder in a selector group", ".a, $p\n  x 1\n.b\n  @extend $p\n", ".a,.b{x:1}"},
		{"unused placeholder prints nothing", "$p\n  x 1\n  em\n    y 1\n.a\n  z 1\n", ".a{z:1}"},
		{"a $ in an attribute is not a placeholder", "a[href$='.pdf']\n  x 1\n", "a[href$='.pdf']{x:1}"},

		// Cycles end instead of growing.
		{"two rules extending each other", ".a\n  x 1\n  @extend .b\n.b\n  y 1\n  @extend .a\n", ".a,.b{x:1}.b,.a{y:1}"},
		{"itself", ".a\n  x 1\n  @extend .a\n", ".a{x:1}"},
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

// TestExtendMissing: a target no rule has used to be ignored.
func TestExtendMissing(t *testing.T) {
	for in, want := range map[string]string{
		".b\n  @extend .no\n":                  `2:3: cannot @extend ".no": no rule has that selector`,
		".a\n  x 1\n.b\n  @extend .a, $no\n":   `4:3: cannot @extend "$no"`,
		"m()\n  @extend .no\n.b\n  y 1\n  m()": `2:3: cannot @extend ".no"`,
		".b\n  @extend !optional\n":            "2:3: @extend requires a selector",
		"@extend .a\n":                         "1:1: @extend .a must appear inside a selector",
	} {
		_, err := styl.Compile(in, styl.Options{})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", in, err, want)
		}
	}
}

// TestExtendTangle bounds the work of rules that all extend each other: every
// path through them leads somewhere new only once.
func TestExtendTangle(t *testing.T) {
	src := "for i in 1..60\n  .r{i}\n    x i\n    .in\n      y i\nfor i in 1..60\n  .r{i}\n    for j in 1..60\n      @extend .r{j}\n"
	start := time.Now()
	out, err := styl.Compile(src, styl.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
	if n := strings.Count(out, ".r60 .in"); n != 60 {
		t.Errorf(".r60 .in appears in %d rules, want 60", n)
	}

	// A sandbox stops it by its output budget.
	_, err = styl.Compile(src, styl.Options{Sandbox: &styl.Sandbox{MaxOutputBytes: 10_000}})
	if !errors.Is(err, styl.ErrLimit) {
		t.Errorf("sandboxed: got %v, want ErrLimit", err)
	}
}

// TestExtendMigrate: the migration shares the resolution, so chains and
// target lists carry over, and rules it had to hoist out of the target follow
// too. A missing target is a note there.
func TestExtendMigrate(t *testing.T) {
	src := ".a\n  x 1\n  &-in\n    y 1\n.b\n  @extend .a\n.c\n  @extend .b, .no\n"
	res, err := styl.Migrate(src, styl.Options{}, styl.MigrateOptions{NoNotes: true})
	if err != nil {
		t.Fatal(err)
	}
	want := ".a, .b, .c {\n  x: 1;\n}\n\n.a-in, .b-in, .c-in {\n  y: 1;\n}"
	if got := strings.TrimSpace(res.CSS); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	found := false
	for _, n := range res.Notes {
		found = found || strings.Contains(n.Msg, "@extend .no: no matching rule")
	}
	if !found {
		t.Errorf("no note for the missing target: %v", res.Notes)
	}
}
