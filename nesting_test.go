package styl_test

import (
	"runtime"
	"strings"
	"testing"
	"time"

	styl "github.com/rohanthewiz/go-styl"
)

// The parser and the evaluator call themselves for what is nested, so nesting has a
// limit: a stack that overflows ends the program, and a sandbox can't prevent it
// (N-088). A megabyte of source used to be enough.
func TestNestingLimit(t *testing.T) {
	const deep, chain = "nested more than 256 levels deep", "operators in one expression"
	pairs := func(open, mid, close string) func(n int) string {
		return func(n int) string { return strings.Repeat(open, n) + mid + strings.Repeat(close, n) }
	}
	for _, c := range []struct {
		name  string
		src   func(n int) string
		want  string
		after string // appended to src
	}{
		{"parentheses", pairs("x = (", "1", ")"), deep, "\n"},
		{"objects", pairs("{a: ", "1", "}"), deep, "\n"},
		{"calls", pairs("f(", "1", ")"), deep, "\n"},
		{"subscripts", pairs("x[", "0", "]"), deep, "\n"},
		{"!", pairs("!", "1", ""), deep, "\n"},
		{"not", pairs("not ", "1", ""), deep, "\n"},
		{"minus", pairs("- ", "1", ""), deep, "\n"},
		{"ternary", pairs("1 ? ", "1", " : 1"), deep, "\n"},
		{"assignments", pairs("(a = ", "1", ")"), deep, "\n"},
		{"code literals", pairs("@(a) { ", "1", " }"), deep, "\n"},
		{"interpolation", pairs("{", "x", "}"), deep, "\n"},
		{"interpolation in a string", func(n int) string { return "'" + pairs("{", "x", "}")(n) + "'" }, deep, "\n"},
		{"over lines", pairs("(\n", "1", "\n)"), deep, "\n"},
		{"sum", pairs("1 + ", "1", ""), chain, "\n"},
		{"power", pairs("1 ** ", "1", ""), chain, "\n"},
		{"keys", pairs("", "x", ".a"), chain, "\n"},
		{"items", pairs("", "x", "[0]"), chain, "\n"},
	} {
		_, err := styl.Compile("x = 1\ny = "+strings.TrimPrefix(c.src(50_000), "x = ")+c.after, styl.Options{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got error %.200v, want %q", c.name, err, c.want)
		}
	}
	for _, c := range []struct{ name, src string }{
		{"blocks", pairs(".a {", "b: c", "}")(50_000)},
		{"selector", ":not" + pairs("(", ".a", ")")(50_000) + "\n  top 0\n"},
		{"query", "@media " + pairs("(", "a", ")")(50_000) + "\n  .a\n    top 0\n"},
		// Text that is only there when the sheet runs.
		{"query in a variable", "s = '" + pairs("(", "a", ")")(50_000) + "'\n@media s\n  .a\n    top 0\n"},
	} {
		if _, err := styl.Compile(c.src, styl.Options{}); err == nil || !strings.Contains(err.Error(), deep) {
			t.Errorf("%s: got error %.200v, want %q", c.name, err, deep)
		}
	}

	// The position is where it gets too deep.
	_, err := styl.Compile(".a\n  top 0\n"+strings.Repeat("(", 300)+"\n", styl.Options{Filename: "a.styl"})
	if err == nil || !strings.HasPrefix(err.Error(), "a.styl:3:257: ") {
		t.Errorf("position: got %v", err)
	}
}

// What a person or a tool may well write is far below the limits, and brackets that
// aren't nested don't count.
func TestNestingWithinLimit(t *testing.T) {
	line := func(s string, n int) string { return strings.Repeat(s, n) }
	runCompileCases(t, []compileCase{
		{"parentheses", ".a\n  top " + line("(", 200) + "1" + line(")", 200) + "\n", ".a{top:1}"},
		{"sum", ".a\n  top " + line("1 + ", 2000) + "1\n", ".a{top:2001}"},
		{"blocks", line("@media print {", 1) + line(".a {", 200) + "top: 0" + line("}", 201), "@media print{" + line(".a ", 199) + ".a{top:0}}"},
		{"unclosed in comments", "/* " + line("(", 300) + " */\n// " + line("{", 300) + "\n.a\n  top 0\n", ".a{top:0}"},
		{"unclosed in strings", ".a\n  content '" + line("(", 300) + "'\n", ".a{content:'" + line("(", 300) + "'}"},
		{"one in a string on each line", line("$x = '{'\n", 300) + ".a\n  top 0\n", ".a{top:0}"},
		{"escaped", ".a" + line(`\(`, 300) + line(`\)`, 300) + "\n  top 0\n", ".a" + line(`\(`, 300) + line(`\)`, 300) + "{top:0}"},
	})
}

// Reading a sheet takes a time that grows with its size, also when all of it is on
// one line, as in minified CSS. Half a megabyte of that used to take minutes.
func TestLongLines(t *testing.T) {
	const size = 500_000
	fill := func(s string) string { return strings.Repeat(s, size/len(s)) }
	for _, c := range []struct{ name, src string }{
		{"minified", fill(".a{b:c}") + "\n"},
		{"blocks", fill(".a { width: 1px } ") + "\n"},
		{"statements", fill("x = 1;") + "\n"},
		{"objects", fill("x = {a: 1};") + "\n"},
		{"interpolation", "y = b\n" + fill(".a-{y} { width: {y} } ") + "\n"},
		{"selectors", "y = b\n" + fill("{y},") + "{y} {\n  top: 0 }\n"},
		{"selectors over lines", fill(".a,\n") + ".b\n  top 0\n"},
		{"list over lines", "x = 1" + fill("\n  , 1") + "\n"},
	} {
		start := time.Now()
		// Some of these are errors in the end, like a rule with too many selectors.
		_, err := styl.Compile(c.src, styl.Options{})
		// They take a tenth of a second or two. A slow machine gets a lot of room.
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("%s: %v (%.100v)", c.name, took, err)
		}
	}
}

