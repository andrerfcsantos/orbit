package golang

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	core "github.com/andrerfcsantos/orbit/internal/core/golang"
)

func serve(t *testing.T, handler http.HandlerFunc) Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return Client{BaseURL: srv.URL, UserAgent: "orb/test"}
}

func sum(s string) string {
	hash := sha256.Sum256([]byte(s))
	return hex.EncodeToString(hash[:])
}

func TestListAsksForTheNewestOrAll(t *testing.T) {
	var queries []string
	client := serve(t, func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.String()+" "+r.UserAgent())
		fmt.Fprint(w, `[{"version":"go1.27.4","stable":true,"files":[{"filename":"f","os":"linux","kind":"archive","size":3}]}]`)
	})
	for _, all := range []bool{false, true} {
		releases, err := client.List(context.Background(), all)
		if err != nil || len(releases) != 1 || releases[0].Version != "go1.27.4" || releases[0].Files[0].Kind != core.Archive {
			t.Fatalf("List = %+v, %v", releases, err)
		}
	}
	if got := strings.Join(queries, "\n"); got != "/dl/?mode=json orb/test\n/dl/?mode=json&include=all orb/test" {
		t.Errorf("asked:\n%s", got)
	}
}

func TestListFails(t *testing.T) {
	client := serve(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	if _, err := client.List(context.Background(), false); err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("err = %v", err)
	}
	client = serve(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "<html>") })
	if _, err := client.List(context.Background(), false); err == nil {
		t.Error("a page was read as a list")
	}
}

func TestDownloadIsChecked(t *testing.T) {
	const body = "the archive"
	client := serve(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
	good := core.File{Filename: "go1.27.4.linux-amd64.tar.gz", SHA256: sum(body), Size: int64(len(body))}

	var done int64
	path, err := client.Download(context.Background(), good, t.TempDir(), func(n int64) { done = n })
	if err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(path); string(content) != body || done != good.Size {
		t.Errorf("saved %q, progress %d", content, done)
	}

	for name, change := range map[string]func(*core.File){
		"checksum":     func(f *core.File) { f.SHA256 = sum("another") },
		"no checksum":  func(f *core.File) { f.SHA256 = "" },
		"too long":     func(f *core.File) { f.Size-- },
		"too short":    func(f *core.File) { f.Size++ },
		"escaping dir": func(f *core.File) { f.Filename = "../go1.tar.gz" },
		"option":       func(f *core.File) { f.Filename = "-go1.tar.gz" },
	} {
		bad := good
		change(&bad)
		if path, err := client.Download(context.Background(), bad, t.TempDir(), nil); err == nil {
			t.Errorf("%s: accepted, at %s", name, path)
		}
	}
}
