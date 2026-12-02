package golang

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/andrerfcsantos/orbit/internal/app"
	"github.com/andrerfcsantos/orbit/internal/cmd/internal/exit"
	core "github.com/andrerfcsantos/orbit/internal/core/golang"
	"github.com/andrerfcsantos/orbit/internal/platform/build"
	platformconfig "github.com/andrerfcsantos/orbit/internal/platform/config"
	"github.com/andrerfcsantos/orbit/internal/platform/logging"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func archive(t *testing.T, version string) []byte {
	t.Helper()
	var out bytes.Buffer
	zipped := gzip.NewWriter(&out)
	w := tar.NewWriter(zipped)
	for name, body := range map[string]string{"go/VERSION": version + "\n", "go/bin/go": "#!/bin/sh\n"} {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(w.Close(), zipped.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// serve stands in for go.dev, with two releases.
func serve(t *testing.T) {
	t.Helper()
	var releases []core.Release
	files := map[string][]byte{}
	arch := goruntime.GOARCH
	if goruntime.GOOS == "linux" && arch == "arm" {
		arch = "armv6l"
	}
	for _, version := range []string{"go1.27.4", "go1.26.9"} {
		name, body := version+".tar.gz", archive(t, version)
		files["/dl/"+name] = body
		hash := sha256.Sum256(body)
		releases = append(releases, core.Release{Version: version, Stable: true, Files: []core.File{{
			Filename: name, OS: goruntime.GOOS, Arch: arch, Version: version,
			SHA256: hex.EncodeToString(hash[:]), Size: int64(len(body)), Kind: core.Archive,
		}}})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/dl/" {
			json.NewEncoder(w).Encode(releases)
			return
		}
		w.Write(files[r.URL.Path])
	}))
	t.Cleanup(srv.Close)
	previous := baseURL
	baseURL = srv.URL
	t.Cleanup(func() { baseURL = previous })
}

type result struct {
	stdout, stderr, log string
	code                int
}

// run executes `orb go` with a home of its own, and no configuration but the
// environment's.
func run(t *testing.T, args ...string) result {
	t.Helper()
	t.Chdir(t.TempDir())
	manager := platformconfig.New("orbit-go-test",
		platformconfig.WithEnvPrefix("ORBIT"),
		platformconfig.WithUserConfigDir(t.TempDir()))
	var runtime *app.Runtime
	root := &cobra.Command{
		Use:           "orb",
		SilenceErrors: true,
		SilenceUsage:  true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if err := manager.Init(); err != nil {
				return err
			}
			if err := manager.BindFlags(cmd); err != nil {
				return err
			}
			runtime = &app.Runtime{Config: manager, BuildInfo: build.NewInfo("v1.2.3", "", "")}
			return nil
		},
	}
	root.AddCommand(New(func() *app.Runtime { return runtime }, manager))
	logger, logs := observer.New(zapcore.DebugLevel)
	ctx, canonical := logging.NewCanonical(context.Background(), zap.New(logger))
	var out, errOut bytes.Buffer
	root.SetIn(&bytes.Buffer{})
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"go"}, args...))
	err := root.ExecuteContext(ctx)
	r := result{stdout: out.String(), stderr: errOut.String()}
	if err != nil {
		canonical.Add(zap.String("error", err.Error()))
		r.stderr += err.Error()
		r.code = -1
		if exitErr := (*exit.Error)(nil); errors.As(err, &exitErr) {
			r.code = exitErr.Code
		}
	}
	canonical.Emit(zapcore.InfoLevel, "done")
	for _, entry := range logs.All() {
		r.log += entry.Message + fmt.Sprint(entry.ContextMap())
	}
	return r
}

// isolate gives the command a home and a root of its own, and no go command.
func isolate(t *testing.T) (root string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("GOBIN", "")
	t.Setenv("GOPATH", "")
	root = filepath.Join(t.TempDir(), "go")
	t.Setenv("ORBIT_GO_ROOT", root)
	bin := t.TempDir()
	if goruntime.GOOS != "windows" {
		// What installing runs, and no go.
		t.Setenv("PATH", bin)
		for _, name := range []string{"sh", "dirname", "mkdir", "mktemp", "rm", "mv", "tar", "head", "gzip"} {
			for _, dir := range []string{"/bin", "/usr/bin"} {
				if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
					if err := os.Symlink(filepath.Join(dir, name), filepath.Join(bin, name)); err != nil {
						t.Fatal(err)
					}
					break
				}
			}
		}
	}
	return root
}

