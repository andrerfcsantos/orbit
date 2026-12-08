package aoc

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
)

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
	// Clearing what isn't there is no failure.
	if err := store.Clear(); err != nil {
		t.Fatalf("Clear() of no file = %v", err)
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
