package golang

import (
	"context"
	"errors"
	"strings"
	"testing"

	core "github.com/andrerfcsantos/orbit/internal/core/golang"
	platformgolang "github.com/andrerfcsantos/orbit/internal/platform/golang"
)

type fakeReleases struct {
	releases   []core.Release
	all        bool
	downloaded []string
	err        error
}

func (f *fakeReleases) List(_ context.Context, all bool) ([]core.Release, error) {
	f.all = all
	return f.releases, f.err
}

func (f *fakeReleases) Download(_ context.Context, file core.File, _ string, progress func(int64)) (string, error) {
	progress(file.Size)
	f.downloaded = append(f.downloaded, file.Filename)
	return file.Filename, f.err
}

type fakeMachine struct {
	inRoot, onPath *platformgolang.Installation
	standalone     []platformgolang.Installation
	checkErr       error
	installed      []string
	// nothing is an installer that installs somewhere else.
	nothing bool
	// during is called in the middle of an install.
	during func()
}

func (f *fakeMachine) Kind() core.Kind                      { return core.Archive }
func (f *fakeMachine) InRoot() *platformgolang.Installation { return f.inRoot }

// OnPath asks the go command, which a context that is done stops.
func (f *fakeMachine) OnPath(ctx context.Context) *platformgolang.Installation {
	if f.onPath != nil && ctx.Err() != nil {
		return &platformgolang.Installation{Version: "unknown"}
	}
	return f.onPath
}

func (f *fakeMachine) CheckRoot() error { return f.checkErr }
func (f *fakeMachine) NeedsSudo() bool  { return true }
func (f *fakeMachine) Standalone(context.Context) ([]platformgolang.Installation, error) {
	return f.standalone, nil
}

func (f *fakeMachine) FindStandalone(_ context.Context, version string) *platformgolang.Installation {
	for _, found := range f.standalone {
		if found.Version == version {
			return &found
		}
	}
	return nil
}

func (f *fakeMachine) InstallDefault(_ context.Context, _, version string) error {
	if f.during != nil {
		f.during()
	}
	f.installed = append(f.installed, version)
	if !f.nothing {
		f.inRoot = &platformgolang.Installation{Version: version, Root: "/root"}
	}
	return nil
}

func (f *fakeMachine) InstallStandalone(_ context.Context, version string) (platformgolang.Installation, error) {
	f.installed = append(f.installed, version)
	return platformgolang.Installation{Version: version, Root: "/sdk/" + version}, nil
}

func release(version string) core.Release {
	return core.Release{Version: version, Stable: !strings.Contains(version, "rc"), Files: []core.File{
		{Filename: version + ".tar.gz", OS: "linux", Arch: "amd64", Kind: core.Archive, Size: 7},
	}}
}

func service(machine *fakeMachine) (Service, *fakeReleases) {
	releases := &fakeReleases{releases: []core.Release{release("go1.28rc1"), release("go1.27.4"), release("go1.26.9")}}
	return Service{Releases: releases, Machine: machine, GOOS: "linux", GOARCH: "amd64"}, releases
}

func in(root, version string) *platformgolang.Installation {
	return &platformgolang.Installation{Version: version, Root: root}
}

func TestResolve(t *testing.T) {
	s, releases := service(&fakeMachine{})
	for text, want := range map[string]string{"": "go1.27.4", "latest": "go1.27.4", "1.26": "go1.26.9", "1.28rc1": "go1.28rc1"} {
		got, err := s.Resolve(context.Background(), text)
		if err != nil || got.Version != want {
			t.Errorf("%q is %q, %v", text, got.Version, err)
		}
		// Only a version that may be old needs the whole list.
		if latest := text == "" || text == "latest"; releases.all == latest {
			t.Errorf("%q: the whole list was asked for: %v", text, releases.all)
		}
	}
	var invalid *core.InvalidError
	if _, err := s.Resolve(context.Background(), "1.99"); !errors.As(err, &invalid) {
		t.Errorf("1.99: %v", err)
	}
	releases.err = errors.New("offline")
	if _, err := s.Resolve(context.Background(), ""); err == nil || errors.As(err, &invalid) {
		t.Errorf("offline: %v", err)
	}
}

func TestInstallDefault(t *testing.T) {
	machine := &fakeMachine{inRoot: in("/root", "go1.26.9"), onPath: in("/other", "go1.20")}
	s, releases := service(machine)
	var stages []Stage
	s.Progress = func(p Progress) {
		stages = append(stages, p.Stage)
		if p.Stage == Installing && !p.Sudo {
			t.Error("the user was not told of sudo")
		}
	}
	result, err := s.InstallDefault(context.Background(), release("go1.27.4"))
	if err != nil || !result.Changed || result.Previous != "go1.26.9" || result.Installed.Version != "go1.27.4" || !result.Shadowed {
		t.Fatalf("%+v, %v", result, err)
	}
	if len(releases.downloaded) != 1 || stages[0] != Downloading || stages[len(stages)-1] != Installing {
		t.Errorf("downloaded %v in stages %v", releases.downloaded, stages)
	}

	machine.onPath = in("/root", "go1.27.4")
	result, err = s.InstallDefault(context.Background(), release("go1.27.4"))
	if err != nil || result.Changed || result.Shadowed || len(machine.installed) != 1 {
		t.Errorf("installed again: %+v, %v", result, err)
	}
}

