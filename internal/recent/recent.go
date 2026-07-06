// Package recent tracks recently-opened uat.yml files so the app can
// resume on the previous document when it launches (plan §14, Cek
// Step 10 #2). Stored as a small JSON file in os.UserConfigDir().
package recent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const (
	appDir     = "uatron"
	stateFile  = "state.json"
	maxEntries = 10
)

// Entry is one recent file: absolute path + when it was last opened.
type Entry struct {
	Path     string    `json:"path"`
	OpenedAt time.Time `json:"opened_at"`
}

type state struct {
	Recent []Entry `json:"recent"`
}

var mu sync.Mutex

// baseDirOverride lets tests point Load/Remember/Forget at a temp
// directory. When empty, os.UserConfigDir() is used.
var baseDirOverride string

// SetBaseDirForTest points the store at a temp dir. Callers must
// reset (with an empty string) in a t.Cleanup so tests don't bleed.
// Intended for tests only.
func SetBaseDirForTest(dir string) {
	mu.Lock()
	baseDirOverride = dir
	mu.Unlock()
}

func statePath() (string, error) {
	base := baseDirOverride
	if base == "" {
		var err error
		base, err = os.UserConfigDir()
		if err != nil {
			return "", err
		}
	}
	return filepath.Join(base, appDir, stateFile), nil
}

// Load reads the current list of recent files. A missing file returns
// an empty slice with no error — it's a legitimate first-run state.
func Load() ([]Entry, error) {
	mu.Lock()
	defer mu.Unlock()
	return loadLocked()
}

func loadLocked() ([]Entry, error) {
	p, err := statePath()
	if err != nil {
		return nil, err
	}
	bytes, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Entry{}, nil
		}
		return nil, err
	}
	var s state
	if err := json.Unmarshal(bytes, &s); err != nil {
		// Corrupt state = clean slate rather than crash.
		return []Entry{}, nil
	}
	return s.Recent, nil
}

// Remember upserts an entry to the top of the list (most-recent-first)
// and trims to maxEntries.
func Remember(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	entries, err := loadLocked()
	if err != nil {
		return err
	}
	// Remove any prior entry for this path.
	kept := entries[:0]
	for _, e := range entries {
		if e.Path != abs {
			kept = append(kept, e)
		}
	}
	kept = append([]Entry{{Path: abs, OpenedAt: time.Now().UTC()}}, kept...)
	if len(kept) > maxEntries {
		kept = kept[:maxEntries]
	}
	// Sort defensively by OpenedAt desc — Remember shouldn't need it
	// but keeps callers safe if they hand-craft state.json.
	sort.SliceStable(kept, func(i, j int) bool {
		return kept[i].OpenedAt.After(kept[j].OpenedAt)
	})
	return saveLocked(kept)
}

// Forget drops the entry for path (matching absolute form).
func Forget(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	entries, err := loadLocked()
	if err != nil {
		return err
	}
	kept := entries[:0]
	for _, e := range entries {
		if e.Path != abs {
			kept = append(kept, e)
		}
	}
	return saveLocked(kept)
}

func saveLocked(entries []Entry) error {
	p, err := statePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	bytes, err := json.MarshalIndent(state{Recent: entries}, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, bytes, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
