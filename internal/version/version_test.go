package version

import (
	"runtime"
	"runtime/debug"
	"testing"
)

func TestSetFromBuildInfo(t *testing.T) {
	origVersion, origGitCommit, origTimestamp := Version, GitCommit, Timestamp
	t.Cleanup(func() { Version, GitCommit, Timestamp = origVersion, origGitCommit, origTimestamp })

	Version, GitCommit, Timestamp = "v0.0.0", "", ""
	setFromBuildInfo(&debug.BuildInfo{
		Main: debug.Module{Path: "github.com/pomerium/datasource", Version: "v0.19.0"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "314501b7c0ffee314501b7c0ffee314501b7c0ff"},
			{Key: "vcs.time", Value: "2026-12-16T12:00:00Z"},
		},
	})
	if Version != "v0.19.0" {
		t.Errorf("Version = %q", Version)
	}
	if GitCommit != "314501b7c0ffee314501b7c0ffee314501b7c0ff" {
		t.Errorf("GitCommit = %q", GitCommit)
	}
	if Timestamp != "1797422400" {
		t.Errorf("Timestamp = %q", Timestamp)
	}

	Version = "v0.0.0"
	setFromBuildInfo(&debug.BuildInfo{Main: debug.Module{Version: "(devel)"}})
	if Version != "v0.0.0" {
		t.Errorf("Version = %q, want default for (devel)", Version)
	}
}

func TestUserAgent(t *testing.T) {
	origVersion, origGitCommit := Version, GitCommit
	t.Cleanup(func() { Version, GitCommit = origVersion, origGitCommit })

	Version, GitCommit = "v1.0.0", "314501b7c0ffee314501b7c0ffee314501b7c0ff"
	want := "pomerium-datasource/v1.0.0 (+https://www.pomerium.com; 314501b7c0ff; " + runtime.Version() + ")"
	if got := UserAgent(); got != want {
		t.Errorf("UserAgent() = %q, want %q", got, want)
	}
}
