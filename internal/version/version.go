// Package version reports the version of this build.
package version

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strconv"
	"time"
)

var (
	// ProjectName is the canonical project name.
	ProjectName = "pomerium-datasource"
	// ProjectURL is the canonical project url.
	ProjectURL = "https://www.pomerium.com"
	// Version is the module version of this build.
	Version = "v0.0.0"
	// GitCommit is the full git commit hash this binary was built from.
	GitCommit = ""
	// Timestamp is the time of the git commit this binary was built from, as a
	// UNIX timestamp.
	Timestamp = ""

	runtimeVersion = runtime.Version()
)

func init() {
	if info, ok := debug.ReadBuildInfo(); ok {
		setFromBuildInfo(info)
	}
}

// setFromBuildInfo populates the version variables from the module and
// version control information the go command embeds in binaries it builds.
func setFromBuildInfo(info *debug.BuildInfo) {
	if v := info.Main.Version; v != "" && v != "(devel)" {
		Version = v
	}
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			GitCommit = s.Value
		case "vcs.time":
			if t, err := time.Parse(time.RFC3339, s.Value); err == nil {
				Timestamp = strconv.FormatInt(t.Unix(), 10)
			}
		}
	}
}

// FullVersion returns the same thing as Version.
func FullVersion() string {
	return Version
}

// UserAgent returns a user-agent string as specified in RFC 2616:14.43
// https://tools.ietf.org/html/rfc2616
func UserAgent() string {
	return fmt.Sprintf("%s/%s (+%s; %s; %s)", ProjectName, Version, ProjectURL, GitCommit[:min(len(GitCommit), 12)], runtimeVersion)
}
