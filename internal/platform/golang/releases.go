// Package golang downloads Go's releases from go.dev, and finds and installs Go
// on this machine.
package golang

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	core "github.com/andrerfcsantos/orbit/internal/core/golang"
)

// BaseURL is the address of Go's site.
const BaseURL = "https://go.dev"

// maxListBytes bounds what is read as the list of releases. The whole of it is
// about 2 MB.
const maxListBytes = 64 << 20

// Client reads Go's releases.
type Client struct {
	// HTTP makes the requests; one that waits 30 seconds for an answer to begin
	// when nil.
	HTTP *http.Client
	// BaseURL is BaseURL when empty. Tests point it at a local server.
	BaseURL   string
	UserAgent string
}

// List lists Go's releases: the newest few, or every one with all.
func (c Client) List(ctx context.Context, all bool) ([]core.Release, error) {
	query := "/dl/?mode=json"
	if all {
		query += "&include=all"
	}
	response, err := c.get(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("listing Go's releases: %w", err)
	}
	defer response.Body.Close()
	var releases []core.Release
	if err := json.NewDecoder(io.LimitReader(response.Body, maxListBytes)).Decode(&releases); err != nil {
		return nil, fmt.Errorf("reading Go's list of releases: %w", err)
	}
	return releases, nil
}

// filenamePattern is a file's name that is safe in a URL and on disk.
var filenamePattern = regexp.MustCompile(`^go[0-9][0-9A-Za-z._-]*$`)

// Download saves a release's file in dir, and returns its path once its size and
// checksum are those go.dev lists. progress, when given, is told the bytes so far.
func (c Client) Download(ctx context.Context, file core.File, dir string, progress func(done int64)) (string, error) {
	if !filenamePattern.MatchString(file.Filename) {
		return "", errors.New("go.dev lists a file whose name orb does not trust")
	}
	if file.SHA256 == "" {
		return "", fmt.Errorf("go.dev lists no checksum for %s, so it cannot be checked", file.Filename)
	}
	response, err := c.get(ctx, "/dl/"+file.Filename)
	if err != nil {
		return "", fmt.Errorf("downloading %s: %w", file.Filename, err)
	}
	defer response.Body.Close()

	path := filepath.Join(dir, file.Filename)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", fmt.Errorf("saving %s: %w", file.Filename, withoutPath(err))
	}
	hash := sha256.New()
	counted := &counter{progress: progress}
	// One byte past the size is enough to tell a file that is too long.
	size, err := io.Copy(io.MultiWriter(out, hash, counted), io.LimitReader(response.Body, file.Size+1))
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", fmt.Errorf("downloading %s: %w", file.Filename, withoutPath(err))
	}
	if size != file.Size || hex.EncodeToString(hash.Sum(nil)) != strings.ToLower(file.SHA256) {
		return "", fmt.Errorf("%s does not match the checksum go.dev lists for it, so it was not used", file.Filename)
	}
	return path, nil
}

func (c Client) get(ctx context.Context, path string) (*http.Response, error) {
	base := c.BaseURL
	if base == "" {
		base = BaseURL
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(base, "/")+path, nil)
	if err != nil {
		return nil, err
	}
	if c.UserAgent != "" {
		request.Header.Set("User-Agent", c.UserAgent)
	}
	client := c.HTTP
	if client == nil {
		// A download may take long, so only the wait for it to begin is bounded.
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.ResponseHeaderTimeout = 30 * time.Second
		client = &http.Client{Transport: transport}
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("it answered %d %s", response.StatusCode, http.StatusText(response.StatusCode))
	}
	return response, nil
}

type counter struct {
	done     int64
	progress func(int64)
}

func (c *counter) Write(p []byte) (int, error) {
	c.done += int64(len(p))
	if c.progress != nil {
		c.progress(c.done)
	}
	return len(p), nil
}

// withoutPath is the error of a file, or of a program that could not be run,
// without its path, which can be a setting's value or name the user, and so is
// not recorded on the canonical entry.
func withoutPath(err error) error {
	if pathErr := (*os.PathError)(nil); errors.As(err, &pathErr) {
		return pathErr.Err
	}
	if execErr := (*exec.Error)(nil); errors.As(err, &execErr) && filepath.Base(execErr.Name) != execErr.Name {
		return execErr.Err
	}
	return err
}
