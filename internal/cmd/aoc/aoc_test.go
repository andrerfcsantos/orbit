package aoc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/andrerfcsantos/orbit/internal/app"
	"github.com/andrerfcsantos/orbit/internal/cmd/internal/exit"
	"github.com/andrerfcsantos/orbit/internal/platform/build"
	platformconfig "github.com/andrerfcsantos/orbit/internal/platform/config"
	"github.com/andrerfcsantos/orbit/internal/platform/logging"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

const session = "53616c7465645f5fsecret"

// server stands in for adventofcode.com, answering with status and body, and
// counting the requests it was sent.
func server(t *testing.T, status int, body string) *atomic.Int32 {
	t.Helper()
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if cookie, err := r.Cookie("session"); err != nil || cookie.Value != session {
			http.Error(w, "Puzzle inputs differ by user.", http.StatusBadRequest)
			return
		}
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	previous := baseURL
	baseURL = srv.URL
	t.Cleanup(func() { baseURL = previous })
	return &requests
}

type result struct {
	stdout string
	err    error
	log    string
}

// run executes `orb aoc` with configuration read only from the environment and
// a working directory of its own, never the developer's config files.
func run(t *testing.T, args ...string) result {
	t.Helper()
	return runWithStdin(t, "", args...)
}

// runWithStdin is run, with stdin.
func runWithStdin(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	t.Chdir(t.TempDir())
	manager := platformconfig.New("orbit-aoc-test",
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

	core, logs := observer.New(zapcore.DebugLevel)
	ctx, canonical := logging.NewCanonical(context.Background(), zap.New(core))
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	root.SetIn(strings.NewReader(stdin))
	err := root.ExecuteContext(ctx)
	if err != nil {
		canonical.Add(zap.String("error", err.Error()))
	}
	canonical.Emit(zapcore.InfoLevel, "done")

	var log strings.Builder
	for _, entry := range logs.All() {
		log.WriteString(entry.Message)
		for key, value := range entry.ContextMap() {
			fmt.Fprintf(&log, " %s=%v", key, value)
		}
	}
	return result{stdout: out.String(), err: err, log: log.String()}
}

func code(err error) int {
	var exitErr *exit.Error
	if errors.As(err, &exitErr) {
		return exitErr.Code
	}
	if err != nil {
		return -1
	}
	return exit.Success
}

func TestInputPrintsTheInput(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", session)
	t.Setenv("AOC_SESSION", "")
	server(t, http.StatusOK, "1721\n979\n")

	got := run(t, "aoc", "input", "--year", "2020", "--day", "1")
	if got.err != nil || got.stdout != "1721\n979\n" {
		t.Fatalf("stdout %q, err %v", got.stdout, got.err)
	}
	for _, want := range []string{"aoc.year=2020", "aoc.day=1", "aoc.input.bytes=9", "aoc.output=stdout"} {
		if !strings.Contains(got.log, want) {
			t.Errorf("log entry lacks %s:\n%s", want, got.log)
		}
	}
}

func TestInputFallsBackToAOCSession(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", "")
	t.Setenv("AOC_SESSION", session)
	server(t, http.StatusOK, "input\n")

	if got := run(t, "aoc", "input", "--year", "2020", "--day", "1"); got.err != nil || got.stdout != "input\n" {
		t.Fatalf("stdout %q, err %v", got.stdout, got.err)
	}
}

func TestInputPrefersOrbitsSessionToAOCSession(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", session)
	t.Setenv("AOC_SESSION", "someone-elses")
	server(t, http.StatusOK, "input\n")

	if got := run(t, "aoc", "input", "--year", "2020", "--day", "1"); got.err != nil || got.stdout != "input\n" {
		t.Fatalf("stdout %q, err %v", got.stdout, got.err)
	}
}

func TestInputSavesToTheOutputFile(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", session)
	server(t, http.StatusOK, "input\n")
	path := filepath.Join(t.TempDir(), "2020", "day01", "input.txt")

	got := run(t, "aoc", "input", "--year", "2020", "--day", "1", "-o", path)
	if got.err != nil || !strings.Contains(got.stdout, "Saved the input of day 1 of 2020") {
		t.Fatalf("stdout %q, err %v", got.stdout, got.err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "input\n" {
		t.Fatalf("saved %q, %v", data, err)
	}
	if strings.Contains(got.log, path) || !strings.Contains(got.log, "aoc.output=file") {
		t.Errorf("log entry:\n%s", got.log)
	}
}

func TestInputDoesNotRecordTheOutputPathItCannotSaveTo(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", session)
	server(t, http.StatusOK, "input\n")
	blocker := filepath.Join(t.TempDir(), "a-file-not-a-directory")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	got := run(t, "aoc", "input", "--year", "2020", "--day", "1", "-o", filepath.Join(blocker, "input.txt"))
	if code(got.err) != exit.Failure || !strings.Contains(got.err.Error(), "--output") {
		t.Fatalf("err %v", got.err)
	}
	if strings.Contains(got.log, "a-file-not-a-directory") {
		t.Errorf("log entry records the path:\n%s", got.log)
	}
}

func TestInputDoesNotRevealARefusedSession(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", session)
	server(t, http.StatusBadRequest, "Puzzle inputs differ by user.")

	got := run(t, "aoc", "input", "--year", "2020", "--day", "1")
	if code(got.err) != exit.Failure || !strings.Contains(got.err.Error(), "refused the session") {
		t.Fatalf("err %v", got.err)
	}
	if strings.Contains(got.log, session) || strings.Contains(got.stdout, session) {
		t.Errorf("the session was written:\n%s\n%s", got.log, got.stdout)
	}
	if !strings.Contains(got.log, "aoc.http.status=400") {
		t.Errorf("log entry lacks the status:\n%s", got.log)
	}
}

func TestInputRefusesAPuzzleThatDoesNotExistWithoutAsking(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", session)
	requests := server(t, http.StatusOK, "input\n")

	got := run(t, "aoc", "input", "--year", "2024", "--day", "26")
	if code(got.err) != exit.UsageCode || !strings.Contains(got.err.Error(), "days 1 to 25") {
		t.Fatalf("err %v", got.err)
	}
	if requests.Load() != 0 {
		t.Errorf("%d requests were sent", requests.Load())
	}
}

func TestInputNeedsASession(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", "")
	t.Setenv("AOC_SESSION", "")
	requests := server(t, http.StatusOK, "input\n")

	got := run(t, "aoc", "input", "--year", "2020", "--day", "1")
	if code(got.err) != exit.Failure || !strings.Contains(got.err.Error(), "ORBIT_AOC_SESSION") {
		t.Fatalf("err %v", got.err)
	}
	if requests.Load() != 0 {
		t.Errorf("%d requests were sent", requests.Load())
	}
}

func TestTheSessionHasNoFlag(t *testing.T) {
	got := run(t, "aoc", "input", "--session", session)
	if got.err == nil || !strings.Contains(got.err.Error(), "unknown flag") {
		t.Fatalf("err %v", got.err)
	}
}

func TestInputReadsADayFromTheEnvironmentInBaseTen(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", session)
	t.Setenv("ORBIT_AOC_DAY", "08")
	t.Setenv("ORBIT_AOC_YEAR", " 2019 ")
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		fmt.Fprint(w, "input\n")
	}))
	t.Cleanup(srv.Close)
	previous := baseURL
	baseURL = srv.URL
	t.Cleanup(func() { baseURL = previous })

	if got := run(t, "aoc", "input"); got.err != nil || asked != "/2019/day/8/input" {
		t.Fatalf("asked for %q, err %v", asked, got.err)
	}
}

