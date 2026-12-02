package golang

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	for text, want := range map[string]string{
		"":           "",
		"latest":     "",
		"1.27.4":     "go1.27.4",
		"go1.27.4":   "go1.27.4",
		" Go1.28RC1": "go1.28rc1",
		"1.27":       "go1.27",
		"1":          "go1",
	} {
		if got, err := Parse(text); err != nil || got != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", text, got, err, want)
		}
	}
	for _, text := range []string{"tip", "1.27.4.1", "../1.27", "1.27.4-foo", "v1.27", "1.x", "go", "1.27 4"} {
		var invalid *InvalidError
		if got, err := Parse(text); !errors.As(err, &invalid) {
			t.Errorf("Parse(%q) = %q, %v; want an InvalidError", text, got, err)
		}
	}
}

func TestFind(t *testing.T) {
	// Out of order, as go.dev's own list is in places.
	releases := []Release{
		{Version: "go1.28rc1"},
		{Version: "go1.27.9", Stable: true},
		{Version: "go1.27.10", Stable: true},
		{Version: "go1.27rc1"},
		{Version: "go1.20.14", Stable: true},
		{Version: "go1.20", Stable: true},
		{Version: "go1.9.2rc2"},
	}
	for name, want := range map[string]string{
		"":          "go1.27.10",
		"go1.27":    "go1.27.10",
		"go1.27.9":  "go1.27.9",
		"go1.27rc1": "go1.27rc1",
		"go1.28rc1": "go1.28rc1",
		"go1.20":    "go1.20",
	} {
		if got, err := Find(releases, name); err != nil || got.Version != want {
			t.Errorf("Find(%q) = %q, %v; want %q", name, got.Version, err, want)
		}
	}
	for _, name := range []string{"go1.28", "go1.27.11", "go1.99"} {
		var invalid *InvalidError
		if got, err := Find(releases, name); !errors.As(err, &invalid) {
			t.Errorf("Find(%q) = %q, %v; want an InvalidError", name, got.Version, err)
		}
	}
	var invalid *InvalidError
	if _, err := Find(nil, ""); err == nil || errors.As(err, &invalid) {
		t.Errorf("Find in no releases: %v; want an error that is not the caller's", err)
	}
}

func TestReleaseFile(t *testing.T) {
	release := Release{Files: []File{
		{Filename: "old.pkg", OS: "darwin", Arch: "amd64", Kind: Installer},
		{Filename: "new.pkg", OS: "darwin", Arch: "amd64", Kind: Installer},
		{Filename: "arm.tar.gz", OS: "linux", Arch: "armv6l", Kind: Archive},
	}}
	if file, ok := release.File("darwin", "amd64", Installer); !ok || file.Filename != "new.pkg" {
		t.Errorf("darwin installer = %q, %v", file.Filename, ok)
	}
	if file, ok := release.File("linux", "arm", Archive); !ok || file.Filename != "arm.tar.gz" {
		t.Errorf("linux/arm archive = %q, %v", file.Filename, ok)
	}
	if file, ok := release.File("windows", "amd64", Installer); ok {
		t.Errorf("windows installer = %q", file.Filename)
	}
}
