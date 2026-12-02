// Package golang is `orb go`'s use cases: installing Go, updating it, and listing
// the versions installed.
package golang

import (
	"context"
	"errors"
	"fmt"
	"os"

	core "github.com/andrerfcsantos/orbit/internal/core/golang"
	platformgolang "github.com/andrerfcsantos/orbit/internal/platform/golang"
	"github.com/andrerfcsantos/orbit/internal/platform/logging"
	"go.uber.org/zap"
)

// Releases is where Go's releases come from.
type Releases interface {
	List(ctx context.Context, all bool) ([]core.Release, error)
	Download(ctx context.Context, file core.File, dir string, progress func(done int64)) (string, error)
}

// Machine is the computer Go is installed on.
type Machine interface {
	// Kind is the file the default Go is installed from.
	Kind() core.Kind
	// InRoot is the Go installed as the default, OnPath the one the go command
	// runs. Either is nil when there is none.
	InRoot() *platformgolang.Installation
	OnPath(ctx context.Context) *platformgolang.Installation
	Standalone(ctx context.Context) ([]platformgolang.Installation, error)
	FindStandalone(ctx context.Context, version string) *platformgolang.Installation

	CheckRoot() error
	NeedsSudo() bool
	InstallDefault(ctx context.Context, path, version string) error
	InstallStandalone(ctx context.Context, version string) (platformgolang.Installation, error)
}

// Stage is a step of an install.
type Stage string

// The steps of an install.
const (
	Downloading Stage = "downloading"
	Installing  Stage = "installing"
	// Failed is a download that did not finish.
	Failed Stage = "failed"
)

// Progress is how far an install is.
type Progress struct {
	Stage   Stage
	Version string
	// Done and Total are the bytes downloaded, and to download.
	Done, Total int64
	// Sudo is whether installing needs administrator rights, so may ask for a
	// password.
	Sudo bool
}

// Service installs Go and finds what is installed.
type Service struct {
	Releases     Releases
	Machine      Machine
	GOOS, GOARCH string
	// Progress, when given, is told what is being done.
	Progress func(Progress)
}

// Result is what an install did.
type Result struct {
	Version    string
	Standalone bool
	// Changed is false when that version was installed already.
	Changed bool
	// Previous is the default version replaced, if any.
	Previous string
	// Installed is the Go there is now.
	Installed platformgolang.Installation
	// OnPath is what the go command runs after installing the default, nil when
	// there is no such command, and Shadowed whether that is some other Go.
	OnPath   *platformgolang.Installation
	Shadowed bool
}

// Versions is what is installed.
type Versions struct {
	// Default is the Go the go command runs, or would were it on the PATH; nil
	// when there is none.
	Default *platformgolang.Installation `json:"default"`
	// Hidden is the Go in orb's own root when the go command runs another.
	Hidden     *platformgolang.Installation  `json:"hidden"`
	Standalone []platformgolang.Installation `json:"standalone"`
}

// Resolve finds the release a version names, as core.Parse reads it: the latest
// when empty. A version there is no release of is a *core.InvalidError.
func (s Service) Resolve(ctx context.Context, text string) (core.Release, error) {
	name, err := core.Parse(text)
	if err != nil {
		return core.Release{}, err
	}
	releases, err := s.Releases.List(ctx, name != "")
	if err != nil {
		return core.Release{}, stopped(ctx, err)
	}
	release, err := core.Find(releases, name)
	if err != nil {
		return core.Release{}, err
	}
	logging.AddFields(ctx, zap.String("go.version", release.Version))
	return release, nil
}

// InstallStandalone installs a release as a command of its own, such as go1.27.4.
func (s Service) InstallStandalone(ctx context.Context, release core.Release) (Result, error) {
	logging.AddFields(ctx, zap.String("go.version", release.Version), zap.Bool("go.standalone", true))
	result := Result{Version: release.Version, Standalone: true}
	if found := s.Machine.FindStandalone(ctx, release.Version); found != nil {
		result.Installed = *found
		return s.done(ctx, result), nil
	}
	s.progress(Progress{Stage: Installing, Version: release.Version})
	installed, err := s.Machine.InstallStandalone(ctx, release.Version)
	if err != nil {
		return Result{}, stopped(ctx, err)
	}
	result.Installed, result.Changed = installed, true
	return s.done(ctx, result), nil
}

// InstallDefault installs a release as the Go the go command runs, in place of
// the one there is.
func (s Service) InstallDefault(ctx context.Context, release core.Release) (Result, error) {
	logging.AddFields(ctx, zap.String("go.version", release.Version), zap.Bool("go.standalone", false))
	result := Result{Version: release.Version}
	if found := s.Machine.InRoot(); found != nil {
		result.Previous = found.Version
	}
	if result.Previous != release.Version {
		if err := s.replace(ctx, release); err != nil {
			return Result{}, err
		}
		result.Changed = true
	}

	found := s.Machine.InRoot()
	// Stopped too late to stop the install, it is still to be told what was done.
	result.OnPath = s.Machine.OnPath(context.WithoutCancel(ctx))
	if found == nil || found.Version != release.Version {
		// Windows' installer lets the user choose another directory.
		found = result.OnPath
	}
	if found == nil || found.Version != release.Version {
		return Result{}, fmt.Errorf("the install finished, but %s is not in the directory of the default Go: "+
			"if you chose another one in the installer, set go.root to it", release.Version)
	}
	result.Installed = *found
	result.Shadowed = result.OnPath != nil && !sameRoot(*found, *result.OnPath)
	return s.done(ctx, result), nil
}

