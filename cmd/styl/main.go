// Command styl compiles Stylus (.styl) files to CSS.
//
// Usage:
//
//	styl [flags] <input.styl>...
//	styl gen [flags] <input.styl>
//	styl migrate [flags] <input.styl>
//	styl fmt [-w] [-l] [files...]
//
// An input of - is stdin, whose imports resolve against the current
// directory. With no input at all, styl reads stdin when something is piped
// into it.
//
// Several inputs are compiled one by one. With -o they are written to that
// directory, a.styl as a.css; without it the CSS goes to stdout in order. A file
// that fails is reported and the others are still compiled; the exit status is
// then 1.
//
// Flags:
//
//	-o <path>     write output to this file instead of stdout (missing
//	              directories are created). A path that ends in / or is a
//	              directory gets <input>.css in it, as with several inputs
//	-I <dir>      also search dir for @import (repeatable)
//	-compress     compressed output (default is pretty/expanded)
//	-merge        merge duplicate rule bodies into selector groups
//	-sourcemap    also emit a source map (requires -o); appends sourceMappingURL
//	-D name=value define a global variable (repeatable); value is a Stylus
//	              expression, e.g. -D primary=#0af -D 'pad=2 * 8px'
//	-cssvar name  expose a root-level variable as a CSS custom property
//	              (repeatable): emits --name on :root, references become
//	              var(--name)
//	-version      print the version and exit
//
// The gen subcommand emits a Go source file of typed constants for every
// class name, element ID, keyframes name, and root-level variable in the
// stylesheet, for typo-proof selector references (b.Div(css.Card)). Wire it
// up with go:generate:
//
//	//go:generate go run github.com/rohanthewiz/go-styl/cmd/styl gen -pkg css -o css_gen.go app.styl
//
// gen flags:
//
//	-o <file>     write the Go source to file instead of stdout
//	-pkg <name>   package name for the generated file (default "css")
//	-I <dir>, -D name=value  as above
//	-scoped       compile as a scoped component (styl.Component): class and
//	              keyframes constants hold the hashed names
//	-css <file>   with -scoped, also write the scoped CSS to file
//
// The migrate subcommand converts a Stylus file to modern CSS for leaving
// the preprocessor: nesting stays nested (native CSS nesting), root-level
// variables become custom properties on :root, and mixins, loops,
// conditionals and @extend are resolved in place, each flagged with a
// /* styl-migrate: … */ comment for review. The notes are also listed on
// stderr. The source's own comments are carried over (`//` as /* … */).
//
// migrate flags:
//
//	-o <file>     write the CSS to file instead of stdout
//	-no-notes     omit the inline review comments
//	-no-vars      inline all variables instead of emitting custom properties
//	-no-comments  drop the source's comments
//	-split        file for file: each imported .styl file becomes its own
//	              CSS file under the -o directory (required), variable/
//	              mixin-only partials vanish, :root goes to tokens.css
//	-tokens <f>   with -split, the tokens file's name
//	-q            don't list the notes on stderr
//	-I <dir>, -D name=value  as above
//
// The fmt subcommand formats Stylus source in place of gofmt's role:
// two-space indentation by nesting depth, single spaces inside lines, no
// trailing whitespace, at most one blank line in a row. Comments are kept,
// and a result that wouldn't parse to the same stylesheet is never written.
// With no files it formats stdin to stdout.
//
// fmt flags:
//
//	-w            rewrite changed files in place
//	-l            list files whose formatting differs
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	styl "github.com/rohanthewiz/go-styl"
)

func main() {
	os.Exit(run(os.Args[1:], stdio{os.Stdin, os.Stdout, os.Stderr}))
}

// stdio is where a command reads and writes, so tests can run one in-process.
type stdio struct {
	in       io.Reader
	out, err io.Writer
}

// fail reports an error and returns the exit status for it.
func (s stdio) fail(format string, args ...any) int {
	fmt.Fprintf(s.err, "error: "+format+"\n", args...)
	return 1
}