// The memory to read a sheet in braces doesn't depend on how deep its blocks nest.
// Each statement used to get its indentation written out, 500 blanks here, and
// every step after that copied it: a megabyte of source took 0.8 GB (N-089).
func TestDeepBlocksMemory(t *testing.T) {
	const depth = 250 // just below the limit
	sheet := func(depth int, open, stmt, close string) string {
		return strings.Repeat(open, depth) + strings.Repeat(stmt, 100_000/len(stmt)) + strings.Repeat(close, depth)
	}
	// allocated is what a compile allocates in all, which unlike the size of the
	// heap doesn't depend on when the garbage collector runs.
	allocated := func(src string) uint64 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if _, err := styl.Compile(src, styl.Options{}); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	for _, c := range []struct{ name, open, stmt, close string }{
		{"one line", "a{", "b: c; ", "}"},
		{"over lines", "a {\n", "b: c\n", "}\n"},
	} {
		flat := allocated(sheet(1, c.open, c.stmt, c.close))
		deep := allocated(sheet(depth, c.open, c.stmt, c.close))
		// They are about the same now, and it was five times as much.
		if deep > 2*flat {
			t.Errorf("%s: %d KB in %d blocks, %d KB in one", c.name, deep>>10, depth, flat>>10)
		}
	}
}

// A statement that has a newline in it, here in an interpolation, doesn't move the
// positions of what comes after it in a sheet with braces.
func TestPositionAfterStatementOverLines(t *testing.T) {
	src := ".a-{(1,\n  2)} { top: 0 }\n.b { left: 1 }\n.c { width: error('no') }\n"
	_, err := styl.Compile(src, styl.Options{Filename: "a.styl"})
	if err == nil || !strings.HasPrefix(err.Error(), "a.styl:4:6: ") {
		t.Errorf("got %v, want an error at 4:6", err)
	}
}