// replace downloads a release and installs it as the default.
func (s Service) replace(ctx context.Context, release core.Release) error {
	file, ok := release.File(s.GOOS, s.GOARCH, s.Machine.Kind())
	if !ok {
		return fmt.Errorf("%s has no %s for %s/%s", release.Version, s.Machine.Kind(), s.GOOS, s.GOARCH)
	}
	if err := s.Machine.CheckRoot(); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "orb-go-")
	if err != nil {
		return errors.New("there is no directory for temporary files to download Go to")
	}
	defer os.RemoveAll(dir)

	s.progress(Progress{Stage: Downloading, Version: release.Version, Total: file.Size})
	path, err := s.Releases.Download(ctx, file, dir, func(done int64) {
		s.progress(Progress{Stage: Downloading, Version: release.Version, Done: done, Total: file.Size})
	})
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		s.progress(Progress{Stage: Failed, Version: release.Version})
		return stopped(ctx, err)
	}
	logging.AddFields(ctx, zap.Int64("go.download.bytes", file.Size))

	s.progress(Progress{Stage: Installing, Version: release.Version, Sudo: s.Machine.NeedsSudo()})
	return stopped(ctx, s.Machine.InstallDefault(ctx, path, release.Version))
}

// Update brings the default Go to the latest release.
func (s Service) Update(ctx context.Context) (Result, error) {
	current := s.Machine.InRoot()
	if current == nil {
		if s.Machine.OnPath(ctx) != nil {
			return Result{}, errors.New("the go command runs a Go that is not in orb's directory for the default one, " +
				"so orb cannot update it. Update it the way it was installed, set go.root to its directory, " +
				"or run orb go install to install the latest beside it")
		}
		return Result{}, errors.New("there is no Go to update: orb go install installs the latest")
	}
	if !core.Valid(current.Version) {
		return Result{}, errors.New("the Go installed is not a release, so orb does not know if the latest is newer: " +
			"orb go install replaces it with the latest")
	}
	latest, err := s.Resolve(ctx, "")
	if err != nil {
		return Result{}, err
	}
	if core.Compare(current.Version, latest.Version) > 0 {
		// A pre-release of the next version: the latest would be a step back.
		latest = core.Release{Version: current.Version}
	}
	return s.InstallDefault(ctx, latest)
}

// Versions lists what is installed.
func (s Service) Versions(ctx context.Context) (Versions, error) {
	standalone, err := s.Machine.Standalone(ctx)
	if err != nil {
		return Versions{}, err
	}
	versions := Versions{Default: s.Machine.OnPath(ctx), Standalone: standalone}
	if versions.Standalone == nil {
		versions.Standalone = []platformgolang.Installation{}
	}
	if inRoot := s.Machine.InRoot(); versions.Default == nil {
		versions.Default = inRoot
	} else if inRoot != nil && !sameRoot(*inRoot, *versions.Default) {
		versions.Hidden = inRoot
	}
	count := len(standalone)
	summary := fmt.Sprintf("no default, %d standalone", count)
	if versions.Default != nil {
		logging.AddFields(ctx, zap.String("go.version", versions.Default.Version))
		summary = fmt.Sprintf("%s by default, %d standalone", versions.Default.Version, count)
	}
	logging.AddFields(ctx, zap.Int("go.versions.standalone", count))
	logging.Summarize(ctx, summary)
	return versions, nil
}

func (s Service) progress(p Progress) {
	if s.Progress != nil {
		s.Progress(p)
	}
}

// done records what an install did.
func (s Service) done(ctx context.Context, result Result) Result {
	logging.AddFields(ctx, zap.Bool("go.changed", result.Changed))
	if result.Previous != "" {
		logging.AddFields(ctx, zap.String("go.previous", result.Previous))
	}
	how := "as the default"
	if result.Standalone {
		how = "standalone"
	}
	if result.Changed {
		logging.Summarize(ctx, fmt.Sprintf("installed %s %s", result.Version, how))
	} else {
		logging.Summarize(ctx, fmt.Sprintf("%s was already installed %s", result.Version, how))
	}
	return result
}

// sameRoot reports whether two installations are the same directory, however it
// is spelled.
func sameRoot(a, b platformgolang.Installation) bool {
	if a.Root == b.Root {
		return true
	}
	infoA, errA := os.Stat(a.Root)
	infoB, errB := os.Stat(b.Root)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// stopped says that an error is the user's doing, when it is.
func stopped(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil {
		return errors.New("stopped before Go was installed")
	}
	return err
}