// usageError is fail for a command line that makes no sense.
func (s stdio) usageError(format string, args ...any) int {
	s.fail(format, args...)
	return 2
}

// run dispatches to a subcommand and returns the exit status: 0, 1 for an
// error in a sheet or a file, 2 for one in the command line.
func run(args []string, std stdio) int {
	if len(args) > 0 {
		switch args[0] {
		case "gen":
			return runGen(args[1:], std)
		case "migrate":
			return runMigrate(args[1:], std)
		case "fmt":
			return runFmt(args[1:], std)
		}
	}
	return runCompile(args, std)
}

// compileFlags are the flags every command that compiles a sheet has.
type compileFlags struct {
	globals map[string]any
	include []string
}

func (c *compileFlags) register(fs *flag.FlagSet) {
	c.globals = map[string]any{}
	fs.Func("D", "define a global variable as name=value (repeatable)", func(s string) error {
		name, val, ok := strings.Cut(s, "=")
		if !ok || name == "" {
			return fmt.Errorf("expected name=value, got %q", s)
		}
		c.globals[name] = val
		return nil
	})
	fs.Func("I", "also search this directory for @import (repeatable)", func(s string) error {
		if s == "" {
			return errors.New("expected a directory")
		}
		c.include = append(c.include, s)
		return nil
	})
}

// newFlags makes a command's flag set, which reports to std instead of exiting.
func newFlags(name, usage string, std stdio) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(std.err)
	fs.Usage = func() {
		fmt.Fprintln(std.err, "Usage:", usage)
		fs.PrintDefaults()
	}
	return fs
}

// parseFlags parses args. When it returns false the command is over, with that
// status: -h was given, or a flag was wrong (already reported).
func parseFlags(fs *flag.FlagSet, args []string) (status int, ok bool) {
	switch err := fs.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return 0, false
	case err != nil:
		return 2, false
	}
	return 0, true
}

func runCompile(args []string, std stdio) int {
	var (
		outPath   string
		compress  bool
		merge     bool
		sourcemap bool
		version   bool
		common    compileFlags
		cssVars   []string
	)
	fs := newFlags("styl", "styl [flags] <input.styl>...  (- for stdin)", std)
	fs.StringVar(&outPath, "o", "", "write CSS to this file, or with several inputs into this directory, instead of stdout")
	fs.BoolVar(&compress, "compress", false, "compressed output")
	fs.BoolVar(&merge, "merge", false, "merge duplicate rule bodies into selector groups")
	fs.BoolVar(&sourcemap, "sourcemap", false, "emit a source map next to the output (requires -o)")
	fs.BoolVar(&version, "version", false, "print the version and exit")
	common.register(fs)
	fs.Func("cssvar", "expose a root-level variable as a CSS custom property (repeatable)", func(s string) error {
		if s == "" {
			return errors.New("expected a variable name")
		}
		cssVars = append(cssVars, s)
		return nil
	})
	if status, ok := parseFlags(fs, args); !ok {
		return status
	}
	if version {
		fmt.Fprintln(std.out, "styl", versionString())
		return 0
	}

	inputs := fs.Args()
	if len(inputs) == 0 {
		if isTerminal(std.in) {
			fs.Usage()
			return 2
		}
		inputs = []string{stdinName}
	}
	if sourcemap && outPath == "" {
		return std.usageError("-sourcemap requires -o <file>")
	}
	outputs, err := outputPaths(inputs, outPath)
	if err != nil {
		return std.usageError("%v", err)
	}

	status := 0
	for i, in := range inputs {
		opts := styl.Options{
			Pretty:           !compress,
			MergeDuplicates:  merge,
			Globals:          common.globals,
			CustomProperties: cssVars,
			IncludePaths:     common.include,
			SourceMap:        sourcemap,
		}
		if err := compileOne(in, outputs[i], opts, std); err != nil {
			status = std.fail("%v", err)
		}
	}
	return status
}

