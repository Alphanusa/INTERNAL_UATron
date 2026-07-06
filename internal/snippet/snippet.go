// Package snippet manages a userdata-scoped library of reusable test
// templates ("snippets"). Save-as-snippet freezes the current test's
// content; Insert reads it back and splices a fresh copy into a
// chain's tests sequence. Editing a snippet afterward does not
// affect any inserted test — insert always copies (plan Step 13
// Cek #3).
package snippet

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	appDir     = "uatron"
	snippetDir = "snippets"
)

// Snippet is one reusable test template. Test holds the raw JSON
// serialization of model.Test — keeping it as RawMessage means we
// never lose fidelity across yaml/json round-trips through the goccy
// AST at Insert time.
type Snippet struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Test        json.RawMessage `json:"test"`
	CreatedAt   time.Time       `json:"created_at"`
}

var mu sync.Mutex

// baseDirOverride lets tests point Load/Save/Delete at a temp dir.
var baseDirOverride string

// SetBaseDirForTest points the store at a temp dir. Reset with "".
func SetBaseDirForTest(dir string) {
	mu.Lock()
	baseDirOverride = dir
	mu.Unlock()
}

func baseDir() (string, error) {
	if baseDirOverride != "" {
		return filepath.Join(baseDirOverride, appDir, snippetDir), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, appDir, snippetDir), nil
}

func ensureDir(dir string) error {
	return os.MkdirAll(dir, 0o700)
}

// List returns every stored snippet, sorted newest-first. Corrupt or
// unreadable files are skipped rather than aborting the whole list.
func List() ([]Snippet, error) {
	mu.Lock()
	defer mu.Unlock()
	return listLocked()
}

func listLocked() ([]Snippet, error) {
	dir, err := baseDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Snippet{}, nil
		}
		return nil, err
	}
	out := make([]Snippet, 0, len(entries))
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		full := filepath.Join(dir, ent.Name())
		bytes, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		var s Snippet
		if err := json.Unmarshal(bytes, &s); err != nil {
			// Corrupt = skip. Don't crash the whole list.
			continue
		}
		if s.ID == "" {
			continue
		}
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// Get loads one snippet by id. Missing → *fs.PathError via ReadFile.
func Get(id string) (*Snippet, error) {
	mu.Lock()
	defer mu.Unlock()
	dir, err := baseDir()
	if err != nil {
		return nil, err
	}
	bytes, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil {
		return nil, err
	}
	var s Snippet
	if err := json.Unmarshal(bytes, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Save creates a new snippet with a fresh ID.
func Save(name, description string, test json.RawMessage) (*Snippet, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("snippet name kosong")
	}
	if len(test) == 0 {
		return nil, errors.New("snippet test kosong")
	}
	mu.Lock()
	defer mu.Unlock()
	dir, err := baseDir()
	if err != nil {
		return nil, err
	}
	if err := ensureDir(dir); err != nil {
		return nil, err
	}
	s := &Snippet{
		ID:          newID(),
		Name:        name,
		Description: strings.TrimSpace(description),
		Test:        test,
		CreatedAt:   time.Now().UTC(),
	}
	bytes, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	tmp := filepath.Join(dir, s.ID+".json.tmp")
	if err := os.WriteFile(tmp, bytes, 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, filepath.Join(dir, s.ID+".json")); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return s, nil
}

// Delete removes the snippet file. Missing = OK.
func Delete(id string) error {
	if id == "" {
		return errors.New("snippet id kosong")
	}
	mu.Lock()
	defer mu.Unlock()
	dir, err := baseDir()
	if err != nil {
		return err
	}
	err = os.Remove(filepath.Join(dir, id+".json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// newID generates a short base36 identifier — same style as
// internal/environment.newID, kept local so the package has no
// cross-import.
func newID() string {
	var b [5]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	var n uint64
	for _, x := range b {
		n = (n << 8) | uint64(x)
	}
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	var out [8]byte
	for i := 7; i >= 0; i-- {
		out[i] = alphabet[n%36]
		n /= 36
	}
	return string(out[:])
}
