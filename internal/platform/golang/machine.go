package golang

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	core "github.com/andrerfcsantos/orbit/internal/core/golang"
)

// Installation is a Go on this machine.
type Installation struct {
	// Version is such as go1.27.4; "unknown" when it cannot be read.
	Version string `json:"version"`
	// Root is its GOROOT.
	Root string `json:"root"`
	// Command is the path of the command that runs it, "" when there is none.
	Command string `json:"command"`
	// OnPath is whether the command runs by its name alone.
	OnPath bool `json:"on_path"`
}

// Machine is the computer Go is installed on.
type Machine struct {
	GOOS string
	// Root is where the default Go is installed; DefaultRoot when empty.
	Root string
	// Home is the user's home directory, where the Go project's own commands for
	// standalone versions keep them (in sdk).
	Home string
	// In is where sudo may ask for a password, and Out where the programs run
	// write what they have to say.
	In  io.Reader
	Out io.Writer
	// Exec runs a program to its end; with the streams above when nil. Tests
	// replace it.
	Exec func(ctx context.Context, env []string, name string, args ...string) error
}

// ErrNoGo is a standalone version asked for with no Go to build its command.
var ErrNoGo = errors.New("a standalone version needs a Go already installed, to build its command: " +
	"orb go install installs the latest as the default")

// DefaultRoot is where Go's installers put Go.
func DefaultRoot(goos string) string {
	if goos == "windows" {
		return filepath.Join(cmp.Or(os.Getenv("ProgramFiles"), `C:\Program Files`), "Go")
	}
	return "/usr/local/go"
}

func (m Machine) root() string { return filepath.Clean(cmp.Or(m.Root, DefaultRoot(m.GOOS))) }