// compileOne compiles one input to the file out, or to stdout when out is "".
func compileOne(in, out string, opts styl.Options, std stdio) error {
	if opts.SourceMap {
		if in == stdinName {
			return errors.New("-sourcemap needs a file to point at, not stdin")
		}
		opts.OutFile = filepath.Base(out)
		// The map is written next to the CSS; naming sources from there lets
		// DevTools fetch them (styles/app.styl → ../styles/app.styl for
		// -o out/app.css).
		opts.MapFile = out + ".map"
	}
	src, err := readInput(in, std)
	if err != nil {
		return err
	}
	opts.Filename = in
	if in == stdinName {
		opts.Filename, opts.BaseDir = "<stdin>", "."
	}
	res, err := styl.Build(src, opts)
	if err != nil {
		return err
	}

	css := res.CSS + "\n"
	if out == "" {
		_, err := io.WriteString(std.out, css)
		return err
	}
	if opts.SourceMap {
		css += "/*# sourceMappingURL=" + filepath.Base(opts.MapFile) + " */\n"
		if err := writeOutput(opts.MapFile, []byte(res.Map)); err != nil {
			return fmt.Errorf("writing source map: %w", err)
		}
	}
	if err := writeOutput(out, []byte(css)); err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}

// stdinName is the input that means stdin.
const stdinName = "-"

// readInput reads an input file, or stdin.
func readInput(in string, std stdio) (string, error) {
	if in == stdinName {
		b, err := io.ReadAll(std.in)
		return string(b), err
	}
	b, err := os.ReadFile(in)
	return string(b), err
}

// isTerminal reports whether r is a terminal, where waiting for a sheet to be
// typed is never what `styl` alone means. (/dev/null counts as one too, which
// suits scripts that run it with no input by mistake.)
func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err != nil || info.Mode()&os.ModeCharDevice != 0
}

// outputPaths returns where each input's CSS goes, "" for stdout. out is a file
// for a single input, and a directory for several, or when it is one already or
// is written with a trailing slash.
func outputPaths(inputs []string, out string) ([]string, error) {
	paths := make([]string, len(inputs))
	if out == "" {
		return paths, nil
	}
	info, err := os.Stat(out)
	exists := err == nil
	isDir := strings.HasSuffix(filepath.ToSlash(out), "/") || exists && info.IsDir()
	if len(inputs) == 1 && !isDir {
		paths[0] = out
		return paths, nil
	}
	if exists && !info.IsDir() {
		return nil, fmt.Errorf("-o %s is a file; %d inputs need a directory", out, len(inputs))
	}
	from := map[string]string{}
	for i, in := range inputs {
		if in == stdinName {
			return nil, errors.New("stdin has no name for a file in a directory; give -o a file name")
		}
		name := filepath.Base(in)
		name = strings.TrimSuffix(name, filepath.Ext(name)) + ".css"
		if other, dup := from[name]; dup {
			return nil, fmt.Errorf("%s and %s would both be written to %s", other, in, filepath.Join(out, name))
		}
		from[name] = in
		paths[i] = filepath.Join(out, name)
	}
	return paths, nil
}

// versionString describes the build: the module version of an installed
// binary, or the commit of one built from a checkout.
func versionString() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "(unknown version)"
	}
	setting := func(key string) string {
		for _, s := range info.Settings {
			if s.Key == key {
				return s.Value
			}
		}
		return ""
	}
	v := info.Main.Version
	if v == "" || v == "(devel)" {
		v = "(devel)"
		if rev := setting("vcs.revision"); rev != "" {
			v += " " + rev[:min(12, len(rev))]
			if setting("vcs.modified") == "true" {
				v += "+changes"
			}
		}
	}
	return v + " " + info.GoVersion
}

// writeOutput writes an output file, first creating any missing parent
// directories, so `-o build/css/app.css` works in a clean checkout as other
// compilers' -o does. Every subcommand's -o (and gen's -css) goes through it;
// fmt -w does not, since it only rewrites files that already exist.
func writeOutput(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, data, 0o644)
}