func TestInstallUpdateAndVersions(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("would run Windows' installer")
	}
	root := isolate(t)
	serve(t)

	if r := run(t, "update"); r.code != exit.Failure || !strings.Contains(r.stderr, "orb go install") {
		t.Errorf("update with no Go: %+v", r)
	}
	r := run(t, "install", "1.26", "--default")
	if r.code != 0 || !strings.Contains(r.stdout, "Installed go1.26.9 in "+root) || !strings.Contains(r.stdout, "export PATH") {
		t.Fatalf("install: %+v", r)
	}
	if strings.Contains(r.log, root) || !strings.Contains(r.log, "go.version:go1.26.9") {
		t.Errorf("log: %s", r.log)
	}
	if r := run(t, "versions"); r.code != 0 || !strings.Contains(r.stdout, "go1.26.9") {
		t.Errorf("versions: %+v", r)
	}
	if r := run(t, "update"); r.code != 0 || !strings.Contains(r.stdout, "Replaced go1.26.9 with go1.27.4") {
		t.Errorf("update: %+v", r)
	}
	// With no version, the latest, as the default, without asking.
	if r := run(t, "install"); r.code != 0 || !strings.Contains(r.stdout, "go1.27.4 is already installed") {
		t.Errorf("install the latest: %+v", r)
	}
	// The flag wins over the variable.
	other := filepath.Join(t.TempDir(), "go")
	if r := run(t, "install", "1.26.9", "--no-standalone", "--root", other); r.code != 0 || !strings.Contains(r.stdout, "Installed go1.26.9 in "+other) {
		t.Errorf("install --root: %+v", r)
	}
	var versions struct {
		Default    struct{ Version, Root string }
		Standalone []any
	}
	if r := run(t, "versions", "--json"); json.Unmarshal([]byte(r.stdout), &versions) != nil ||
		versions.Default.Version != "go1.27.4" || versions.Default.Root != root || versions.Standalone == nil {
		t.Errorf("versions --json: %+v", r)
	}
}

func TestStandaloneIsAsked(t *testing.T) {
	isolate(t)
	if goruntime.GOOS == "windows" {
		t.Setenv("PATH", t.TempDir())
	}
	serve(t)
	// No Go to build the command with, which is as far as a standalone install gets here.
	for _, args := range [][]string{
		{"install", "1.26.9", "--standalone"}, {"install", "1.26.9", "--no-default"}, {"install", "--standalone"},
		{"install", "1.26.9", "--default=false"}, {"install", "1.26.9", "--standalone", "--no-default"},
	} {
		if r := run(t, args...); r.code != exit.Failure || !strings.Contains(r.stderr, "standalone version needs a Go") {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

func TestInstallIsCalledWrongly(t *testing.T) {
	isolate(t)
	serve(t)
	for _, test := range []struct {
		want string
		args []string
	}{
		{"add --default or --standalone", []string{"install", "1.26.9"}},
		{"one or the other", []string{"install", "1.26.9", "--default", "--standalone"}},
		{"one or the other", []string{"install", "--no-default", "--no-standalone"}},
		{"not a Go version", []string{"install", "nonsense", "--default"}},
		{"no such release", []string{"install", "1.99.1", "--default"}},
		{"one version", []string{"install", "1.26", "1.27"}},
		{"takes no arguments", []string{"update", "1.27"}},
		{"takes no arguments", []string{"versions", "1.27"}},
		{"unknown command", []string{"nonsense"}},
	} {
		r := run(t, test.args...)
		if r.code != exit.UsageCode || !strings.Contains(r.stderr, test.want) {
			t.Errorf("%v: %+v", test.args, r)
		}
		if strings.Contains(r.log, "nonsense") || strings.Contains(r.log, "1.99") {
			t.Errorf("%v: the argument is in the log: %s", test.args, r.log)
		}
	}
}
