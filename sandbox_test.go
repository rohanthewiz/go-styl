package styl_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rohanthewiz/go-styl"
)

// TestSandboxOrdinarySheet: a normal theme compiles identically with and
// without the default sandbox.
func TestSandboxOrdinarySheet(t *testing.T) {
	src := "primary = #0af\n" +
		"pad(n)\n  padding n\n" +
		"for i in 1..10\n  .m-{i}\n    margin (i * 4px)\n" +
		".btn\n  color primary\n  pad(4px)\n  background darken(primary, 10%)\n"
	plain, err := styl.Compile(src, styl.Options{})
	if err != nil {
		t.Fatal(err)
	}
	sandboxed, err := styl.Compile(src, styl.Options{Sandbox: &styl.Sandbox{}})
	if err != nil {
		t.Fatalf("sandboxed compile: %v", err)
	}
	if plain != sandboxed {
		t.Errorf("sandbox changed output:\n%s\nvs\n%s", plain, sandboxed)
	}
}

// TestSandboxLimits: each hostile pattern trips its limit with an error
// matching ErrLimit, and the same sheet without a sandbox would not (or would
// not quickly) fail.
func TestSandboxLimits(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		sb      styl.Sandbox
		wantMsg string
	}{
		{
			// Each loop is within maxRangeLen, but they multiply to 4e9.
			name:    "nested loops hit MaxSteps",
			src:     "for i in 1..65536\n  for j in 1..65536\n    x = i\n",
			wantMsg: "statements executed",
		},
		{
			name:    "custom MaxSteps",
			src:     "for i in 1..100\n  x = i\n",
			sb:      styl.Sandbox{MaxSteps: 50},
			wantMsg: "more than 50 statements",
		},
		{
			name: "timeout",
			src:  "for i in 1..65536\n  for j in 1..65536\n    x = i\n",
			// Steps unlimited so only the clock can stop it.
			sb:      styl.Sandbox{MaxSteps: -1, Timeout: 20 * time.Millisecond},
			wantMsg: "timed out",
		},
		{
			// Doubling: 2^40 bytes if unchecked.
			name:    "string doubling hits MaxValueBytes",
			src:     "s = 'ab'\nfor i in 1..40\n  s = s + s\n",
			wantMsg: "value exceeds",
		},
		{
			// Shared sub-lists: tiny in memory, 2^40 items rendered.
			name:    "list doubling hits MaxValueBytes",
			src:     "l = a b\nfor i in 1..40\n  l = l l\n",
			wantMsg: "value exceeds",
		},
		{
			name:    "recursive function doubling",
			src:     "f(s, n)\n  if n > 0\n    return f(s + s, n - 1)\n  return s\n.a\n  b f('x', 60)\n",
			wantMsg: "value exceeds",
		},
		{
			name:    "output cap",
			src:     "for i in 1..2000\n  .c{i}\n    color red\n",
			sb:      styl.Sandbox{MaxOutputBytes: 1000},
			wantMsg: "output exceeds",
		},
		{
			// 200 extends x 200 shared rules = 40,000 grafted selectors.
			name: "extend fan-out charged to output",
			src: "for i in 1..200\n  .t\n    color red\n" +
				"for i in 1..200\n  .e{i}\n    @extend .t\n",
			sb:      styl.Sandbox{MaxOutputBytes: 10000},
			wantMsg: "@extend output exceeds",
		},
		{
			name:    "source cap",
			src:     strings.Repeat(".a\n  color red\n", 100),
			sb:      styl.Sandbox{MaxSourceBytes: 100},
			wantMsg: "source exceeds",
		},
		{
			name:    "no OS imports",
			src:     "@import 'anything'\n",
			wantMsg: "imports need Options.FS",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sb := c.sb
			start := time.Now()
			_, err := styl.Compile(c.src, styl.Options{Sandbox: &sb})
			if err == nil {
				t.Fatal("expected a sandbox error")
			}
			if !errors.Is(err, styl.ErrLimit) {
				t.Errorf("error does not match ErrLimit: %v", err)
			}
			if !strings.Contains(err.Error(), c.wantMsg) {
				t.Errorf("error %q does not mention %q", err, c.wantMsg)
			}
			if d := time.Since(start); d > 3*time.Second {
				t.Errorf("limit took %v to trip", d)
			}
		})
	}
}

