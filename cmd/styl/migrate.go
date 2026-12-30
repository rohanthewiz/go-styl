package main

import (
	"fmt"
	"io"
	"path/filepath"

	styl "github.com/rohanthewiz/go-styl"
)

// runMigrate implements `styl migrate`: convert a Stylus file to modern,
// nested CSS, printing the review notes to stderr.
func runMigrate(args []string, std stdio) int {
	var (
		outPath string
		mopts   styl.MigrateOptions
		quiet   bool
		common  compileFlags
	)
	fs := newFlags("styl migrate", "styl migrate [flags] <input.styl>  (- for stdin)", std)
	fs.StringVar(&outPath, "o", "", "write CSS to this file instead of stdout")
	fs.BoolVar(&mopts.NoNotes, "no-notes", false, "omit the inline /* styl-migrate: … */ review comments")
	fs.BoolVar(&mopts.NoVars, "no-vars", false, "inline all variables instead of emitting custom properties")
	fs.BoolVar(&mopts.NoComments, "no-comments", false, "drop the source's comments instead of carrying them into the CSS")
	fs.BoolVar(&mopts.Split, "split", false, "write each imported .styl file as its own CSS file (needs -o <dir>)")
	fs.StringVar(&mopts.TokensFile, "tokens", "", "with -split, the shared custom-property file (default tokens.css)")
	fs.BoolVar(&quiet, "q", false, "don't list the review notes on stderr")
	common.register(fs)
	if status, ok := parseFlags(fs, args); !ok {
		return status
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	if mopts.Split && outPath == "" {
		return std.usageError("-split writes several files; give an output directory with -o")
	}

	in := fs.Arg(0)
	if mopts.Split && in == stdinName {
		return std.usageError("-split names the files after the input, so it can't be stdin")
	}
	src, err := readInput(in, std)
	if err != nil {
		return std.fail("%v", err)
	}
	opts := styl.Options{Globals: common.globals, IncludePaths: common.include, Filename: in}
	if in == stdinName {
		opts.Filename, opts.BaseDir = "<stdin>", "."
	}
	res, err := styl.Migrate(src, opts, mopts)
	if err != nil {
		return std.fail("%v", err)
	}

	if !quiet && len(res.Notes) > 0 {
		for _, n := range res.Notes {
			fmt.Fprintln(std.err, n)
		}
		fmt.Fprintf(std.err, "%d note(s) to review\n", len(res.Notes))
	}

	switch {
	case mopts.Split:
		return writeSplit(outPath, res.Files, quiet, std)
	case outPath == "":
		io.WriteString(std.out, res.CSS)
		return 0
	}
	if err := writeOutput(outPath, []byte(res.CSS)); err != nil {
		return std.fail("writing output: %v", err)
	}
	return 0
}

// writeSplit writes a -split migration's files under dir, creating dir and
// subdirectories as the paths need (writeOutput). Paths come from the migration (never
// absolute, never above the output root), so they are joined as given.
func writeSplit(dir string, files []styl.MigratedFile, quiet bool, std stdio) int {
	for _, f := range files {
		dst := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := writeOutput(dst, []byte(f.CSS)); err != nil {
			return std.fail("writing output: %v", err)
		}
		if !quiet {
			fmt.Fprintln(std.err, "wrote", dst)
		}
	}
	return 0
}
