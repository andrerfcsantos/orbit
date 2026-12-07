package aoc

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
)

func readFixture(t *testing.T, name string) core.Article {
	t.Helper()
	page, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	article, err := ReadArticle(page, "https://adventofcode.com/2026/day/2/answer")
	if err != nil {
		t.Fatalf("ReadArticle(%s) = %v", name, err)
	}
	return article
}

func TestReadArticleReadsEachReply(t *testing.T) {
	tests := []struct {
		page    string
		verdict core.Verdict
		wait    time.Duration
	}{
		{"right.html", core.Right, 0},
		{"right_completed.html", core.Right, 0},
		{"too_high.html", core.TooHigh, time.Minute},
		{"too_low.html", core.TooLow, time.Minute},
		{"wrong_wait.html", core.Wrong, 5 * time.Minute},
		{"too_recent.html", core.TooSoon, 23 * time.Second},
		{"too_recent_minutes.html", core.TooSoon, time.Minute + 2*time.Second},
		{"wrong_level.html", core.WrongLevel, 0},
	}
	for _, test := range tests {
		reply := core.ReadReply(readFixture(t, test.page))
		if reply.Verdict != test.verdict || reply.Wait != test.wait {
			t.Errorf("%s: %s, %s; want %s, %s", test.page, reply.Verdict, reply.Wait, test.verdict, test.wait)
		}
	}
}

func TestReadArticleKeepsTheStylesAndLinks(t *testing.T) {
	article := readFixture(t, "right_completed.html")
	if len(article) != 2 {
		t.Fatalf("%d paragraphs, want 2: %q", len(article), article.Text())
	}
	want := "That's the right answer! You are one gold star closer to collecting the present supplies."
	if got := article[0].Text(); got != want {
		t.Errorf("first paragraph %q, want %q", got, want)
	}
	if star := article[0][1]; star.Text != "one gold star" || star.Style != core.Star {
		t.Errorf("the star is %+v", star)
	}
	// The links to share on are shown on hover, so aren't read.
	second := article[1].Text()
	if !strings.Contains(second, "You can [Share] this victory") || strings.Contains(second, "Bluesky") {
		t.Errorf("second paragraph %q", second)
	}
	last := article[1][len(article[1])-2]
	if last.Text != "[Return to Your Advent Calendar]" || last.Link != "https://adventofcode.com/2026" {
		t.Errorf("the calendar link is %+v", last)
	}

	// A link relative to the page is made absolute.
	level := readFixture(t, "wrong_level.html")
	if link := level[0][len(level[0])-1]; link.Link != "https://adventofcode.com/2026/day/2" {
		t.Errorf("the day's link is %+v", link)
	}
}

func TestReadArticleNeedsAMain(t *testing.T) {
	if _, err := ReadArticle(strings.NewReader("<html><body><p>Log in</p></body></html>"), "https://adventofcode.com/"); !errors.Is(err, ErrNoArticle) {
		t.Fatalf("ReadArticle() = %v, want ErrNoArticle", err)
	}
}

func TestAnswerPostsTheFormAndReadsTheReply(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("testdata", "too_low.html"))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/2026/day/2/answer" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if cookie, err := r.Cookie("session"); err != nil || cookie.Value != "abc123" {
			t.Errorf("session cookie = %v, %v", cookie, err)
		}
		if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %s", r.Header.Get("Content-Type"))
		}
		if r.FormValue("level") != "1" || r.FormValue("answer") != "1458" {
			t.Errorf("form = %v", r.Form)
		}
		_, _ = w.Write(page)
	}))
	defer server.Close()

	article, err := Client{BaseURL: server.URL, Session: "abc123"}.Answer(context.Background(), 2026, 2, 1, "1458")
	if err != nil {
		t.Fatalf("Answer() = %v", err)
	}
	if reply := core.ReadReply(article); reply.Verdict != core.TooLow {
		t.Errorf("verdict %s", reply.Verdict)
	}
}

func TestAnswerReportsTheStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/auth/login", http.StatusFound)
	}))
	defer server.Close()

	_, err := Client{BaseURL: server.URL, Session: "expired"}.Answer(context.Background(), 2026, 2, 1, "1")
	var status *StatusError
	if !errors.As(err, &status) || status.Code != http.StatusFound {
		t.Fatalf("Answer() = %v, want a 302 StatusError", err)
	}
}

func TestStoreKeepsTheCache(t *testing.T) {
	store := Store{Path: filepath.Join(t.TempDir(), "aoc", AnswersFile)}
	cache, err := store.Load()
	if err != nil || len(cache.Entries) != 0 {
		t.Fatalf("Load() of no file = %+v, %v", cache, err)
	}
	entry := cache.Entry(core.Key{Year: 2026, Day: 2, Part: 1, Input: "abc"})
	entry.Record("100", core.Reply{Verdict: core.TooLow, Wait: time.Minute}, time.Now())
	cache.Put(entry)
	if err := store.Save(cache); err != nil {
		t.Fatalf("Save() = %v", err)
	}
	loaded, err := store.Load()
	if err != nil || len(loaded.Entries) != 1 || loaded.Entries[0].Attempts[0].Verdict != core.TooLow {
		t.Fatalf("Load() = %+v, %v", loaded, err)
	}

	if err := os.WriteFile(store.Path, []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); !errors.Is(err, ErrUnreadableCache) {
		t.Fatalf("Load() of a broken file = %v", err)
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the file is still there: %v", err)
	}
}

func TestStoreRefusesANewerLayout(t *testing.T) {
	store := Store{Path: filepath.Join(t.TempDir(), AnswersFile)}
	if err := os.WriteFile(store.Path, []byte(`{"version": 99, "entries": []}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); !errors.Is(err, ErrNewerCache) || !errors.Is(err, ErrUnreadableCache) {
		t.Fatalf("Load() = %v, want ErrNewerCache", err)
	}
}

func TestStoreErrorsNameNoPath(t *testing.T) {
	dir := t.TempDir()
	// A directory where the file should be: the rename over it fails.
	store := Store{Path: filepath.Join(dir, "secret-place", AnswersFile)}
	if err := os.MkdirAll(filepath.Join(store.Path, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	err := store.Save(core.Cache{})
	if err == nil || strings.Contains(err.Error(), "secret-place") {
		t.Fatalf("Save() = %v, want an error without the path", err)
	}
}