// TestSandboxErrorPositioned: a limit error inside the sheet carries the
// statement's position like any compile error.
func TestSandboxErrorPositioned(t *testing.T) {
	_, err := styl.Compile("x = 1\ns = 'ab'\nfor i in 1..40\n  s = s + s\n",
		styl.Options{Filename: "theme.styl", Sandbox: &styl.Sandbox{}})
	if err == nil || !strings.Contains(err.Error(), "theme.styl:4:") {
		t.Fatalf("want error positioned at theme.styl:4, got %v", err)
	}
}

// TestSandboxContext: a cancelled context stops the compile, and the error
// matches both ErrLimit and context.Canceled.
func TestSandboxContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := styl.Compile(".a\n  color red\n",
		styl.Options{Sandbox: &styl.Sandbox{Context: ctx}})
	if !errors.Is(err, styl.ErrLimit) || !errors.Is(err, context.Canceled) {
		t.Fatalf("want ErrLimit + context.Canceled, got %v", err)
	}

	// Cancelled mid-compile.
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = styl.Compile("for i in 1..65536\n  for j in 1..65536\n    x = i\n",
		styl.Options{Sandbox: &styl.Sandbox{Context: ctx, MaxSteps: -1, Timeout: -1}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want context.DeadlineExceeded, got %v", err)
	}
}

