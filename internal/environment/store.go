// Package environment manages UAT environments — named collections of
// values for the document's config.global keys. Each environment lives
// as a hidden JSON cache file next to uat.yml, keyed by a stable ID so
// rename doesn't disturb the filename (plan §4, §12).
//
// Design:
//   - Environment values (including sensitive ones) live *outside* the
//     yaml, gitignored, plaintext. That's why cache files are hidden
//     and the .gitignore pattern is auto-appended on Open.
//   - Stable ID means the UI can rename freely — everything keyed by
//     ID keeps working.
//   - Store always guarantees ≥1 environment. Deleting the last one
//     spawns a fresh "default" seeded from yaml defaults.
package environment

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/alphanusa/uatron/internal/model"
)

// cacheExt is the suffix used for both per-env cache files and the
// active-marker file. Combined with the "." prefix, everything UATron
// writes gets swept by the gitignore pattern.
const cacheExt = ".uatrun"

// Env is one environment. ID never changes across rename so cache
// filenames stay stable.
type Env struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Global map[string]any `json:"global"`
}

// Store is the coordinator over the set of environments for one
// uat.yml. Cheap to hold long-lived — every mutation persists inline.
type Store struct {
	mu sync.Mutex

	dir      string
	ymlBase  string
	envs     []*Env
	activeID string
	decl     map[string]model.Input
}

// Open reads all cached environments beside ymlPath, seeds a default
// from globalDecl if none exist, and appends the gitignore pattern.
func Open(ymlPath string, globalDecl map[string]model.Input) (*Store, error) {
	if ymlPath == "" {
		return nil, errors.New("environment: empty ymlPath")
	}
	abs, err := filepath.Abs(ymlPath)
	if err != nil {
		return nil, fmt.Errorf("environment: resolve ymlPath: %w", err)
	}
	dir := filepath.Dir(abs)
	base := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	s := &Store{
		dir:     dir,
		ymlBase: base,
		decl:    cloneDecl(globalDecl),
	}
	if err := s.loadFromDisk(); err != nil {
		return nil, err
	}
	if len(s.envs) == 0 {
		def := newEnv("default", inputDefaults(s.decl))
		s.envs = append(s.envs, def)
		s.activeID = def.ID
		if err := s.persistEnvLocked(def); err != nil {
			return nil, err
		}
		if err := s.persistActiveLocked(); err != nil {
			return nil, err
		}
	} else if _, ok := s.findLocked(s.activeID); !ok {
		s.activeID = s.envs[0].ID
		if err := s.persistActiveLocked(); err != nil {
			return nil, err
		}
	}
	// Reseed applies drift (yml added or removed globals) to every env.
	if s.reseedLocked(); false {
		// no-op branch; reseedLocked returns whether anything changed.
		_ = 0
	}
	if err := s.ensureGitignoreLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

// List returns a snapshot of every environment. Default (if present)
// stays first; the rest sort alphabetically.
func (s *Store) List() []*Env {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.orderedLocked()
}

// Active returns the currently active environment. Never nil once
// Open has succeeded.
func (s *Store) Active() *Env {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, _ := s.findLocked(s.activeID)
	return cloneEnv(e)
}

// ActiveID returns the active environment's stable ID.
func (s *Store) ActiveID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeID
}

// SetActive switches the active env to id. No-op if id is already
// active; error if id doesn't exist.
func (s *Store) SetActive(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.findLocked(id); !ok {
		return fmt.Errorf("env %q not found", id)
	}
	if s.activeID == id {
		return nil
	}
	s.activeID = id
	return s.persistActiveLocked()
}

// Create adds a new environment seeded from the current global decl
// defaults. Names must be non-empty and unique (case-insensitive).
func (s *Store) Create(name string) (*Env, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("nama env tidak boleh kosong")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nameTakenLocked(name, "") {
		return nil, fmt.Errorf("nama env %q sudah dipakai", name)
	}
	e := newEnv(name, inputDefaults(s.decl))
	s.envs = append(s.envs, e)
	if err := s.persistEnvLocked(e); err != nil {
		return nil, err
	}
	return cloneEnv(e), nil
}

// Rename updates the display name of an env. ID + cache filename
// stay the same, so state stays connected across the rename.
func (s *Store) Rename(id, newName string) error {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return errors.New("nama env tidak boleh kosong")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.findLocked(id)
	if !ok {
		return fmt.Errorf("env %q not found", id)
	}
	if s.nameTakenLocked(newName, id) {
		return fmt.Errorf("nama env %q sudah dipakai", newName)
	}
	if e.Name == newName {
		return nil
	}
	e.Name = newName
	return s.persistEnvLocked(e)
}

// Delete removes an env. If the last env is deleted, a fresh
// "default" is created immediately so the store still has ≥1. Active
// migrates to the first remaining env if needed.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.findLocked(id)
	if !ok {
		return fmt.Errorf("env %q not found", id)
	}
	// Remove file (best-effort; missing file is fine).
	_ = os.Remove(s.envCachePathLocked(e.ID))
	// Drop from slice.
	kept := s.envs[:0]
	for _, x := range s.envs {
		if x.ID != id {
			kept = append(kept, x)
		}
	}
	s.envs = kept
	if len(s.envs) == 0 {
		def := newEnv("default", inputDefaults(s.decl))
		s.envs = append(s.envs, def)
		s.activeID = def.ID
		if err := s.persistEnvLocked(def); err != nil {
			return err
		}
		return s.persistActiveLocked()
	}
	if s.activeID == id {
		s.activeID = s.envs[0].ID
		return s.persistActiveLocked()
	}
	return nil
}

