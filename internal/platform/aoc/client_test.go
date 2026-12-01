package aoc

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInputSendsTheSessionAndReturnsTheBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/2023/day/7/input" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if cookie, err := r.Cookie("session"); err != nil || cookie.Value != "abc123" {
			t.Errorf("session cookie = %v, %v", cookie, err)
		}
		if got := r.Header.Get("User-Agent"); got != "orb/test" {
			t.Errorf("User-Agent = %q", got)
		}
		_, _ = w.Write([]byte("1\n2\n"))
	}))
	defer server.Close()

	// A cookie copied with its name, and a trailing newline, still works.
	client := Client{BaseURL: server.URL, Session: " session=abc123\n", UserAgent: "orb/test"}
	body, err := client.Input(context.Background(), 2023, 7)
	if err != nil || string(body) != "1\n2\n" {
		t.Fatalf("Input() = %q, %v", body, err)
	}
}

func TestInputReportsTheStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Puzzle inputs differ by user. Please log in to get your puzzle input.", http.StatusBadRequest)
	}))
	defer server.Close()

	_, err := Client{BaseURL: server.URL, Session: "expired"}.Input(context.Background(), 2023, 7)
	var status *StatusError
	if !errors.As(err, &status) || status.Code != http.StatusBadRequest {
		t.Fatalf("Input() error = %v, want a 400 StatusError", err)
	}
}

func TestInputNeedsASession(t *testing.T) {
	if _, err := (Client{BaseURL: "http://127.0.0.1:0", Session: "  "}).Input(context.Background(), 2023, 7); err == nil {
		t.Fatal("Input() with no session succeeded")
	}
}

func TestInputDoesNotFollowARedirect(t *testing.T) {
	var followed bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		followed = true
		_, _ = w.Write([]byte("<html>log in</html>"))
	}))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/login", http.StatusFound)
	}))
	defer server.Close()

	for _, client := range []Client{
		{BaseURL: server.URL, Session: "abc123"},
		{BaseURL: server.URL, Session: "abc123", HTTP: &http.Client{}},
	} {
		_, err := client.Input(context.Background(), 2023, 7)
		var status *StatusError
		if !errors.As(err, &status) || status.Code != http.StatusFound {
			t.Errorf("Input() error = %v, want a 302 StatusError", err)
		}
	}
	if followed {
		t.Error("the redirect was followed")
	}
}

func TestCleanSession(t *testing.T) {
	for pasted, want := range map[string]string{
		"abc123":                              "abc123",
		" session=abc123\n":                   "abc123",
		`"abc123"`:                            "abc123",
		"session=abc123; _ga=GA1.2.3":         "abc123",
		"_ga=GA1.2.3; session=abc123; _gid=x": "abc123",
		"Cookie: session=abc123; _ga=GA1.2.3": "abc123",
		"cookie:session=abc123":               "abc123",
		`"session=abc123"`:                    "abc123",
		"Session=abc123":                      "abc123",
		"session=":                            "",
		"  ":                                  "",
	} {
		if got := CleanSession(pasted); got != want {
			t.Errorf("CleanSession(%q) = %q, want %q", pasted, got, want)
		}
	}
}

func TestValidSession(t *testing.T) {
	for session, want := range map[string]bool{
		"53616c7465645f5f": true,
		"abc def":          false,
		"abc…":             false,
		"abc,def":          false,
		`abc\def`:          false,
		"":                 false,
	} {
		if got := ValidSession(session); got != want {
			t.Errorf("ValidSession(%q) = %v, want %v", session, got, want)
		}
	}
}