// TestSandboxImports: imports resolve through Options.FS only, AllowImport
// vets them, and imported source counts against the budgets.
func TestSandboxImports(t *testing.T) {
	fsys := fstest.MapFS{
		"shared/vars.styl":   {Data: []byte("primary = #0af\n")},
		"shared/mixins.styl": {Data: []byte("pad(n)\n  padding n\n")},
		"secret/keys.styl":   {Data: []byte("k = 1\n")},
		"big.styl":           {Data: []byte(strings.Repeat("// padding\n", 200))},
	}
	allowShared := func(p string) bool { return strings.HasPrefix(p, "shared/") }

	t.Run("allowed", func(t *testing.T) {
		out, err := styl.Compile("@import 'shared/vars'\n@import 'shared/mixins'\n.a\n  color primary\n  pad(2px)\n",
			styl.Options{FS: fsys, Sandbox: &styl.Sandbox{AllowImport: allowShared}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "color:#0af") || !strings.Contains(out, "padding:2px") {
			t.Errorf("unexpected output %q", out)
		}
	})
	t.Run("denied by AllowImport", func(t *testing.T) {
		_, err := styl.Compile("@import 'secret/keys'\n",
			styl.Options{FS: fsys, Sandbox: &styl.Sandbox{AllowImport: allowShared}})
		if !errors.Is(err, styl.ErrLimit) || !strings.Contains(err.Error(), "not allowed") {
			t.Fatalf("want not-allowed error, got %v", err)
		}
	})
	t.Run("glob denied if any match is", func(t *testing.T) {
		_, err := styl.Compile("@import '*/*'\n",
			styl.Options{FS: fsys, Sandbox: &styl.Sandbox{AllowImport: allowShared}})
		if !errors.Is(err, styl.ErrLimit) {
			t.Fatalf("want ErrLimit, got %v", err)
		}
	})
	t.Run("parent escape", func(t *testing.T) {
		_, err := styl.Compile("@import '../etc/passwd'\n",
			styl.Options{FS: fsys, BaseDir: "shared", Sandbox: &styl.Sandbox{}})
		if err == nil {
			t.Fatal("expected an error")
		}
	})
	t.Run("MaxImports", func(t *testing.T) {
		_, err := styl.Compile("@import 'shared/vars'\n@import 'shared/vars'\n",
			styl.Options{FS: fsys, Sandbox: &styl.Sandbox{MaxImports: 1}})
		if !errors.Is(err, styl.ErrLimit) || !strings.Contains(err.Error(), "more than 1 imports") {
			t.Fatalf("want MaxImports error, got %v", err)
		}
	})
	t.Run("import source counts", func(t *testing.T) {
		_, err := styl.Compile("@import 'big'\n",
			styl.Options{FS: fsys, Sandbox: &styl.Sandbox{MaxSourceBytes: 500}})
		if !errors.Is(err, styl.ErrLimit) || !strings.Contains(err.Error(), "total source exceeds") {
			t.Fatalf("want source budget error, got %v", err)
		}
	})
	t.Run("CompileFile from FS", func(t *testing.T) {
		if _, err := styl.CompileFile("shared/vars.styl",
			styl.Options{FS: fsys, Sandbox: &styl.Sandbox{}}); err != nil {
			t.Fatal(err)
		}
	})
}

// TestSandboxNoOSFiles: with no FS, neither the entry file nor an import may
// touch the OS disk — even one that exists.
func TestSandboxNoOSFiles(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "real.styl")
	if err := os.WriteFile(p, []byte(".a\n  color red\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := styl.CompileFile(p, styl.Options{Sandbox: &styl.Sandbox{}}); !errors.Is(err, styl.ErrLimit) {
		t.Errorf("CompileFile read the OS disk: %v", err)
	}
	_, err := styl.Compile("@import 'real'\n", styl.Options{BaseDir: dir, Sandbox: &styl.Sandbox{}})
	if !errors.Is(err, styl.ErrLimit) {
		t.Errorf("@import read the OS disk: %v", err)
	}
	// Control: without a sandbox the import works.
	if _, err := styl.Compile("@import 'real'\n", styl.Options{BaseDir: dir}); err != nil {
		t.Errorf("control compile: %v", err)
	}
}

// TestSandboxWarn: warn() never reaches stderr in a sandbox, but still
// reaches an explicit Warn hook.
func TestSandboxWarn(t *testing.T) {
	var got []string
	_, err := styl.Compile("warn('hi')\n", styl.Options{
		Sandbox: &styl.Sandbox{},
		Warn:    func(m string) { got = append(got, m) },
	})
	if err != nil || len(got) != 1 || got[0] != "hi" {
		t.Fatalf("Warn hook: got %v, err %v", got, err)
	}
	// No hook: dropped (no stderr assertion is practical; just no error).
	if _, err := styl.Compile("warn('hi')\n", styl.Options{Sandbox: &styl.Sandbox{}}); err != nil {
		t.Fatal(err)
	}
}

// TestSandboxOtherEntryPoints: the sandbox applies to every compile entry
// point, not just Compile.
func TestSandboxOtherEntryPoints(t *testing.T) {
	bomb := "s = 'ab'\nfor i in 1..40\n  s = s + s\n"
	opts := styl.Options{Sandbox: &styl.Sandbox{}}
	check := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, styl.ErrLimit) {
			t.Errorf("%s: want ErrLimit, got %v", name, err)
		}
	}
	_, err := styl.Build(bomb, opts)
	check("Build", err)
	_, _, err = styl.CompileMap(bomb, opts)
	check("CompileMap", err)
	_, err = styl.Extract(bomb, opts)
	check("Extract", err)
	_, err = styl.Prune(bomb, styl.Used{}, opts)
	check("Prune", err)
	_, err = styl.Component(bomb, opts)
	check("Component", err)
	_, err = styl.Migrate(bomb, opts, styl.MigrateOptions{})
	check("Migrate", err)
}

// TestSandboxSelfReferentialObject: a cyclic object doesn't hang the value
// size check.
func TestSandboxSelfReferentialObject(t *testing.T) {
	_, err := styl.Compile("o = {a: 1}\no.self = o\nk = keys(o)\n",
		styl.Options{Sandbox: &styl.Sandbox{}})
	if err != nil {
		t.Fatal(err)
	}
}

