package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stylCmd runs the command in-process with stdin as its input.
func stylCmd(stdin string, args ...string) (status int, stdout, stderr string) {
	var out, errb bytes.Buffer
	status = run(args, stdio{strings.NewReader(stdin), &out, &errb})
	return status, out.String(), errb.String()
}

// sheets writes files into a new directory and moves there, so tests can use
// the short relative paths a user would.
func sheets(t *testing.T, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, src := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// (testing.T.Chdir needs a newer Go than go.mod asks for.)
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Error(err)
	}
	return string(b)
}

func TestCompile(t *testing.T) {
	sheets(t, map[string]string{
		"a.styl":         "@import 'vars'\n.a\n  width w\n  height h\n",
		"b.styl":         ".b\n  top 0\n.c\n  top 0\n",
		"bad.styl":       ".a\n  nope()\n",
		"sub/a.styl":     ".s\n  x 1\n",
		"inc/vars.styl":  "w = 1px\nh ?= 2px\n",
		"old/readme.txt": "",
	})
	const a = ".a{width:1px;height:2px}\n"

	for _, c := range []struct {
		name, stdin string
		args        []string
		status      int
		out, err    string // out is exact, err a part
	}{
		{"file to stdout", "", []string{"-compress", "b.styl"}, 0, ".b{top:0}.c{top:0}\n", ""},
		{"pretty by default", "", []string{"sub/a.styl"}, 0, ".s {\n\tx: 1;\n}\n", ""},
		{"-merge", "", []string{"-compress", "-merge", "b.styl"}, 0, ".b,.c{top:0}\n", ""},
		{"-I", "", []string{"-compress", "-I", "old", "-I", "inc", "a.styl"}, 0, a, ""},
		{"-D", "", []string{"-compress", "-I", "inc", "-D", "h=1px + 8", "a.styl"}, 0, ".a{width:1px;height:9px}\n", ""},
		{"-cssvar", "", []string{"-compress", "-I", "inc", "-cssvar", "w", "a.styl"}, 0, ":root{--w:1px}.a{width:var(--w);height:2px}\n", ""},
		{"stdin as -", ".p\n  q 1\n", []string{"-compress", "-"}, 0, ".p{q:1}\n", ""},
		{"piped stdin", ".p\n  q 1\n", []string{"-compress"}, 0, ".p{q:1}\n", ""},
		{"imports of stdin", "@import 'inc/vars'\n.p\n  q w\n", []string{"-compress", "-"}, 0, ".p{q:1px}\n", ""},
		{"several files", "", []string{"-compress", "b.styl", "sub/a.styl"}, 0, ".b{top:0}.c{top:0}\n.s{x:1}\n", ""},
		{"a bad file among several", "", []string{"-compress", "bad.styl", "sub/a.styl"}, 1, ".s{x:1}\n", `error: bad.styl:2:3: undefined mixin "nope"`},
		{"error in stdin", ".a\n  nope()\n", []string{"-"}, 1, "", "error: <stdin>:2:3: undefined mixin"},
		{"missing import", "", []string{"a.styl"}, 1, "", `@import "vars": file not found`},
		{"missing file", "", []string{"zz.styl"}, 1, "", "zz.styl"},
		{"bad flag", "", []string{"-zz"}, 2, "", "Usage: styl"},
		{"bad -D", "", []string{"-D", "x", "b.styl"}, 2, "", "expected name=value"},
		{"help", "", []string{"-h"}, 0, "", "Usage: styl"},
		{"-sourcemap needs -o", "", []string{"-sourcemap", "b.styl"}, 2, "", "-sourcemap requires -o"},
		{"-sourcemap of stdin", ".a\n  b c\n", []string{"-sourcemap", "-o", "x.css", "-"}, 1, "", "not stdin"},
		{"several into a file", "", []string{"-o", "old/readme.txt", "b.styl", "sub/a.styl"}, 2, "", "is a file; 2 inputs need a directory"},
		{"two with one name", "", []string{"-o", "out", "a.styl", "sub/a.styl"}, 2, "", "would both be written to"},
		{"stdin into a directory", "", []string{"-o", "out/", "-"}, 2, "", "stdin has no name"},
	} {
		t.Run(c.name, func(t *testing.T) {
			status, out, errs := stylCmd(c.stdin, c.args...)
			if status != c.status || out != c.out || !strings.Contains(errs, c.err) || c.err == "" && errs != "" {
				t.Errorf("status %d, stdout %q, stderr %q\nwant   %d, %q, %q", status, out, errs, c.status, c.out, c.err)
			}
		})
	}

	// No input and nothing piped in. /dev/null stands in for a terminal.
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	var errb bytes.Buffer
	if status := run(nil, stdio{null, &errb, &errb}); status != 2 || !strings.Contains(errb.String(), "Usage: styl") {
		t.Errorf("no input: status %d, %q", status, errb.String())
	}
}

