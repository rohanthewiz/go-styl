package main

import (
	"bytes"
	"fmt"
	"io"
	"os"

	styl "github.com/rohanthewiz/go-styl"
)

// runFmt implements `styl fmt [-w] [-l] [files...]`, modeled on gofmt: with
// no files it formats stdin to stdout; with files it prints each formatted
// file, or with -w rewrites changed files in place, and with -l lists the
// files whose formatting differs. The exit status is 1 if any file failed
// to parse or format.
func runFmt(args []string, std stdio) int {
	fs := newFlags("styl fmt", "styl fmt [-w] [-l] [file.styl ...]", std)
	write := fs.Bool("w", false, "write the result back to each file instead of stdout")
	list := fs.Bool("l", false, "list files whose formatting differs")
	if status, ok := parseFlags(fs, args); !ok {
		return status
	}

	if fs.NArg() == 0 {
		if *write {
			return std.usageError("-w needs file arguments")
		}
		src, err := io.ReadAll(std.in)
		if err != nil {
			return std.fail("%v", err)
		}
		out, err := styl.Format(string(src))
		if err != nil {
			return std.fail("<stdin>: %v", err)
		}
		switch {
		case !*list:
			io.WriteString(std.out, out)
		case out != string(src):
			fmt.Fprintln(std.out, "<stdin>")
		}
		return 0
	}

	status := 0
	for _, path := range fs.Args() {
		src, err := os.ReadFile(path)
		if err != nil {
			status = std.fail("%v", err)
			continue
		}
		out, err := styl.Format(string(src))
		if err != nil {
			// Parse errors from Format carry "<input>:line:col"; name the file.
			status = std.fail("%s: %v", path, err)
			continue
		}
		changed := !bytes.Equal(src, []byte(out))
		if *list && changed {
			fmt.Fprintln(std.out, path)
		}
		if *write {
			if changed {
				if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
					status = std.fail("%v", err)
				}
			}
			continue
		}
		if !*list {
			io.WriteString(std.out, out)
		}
	}
	return status
}