// TestSandboxFiles: the built-ins that read files follow the rules of @import.
// json() used to read from the OS filesystem in a sandbox with no FS.
func TestSandboxFiles(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(dir, "secret.json")
	if err := os.WriteFile(secret, []byte(`{"secret": "leaked"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	src := func(p, opts string) string {
		return "json('" + filepath.ToSlash(p) + "'" + opts + ")\n.a\n  p secret\n"
	}

	for name, c := range map[string]struct {
		src  string
		opts styl.Options
	}{
		"no FS, absolute path": {src(secret, ""), styl.Options{Sandbox: &styl.Sandbox{}}},
		"no FS, relative path": {src("secret.json", ""), styl.Options{BaseDir: dir, Sandbox: &styl.Sandbox{}}},
		// `optional` must not turn the refusal into a way to probe for files.
		"no FS, optional": {src(secret, ", {optional: true}"), styl.Options{Sandbox: &styl.Sandbox{}}},
		"not allowed": {src("private/t.json", ""), styl.Options{
			FS:      fstest.MapFS{"private/t.json": {Data: []byte(`{"secret": 1}`)}},
			Sandbox: &styl.Sandbox{AllowImport: func(p string) bool { return strings.HasPrefix(p, "shared/") }}}},
		"over the source budget": {src("t.json", ""), styl.Options{
			FS:      fstest.MapFS{"t.json": {Data: []byte(`{"secret": "` + strings.Repeat("x", 5000) + `"}`)}},
			Sandbox: &styl.Sandbox{MaxSourceBytes: 1000}}},
	} {
		out, err := styl.Compile(c.src, c.opts)
		if !errors.Is(err, styl.ErrLimit) {
			t.Errorf("%s: got %q, %v; want ErrLimit", name, out, err)
		}
	}

	out, err := styl.Compile(src("shared/t.json", ""), styl.Options{
		FS:      fstest.MapFS{"shared/t.json": {Data: []byte(`{"secret": "fine"}`)}},
		Sandbox: &styl.Sandbox{AllowImport: func(p string) bool { return strings.HasPrefix(p, "shared/") }}})
	if err != nil || out != ".a{p:fine}" {
		t.Errorf("allowed file: got %q, %v", out, err)
	}
}

// TestSandboxMemory: a sheet can't fill the memory with values or rules that are
// each within the limits, or in one step before the result is looked at. Without the
// totals and the checks beforehand most of these took from 1 to 16 GB (N-086).
func TestSandboxMemory(t *testing.T) {
	const long = "s = 'xxxxxxxxxxxxxxxx'\nfor i in 1..13\n  s = s + s\n" // 128 KB
	many := func(s, sep string) string { return strings.TrimSuffix(strings.Repeat(s+sep, 3000), sep) }
	numbered := func(format, sep string) string {
		parts := make([]string, 3000)
		for i := range parts {
			parts[i] = fmt.Sprintf(format, i)
		}
		return strings.Join(parts, sep)
	}
	nested := func(levels int, sel string) string {
		b := ".aaaaaaaa\n"
		for i := range levels {
			b += strings.Repeat("  ", i+1) + sel + "\n"
		}
		return b + strings.Repeat("  ", levels+1) + "p 1\n"
	}
	const (
		value  = "value exceeds"
		values = "all values together"
		output = "output exceeds"
	)
	for _, c := range []struct{ name, src, wantMsg string }{
		// Many operands at once.
		{"arguments of an unknown function", long + "x = foo(" + many("s", ", ") + ")\n", value},
		{"arguments of clamp()", long + "v = foo(s)\nx = clamp(" + many("v", ", ") + ")\n", value},
		{"operands in min()", "x = min(" + many("1vw + 1px", " + ") + ", foo(1))\n", ""},
		{"join()", long + "x = join('', " + many("s", ", ") + ")\n", value},
		{"s()", long + "x = s('" + many("%s", "") + "', " + many("s", ", ") + ")\n", value},
		{"format operator", long + "x = '" + many("%s", "") + "' % (" + many("s", " ") + ")\n", value},
		{"selector()", long + "x = selector(" + many("s", ", ") + ")\n", value},
		{"+cache()", long + ".a\n  +cache(" + many("s", ", ") + ")\n    p 1\n", value},
		{"replace()", long + "x = replace('x', s, s)\n", value},
		{"base-convert()", "x = base-convert(1, 2, 2000000000)\n", "width must be at most"},

		// Interpolation, wherever it can be.
		{"string", long + "x = '" + many("{s}", "") + "'\n", value},
		{"string, doubling", "s = 'ab'\nfor i in 1..40\n  s = '{s}{s}'\n", value},
		{"word", long + "x = a-" + many("{s}", "") + "\n", value},
		{"selector", long + "." + many("{s}", "") + "\n  p 1\n", value},
		{"property", long + ".a\n  " + many("{s}", "") + " 1\n", value},
		{"@media", long + "@media " + many("{s}", "") + "\n  .a\n    p 1\n", value},
		{"@media, variables", long + "@media " + many("s", ", ") + "\n  .a\n    p 1\n", value},
		{"@media, features", long + "@media " + many("(s)", " and ") + "\n  .a\n    p 1\n", value},

		// Values that are kept.
		{"variables", long + "for i in 1..5000\n  define('v' + i, s + i)\n", values},
		{"keys", long + "o = {}\nfor i in 1..5000\n  o[s + i] = 1\n", values},
		{"interpolated strings", long + "for i in 1..5000\n  define('v' + i, '{s}')\n", values},
		{"results of built-ins", long + "for i in 1..5000\n  define('v' + i, uppercase(s))\n", values},
		{"ranges", "for i in 1..5000\n  define('v' + i, 1..65536)\n", values},
		{"parts of a range", "r = 1..65536\nfor i in 1..5000\n  define('v' + i, r[r])\n", values},

		// Rules, in many statements or in one.
		{"declarations", long + ".a\n  for i in 1..5000\n    p s\n", output},
		{"declarations that aren't printed", long + "for i in 1..5000\n  $a{i}\n    p s\n", output},
		{"add-property()", long + ".a\n  for i in 1..5000\n    add-property('p', s)\n", output},
		{"selectors", long + "for i in 1..5000\n  .{s}\n    p 1\n", output},
		{"at-rules", long + "for i in 1..5000\n  @foo {s}\n", output},
		{"@keyframes", long + "for i in 1..5000\n  @keyframes {s}\n    from\n      p 1\n", output},
		{"comments", "for i in 1..60000\n  /*! " + many("a long comment", " ") + " */\n  .a\n    p 1\n", output},
		{"@css", "for i in 1..60000\n  @css {\n" + many("a long text", " ") + "\n  }\n", output},
		{"selectors below a long one", long + ".{s}\n  " + numbered(".b%d", ",\n  ") + "\n    p 1\n", output},
		{"nested references", nested(28, "&&"), output},
		{"nested references to a level", nested(28, "^[0]&&"), output},
		{"prefix-classes()", long + "+prefix-classes(s)\n  " + numbered(".b%d", ",\n  ") + "\n    p 1\n", output},
	} {
		t.Run(c.name, func(t *testing.T) {
			compile := func(src string, opts styl.Options) error {
				_, err := styl.Compile(src, opts)
				return err
			}
			migrate := func(src string, opts styl.Options) error {
				_, err := styl.Migrate(src, opts, styl.MigrateOptions{})
				return err
			}
			for name, run := range map[string]func(string, styl.Options) error{"Compile": compile, "Migrate": migrate} {
				if name == "Migrate" && (c.name == "+cache()" || c.name == "comments") {
					continue // it runs the block each time, and writes a comment in a loop once
				}
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				// No clock, so that a slow machine gives the same error.
				err := run(c.src, styl.Options{Sandbox: &styl.Sandbox{Timeout: -1}})
				runtime.ReadMemStats(&after)
				switch {
				case c.wantMsg == "" && err != nil:
					t.Errorf("%s: %v", name, err)
				case c.wantMsg != "" && (err == nil || !strings.Contains(err.Error(), c.wantMsg)):
					t.Errorf("%s: got error %.200v, want %q", name, err, c.wantMsg)
				}
				if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 1000 {
					t.Errorf("%s: allocated %d MB", name, mb)
				}
			}
		})
	}
}
