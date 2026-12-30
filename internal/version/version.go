// Package version tells which build of go-styl a binary is.
package version

import "runtime/debug"

// String describes the build: the module version of an installed binary, or the
// commit of one built from a checkout, then the Go version. It comes from what
// the go command records in the binary, so there is no constant to forget when
// a version is tagged.
func String() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "(unknown version)"
	}
	return describe(info) + " " + info.GoVersion
}

func describe(info *debug.BuildInfo) string {
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	v, rev, modified := "(devel)", "", false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if rev != "" {
		v += " " + rev[:min(12, len(rev))]
		if modified {
			v += "+changes"
		}
	}
	return v
}
