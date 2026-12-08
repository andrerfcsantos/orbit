package aoc

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/andrerfcsantos/orbit/internal/cmd/internal/exit"
)

// site stands in for adventofcode.com: it serves an input, and answers each
// answer with the next of the replies, pages from platform/aoc's testdata.
func site(t *testing.T, replies ...string) *[]string {
	t.Helper()
	var (
		mu   sync.Mutex
		sent []string
	)
	// Read before run moves to a directory of its own.
	testdata, err := filepath.Abs(filepath.Join("..", "..", "platform", "aoc", "testdata"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie("session"); err != nil || cookie.Value != session {
			http.Error(w, "Puzzle inputs differ by user.", http.StatusBadRequest)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/input") {
			_, _ = w.Write([]byte("1\n2\n3\n"))
			return
		}
		mu.Lock()
		defer mu.Unlock()
		sent = append(sent, r.URL.Path+" level="+r.FormValue("level")+" answer="+r.FormValue("answer"))
		if len(replies) == 0 {
			t.Errorf("an answer more than expected: %s", sent[len(sent)-1])
			return
		}
		page, err := os.ReadFile(filepath.Join(testdata, replies[0]))
		if err != nil {
			t.Error(err)
		}
		replies = replies[1:]
		_, _ = w.Write(page)
	}))
	t.Cleanup(srv.Close)
	previous := baseURL
	baseURL = srv.URL
	t.Cleanup(func() { baseURL = previous })
	t.Setenv("ORBIT_AOC_SESSION", session)
	t.Setenv("AOC_SESSION", "")
	t.Setenv("ORBIT_AOC_CACHE_DIR", t.TempDir())
	return &sent
}

func TestSubmitShowsTheReplyAndKeepsTheHint(t *testing.T) {
	sent := site(t, "too_low.html")

	got := run(t, "aoc", "submit", "1458", "--year", "2025", "--day", "2")
	if code(got.err) != exit.Failure {
		t.Fatalf("exit %d, err %v", code(got.err), got.err)
	}
	for _, want := range []string{
		"Advent of Code 2025 · day 2 · part 1 · 1458",
		"That's not the right answer; your answer is too low.",
		"[Return to Day 2]",
		"✗ 1458 is too low.",
		"The answer is above 1458.",
		"Advent of Code takes another answer at",
	} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, got.stdout)
		}
	}
	if len(*sent) != 1 || (*sent)[0] != "/2025/day/2/answer level=1 answer=1458" {
		t.Fatalf("sent %v", *sent)
	}
	for _, want := range []string{"aoc.verdict=too-low", "aoc.part=1", "aoc.input.source=download"} {
		if !strings.Contains(got.log, want) {
			t.Errorf("log entry lacks %s:\n%s", want, got.log)
		}
	}
	if strings.Contains(got.log, "1458") {
		t.Errorf("the log entry holds the answer:\n%s", got.log)
	}

	// A lower answer is not sent: the cache knows it is too low.
	got = run(t, "aoc", "submit", "1000", "--year", "2025", "--day", "2")
	if code(got.err) != exit.Failure || !strings.Contains(got.stdout, "Not sent: 1000 can't be right, since 1458 was too low") {
		t.Fatalf("exit %d, stdout:\n%s", code(got.err), got.stdout)
	}
	if len(*sent) != 1 {
		t.Fatalf("sent %v", *sent)
	}

	got = run(t, "aoc", "cache", "--year", "2025", "--day", "2")
	if got.err != nil || !strings.Contains(got.stdout, "2025 · day 2 · part 1") || !strings.Contains(got.stdout, "too low") ||
		!strings.Contains(got.stdout, "above 1458") {
		t.Fatalf("cache: %v\n%s", got.err, got.stdout)
	}
}