func (m Machine) exe(name string) string {
	if m.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// Kind is what the default Go is installed from: the installer on Windows, and
// on macOS unless another root than the installer's is set; the archive elsewhere.
func (m Machine) Kind() core.Kind {
	if m.GOOS == "windows" || m.GOOS == "darwin" && m.root() == filepath.Clean(DefaultRoot(m.GOOS)) {
		return core.Installer
	}
	return core.Archive
}

// InRoot is the Go installed in the root, nil when there is none.
func (m Machine) InRoot() *Installation {
	root := m.root()
	version, ok := m.readVersion(root)
	if !ok {
		return nil
	}
	return &Installation{Version: version, Root: root, Command: filepath.Join(root, "bin", m.exe("go"))}
}

// OnPath is the Go the go command runs, nil when there is no such command. A go
// command that does not work is an unknown version.
func (m Machine) OnPath(ctx context.Context) *Installation {
	command, err := exec.LookPath("go")
	if err != nil {
		return nil
	}
	found := Installation{Version: "unknown", Command: command, OnPath: true}
	env, err := m.goEnv(ctx, command)
	if err != nil {
		return &found
	}
	found.Root = env.GOROOT
	if fields := strings.Fields(env.GOVERSION); len(fields) > 0 {
		found.Version = fields[0]
	} else if version, ok := m.readVersion(env.GOROOT); ok {
		found.Version = version
	}
	return &found
}

// Standalone lists the standalone versions, oldest first: those the Go project's
// golang.org/dl commands downloaded, with orb's help or without.
func (m Machine) Standalone(ctx context.Context) ([]Installation, error) {
	entries, err := os.ReadDir(filepath.Join(m.Home, "sdk"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading the standalone versions in ~/sdk: %w", withoutPath(err))
	}
	var found []Installation
	bin := ""
	for _, entry := range entries {
		version := entry.Name()
		root := m.sdk(version)
		if !core.Valid(version) || !exists(filepath.Join(root, ".unpacked-success")) {
			continue
		}
		if bin == "" {
			bin = m.binDir(ctx)
		}
		found = append(found, m.standalone(version, bin))
	}
	slices.SortFunc(found, func(a, b Installation) int { return core.Compare(a.Version, b.Version) })
	return found, nil
}

func (m Machine) sdk(version string) string { return filepath.Join(m.Home, "sdk", version) }

func (m Machine) standalone(version, bin string) Installation {
	found := Installation{Version: version, Root: m.sdk(version)}
	if command, err := exec.LookPath(version); err == nil {
		found.Command, found.OnPath = command, true
	} else if command := filepath.Join(bin, m.exe(version)); exists(command) {
		found.Command = command
	}
	return found
}

// FindStandalone is an installed standalone version, with its command; nil when
// either is missing.
func (m Machine) FindStandalone(ctx context.Context, version string) *Installation {
	if !exists(filepath.Join(m.sdk(version), ".unpacked-success")) {
		return nil
	}
	if found := m.standalone(version, m.binDir(ctx)); found.Command != "" {
		return &found
	}
	return nil
}

// InstallStandalone installs a version as a command of its own, such as
// go1.27.4, as https://go.dev/doc/manage-install says to: the command is built
// with the Go there is, and downloads its version.
func (m Machine) InstallStandalone(ctx context.Context, version string) (Installation, error) {
	if !core.Valid(version) {
		return Installation{}, errors.New("that is not a Go version")
	}
	command := m.goCommand()
	if command == "" {
		return Installation{}, ErrNoGo
	}
	env := hostEnv()
	if found, err := m.goEnv(ctx, command); err == nil && found.GOHOSTOS != "" && found.GOHOSTARCH != "" {
		// Over those go env -w saved, which the environment without any would use.
		env = append(env, "GOOS="+found.GOHOSTOS, "GOARCH="+found.GOHOSTARCH)
	}
	if err := m.exec(ctx, env, command, "install", "golang.org/dl/"+version+"@latest"); err != nil {
		return Installation{}, fmt.Errorf("building the %s command with go install: %w", version, err)
	}
	built := filepath.Join(m.binDir(ctx), m.exe(version))
	if !exists(built) {
		return Installation{}, fmt.Errorf("go install did not leave the %s command where it was expected", version)
	}
	if err := m.exec(ctx, hostEnv(), built, "download"); err != nil {
		return Installation{}, fmt.Errorf("downloading %s: %w", version, err)
	}
	return m.standalone(version, m.binDir(ctx)), nil
}

// CheckRoot says why the default Go cannot be installed in the root, before
// anything is downloaded.
func (m Machine) CheckRoot() error {
	if m.GOOS == "windows" {
		// Its installer deletes only what an installer put there.
		return nil
	}
	if m.Kind() == core.Archive && !filepath.IsAbs(m.root()) {
		return errors.New("go.root must be a full path, such as /usr/local/go")
	}
	// macOS's installer deletes what is there too, whatever it is.
	if err := m.checkReplaceable(m.root()); err != nil {
		return err
	}
	if m.NeedsSudo() {
		if _, err := exec.LookPath("sudo"); err != nil {
			return errors.New("installing there needs administrator rights, and there is no sudo: " +
				"run orb as root, or set go.root to a directory you can write to")
		}
	}
	return nil
}

// checkReplaceable says why a directory must not be replaced: it holds something
// that is not an install of Go.
func (m Machine) checkReplaceable(root string) error {
	info, err := os.Lstat(root)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return fmt.Errorf("reading the directory of the default Go (go.root): %w", withoutPath(err))
	case info.Mode()&os.ModeSymlink != 0:
		return errors.New("the directory of the default Go is a symbolic link, which something else may manage: " +
			"set go.root to the directory to install in")
	case !info.IsDir():
		return errors.New("the directory of the default Go (go.root) is a file")
	case exists(filepath.Join(root, ".git")):
		return errors.New("the directory of the default Go (go.root) is a git checkout, " +
			"which installing there would delete: set go.root to another")
	default:
		// Replacing it deletes what it holds, so it must be Go, or nothing.
		if _, isGo := m.readVersion(root); !isGo {
			entries, err := os.ReadDir(root)
			if err != nil {
				return fmt.Errorf("reading the directory of the default Go (go.root): %w", withoutPath(err))
			}
			if len(entries) > 0 {
				return errors.New("the directory of the default Go (go.root) holds something that is not Go, " +
					"which installing there would delete: empty it, or set go.root to another")
			}
		}
	}
	return nil
}

// NeedsSudo reports whether installing the default Go needs administrator rights
// orb does not have, which sudo gives it. On Windows, the installer asks itself.
func (m Machine) NeedsSudo() bool {
	if m.GOOS == "windows" || os.Geteuid() == 0 {
		return false
	}
	if m.Kind() == core.Installer {
		return true
	}
	root := m.root()
	if exists(root) && !writable(root) {
		return true
	}
	parent := filepath.Dir(root)
	for !exists(parent) && parent != filepath.Dir(parent) {
		parent = filepath.Dir(parent)
	}
	return !writable(parent)
}

// replaceScript puts an archive's Go in place of the one there. The new one is
// unpacked beside it and checked first, and the old one moved aside, so failing
// or being stopped leaves the old one where it was. Once the swap begins, it is
// not stopped, and what is left to delete is no failure. It is one script so that
// sudo runs, and asks, once.
const replaceScript = `set -eu
umask 022
archive=$1 root=$2 version=$3
parent=$(dirname -- "$root")
mkdir -p -- "$parent"
stage=$(mktemp -d "$parent/.orb-go-XXXXXX")
finish() {
	trap '' HUP INT TERM
	if [ -d "$stage/old" ] && [ ! -e "$root" ] && ! mv -- "$stage/old" "$root"; then
		echo "The Go that was there is in $stage/old" >&2
		return
	fi
	rm -rf -- "$stage" || echo "Some of $stage could not be deleted: delete it yourself" >&2
}
trap finish EXIT
trap 'exit 130' HUP INT TERM
tar -C "$stage" --no-same-owner -xzf "$archive"
if [ "$(head -n 1 "$stage/go/VERSION")" != "$version" ]; then
	echo "The archive does not hold $version" >&2
	exit 1
fi
trap '' HUP INT TERM
if [ -e "$root" ]; then mv -- "$root" "$stage/old"; fi
mv -- "$stage/go" "$root"
`

// InstallDefault installs a downloaded file as the default Go, in place of any
// there is.
func (m Machine) InstallDefault(ctx context.Context, path, version string) error {
	if err := m.CheckRoot(); err != nil {
		return err
	}
	// Ctrl-C reaches what is run from the terminal, and it cleans up after itself.
	// Killing it too would stop it halfway.
	ctx = context.WithoutCancel(ctx)
	command := m.installCommand(path, version)
	if m.NeedsSudo() {
		command = append([]string{"sudo", "--"}, command...)
	}
	err := m.exec(ctx, nil, command[0], command[1:]...)
	if m.GOOS == "windows" {
		return msiError(err)
	}
	if err != nil {
		return fmt.Errorf("installing %s: %w", version, err)
	}
	return nil
}

// installCommand is what installs a downloaded file as the default Go.
func (m Machine) installCommand(path, version string) []string {
	switch {
	case m.Kind() == core.Archive:
		return []string{"sh", "-c", replaceScript, "orb", path, m.root(), version}
	case m.GOOS == "windows":
		return []string{"msiexec", "/i", path}
	}
	return []string{"installer", "-pkg", path, "-target", "/"}
}

// msiError reads the exit code of Windows' installer.
func msiError(err error) error {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return err
	}
	return msiCodeError(exitErr.ExitCode())
}

