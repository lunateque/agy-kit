package main

import (
	"runtime/debug"
	"testing"
)

func TestFormatVersion(t *testing.T) {
	cases := []struct {
		ver, rev, built string
		want            string
	}{
		{"dev", "none", "unknown", "agy-kit dev"},
		{"0.2.0", "abc1234", "2026-04-20T00:00:00Z", "agy-kit 0.2.0 (commit abc1234, built 2026-04-20T00:00:00Z)"},
		{"0.2.0", "abc1234", "unknown", "agy-kit 0.2.0 (commit abc1234)"},
		{"0.2.0", "none", "2026-04-20T00:00:00Z", "agy-kit 0.2.0 (built 2026-04-20T00:00:00Z)"},
	}
	for _, tc := range cases {
		if got := formatVersion(tc.ver, tc.rev, tc.built); got != tc.want {
			t.Fatalf("formatVersion(%q, %q, %q) = %q, want %q", tc.ver, tc.rev, tc.built, got, tc.want)
		}
	}
}

func TestResolveVersionMetaFallback(t *testing.T) {
	info := &debug.BuildInfo{
		Main: debug.Module{Version: "v0.2.0"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "1234567890abcdef"},
			{Key: "vcs.time", Value: "2026-04-20T12:00:00Z"},
		},
	}
	ver, rev, built := resolveVersionMeta("dev", "none", "unknown", info)
	if ver != "v0.2.0" || rev != "1234567890ab" || built != "2026-04-20T12:00:00Z" {
		t.Fatalf("got (%q, %q, %q), want (v0.2.0, 1234567890ab, 2026-04-20T12:00:00Z)", ver, rev, built)
	}

	// Explicit ldflags override BuildInfo.
	ver2, rev2, built2 := resolveVersionMeta("0.3.0", "deadbeef", "2026-05-01T00:00:00Z", info)
	if ver2 != "0.3.0" || rev2 != "deadbeef" || built2 != "2026-05-01T00:00:00Z" {
		t.Fatalf("ldflags were overridden: got (%q, %q, %q)", ver2, rev2, built2)
	}
}