func TestSubmitTheRightAnswerAndThenPartTwo(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.txt")
	if err := os.WriteFile(input, []byte("1\n2\n3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sent := site(t, "right.html", "right_completed.html")

	got := run(t, "aoc", "submit", "42", "--year", "2025", "--day", "2", "--input", input)
	if got.err != nil || !strings.Contains(got.stdout, "★ 42 is the right answer to part 1.") ||
		!strings.Contains(got.stdout, "[Continue to Part Two]") {
		t.Fatalf("err %v, stdout:\n%s", got.err, got.stdout)
	}
	if !strings.Contains(got.log, "aoc.input.source=file") {
		t.Errorf("log entry: %s", got.log)
	}
	// Part 1's answer again, with no --part, isn't sent to part 2.
	got = run(t, "aoc", "submit", "42", "--year", "2025", "--day", "2", "-i", input)
	if code(got.err) != exit.Failure || !strings.Contains(got.stdout, "Not sent: 42 is the right answer to part 1") ||
		len(*sent) != 1 {
		t.Fatalf("exit %d, sent %v, stdout:\n%s", code(got.err), *sent, got.stdout)
	}
	got = run(t, "aoc", "submit", "43", "--year", "2025", "--day", "2", "-i", input)
	if got.err != nil || !strings.Contains(got.stdout, "★ 43 is the right answer to part 2.") ||
		!strings.Contains(got.stdout, "You have completed Day 2!") {
		t.Fatalf("err %v, stdout:\n%s", got.err, got.stdout)
	}
	if len(*sent) != 2 || !strings.Contains((*sent)[1], "level=2") {
		t.Fatalf("sent %v", *sent)
	}
	// Solved, so nothing more is sent.
	got = run(t, "aoc", "submit", "43", "--year", "2025", "--day", "2", "-i", input, "--part", "2")
	if got.err != nil || !strings.Contains(got.stdout, "There is nothing left to send") {
		t.Fatalf("err %v, stdout:\n%s", got.err, got.stdout)
	}

	got = run(t, "aoc", "cache", "--json")
	var entries []struct {
		Part   int    `json:"part"`
		Answer string `json:"answer"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &entries); err != nil || len(entries) != 2 || entries[1].Answer != "43" {
		t.Fatalf("cache --json: %v\n%s", err, got.stdout)
	}

	got = run(t, "aoc", "cache", "clear", "--yes")
	if got.err != nil || !strings.Contains(got.stdout, "Forgot the answers to 2 parts.") {
		t.Fatalf("clear: %v\n%s", got.err, got.stdout)
	}
	if got = run(t, "aoc", "cache"); !strings.Contains(got.stdout, "No answers are cached") {
		t.Fatalf("cache after clear:\n%s", got.stdout)
	}
}

func TestSubmitSaysHowLongToWait(t *testing.T) {
	site(t, "too_recent_minutes.html")
	got := run(t, "aoc", "submit", "7", "--year", "2025", "--day", "2", "--json")
	if code(got.err) != exit.Failure {
		t.Fatalf("exit %d", code(got.err))
	}
	var sub struct {
		Sent  bool `json:"sent"`
		Reply struct {
			Verdict string `json:"verdict"`
		} `json:"reply"`
		Cache struct {
			RetryAt string `json:"retry_at"`
		} `json:"cache"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &sub); err != nil || !sub.Sent || sub.Reply.Verdict != "too-soon" || sub.Cache.RetryAt == "" {
		t.Fatalf("%v: %s", err, got.stdout)
	}
	// The wait is kept: nothing is sent before it is over.
	got = run(t, "aoc", "submit", "8", "--year", "2025", "--day", "2")
	if !strings.Contains(got.stdout, "Not sent: the last answer was too recent.") || !strings.Contains(got.stdout, "in 1m") {
		t.Fatalf("stdout:\n%s", got.stdout)
	}
}

func TestSubmitReadsTheAnswerFromStdin(t *testing.T) {
	sent := site(t, "right.html")
	got := runWithStdin(t, "  99\n", "aoc", "submit", "-", "--year", "2025", "--day", "2")
	if got.err != nil || len(*sent) != 1 || !strings.HasSuffix((*sent)[0], "answer=99") {
		t.Fatalf("err %v, sent %v", got.err, *sent)
	}
}

func TestSubmitNeedsAnAnswerAndAPart(t *testing.T) {
	site(t)
	for _, args := range [][]string{
		{"aoc", "submit", "--year", "2025", "--day", "2"},
		{"aoc", "submit", "1", "--year", "2025", "--day", "2", "--part", "3"},
		{"aoc", "submit", "1", "--year", "2025", "--day", "13"},
		{"aoc", "submit", "1", "--year", "2025", "--day", "2", "--input", "missing.txt"},
	} {
		if got := run(t, args...); code(got.err) != exit.UsageCode {
			t.Errorf("%v: exit %d, err %v", args, code(got.err), got.err)
		}
	}
}

func TestCacheClearAsksFirst(t *testing.T) {
	site(t)
	if got := run(t, "aoc", "cache", "clear"); code(got.err) != exit.UsageCode {
		t.Fatalf("exit %d, err %v", code(got.err), got.err)
	}
}

func TestSubmitTakesANegativeAnswerAfterDashes(t *testing.T) {
	sent := site(t, "right.html")
	got := run(t, "aoc", "submit", "--year", "2025", "--day", "2", "--", "-12")
	if got.err != nil || len(*sent) != 1 || !strings.HasSuffix((*sent)[0], "answer=-12") {
		t.Fatalf("err %v, sent %v", got.err, *sent)
	}
}

func TestJSONIsNotMixedWithLogsOnStdout(t *testing.T) {
	sent := site(t)
	t.Setenv("ORBIT_LOG_STDOUT", "true")
	for _, args := range [][]string{
		{"aoc", "submit", "1", "--year", "2025", "--day", "2", "--json"},
		{"aoc", "cache", "--json"},
	} {
		if got := run(t, args...); code(got.err) != exit.UsageCode {
			t.Errorf("%v: exit %d, err %v", args, code(got.err), got.err)
		}
	}
	if len(*sent) != 0 {
		t.Fatalf("sent %v", *sent)
	}
}

func TestCacheDirExpandsHomeAndRefusesRelativePaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	abs := filepath.Join(t.TempDir(), "aoc")
	for in, want := range map[string]string{"": "", "~": home, "~/aoc": filepath.Join(home, "aoc"), abs: abs} {
		if got, err := cacheDir(in); err != nil || got != want {
			t.Errorf("cacheDir(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"aoc-cache", "./aoc", "~other/aoc"} {
		if _, err := cacheDir(bad); code(err) != exit.UsageCode || strings.Contains(err.Error(), bad) {
			t.Errorf("cacheDir(%q) = %v, want a usage error that doesn't quote it", bad, err)
		}
	}
}