func TestInputRefusesADayItCannotRead(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", session)
	t.Setenv("ORBIT_AOC_DAY", "three")
	requests := server(t, http.StatusOK, "input\n")

	got := run(t, "aoc", "input", "--year", "2020")
	if code(got.err) != exit.UsageCode || !strings.Contains(got.err.Error(), "aoc.day") || strings.Contains(got.err.Error(), "three") {
		t.Fatalf("err %v", got.err)
	}
	if requests.Load() != 0 {
		t.Errorf("%d requests were sent", requests.Load())
	}
}

func TestInputReadsADayFlagInBaseTen(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", session)
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		fmt.Fprint(w, "input\n")
	}))
	t.Cleanup(srv.Close)
	previous := baseURL
	baseURL = srv.URL
	t.Cleanup(func() { baseURL = previous })

	for flag, want := range map[string]string{"08": "/2020/day/8/input", "010": "/2020/day/10/input"} {
		if got := run(t, "aoc", "input", "--year", "2020", "--day", flag); got.err != nil || asked != want {
			t.Errorf("--day %s asked for %q, err %v; want %s", flag, asked, got.err, want)
		}
	}
}

func TestInputTreatsABlankSessionAsNone(t *testing.T) {
	requests := server(t, http.StatusOK, "input\n")
	for _, blank := range []string{"  ", "session=", " session= "} {
		t.Setenv("ORBIT_AOC_SESSION", blank)
		got := run(t, "aoc", "input", "--year", "2020", "--day", "1")
		if code(got.err) != exit.Failure || !strings.Contains(got.err.Error(), "export ORBIT_AOC_SESSION") {
			t.Errorf("ORBIT_AOC_SESSION=%q: err %v", blank, got.err)
		}
	}
	if requests.Load() != 0 {
		t.Errorf("%d requests were sent", requests.Load())
	}
}

// With logs on stdout, the canonical entry would follow the input there.
func TestInputRefusesStdoutWhenLogsGoThere(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", session)
	t.Setenv("ORBIT_LOG_STDOUT", "true")
	requests := server(t, http.StatusOK, "input\n")

	got := run(t, "aoc", "input", "--year", "2020", "--day", "1")
	if code(got.err) != exit.UsageCode || !strings.Contains(got.err.Error(), "--output") {
		t.Fatalf("err %v", got.err)
	}
	if requests.Load() != 0 {
		t.Errorf("%d requests were sent", requests.Load())
	}
	path := filepath.Join(t.TempDir(), "input.txt")
	if got := run(t, "aoc", "input", "--year", "2020", "--day", "1", "-o", path); got.err != nil {
		t.Fatalf("with --output: %v", got.err)
	}
}

func TestInputRefusesASessionACookieCannotHold(t *testing.T) {
	t.Setenv("ORBIT_AOC_SESSION", "53616c74…")
	requests := server(t, http.StatusOK, "input\n")

	got := run(t, "aoc", "input", "--year", "2020", "--day", "1")
	if code(got.err) != exit.UsageCode || !strings.Contains(got.err.Error(), "characters a cookie cannot") ||
		strings.Contains(got.err.Error(), "53616c74") {
		t.Fatalf("err %v", got.err)
	}
	if requests.Load() != 0 {
		t.Errorf("%d requests were sent", requests.Load())
	}
}