// SetValue updates one global value for env id. Unknown keys (not in
// current decl) are rejected so drift can only enter via Reseed.
func (s *Store) SetValue(id, key string, value any) error {
	if key == "" {
		return errors.New("key kosong")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.decl[key]; !ok {
		return fmt.Errorf("global key %q tidak dideklarasikan di uat.yml", key)
	}
	e, ok := s.findLocked(id)
	if !ok {
		return fmt.Errorf("env %q not found", id)
	}
	if e.Global == nil {
		e.Global = map[string]any{}
	}
	e.Global[key] = value
	return s.persistEnvLocked(e)
}

// Reseed applies a new decl set: any key removed from yaml is dropped
// from every env; any new key gets the decl default. Returns whether
// anything changed (so the caller can skip a rebuild on no-op).
func (s *Store) Reseed(newDecl map[string]model.Input) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.decl = cloneDecl(newDecl)
	return s.reseedLocked()
}

// --- internal helpers -------------------------------------------------

func (s *Store) loadFromDisk() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	prefix := "." + s.ymlBase + "."
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, cacheExt) {
			continue
		}
		if name == "."+s.ymlBase+cacheExt+"-active" || strings.HasSuffix(name, ".tmp") {
			continue
		}
		full := filepath.Join(s.dir, name)
		bytes, err := os.ReadFile(full)
		if err != nil {
			continue // best-effort
		}
		var e Env
		if err := json.Unmarshal(bytes, &e); err != nil {
			continue
		}
		if e.ID == "" || e.Name == "" {
			continue
		}
		if e.Global == nil {
			e.Global = map[string]any{}
		}
		s.envs = append(s.envs, &e)
	}
	// Active marker.
	if bytes, err := os.ReadFile(s.activePathLocked()); err == nil {
		s.activeID = strings.TrimSpace(string(bytes))
	}
	return nil
}

func (s *Store) reseedLocked() bool {
	changed := false
	for _, e := range s.envs {
		before := e.Global
		next := map[string]any{}
		for k, in := range s.decl {
			if v, ok := before[k]; ok {
				next[k] = v
			} else {
				next[k] = in.Default
				changed = true
			}
		}
		if len(before) != len(next) {
			changed = true
		}
		e.Global = next
		if changed {
			_ = s.persistEnvLocked(e)
		}
	}
	return changed
}

func (s *Store) findLocked(id string) (*Env, bool) {
	for _, e := range s.envs {
		if e.ID == id {
			return e, true
		}
	}
	return nil, false
}

func (s *Store) nameTakenLocked(name, exceptID string) bool {
	needle := strings.ToLower(name)
	for _, e := range s.envs {
		if e.ID == exceptID {
			continue
		}
		if strings.ToLower(e.Name) == needle {
			return true
		}
	}
	return false
}

func (s *Store) orderedLocked() []*Env {
	out := make([]*Env, 0, len(s.envs))
	for _, e := range s.envs {
		out = append(out, cloneEnv(e))
	}
	sort.SliceStable(out, func(i, j int) bool {
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li == "default" && lj != "default" {
			return true
		}
		if lj == "default" && li != "default" {
			return false
		}
		return li < lj
	})
	return out
}

func (s *Store) envCachePathLocked(id string) string {
	return filepath.Join(s.dir, "."+s.ymlBase+"."+id+cacheExt)
}

func (s *Store) activePathLocked() string {
	return filepath.Join(s.dir, "."+s.ymlBase+cacheExt+"-active")
}

func (s *Store) persistEnvLocked(e *Env) error {
	if e.Global == nil {
		e.Global = map[string]any{}
	}
	bytes, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(s.envCachePathLocked(e.ID), bytes)
}

func (s *Store) persistActiveLocked() error {
	return atomicWrite(s.activePathLocked(), []byte(s.activeID))
}

func (s *Store) ensureGitignoreLocked() error {
	path := filepath.Join(s.dir, ".gitignore")
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	pattern := ".*" + cacheExt
	activePattern := ".*" + cacheExt + "-active"
	hasEnv := containsLine(existing, pattern)
	hasActive := containsLine(existing, activePattern)
	if hasEnv && hasActive {
		return nil
	}
	var buf strings.Builder
	if len(existing) > 0 {
		buf.Write(existing)
		if !strings.HasSuffix(string(existing), "\n") {
			buf.WriteByte('\n')
		}
	}
	buf.WriteString("\n# UATron env cache — diabaikan otomatis, JANGAN commit rahasia\n")
	if !hasEnv {
		buf.WriteString(pattern + "\n")
	}
	if !hasActive {
		buf.WriteString(activePattern + "\n")
	}
	return os.WriteFile(path, []byte(buf.String()), 0o644)
}

func containsLine(existing []byte, line string) bool {
	for _, ln := range strings.Split(string(existing), "\n") {
		if strings.TrimSpace(ln) == line {
			return true
		}
	}
	return false
}

func atomicWrite(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func newEnv(name string, global map[string]any) *Env {
	return &Env{ID: newID(), Name: name, Global: global}
}

func newID() string {
	// 5 bytes → 8 chars of base36.
	var b [5]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Random exhaustion is fatal; caller will surface. Zero id is
		// caught by the ID != "" check on load.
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

func cloneEnv(e *Env) *Env {
	if e == nil {
		return nil
	}
	return &Env{ID: e.ID, Name: e.Name, Global: cloneMap(e.Global)}
}

func cloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func cloneDecl(m map[string]model.Input) map[string]model.Input {
	out := make(map[string]model.Input, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func inputDefaults(m map[string]model.Input) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v.Default
	}
	return out
}
