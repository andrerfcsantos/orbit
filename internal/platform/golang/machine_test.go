package golang

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	core "github.com/andrerfcsantos/orbit/internal/core/golang"
)

func needsShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("archives are unpacked by a shell script, which Windows never runs")
	}
}

// archive is a release's archive, holding a go command and a VERSION.
func archive(t *testing.T, version string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "go.tar.gz")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	zipped := gzip.NewWriter(out)
	defer zipped.Close()
	w := tar.NewWriter(zipped)
	defer w.Close()
	for name, body := range map[string]string{"go/VERSION": version + "\ntime 2026\n", "go/bin/go": "#!/bin/sh\n"} {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// place puts a Go in a directory.
func place(t *testing.T, root, version string) {
	t.Helper()
	write(t, filepath.Join(root, "VERSION"), version+"\n")
	write(t, filepath.Join(root, "bin", "go"), "")
}

func machine(t *testing.T) (Machine, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	return Machine{GOOS: "linux", Root: filepath.Join(t.TempDir(), "opt", "go"), Home: t.TempDir(), Out: &out}, &out
}

// only checks that nothing but the Go is left beside it.
func only(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(root))
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(root) {
		t.Errorf("beside the root: %v, %v", entries, err)
	}
}

func TestInstallDefaultReplacesTheGoThere(t *testing.T) {
	needsShell(t)
	m, out := machine(t)
	for _, version := range []string{"go1.26.1", "go1.27.4"} {
		if err := m.InstallDefault(context.Background(), archive(t, version), version); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if found := m.InRoot(); found == nil || found.Version != version {
			t.Fatalf("in root: %+v", found)
		}
		only(t, m.Root)
		write(t, filepath.Join(m.Root, "stale"), "from the version before")
	}
	if err := m.InstallDefault(context.Background(), archive(t, "go1.28.0"), "go1.28.0"); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(m.Root, "stale")) {
		t.Error("a file of the version before is still there")
	}
}

func TestInstallDefaultThatFailsKeepsTheGoThere(t *testing.T) {
	needsShell(t)
	m, _ := machine(t)
	place(t, m.Root, "go1.26.1")
	broken := filepath.Join(t.TempDir(), "broken.tar.gz")
	write(t, broken, "not an archive")
	for name, path := range map[string]string{"broken archive": broken, "another version": archive(t, "go1.5")} {
		if err := m.InstallDefault(context.Background(), path, "go1.27.4"); err == nil {
			t.Errorf("%s: installed", name)
		}
		if found := m.InRoot(); found == nil || found.Version != "go1.26.1" {
			t.Errorf("%s: in root: %+v", name, found)
		}
		only(t, m.Root)
	}

	// The last step fails: the old one is put back.
	bin := t.TempDir()
	mv := "#!/bin/sh\ncase \"$2 $3\" in */go\\ " + m.Root + ") exit 1;; esac\nexec /bin/mv \"$@\"\n"
	write(t, filepath.Join(bin, "mv"), mv)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := m.InstallDefault(context.Background(), archive(t, "go1.27.4"), "go1.27.4"); err == nil {
		t.Error("installed, though the last step failed")
	}
	if found := m.InRoot(); found == nil || found.Version != "go1.26.1" {
		t.Errorf("in root after the last step failed: %+v", found)
	}
	only(t, m.Root)
}

func TestInstallDefaultUsesSudoWhereItMust(t *testing.T) {
	needsShell(t)
	if os.Geteuid() == 0 {
		t.Skip("root never needs sudo")
	}
	m, out := machine(t)
	parent := filepath.Dir(m.Root)
	if err := os.MkdirAll(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(parent, 0o755) })
	if !m.NeedsSudo() {
		t.Fatal("sudo is not needed in a directory that cannot be written to")
	}

	// A sudo that gives the rights it is asked for.
	bin := t.TempDir()
	write(t, filepath.Join(bin, "sudo"), "#!/bin/sh\n[ \"$1\" = -- ] || exit 9\nshift\nchmod 755 '"+parent+"'\nexec \"$@\"\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := m.InstallDefault(context.Background(), archive(t, "go1.27.4"), "go1.27.4"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if found := m.InRoot(); found == nil || found.Version != "go1.27.4" {
		t.Errorf("in root: %+v", found)
	}
}

