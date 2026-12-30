package difftest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	styl "github.com/rohanthewiz/go-styl"
)

// upstreamDir holds the fetched suite, relative to this package.
const upstreamDir = "upstream"

// upstreamSkips are the cases that need a setting only the JavaScript API has.
// Upstream's test/run.js turns each one on for the cases whose name contains
// the key, so the same substring selects them here.
var upstreamSkips = map[string]string{
	"include":  "`include css` (inline a .css import)",
	"prefix.":  "`prefix` (prefix every class name)",
	"hoist.":   "`hoist atrules`",
	"resolver": "a url() replaced by stylus.resolver()",
}

// TestUpstreamSuite compiles the cases that ship with the reference compiler
// (test/cases in the stylus repo) with both compilers and compares the
// output, with its own ratchet file, upstream_known_diffs.txt.
//
// The corpus of TestDifferential was written alongside go-styl, so it shows
// that supported features stay correct but says little about what is missing.
// These cases weren't, so their score is the one to read as compatibility.
//
// Both sides compile compressed and go through normalize, as in
// TestDifferential. The suite's own expected .css files aren't used: they are
// expanded output, which would add formatting differences to every case.
//
// Fetch the suite first with difftest/fetch_upstream.sh; without it the test
// skips.
func TestUpstreamSuite(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found in PATH; skipping the upstream suite")
	}
	if _, err := os.Stat(filepath.Join("node_modules", "stylus", "package.json")); err != nil {
		t.Skip("stylus npm package not installed; run: npm install --prefix difftest")
	}
	if _, err := os.Stat(filepath.Join(upstreamDir, "VERSION")); err != nil {
		t.Skip("upstream suite not fetched; run: difftest/fetch_upstream.sh")
	}

	files := upstreamFiles(t)
	if len(files) == 0 {
		t.Fatal("no upstream cases found")
	}

	// The include paths upstream's runner sets for every case.
	var include []string
	for _, dir := range []string{"images", "cases/import.basic"} {
		abs, err := filepath.Abs(filepath.Join(upstreamDir, filepath.FromSlash(dir)))
		if err != nil {
			t.Fatal(err)
		}
		include = append(include, abs)
	}
	ref := compileStylus(t, nodeBin, files, include)

	opts := styl.Options{
		IncludePaths: include,
		Warn:         func(string) {}, // some cases test warn(); keep the log clean
	}
	var outcomes []outcome
	for _, f := range files {
		outcomes = append(outcomes, compare(f, opts, ref[f]))
	}
	checkKnownDiffs(t, "upstream_known_diffs.txt", outcomes)
	t.Logf("upstream suite score: %s vs reference stylus", score(outcomes))
}

// upstreamFiles returns the applicable cases as repo-root-relative slash
// paths, in name order. Files in subdirectories are partials.
func upstreamFiles(t *testing.T) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(upstreamDir, "cases", "*.styl"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
next:
	for _, m := range matches {
		name := filepath.Base(m)
		for sub := range upstreamSkips {
			if strings.Contains(name, sub) {
				continue next
			}
		}
		out = append(out, "difftest/"+filepath.ToSlash(m))
	}
	return out
}