func TestCompileToFiles(t *testing.T) {
	sheets(t, map[string]string{
		"styles/a.styl": ".a\n  x 1\n",
		"styles/b.styl": ".b\n  y 2\n",
		"have/x":        "",
	})
	ok := func(args ...string) {
		t.Helper()
		if status, out, errs := stylCmd("", args...); status != 0 || out != "" || errs != "" {
			t.Errorf("%v: status %d, %q, %q", args, status, out, errs)
		}
	}

	ok("-compress", "-o", "build/css/one.css", "styles/a.styl")
	if got := read(t, "build/css/one.css"); got != ".a{x:1}\n" {
		t.Errorf("one.css: %q", got)
	}

	// Several inputs, a trailing slash, and an existing directory.
	ok("-compress", "-o", "many", "styles/a.styl", "styles/b.styl")
	ok("-compress", "-o", "slash/", "styles/a.styl")
	ok("-compress", "-o", "have", "styles/b.styl")
	for path, want := range map[string]string{
		"many/a.css": ".a{x:1}\n", "many/b.css": ".b{y:2}\n", "slash/a.css": ".a{x:1}\n", "have/b.css": ".b{y:2}\n",
	} {
		if got := read(t, path); got != want {
			t.Errorf("%s: %q", path, got)
		}
	}

	ok("-compress", "-sourcemap", "-o", "maps", "styles/a.styl", "styles/b.styl")
	if got := read(t, "maps/b.css"); got != ".b{y:2}\n/*# sourceMappingURL=b.css.map */\n" {
		t.Errorf("maps/b.css: %q", got)
	}
	var m struct {
		File    string
		Sources []string
	}
	if err := json.Unmarshal([]byte(read(t, "maps/b.css.map")), &m); err != nil || m.File != "b.css" ||
		len(m.Sources) != 1 || m.Sources[0] != "../styles/b.styl" {
		t.Errorf("map: %+v, %v", m, err)
	}
}

func TestVersion(t *testing.T) {
	status, out, _ := stylCmd("", "-version")
	if status != 0 || !strings.HasPrefix(out, "styl ") || !strings.Contains(out, "go1.") {
		t.Errorf("status %d, %q", status, out)
	}
}

