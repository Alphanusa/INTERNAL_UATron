// Package prefs stores per-user UI preferences that survive across
// sessions (split-pane fractions, future theme choice, etc). Persisted
// as a small JSON file in os.UserConfigDir(), mirroring the pattern
// used by internal/recent.
package prefs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

const (
	appDir    = "uatron"
	stateFile = "layout.json"

	minFrac = 0.15
	maxFrac = 0.85

	minDrawerHeight     = 60
	maxDrawerHeight     = 720
	defaultDrawerHeight = 220

	defaultBuildLeft = 0.5
	defaultRunLeft   = 0.75
)

// Layout captures the split-pane fractions plus the bottom drawer
// height the app persists.
type Layout struct {
	BuildLeftFrac float64 `json:"build_left_frac"`
	RunLeftFrac   float64 `json:"run_left_frac"`
	DrawerHeight  float64 `json:"drawer_height"` // px
}

func Default() Layout {
	return Layout{
		BuildLeftFrac: defaultBuildLeft,
		RunLeftFrac:   defaultRunLeft,
		DrawerHeight:  defaultDrawerHeight,
	}
}

var (
	mu              sync.Mutex
	baseDirOverride string
)

// SetBaseDirForTest points Load/Save at a temp directory. Reset with
// "" in t.Cleanup to keep tests isolated.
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

// Load returns the persisted layout, falling back to Default() if the
// file is missing or corrupt. Returns error only for unexpected IO.
func Load() (Layout, error) {
	mu.Lock()
	defer mu.Unlock()
	p, err := statePath()
	if err != nil {
		return Default(), err
	}
	bytes, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Default(), err
	}
	var l Layout
	if err := json.Unmarshal(bytes, &l); err != nil {
		return Default(), nil
	}
	return clamp(l), nil
}

// Save clamps fractions into [minFrac, maxFrac] then persists them.
func Save(l Layout) error {
	l = clamp(l)
	mu.Lock()
	defer mu.Unlock()
	p, err := statePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	bytes, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, bytes, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func clamp(l Layout) Layout {
	l.BuildLeftFrac = clampFrac(l.BuildLeftFrac, defaultBuildLeft)
	l.RunLeftFrac = clampFrac(l.RunLeftFrac, defaultRunLeft)
	l.DrawerHeight = clampDrawer(l.DrawerHeight, defaultDrawerHeight)
	return l
}

func clampFrac(v, fallback float64) float64 {
	if v == 0 {
		return fallback
	}
	if v < minFrac {
		return minFrac
	}
	if v > maxFrac {
		return maxFrac
	}
	return v
}

func clampDrawer(v, fallback float64) float64 {
	if v == 0 {
		return fallback
	}
	if v < minDrawerHeight {
		return minDrawerHeight
	}
	if v > maxDrawerHeight {
		return maxDrawerHeight
	}
	return v
}
