package eval

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Finding the files of an @import.

// importFiles is the filesystem imports are looked up in: Options.FS with
// slash-separated paths, or the OS with its own.
type importFiles struct {
	isFile func(p string) bool
	read   func(p string) ([]byte, error)
	join   func(elem ...string) string
	base   func(p string) string
	// sub returns a filesystem rooted at a directory, for globs.
	sub func(dir string) (fs.FS, error)
	// final turns a path found into the form the evaluator keeps.
	final func(p string) (string, error)
}

var osImports = importFiles{
	isFile: func(p string) bool {
		info, err := os.Stat(p)
		return err == nil && !info.IsDir()
	},
	read:  os.ReadFile,
	join:  filepath.Join,
	base:  filepath.Base,
	sub:   func(dir string) (fs.FS, error) { return os.DirFS(dir), nil },
	final: filepath.Abs,
}

func fsImports(fsys fs.FS) importFiles {
	return importFiles{
		isFile: func(p string) bool {
			if !fs.ValidPath(p) {
				return false
			}
			info, err := fs.Stat(fsys, p)
			return err == nil && !info.IsDir()
		},
		read:  func(p string) ([]byte, error) { return fs.ReadFile(fsys, p) },
		join:  path.Join,
		base:  path.Base,
		sub:   func(dir string) (fs.FS, error) { return fs.Sub(fsys, dir) },
		final: func(p string) (string, error) { return p, nil },
	}
}

// resolveImport locates the file(s) for a .styl import. It searches dir first,
// then each include path. With a non-nil fsys, resolution uses slash-separated
// fs.FS paths (a leading '/' is treated as the FS root); otherwise the OS
// filesystem, returning absolute paths. See importFiles.find and glob for what
// a path can match.
func resolveImport(fsys fs.FS, dir, imp string, includePaths []string) ([]string, error) {
	files := osImports
	bases := append([]string{dir}, includePaths...)
	switch {
	case fsys != nil:
		files = fsImports(fsys)
		if strings.HasPrefix(imp, "/") {
			imp = strings.TrimPrefix(imp, "/")
			bases = []string{"."}
		} else if dir == "" {
			bases[0] = "."
		}
	case filepath.IsAbs(imp):
		bases = []string{""}
	}

	for _, base := range bases {
		var found []string
		if isGlob(imp) {
			var err error
			if found, err = files.glob(base, imp); err != nil {
				return nil, fmt.Errorf("@import %q: %w", imp, err)
			}
		} else if p, ok := files.find(base, imp); ok {
			found = []string{p}
		}
		if len(found) == 0 {
			continue
		}
		for i, p := range found {
			var err error
			if found[i], err = files.final(p); err != nil {
				return nil, err
			}
		}
		return found, nil
	}
	return nil, fmt.Errorf("@import %q: file not found", imp)
}

// find looks an import up below one base directory. `@import 'card'` is the
// first of these there is, in Stylus's order:
//
//	card  card.styl            the path itself
//	card/index.styl            a directory's index
//	card/card.styl             or its file of the same name
//	node_modules/card/…        a package: what its package.json calls main,
//	                           or the directory as above
//	node_modules/card.styl/…   the same for a package with that suffix
func (files importFiles) find(base, imp string) (string, bool) {
	join := func(elem ...string) string {
		if base == "" { // an absolute path
			return files.join(elem...)
		}
		return files.join(append([]string{base}, elem...)...)
	}
	if p := join(imp); files.isFile(p) {
		return p, true
	} else if files.isFile(p + ".styl") {
		return p + ".styl", true
	}
	if p, ok := files.index(join(imp)); ok || base == "" {
		return p, ok
	}

	for _, dir := range []string{join("node_modules", imp), join("node_modules", imp+".styl")} {
		if data, err := files.read(files.join(dir, "package.json")); err == nil {
			var pkg struct{ Main string }
			// A package.json that can't be read has no main, like most.
			_ = json.Unmarshal(data, &pkg)
			if p := files.join(dir, pkg.Main); pkg.Main != "" && strings.HasSuffix(pkg.Main, ".styl") && files.isFile(p) {
				return p, true
			}
		}
		if p, ok := files.index(dir); ok {
			return p, true
		}
	}
	return "", false
}

// index returns the file an import of a directory means.
func (files importFiles) index(dir string) (string, bool) {
	name := strings.TrimSuffix(files.base(dir), ".styl") + ".styl"
	for _, p := range []string{files.join(dir, "index.styl"), files.join(dir, name)} {
		if files.isFile(p) {
			return p, true
		}
	}
	return "", false
}

// isGlob reports whether an import path contains glob metacharacters.
func isGlob(imp string) bool {
	return strings.ContainsAny(imp, "*?[")
}

// globPattern appends ".styl" to a glob that doesn't already name that
// extension, as Stylus does, so `_styl/*` matches only the .styl partials in
// the directory and skips any .css or other files beside them.
func globPattern(imp string) string {
	if strings.HasSuffix(strings.ToLower(imp), ".styl") {
		return imp
	}
	return imp + ".styl"
}

// glob returns every file below base that imp matches, sorted by path so that
// imports run in a stable order (_a before _b), as in Stylus. `*` stays in one
// directory and `**` is any number of them, including none.
func (files importFiles) glob(base, imp string) ([]string, error) {
	// The part before the first wildcard is an ordinary path, which may have
	// `..` in it or characters that mean something in a pattern.
	segs := strings.Split(filepath.ToSlash(globPattern(imp)), "/")
	n := slices.IndexFunc(segs, isGlob)
	dir := strings.Join(segs[:n], "/")
	if strings.HasPrefix(imp, "/") && dir == "" {
		dir = "/"
	}
	dir = files.join(base, dir)
	if dir == "" {
		dir = "."
	}
	pattern := strings.Join(segs[n:], "/")
	if _, err := path.Match(pattern, ""); err != nil {
		return nil, err
	}
	sub, err := files.sub(dir)
	if err != nil {
		return nil, nil // not a path in this filesystem
	}
	matches, err := globStar(sub, pattern)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(matches))
	for i, m := range matches {
		out[i] = files.join(dir, m)
	}
	return out, nil
}

// globStar is fs.Glob for files, with `**` as a segment of the pattern. Like
// npm's glob, `**` skips directories whose name starts with a dot.
func globStar(fsys fs.FS, pattern string) ([]string, error) {
	segs := strings.Split(pattern, "/")
	at := slices.Index(segs, "**")
	if at < 0 {
		matches, err := fs.Glob(fsys, pattern)
		return slices.DeleteFunc(matches, func(m string) bool {
			info, err := fs.Stat(fsys, m)
			return err != nil || info.IsDir()
		}), err
	}
	tops := []string{"."}
	if at > 0 {
		var err error
		if tops, err = fs.Glob(fsys, strings.Join(segs[:at], "/")); err != nil {
			return nil, err
		}
	}
	rest := strings.Join(segs[at+1:], "/")
	if rest == "" {
		rest = "*"
	}
	var out []string
	for _, top := range tops {
		err := fs.WalkDir(fsys, top, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return nil // unreadable, so nothing in it matches
			case !d.IsDir():
				return nil
			case p != top && strings.HasPrefix(d.Name(), "."):
				return fs.SkipDir
			}
			sub, err := fs.Sub(fsys, p)
			if err != nil {
				return err
			}
			matches, err := globStar(sub, rest)
			for _, m := range matches {
				out = append(out, path.Join(p, m))
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	// A second `**` can reach a file in more than one way.
	slices.Sort(out)
	return slices.Compact(out), nil
}
