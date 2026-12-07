package aoc

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	appdirs "github.com/andrerfcsantos/gappdirs"
	core "github.com/andrerfcsantos/orbit/internal/core/aoc"
)

// AnswersFile is the name of the file the answer cache is kept in.
const AnswersFile = "answers.json"

// storeVersion is the layout of the file. A file of a later layout is not
// read, nor written over.
const storeVersion = 1

// DefaultCacheDir is the directory the answer cache is kept in when nothing
// says otherwise: in the user's data directory, since what it holds can't be
// had again.
func DefaultCacheDir(appName string) string {
	return filepath.Join(appdirs.NewUserResolver(appName).DataDir(), "aoc")
}

// ErrUnreadableCache is a cache file orb can't make sense of.
var ErrUnreadableCache = errors.New("the answer cache can't be read")

// ErrNewerCache is a cache file a newer orb wrote, in a layout this one
// doesn't know. It is an ErrUnreadableCache too.
var ErrNewerCache = fmt.Errorf("%w: a newer orb wrote it", ErrUnreadableCache)

// Store keeps the answer cache in a file.
type Store struct {
	Path string
}

type storeFile struct {
	Version int `json:"version"`
	core.Cache
}

// Load reads the cache. A file that doesn't exist is an empty cache.
func (s Store) Load() (core.Cache, error) {
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return core.Cache{}, nil
	}
	if err != nil {
		return core.Cache{}, fmt.Errorf("reading the answer cache: %w", withoutPath(err))
	}
	var file storeFile
	if err := json.Unmarshal(data, &file); err != nil {
		return core.Cache{}, fmt.Errorf("%w (%v)", ErrUnreadableCache, err)
	}
	if file.Version > storeVersion {
		return core.Cache{}, ErrNewerCache
	}
	return file.Cache, nil
}

// Save writes the cache, replacing the file whole, so a reader never sees half
// of it.
func (s Store) Save(cache core.Cache) error {
	data, err := json.MarshalIndent(storeFile{Version: storeVersion, Cache: cache}, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating the directory of the answer cache: %w", withoutPath(err))
	}
	temp, err := os.CreateTemp(dir, ".answers-*.json")
	if err != nil {
		return fmt.Errorf("saving the answer cache: %w", withoutPath(err))
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(append(data, '\n')); err != nil {
		temp.Close()
		return fmt.Errorf("saving the answer cache: %w", withoutPath(err))
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("saving the answer cache: %w", withoutPath(err))
	}
	if err := os.Rename(temp.Name(), s.Path); err != nil {
		return fmt.Errorf("saving the answer cache: %w", withoutPath(err))
	}
	return nil
}

// Clear removes the cache file, whatever it holds.
func (s Store) Clear() error {
	if err := os.Remove(s.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing the answer cache: %w", withoutPath(err))
	}
	return nil
}

// withoutPath drops the paths an error names, which come from configuration.
func withoutPath(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	var linkErr *os.LinkError
	if errors.As(err, &linkErr) {
		return linkErr.Err
	}
	return err
}
