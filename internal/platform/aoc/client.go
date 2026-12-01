// Package aoc talks to adventofcode.com.
package aoc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// BaseURL is Advent of Code's address.
const BaseURL = "https://adventofcode.com"

// maxInputBytes bounds what is read as an input. The largest are tens of
// kilobytes.
const maxInputBytes = 16 << 20

// StatusError is an answer other than 200 OK. It carries the status alone: the
// body is a page meant for a browser.
type StatusError struct {
	Code int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("Advent of Code answered %d %s", e.Code, http.StatusText(e.Code))
}

// Client downloads from Advent of Code as the user whose session it holds.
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
	session := CleanSession(c.Session)
	if session == "" {
		return nil, errors.New("no session to download the input with")
	}
	if !ValidSession(session) {
		return nil, errors.New("the session holds characters a cookie cannot")
	}
	base := c.BaseURL
	if base == "" {
		base = BaseURL
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/%d/day/%d/input", strings.TrimSuffix(base, "/"), year, day), nil)
	if err != nil {
		return nil, err
	}
	request.AddCookie(&http.Cookie{Name: "session", Value: session})
	if c.UserAgent != "" {
		request.Header.Set("User-Agent", c.UserAgent)
	}

	client := http.Client{Timeout: 30 * time.Second}
	if c.HTTP != nil {
		client = *c.HTTP
	}
	// The input is never redirected to. Following one would save whatever page
	// it leads to as the input, and could send the session elsewhere.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, &StatusError{Code: response.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxInputBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading the input: %w", err)
	}
	if len(body) > maxInputBytes {
		return nil, fmt.Errorf("the input is larger than %d bytes", maxInputBytes)
	}
	return body, nil
}