func TestCheckRootNeverReplacesWhatIsNotGo(t *testing.T) {
	needsShell(t)
	dir := t.TempDir()
	write(t, filepath.Join(dir, "project", "go.mod"), "module m\n")
	write(t, filepath.Join(dir, "versioned", "VERSION"), "go1.27.4\n")
	write(t, filepath.Join(dir, "file"), "")
	place(t, filepath.Join(dir, "real"), "go1.26.1")
	if err := os.Symlink(filepath.Join(dir, "real"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	place(t, filepath.Join(dir, "checkout"), "go1.26.1")
	write(t, filepath.Join(dir, "checkout", ".git", "HEAD"), "ref: refs/heads/main\n")
	for _, name := range []string{"project", "versioned", "file", "link", "checkout"} {
		err := Machine{GOOS: "linux", Root: filepath.Join(dir, name)}.CheckRoot()
		if err == nil || strings.Contains(err.Error(), dir) {
			t.Errorf("%s: err = %v; want one that does not hold the path", name, err)
		}
	}
	for _, name := range []string{"real", "empty", "missing"} {
		if err := (Machine{GOOS: "linux", Root: filepath.Join(dir, name)}).CheckRoot(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// macOS's installer deletes what it finds, so the same is kept from it.
	for name, refused := range map[string]bool{"checkout": true, "project": true, "link": true, "real": false, "missing": false} {
		err := Machine{GOOS: "darwin"}.checkReplaceable(filepath.Join(dir, name))
		if (err != nil) != refused {
			t.Errorf("%s on macOS: %v", name, err)
		}
	}
	if err := (Machine{GOOS: "linux", Root: "go"}).CheckRoot(); err == nil {
		t.Error("a relative root was taken")
	}
}

func TestInstallersAreRunOnMacOSAndWindows(t *testing.T) {
	for goos, want := range map[string]string{
		"darwin":  "installer -pkg /tmp/go.pkg -target /",
		"windows": "msiexec /i /tmp/go.pkg",
	} {
		m := Machine{GOOS: goos}
		if m.Kind() != core.Installer {
			t.Errorf("%s: installed from %s", goos, m.Kind())
		}
		if got := strings.Join(m.installCommand("/tmp/go.pkg", "go1.27.4"), " "); got != want {
			t.Errorf("%s: runs %q, want %q", goos, got, want)
		}
	}
	// macOS's installer only installs in /usr/local/go.
	if kind := (Machine{GOOS: "darwin", Root: "/opt/go"}).Kind(); kind != core.Archive {
		t.Errorf("another root on macOS is installed from %s", kind)
	}
}

// fakeGo is a go command that answers as Go does, and builds commands that
// download nothing.
func fakeGo(t *testing.T, m Machine, root, bin string) {
	t.Helper()
	write(t, filepath.Join(root, "bin", "go"), `#!/bin/sh
case "$1" in
env) [ "$GOTOOLCHAIN" = local ] || exit 1
  echo '{"GOBIN":"`+bin+`","GOPATH":"/nowhere","GOROOT":"`+root+`","GOVERSION":"go1.27.4","GOHOSTOS":"hostos","GOHOSTARCH":"hostarch"}' ;;
install)
  [ "$GOOS/$GOARCH/$GOFLAGS" = hostos/hostarch/ ] || exit 1
  name=${2#golang.org/dl/}; name=${name%@latest}
  printf '#!/bin/sh\n[ "$1" = download ] && mkdir -p "%s" && : > "%s/.unpacked-success"\n' "`+m.Home+`/sdk/$name" "`+m.Home+`/sdk/$name" > "`+bin+`/$name"
  chmod +x "`+bin+`/$name" ;;
esac
`)
	t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+"/usr/bin"+string(os.PathListSeparator)+"/bin")
}

func TestStandaloneVersions(t *testing.T) {
	needsShell(t)
	ctx := context.Background()
	m, out := machine(t)
	root, bin := t.TempDir(), t.TempDir()
	fakeGo(t, m, root, bin)
	// A build for another machine, or with flags, is not what is wanted.
	t.Setenv("GOOS", "plan9")
	t.Setenv("GOFLAGS", "-mod=vendor")

	if found := m.OnPath(ctx); found == nil || found.Version != "go1.27.4" || found.Root != root {
		t.Errorf("on the PATH: %+v", found)
	}
	for _, version := range []string{"go1.26.10", "go1.26.9"} {
		if found := m.FindStandalone(ctx, version); found != nil {
			t.Fatalf("%s is installed already: %+v", version, found)
		}
		installed, err := m.InstallStandalone(ctx, version)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if installed.Command != filepath.Join(bin, version) || installed.OnPath {
			t.Errorf("installed %+v", installed)
		}
		if m.FindStandalone(ctx, version) == nil {
			t.Errorf("%s is not found", version)
		}
	}
	// Neither a download left halfway nor something else is a version.
	write(t, filepath.Join(m.Home, "sdk", "go1.25.0", "go1.25.0.tar.gz"), "")
	write(t, filepath.Join(m.Home, "sdk", "android", ".unpacked-success"), "")
	// Downloaded, with its command deleted since.
	write(t, filepath.Join(m.Home, "sdk", "go1.24.0", ".unpacked-success"), "")

	found, err := m.Standalone(ctx)
	var versions []string
	for _, f := range found {
		versions = append(versions, f.Version)
	}
	if err != nil || !slices.Equal(versions, []string{"go1.24.0", "go1.26.9", "go1.26.10"}) || found[0].Command != "" {
		t.Fatalf("standalone: %+v, %v", found, err)
	}

	t.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+bin)
	if found := m.FindStandalone(ctx, "go1.26.9"); found == nil || !found.OnPath {
		t.Errorf("on the PATH: %+v", found)
	}
}

func TestStandaloneNeedsAGo(t *testing.T) {
	m, _ := machine(t)
	t.Setenv("PATH", t.TempDir())
	if m.OnPath(context.Background()) != nil {
		t.Error("a go command was found")
	}
	if _, err := m.InstallStandalone(context.Background(), "go1.26.1"); !errors.Is(err, ErrNoGo) {
		t.Errorf("err = %v", err)
	}
	if found, err := m.Standalone(context.Background()); len(found) != 0 || err != nil {
		t.Errorf("standalone: %v, %v", found, err)
	}
}

func TestMSIExitCodes(t *testing.T) {
	for code, want := range map[int]string{
		3010: "", 1641: "", 1602: "cancelled", 1618: "another installer", 1603: "1603",
	} {
		err := msiCodeError(code)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%d: %v", code, err)
		}
	}
	if err := msiError(nil); err != nil {
		t.Errorf("success: %v", err)
	}
}

func TestAProgramThatCannotRunIsNamedWithoutItsPath(t *testing.T) {
	needsShell(t)
	m, _ := machine(t)
	place(t, m.Root, "go1.26.1")
	t.Setenv("PATH", t.TempDir())
	if err := os.Chmod(filepath.Join(m.Root, "bin", "go"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.InstallStandalone(context.Background(), "go1.26.9"); err == nil || strings.Contains(err.Error(), m.Root) {
		t.Errorf("err = %v; want one that does not hold the root", err)
	}
	if err := os.Remove(filepath.Join(m.Root, "bin", "go")); err != nil {
		t.Fatal(err)
	}
	err := m.exec(context.Background(), nil, filepath.Join(m.Root, "bin", "go"))
	if err == nil || strings.Contains(err.Error(), m.Root) {
		t.Errorf("err = %v; want one that does not hold the root", err)
	}
}

func TestInstallDefaultWarnsOfWhatItCannotDelete(t *testing.T) {
	needsShell(t)
	m, out := machine(t)
	place(t, m.Root, "go1.26.1")
	bin := t.TempDir()
	write(t, filepath.Join(bin, "rm"), "#!/bin/sh\nexit 1\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := m.InstallDefault(context.Background(), archive(t, "go1.27.4"), "go1.27.4"); err != nil {
		t.Errorf("the Go is installed, but: %v", err)
	}
	if found := m.InRoot(); found == nil || found.Version != "go1.27.4" || !strings.Contains(out.String(), "could not be deleted") {
		t.Errorf("in root: %+v, said:\n%s", found, out)
	}
}
