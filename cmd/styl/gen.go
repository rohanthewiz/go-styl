package main

import styl "github.com/rohanthewiz/go-styl"

// runGen implements `styl gen`: extract the class/ID/keyframes/variable
// manifest of a stylesheet and emit it as a Go constants file.
func runGen(args []string, std stdio) int {
	var (
		outPath string
		pkg     string
		scoped  bool
		cssOut  string
		common  compileFlags
	)
	fs := newFlags("styl gen", "styl gen [flags] <input.styl>", std)
	fs.StringVar(&outPath, "o", "", "write Go source to this file instead of stdout")
	fs.StringVar(&pkg, "pkg", "css", "package name for the generated file")
	fs.BoolVar(&scoped, "scoped", false, "compile as a scoped component (styl.Component): class and keyframes constants hold the hashed names")
	fs.StringVar(&cssOut, "css", "", "with -scoped, also write the scoped CSS to this file")
	common.register(fs)
	if status, ok := parseFlags(fs, args); !ok {
		return status
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	if cssOut != "" && !scoped {
		return std.usageError("-css requires -scoped")
	}

	// Both paths yield a Manifest for the same GoSource renderer; a scoped
	// one differs only in carrying the local -> hashed name map.
	opts := styl.Options{Globals: common.globals, IncludePaths: common.include}
	var manifest *styl.Manifest
	if scoped {
		opts.Pretty = true
		comp, err := styl.ComponentFile(fs.Arg(0), opts)
		if err != nil {
			return std.fail("%v", err)
		}
		manifest = comp.Manifest
		if cssOut != "" {
			if err := writeOutput(cssOut, []byte(comp.CSS+"\n")); err != nil {
				return std.fail("writing CSS: %v", err)
			}
		}
	} else {
		var err error
		manifest, err = styl.ExtractFile(fs.Arg(0), opts)
		if err != nil {
			return std.fail("%v", err)
		}
	}
	src, err := manifest.GoSource(pkg)
	if err != nil {
		return std.fail("%v", err)
	}

	if outPath == "" {
		std.out.Write(src)
		return 0
	}
	if err := writeOutput(outPath, src); err != nil {
		return std.fail("writing output: %v", err)
	}
	return 0
}
