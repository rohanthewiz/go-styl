package version

import (
	"runtime/debug"
	"testing"
)

func TestDescribe(t *testing.T) {
	setting := func(k, v string) debug.BuildSetting { return debug.BuildSetting{Key: k, Value: v} }
	rev := setting("vcs.revision", "0123456789abcdef0123")
	for _, c := range []struct {
		version  string
		settings []debug.BuildSetting
		want     string
	}{
		{"v0.3.0", nil, "v0.3.0"},
		{"(devel)", nil, "(devel)"},
		{"(devel)", []debug.BuildSetting{rev, setting("vcs.modified", "false")}, "(devel) 0123456789ab"},
		{"", []debug.BuildSetting{rev, setting("vcs.modified", "true")}, "(devel) 0123456789ab+changes"},
	} {
		info := &debug.BuildInfo{Settings: c.settings}
		info.Main.Version = c.version
		if got := describe(info); got != c.want {
			t.Errorf("%q %v: got %q, want %q", c.version, c.settings, got, c.want)
		}
	}
}
