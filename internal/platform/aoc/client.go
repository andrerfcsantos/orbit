// Package aoc talks to adventofcode.com.
package aoc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
)

// BaseURL is Advent of Code's address.
const BaseURL = "https://adventofcode.com"

// maxInputBytes bounds what is read as an input. The largest are tens of
// kilobytes.
const maxInputBytes = 16 << 20

// maxPageBytes bounds what is read of a page. Advent of Code's are a few
// kilobytes.
const maxPageBytes = 1 << 20

// StatusError is an answer other than 200 OK. It carries the status alone: the
// body is a page meant for a browser.
type StatusError struct {
	Code int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("Advent of Code answered %d %s", e.Code, http.StatusText(e.Code))
}

// Client talks to Advent of Code as the user whose session it holds.
type Client struct {
	// HTTP makes the requests; a client with a 30 second timeout when nil.
	// Redirects are never followed, whichever client it is.
	HTTP *http.Client
	// BaseURL is BaseURL when empty. Tests point it at a local server.
	BaseURL string
	// Session is the value of the session cookie of an Advent of Code login. It
	// is sent to BaseURL alone, and never written anywhere else.
	Session string
	// UserAgent identifies the client, as Advent of Code asks automated tools to.
	UserAgent string
}

// CleanSession returns the value of a session cookie as it may have been
// copied: with spaces or quotes around it, with the cookie's name, or as the
// whole Cookie header, other cookies and all.
func CleanSession(session string) string {
	session = trimPrefixFold(unquote(session), "cookie:")
	parts := strings.Split(session, ";")
	value := parts[0]
	for _, part := range parts {
		if part = unquote(part); hasPrefixFold(part, "session=") {
			value = part
			break
		}
	}
	return unquote(trimPrefixFold(unquote(value), "session="))
}

// ValidSession reports whether a cleaned session can be sent as a cookie's
// value: visible ASCII, with none of the characters a cookie cannot hold.
func ValidSession(session string) bool {
	for i := 0; i < len(session); i++ {
		if c := session[i]; c <= ' ' || c >= 0x7f || c == '"' || c == ';' || c == '\\' || c == ',' {
			return false
		}
	}
	return session != ""
}

func unquote(s string) string {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(s), `"`))
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

func trimPrefixFold(s, prefix string) string {
	if hasPrefixFold(s, prefix) {
		return strings.TrimSpace(s[len(prefix):])
	}
	return s
}

// Input downloads the puzzle input of a day of an event.
func (c Client) Input(ctx context.Context, year, day int) ([]byte, error) {
	response, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/%d/day/%d/input", year, day), nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxInputBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading the input: %w", err)
	}
	if len(body) > maxInputBytes {
		return nil, fmt.Errorf("the input is larger than %d bytes", maxInputBytes)
	}
	return body, nil
}

// Answer sends the answer to a part of a day's puzzle, and returns what Advent
// of Code said of it.
func (c Client) Answer(ctx context.Context, year, day, part int, answer string) (core.Article, error) {
	form := url.Values{"level": {strconv.Itoa(part)}, "answer": {answer}}
	response, err := c.do(ctx, http.MethodPost, fmt.Sprintf("/%d/day/%d/answer", year, day),
		strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return ReadArticle(io.LimitReader(response.Body, maxPageBytes), response.Request.URL.String())
}

// do makes a request as the user, and returns the response if it is 200 OK.
func (c Client) do(ctx context.Context, method, path string, form io.Reader) (*http.Response, error) {
	session := CleanSession(c.Session)
	if session == "" {
		return nil, errors.New("no Advent of Code session to send")
	}
	if !ValidSession(session) {
		return nil, errors.New("the session holds characters a cookie cannot")
	}
	base := c.BaseURL
	if base == "" {
		base = BaseURL
	}
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(base, "/")+path, form)
	if err != nil {
		return nil, err
	}
	request.AddCookie(&http.Cookie{Name: "session", Value: session})
	if c.UserAgent != "" {
		request.Header.Set("User-Agent", c.UserAgent)
	}
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	client := http.Client{Timeout: 30 * time.Second}
	if c.HTTP != nil {
		client = *c.HTTP
	}
	// Nothing orb asks for is redirected to. Following a redirect would read
	// whatever page it leads to, a login page as an input, and could send the
	// session elsewhere.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, &StatusError{Code: response.StatusCode}
	}
	return response, nil
}
