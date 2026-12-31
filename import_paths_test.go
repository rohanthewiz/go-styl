package styl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// importPathFiles is one tree for TestImportPaths, which looks it up through an
// fs.FS and on disk.
var importPathFiles = map[string]string{
	"s/card/card.styl":                         ".card\n  top 0\n",
	"s/deep/one.styl":                          ".one\n  top 0\n",
	"s/deep/a/two.styl":                        ".two\n  top 0\n",
	"s/deep/a/b/three.styl":                    ".three\n  top 0\n",
	"s/deep/.hidden/no.styl":                   ".no\n  top 0\n",
	"s/parts/first.styl":                       "@import 'parts/second'\n",
	"s/parts/second.styl":                      ".second\n  top 0\n",
	"s/node_modules/pkg/package.json":          `{"main": "lib/main.styl"}`,
	"s/node_modules/pkg/lib/main.styl":         ".pkg\n  top 0\n",
	"s/node_modules/plain.styl/index.styl":     ".plain\n  top 0\n",
	"s/node_modules/js/package.json":           `{"main": "index.js"}`,
	"s/node_modules/js/index.js":               "module.exports = 1",
	"s/node_modules/js/index.styl":             ".js\n  top 0\n",
	"s/node_modules/broken/package.json":       "{",
	"s/node_modules/broken/broken.styl":        ".broken\n  top 0\n",
	"s/node_modules/@scope/theme/package.json": `{"main": "theme.styl"}`,
	"s/node_modules/@scope/theme/theme.styl":   ".theme\n  top 0\n",
}

// TestImportPaths covers what @import can name (N-072). All rows match Stylus
// 0.64, except that `**` doesn't follow symbolic links.
func TestImportPaths(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"a directory's file of the same name", "@import 'card'", ".card{top:0}"},
		{"any depth", "@import 'deep/**/*'", ".three{top:0}.two{top:0}.one{top:0}"},
		{"any depth, by name", "@import './deep/**/t*.styl'", ".three{top:0}.two{top:0}"},
		{"beside the entry sheet", "@import 'parts/first'", ".second{top:0}"},
		{"a package's main", "@import 'pkg'", ".pkg{top:0}"},
		{"a package with the suffix", "@import 'plain'", ".plain{top:0}"},
		{"a package with another main", "@import 'js'", ".js{top:0}"},
		{"a package.json that doesn't parse", "@import 'broken'", ".broken{top:0}"},
		{"a scoped package", "@import '@scope/theme'", ".theme{top:0}"},
		{"a variable", "p = 'deep/one'\n@import p", ".one{top:0}"},
		{"an expression", "d = 'deep'\n@import d + '/one'", ".one{top:0}"},
		{"a parameter", "get(p)\n  @import p\nget('deep/one')", ".one{top:0}"},
		{"no quotes", "@import deep/one", ".one{top:0}"},
		{"a variable with a CSS file", "p = 'x.css'\n@import p", `@import "x.css";`},
		{"conditions", `@import "a.css" layer(x) screen and (color)`, `@import "a.css" layer(x) screen and (color);`},
	}
	root := t.TempDir()
	mem := fstest.MapFS{}
	for name, data := range importPathFiles {
		mem[name] = &fstest.MapFile{Data: []byte(data)}
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for where, opts := range map[string]Options{
				"fs.FS": {FS: mem, BaseDir: "s"},
				"disk":  {BaseDir: filepath.Join(root, "s")},
			} {
				got, err := Compile(c.src+"\n", opts)
				if err != nil {
					t.Errorf("%s: %v", where, err)
				} else if got != c.want {
					t.Errorf("%s: got %s\nwant %s", where, got, c.want)
				}
			}
		})
	}
}

// A package can't point outside the filesystem a sandboxed sheet is given.
func TestImportPackageStaysInFS(t *testing.T) {
	fsys := fstest.MapFS{"node_modules/x/package.json": &fstest.MapFile{Data: []byte(`{"main": "../../../etc/x.styl"}`)}}
	_, err := Compile("@import 'x'\n", Options{FS: fsys})
	if err == nil || !strings.Contains(err.Error(), "file not found") {
		t.Errorf("got %v, want a file-not-found error", err)
	}
}
