// Package version holds build metadata injected at link time.
package version

import (
	"encoding/json"
	"fmt"
	"runtime"
)

var (
	// Version is updated by release-please in release PRs.
	Version = "0.4.0" // x-release-please-version
	Commit  = "none"
	Date    = "unknown"
)

// Info is the machine-readable build description.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	Date      string `json:"date"`
	GoVersion string `json:"go_version"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

// Current returns the build metadata.
func Current() Info {
	return Info{
		Version:   Version,
		Commit:    Commit,
		Date:      Date,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
}

// String formats the human-readable version line.
func String() string {
	return fmt.Sprintf("offbox %s (commit %s, built %s, %s/%s, %s)",
		Version, Commit, Date, runtime.GOOS, runtime.GOARCH, runtime.Version())
}

// JSON returns the indented JSON metadata.
func JSON() string {
	b, _ := json.MarshalIndent(Current(), "", "  ")
	return string(b)
}