func TestInstallDefaultRefusesBeforeDownloading(t *testing.T) {
	machine := &fakeMachine{checkErr: errors.New("not Go")}
	s, releases := service(machine)
	if _, err := s.InstallDefault(context.Background(), release("go1.27.4")); err == nil {
		t.Error("installed where it must not")
	}
	machine.checkErr = nil
	s.GOARCH = "pdp11"
	if _, err := s.InstallDefault(context.Background(), release("go1.27.4")); err == nil || !strings.Contains(err.Error(), "linux/pdp11") {
		t.Errorf("err = %v", err)
	}
	if len(releases.downloaded) > 0 {
		t.Errorf("downloaded %v", releases.downloaded)
	}
}

func TestInstallDefaultElsewhereIsNotSuccess(t *testing.T) {
	machine := &fakeMachine{nothing: true, onPath: in("/other", "go1.26.9")}
	s, _ := service(machine)
	if _, err := s.InstallDefault(context.Background(), release("go1.27.4")); err == nil || !strings.Contains(err.Error(), "go.root") {
		t.Errorf("err = %v", err)
	}
	// Installed elsewhere, where the go command is.
	machine.onPath = in("/other", "go1.27.4")
	if result, err := s.InstallDefault(context.Background(), release("go1.27.4")); err != nil || result.Installed.Root != "/other" || result.Shadowed {
		t.Errorf("%+v, %v", result, err)
	}
}

func TestInstallStandalone(t *testing.T) {
	machine := &fakeMachine{standalone: []platformgolang.Installation{*in("/sdk/go1.26.9", "go1.26.9")}}
	s, _ := service(machine)
	result, err := s.InstallStandalone(context.Background(), release("go1.26.9"))
	if err != nil || result.Changed || len(machine.installed) != 0 {
		t.Errorf("installed again: %+v, %v", result, err)
	}
	result, err = s.InstallStandalone(context.Background(), release("go1.27.4"))
	if err != nil || !result.Changed || !result.Standalone || result.Installed.Root != "/sdk/go1.27.4" {
		t.Errorf("%+v, %v", result, err)
	}
}

func TestUpdate(t *testing.T) {
	for name, test := range map[string]struct {
		inRoot, onPath *platformgolang.Installation
		changed        bool
		version, fails string
	}{
		"older":              {inRoot: in("/root", "go1.26.9"), changed: true, version: "go1.27.4"},
		"latest":             {inRoot: in("/root", "go1.27.4"), version: "go1.27.4"},
		"newer pre-release":  {inRoot: in("/root", "go1.28rc1"), version: "go1.28rc1"},
		"not a release":      {inRoot: in("/root", "devel"), fails: "not a release"},
		"nothing":            {fails: "no Go to update"},
		"installed some how": {onPath: in("/usr/lib/go", "go1.22"), fails: "Update it the way it was installed"},
	} {
		machine := &fakeMachine{inRoot: test.inRoot, onPath: test.onPath}
		s, _ := service(machine)
		result, err := s.Update(context.Background())
		if test.fails != "" {
			if err == nil || !strings.Contains(err.Error(), test.fails) || len(machine.installed) > 0 {
				t.Errorf("%s: %v, installed %v", name, err, machine.installed)
			}
			continue
		}
		if err != nil || result.Changed != test.changed || result.Version != test.version {
			t.Errorf("%s: %+v, %v", name, result, err)
		}
	}
}

func TestVersions(t *testing.T) {
	machine := &fakeMachine{}
	s, _ := service(machine)
	versions, err := s.Versions(context.Background())
	if err != nil || versions.Default != nil || versions.Hidden != nil || versions.Standalone == nil {
		t.Errorf("none: %+v, %v", versions, err)
	}
	machine.inRoot = in("/root", "go1.27.4")
	if versions, _ = s.Versions(context.Background()); versions.Default != machine.inRoot {
		t.Errorf("not on the PATH: %+v", versions)
	}
	machine.onPath = in("/root", "go1.27.4")
	if versions, _ = s.Versions(context.Background()); versions.Default != machine.onPath || versions.Hidden != nil {
		t.Errorf("on the PATH: %+v", versions)
	}
	machine.onPath = in("/usr/lib/go", "go1.22")
	if versions, _ = s.Versions(context.Background()); versions.Default != machine.onPath || versions.Hidden != machine.inRoot {
		t.Errorf("another on the PATH: %+v", versions)
	}
}

func TestAStopIsSaidPlainly(t *testing.T) {
	s, releases := service(&fakeMachine{})
	releases.err = context.Canceled
	var last Stage
	s.Progress = func(p Progress) { last = p.Stage }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.InstallDefault(ctx, release("go1.27.4")); err == nil || !strings.HasPrefix(err.Error(), "stopped") || last != Failed {
		t.Errorf("err = %v, last stage %q", err, last)
	}
}

func TestAStopTooLateToStopTheInstallIsNoPathProblem(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	machine := &fakeMachine{onPath: in("/root", "go1.27.4"), during: cancel}
	s, _ := service(machine)
	result, err := s.InstallDefault(ctx, release("go1.27.4"))
	if err != nil || !result.Changed || result.Shadowed || result.OnPath.Version != "go1.27.4" {
		t.Errorf("%+v, %v", result, err)
	}
}
