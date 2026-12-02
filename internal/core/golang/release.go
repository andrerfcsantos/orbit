// Package golang is the domain of `orb go`: Go's versions, its releases, and the
// file of a release that suits a machine.
package golang

import (
	"errors"
	"go/version"
	"regexp"
	"slices"
	"strings"
)

// InvalidError is a version that names no Go release.
type InvalidError struct{ reason string }

func (e *InvalidError) Error() string { return e.reason }

// Kind is what a release's file is.
type Kind string

// The kinds of file go.dev lists that Go can be installed from.
const (
	Archive   Kind = "archive"
	Installer Kind = "installer"
)

// File is one download of a release.
type File struct {
	Filename string `json:"filename"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Version  string `json:"version"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	Kind     Kind   `json:"kind"`
}

// Release is a version of Go as go.dev lists it.
type Release struct {
	// Version is the release's name, such as go1.27.4 or go1.28rc1.
	Version string `json:"version"`
	Stable  bool   `json:"stable"`
	Files   []File `json:"files"`
}

// File is the release's file of a kind for a machine. Releases from before Go
// 1.5 have one for each of several macOS versions: the newest is last.
func (r Release) File(goos, goarch string, kind Kind) (File, bool) {
	if goos == "linux" && goarch == "arm" {
		goarch = "armv6l"
	}
	for _, file := range slices.Backward(r.Files) {
		if file.OS == goos && file.Arch == goarch && file.Kind == kind {
			return file, true
		}
	}
	return File{}, false
}

// versionPattern is every version Go has released: go1, go1.27, go1.27.4,
// go1.28rc1.
var versionPattern = regexp.MustCompile(`^go[0-9]+(\.[0-9]+){0,2}((alpha|beta|rc)[0-9]+)?$`)

// Valid reports whether name is spelled as a Go version, go prefix and all.
func Valid(name string) bool { return versionPattern.MatchString(name) && version.IsValid(name) }

// Parse reads a version as the user writes it, with or without the go prefix,
// as go1.27.4. Empty or "latest" is the latest release, and reads as "".
func Parse(text string) (string, error) {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" || text == "latest" {
		return "", nil
	}
	name := "go" + strings.TrimPrefix(text, "go")
	if !Valid(name) {
		return "", &InvalidError{"that is not a Go version, such as 1.27.4, 1.27 or 1.28rc1"}
	}
	return name, nil
}

// Find is the release a parsed version names: the one of that exact name, or
// else the newest stable one of that line (go1.27 is go1.27.4). "" is the newest
// stable one of all.
func Find(releases []Release, name string) (Release, error) {
	var newest Release
	preRelease := ""
	for _, release := range releases {
		if !Valid(release.Version) {
			continue
		}
		if name != "" && release.Version == name {
			return release, nil
		}
		if name != "" && version.Lang(release.Version) != name {
			continue
		}
		if !release.Stable {
			if preRelease == "" || version.Compare(release.Version, preRelease) > 0 {
				preRelease = release.Version
			}
			continue
		}
		if newest.Version == "" || version.Compare(release.Version, newest.Version) > 0 {
			newest = release
		}
	}
	switch {
	case newest.Version != "":
		return newest, nil
	case name == "":
		return Release{}, errors.New("go.dev lists no stable release of Go")
	case preRelease != "":
		return Release{}, &InvalidError{"that version has no stable release yet: its newest pre-release is " + preRelease}
	}
	return Release{}, &InvalidError{"there is no such release of Go"}
}

// Compare orders two versions, oldest first.
func Compare(a, b string) int { return version.Compare(a, b) }