func TestSubcommands(t *testing.T) {
	sheets(t, map[string]string{
		"a.styl":        "@import 'vars'\nw = 1px\n.a // x\n  width w\n  top t\n",
		"m.styl":        "@import 'part'\n.a\n  x 1\n",
		"part.styl":     ".p\n  y 2\n",
		"inc/vars.styl": "t = 3px\n",
		"messy.styl":    ".a\n    color:red\n",
		"tidy.styl":     ".a\n  color: red\n",
		"broken.styl":   ".a\n  b (\n",
	})
	for _, c := range []struct {
		name, stdin string
		args        []string
		status      int
		out, err    string // parts
	}{
		{"gen", "", []string{"gen", "-I", "inc", "-pkg", "ui", "a.styl"}, 0, "package ui", ""},
		{"gen writes", "", []string{"gen", "-I", "inc", "-o", "gen/css.go", "a.styl"}, 0, "", ""},
		{"gen -scoped", "", []string{"gen", "-I", "inc", "-scoped", "-css", "gen/a.css", "a.styl"}, 0, `= "a_`, ""},
		{"gen -css alone", "", []string{"gen", "-css", "x.css", "a.styl"}, 2, "", "-css requires -scoped"},
		{"gen without a file", "", []string{"gen"}, 2, "", "Usage: styl gen"},
		{"gen of a bad sheet", "", []string{"gen", "broken.styl"}, 1, "", "broken.styl:2:3"},

		{"migrate", "", []string{"migrate", "-I", "inc", "-no-notes", "a.styl"}, 0, "--w: 1px;", ""},
		{"migrate lists its notes", "", []string{"migrate", "m.styl"}, 0, "styl-migrate: import", `inlined @import "part"`},
		{"migrate -q from stdin", "w = 1px\n.a\n  x w\n", []string{"migrate", "-q", "-no-vars", "-"}, 0, "x: 1px;", ""},
		{"migrate writes", "", []string{"migrate", "-I", "inc", "-q", "-o", "mig/a.css", "a.styl"}, 0, "", ""},
		{"migrate -split", "", []string{"migrate", "-split", "-o", "split", "m.styl"}, 0, "", "wrote " + filepath.Join("split", "part.css")},
		{"migrate -split without -o", "", []string{"migrate", "-split", "m.styl"}, 2, "", "give an output directory"},
		{"migrate -split of stdin", "", []string{"migrate", "-split", "-o", "x", "-"}, 2, "", "can't be stdin"},
		{"migrate of a missing file", "", []string{"migrate", "zz.styl"}, 1, "", "zz.styl"},

		{"fmt stdin", ".a\n    color:red\n", []string{"fmt"}, 0, ".a\n  color: red\n", ""},
		{"fmt -l stdin", ".a\n    color:red\n", []string{"fmt", "-l"}, 0, "<stdin>\n", ""},
		{"fmt -l", "", []string{"fmt", "-l", "messy.styl", "tidy.styl"}, 0, "messy.styl\n", ""},
		{"fmt file", "", []string{"fmt", "messy.styl"}, 0, ".a\n  color: red\n", ""},
		{"fmt goes on after an error", "", []string{"fmt", "broken.styl", "messy.styl"}, 1, "color: red", "broken.styl"},
		{"fmt -w needs files", "", []string{"fmt", "-w"}, 2, "", "-w needs file arguments"},
	} {
		t.Run(c.name, func(t *testing.T) {
			status, out, errs := stylCmd(c.stdin, c.args...)
			if status != c.status || !strings.Contains(out, c.out) || !strings.Contains(errs, c.err) {
				t.Errorf("status %d, stdout %q, stderr %q\nwant   %d, %q, %q", status, out, errs, c.status, c.out, c.err)
			}
		})
	}

	if got := read(t, "gen/css.go"); !strings.Contains(got, "package css") {
		t.Errorf("gen/css.go: %q", got)
	}
	if got := read(t, "gen/a.css"); !strings.Contains(got, ".a_") {
		t.Errorf("gen/a.css: %q", got)
	}
	if got := read(t, "mig/a.css"); !strings.Contains(got, "--t: 3px;") {
		t.Errorf("mig/a.css: %q", got)
	}
	if got := read(t, "split/m.css"); !strings.Contains(got, `@import "part.css";`) {
		t.Errorf("split/m.css: %q", got)
	}
	if status, _, errs := stylCmd("", "fmt", "-w", "messy.styl"); status != 0 || read(t, "messy.styl") != ".a\n  color: red\n" {
		t.Errorf("fmt -w: %d, %q", status, errs)
	}
}

// TestWriteOutputCreatesDirs: -o into a directory that doesn't exist yet
// creates it (and any parents), and a second write into it still works.
func TestWriteOutputCreatesDirs(t *testing.T) {
	p := filepath.Join(t.TempDir(), "build", "css", "app.css")
	if err := writeOutput(p, []byte("a{}")); err != nil {
		t.Fatal(err)
	}
	if err := writeOutput(p+".map", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(p); err != nil || string(got) != "a{}" {
		t.Errorf("read back %q, %v", got, err)
	}
}