func msiCodeError(code int) error {
	switch code {
	case 1641, 3010: // Done, once the computer restarts.
		return nil
	case 1602:
		return errors.New("the installer was cancelled")
	case 1618:
		return errors.New("another installer is running: try again when it is done")
	}
	return fmt.Errorf("the installer failed with code %d", code)
}

// goCommand is the go command on the PATH, or else the one in the root, which a
// terminal opened before it was installed does not have on its PATH.
func (m Machine) goCommand() string {
	if command, err := exec.LookPath("go"); err == nil {
		return command
	}
	if found := m.InRoot(); found != nil {
		return found.Command
	}
	return ""
}

// binDir is where go install puts commands.
func (m Machine) binDir(ctx context.Context) string {
	gobin, gopath := os.Getenv("GOBIN"), os.Getenv("GOPATH")
	if command := m.goCommand(); command != "" {
		if env, err := m.goEnv(ctx, command); err == nil {
			gobin, gopath = env.GOBIN, env.GOPATH
		}
	}
	if gobin != "" {
		return gobin
	}
	if first := filepath.SplitList(gopath); len(first) > 0 && first[0] != "" {
		return filepath.Join(first[0], "bin")
	}
	return filepath.Join(m.Home, "go", "bin")
}

type goEnv struct{ GOBIN, GOPATH, GOROOT, GOVERSION, GOHOSTOS, GOHOSTARCH string }

func (m Machine) goEnv(ctx context.Context, command string) (goEnv, error) {
	cmd := exec.CommandContext(ctx, command, "env", "-json")
	cmd.Dir = m.Home
	// The version installed, rather than the one it would download to suit a
	// go.mod or a setting.
	cmd.Env = append(hostEnv(), "GOTOOLCHAIN=local")
	output, err := cmd.Output()
	if err != nil {
		return goEnv{}, err
	}
	var env goEnv
	return env, json.Unmarshal(output, &env)
}

// hostEnv is the environment without what would make go build for another
// machine, with other settings, or run as another Go.
func hostEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return slices.Contains([]string{"GOOS", "GOARCH", "GOFLAGS", "GOROOT", "GOEXPERIMENT", "GO111MODULE",
			"GOTOOLCHAIN_INTERNAL_SWITCH_VERSION", "GOTOOLCHAIN_INTERNAL_SWITCH_COUNT"}, name)
	})
}

func (m Machine) exec(ctx context.Context, env []string, name string, args ...string) error {
	if m.Exec != nil {
		return m.Exec(ctx, env, name, args...)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	// A neutral directory, so no go.mod has a say.
	cmd.Dir = m.Home
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = m.In, m.Out, m.Out
	return withoutPath(cmd.Run())
}

// readVersion reads the version of the Go in a directory, if it holds one.
func (m Machine) readVersion(root string) (string, bool) {
	if !exists(filepath.Join(root, "bin", m.exe("go"))) {
		return "", false
	}
	content, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return "", false
	}
	line, _, _ := bytes.Cut(content, []byte("\n"))
	fields := strings.Fields(string(line))
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "go") && fields[0] != "devel" {
		return "", false
	}
	return fields[0], true
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
