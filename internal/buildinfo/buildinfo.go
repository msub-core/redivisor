// Package buildinfo exposes version and build metadata that are injected
// at link time via -ldflags by goreleaser (and by the Makefile during
// local development).
package buildinfo

import (
	"fmt"
	"runtime"
	"runtime/debug"
)

// These variables are overridden at build time:
//
//	-ldflags "-X github.com/lee101570/redivisor/internal/buildinfo.version=v0.1.0 ..."
//
// When unset (typical for `go run` or `go install`), Info() falls back to
// runtime/debug.ReadBuildInfo so unversioned builds still report something
// useful.
var (
	version = ""
	commit  = ""
	date    = ""
)

// Info is a snapshot of build metadata for a running redivisor binary.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
	GoVersion string `json:"go_version"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

// Get returns the current build info, falling back to runtime/debug data
// when ldflags were not provided.
func Get() Info {
	v, c, d := version, commit, date

	if v == "" || c == "" {
		if bi, ok := debug.ReadBuildInfo(); ok {
			if v == "" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
				v = bi.Main.Version
			}
			if c == "" {
				for _, s := range bi.Settings {
					switch s.Key {
					case "vcs.revision":
						c = s.Value
					case "vcs.time":
						if d == "" {
							d = s.Value
						}
					}
				}
			}
		}
	}

	if v == "" {
		v = "dev"
	}
	if c == "" {
		c = "unknown"
	}
	if d == "" {
		d = "unknown"
	}

	return Info{
		Version:   v,
		Commit:    c,
		BuildDate: d,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
}

// String returns a human-friendly one-line summary, e.g.
//
//	redivisor v0.1.0 (commit abc1234, built 2026-05-13, go1.23, linux/amd64)
func (i Info) String() string {
	return fmt.Sprintf(
		"redivisor %s (commit %s, built %s, %s, %s/%s)",
		i.Version, shortCommit(i.Commit), i.BuildDate, i.GoVersion, i.OS, i.Arch,
	)
}

func shortCommit(c string) string {
	const n = 7
	if len(c) > n {
		return c[:n]
	}
	return c
}
