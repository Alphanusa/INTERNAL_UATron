package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/alphanusa/uatron/internal/engine"
	"github.com/alphanusa/uatron/internal/environment"
	"github.com/alphanusa/uatron/internal/export"
	"github.com/alphanusa/uatron/internal/model"
	"github.com/alphanusa/uatron/internal/prefs"
	"github.com/alphanusa/uatron/internal/recent"
	"github.com/alphanusa/uatron/internal/snippet"
	"github.com/alphanusa/uatron/internal/watcher"
	"github.com/alphanusa/uatron/internal/yamlstore"
)

// osStat and osWriteFile are aliased so NewProject reads cleanly and
// (should we ever need to) the calls are trivially swappable in tests.
var (
	osStat      = os.Stat
	osWriteFile = os.WriteFile
)

// Event names used across main.go (register) and app.go (emit).
const (
	EventUATChanged = "uat:changed"
	EventRunLog     = "run:log"
	EventEnvChanged = "env:changed"
)

// EnvView is the Wails-serializable snapshot of one environment.
type EnvView struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Global map[string]any `json:"global"`
}

func toEnvView(e *environment.Env) EnvView {
	if e == nil {
		return EnvView{}
	}
	return EnvView{ID: e.ID, Name: e.Name, Global: e.Global}
}

func toEnvViews(list []*environment.Env) []EnvView {
	out := make([]EnvView, 0, len(list))
	for _, e := range list {
		out = append(out, toEnvView(e))
	}
	return out
}

// LogEvent is the payload for EventRunLog.
type LogEvent struct {
	ChainIndex int    `json:"chain_index"`
	TestIndex  int    `json:"test_index"`
	Phase      string `json:"phase"`
	Kind       string `json:"kind"`
	Message    string `json:"message"`
	TS         int64  `json:"ts"`
}

// Verdict is the human's rating of one test run.
type Verdict struct {
	Value string    `json:"value"`
	Note  string    `json:"note"`
	At    time.Time `json:"at"`
}

// RecentFile mirrors recent.Entry for JSON-friendly wire shape.
type RecentFile struct {
	Path     string    `json:"path"`
	OpenedAt time.Time `json:"opened_at"`
}

// SessionState is the snapshot the frontend uses to seed the UI on
// mount and to re-hydrate after events like env:changed.
type SessionState struct {
	ChainParams map[int]map[string]any          `json:"chain_params"`
	Verdicts    map[int]map[int]Verdict         `json:"verdicts"`
	Vars        map[int]map[string]any          `json:"vars"`
	Reports     map[int]map[int]json.RawMessage `json:"reports"`
	Global      map[string]any                  `json:"global"`
	EnvName     string                          `json:"env_name"`
	EnvID       string                          `json:"env_id"`
	Envs        []EnvView                       `json:"envs"`
	GlobalDecl  map[string]model.Input          `json:"global_decl"`
	Dirty       bool                            `json:"dirty"`
	CachedIn    environment.CacheLocation       `json:"cached_in"`
	Path        string                          `json:"path"`
	Layout      LayoutPrefs                     `json:"layout"`
}

// LayoutPrefs mirrors prefs.Layout for the wire so the frontend can
// hydrate split-pane fractions + drawer height on mount.
type LayoutPrefs struct {
	BuildLeftFrac float64 `json:"build_left_frac"`
	RunLeftFrac   float64 `json:"run_left_frac"`
	DrawerHeight  float64 `json:"drawer_height"`
}

// AppService binds Go methods callable from the frontend via Wails.
type AppService struct {
	mu          sync.Mutex
	watcher     *watcher.Watcher
	watchedPath string

	doc  *yamlstore.Doc
	envs *environment.Store
	eng  *engine.Engine

	// verdicts + lastReports mirror what's persisted in the active env
	// so SessionState can return them without hitting the store.
	// They're re-hydrated at LoadYAML / SetActiveEnv time.
	verdicts    map[int]map[int]Verdict
	lastReports map[int]map[int]json.RawMessage
}

func (a *AppService) Ping() string { return "pong" }

// LoadResult is what the frontend gets from LoadYAML — either a parsed
// document with lint findings, or a ParseError with line/col pointing at
// the bad token.
type LoadResult struct {
	Path   string                `json:"path"`
	Model  *model.Config         `json:"model,omitempty"`
	Source string                `json:"source,omitempty"`
	Lint   []yamlstore.LintIssue `json:"lint"`
	Error  *yamlstore.ParseError `json:"error,omitempty"`
}

// LoadYAML reads a uat.yml from disk, parses it, boots/refreshes the
// env store, rebuilds the engine with the active env's Global +
// hydrated verdicts / chain params / last reports / chain vars from
// the env cache, and remembers the path in the recent-files list.
func (a *AppService) LoadYAML(path string) *LoadResult {
	res := &LoadResult{Path: path, Lint: []yamlstore.LintIssue{}}
	doc, err := yamlstore.Open(path)
	if err != nil {
		if pe, ok := err.(*yamlstore.ParseError); ok {
			res.Error = pe
			return res
		}
		res.Error = &yamlstore.ParseError{Path: path, Reason: err.Error()}
		return res
	}
	res.Model = doc.Model()
	res.Source = string(doc.Source())
	res.Lint = yamlstore.Lint(doc)

	a.mu.Lock()
	defer a.mu.Unlock()
	a.doc = doc

	decl := doc.Model().Config.Global
	if a.envs == nil || !sameDir(a.watchedPath, path) {
		store, err := environment.Open(path, decl)
		if err != nil {
			res.Error = &yamlstore.ParseError{
				Path:   path,
				Reason: "environment: " + err.Error(),
			}
			return res
		}
		a.envs = store
	} else {
		a.envs.Reseed(decl)
	}

	a.rebuildEngineLocked()
	a.hydrateSessionFromEnvLocked()

	// Remember this open in the recent-files list — best-effort, never
	// blocks or fails the load.
	go func(p string) { _ = recent.Remember(p) }(path)
	return res
}

func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	da, _ := filepath.Abs(filepath.Dir(a))
	db, _ := filepath.Abs(filepath.Dir(b))
	return da == db
}

// rebuildEngineLocked constructs a fresh engine.Engine using the doc +
// active env values. Caller must hold a.mu.
func (a *AppService) rebuildEngineLocked() {
	if a.doc == nil || a.envs == nil {
		a.eng = nil
		return
	}
	act := a.envs.Active()
	envName := "default"
	var global map[string]any
	if act != nil {
		envName = act.Name
		global = cloneAnyMap(act.Global)
	}
	a.eng = engine.New(a.doc.Model(), engine.Options{
		EnvName: envName,
		Global:  global,
		Logger:  &wailsLogger{},
	})
}

// hydrateSessionFromEnvLocked pulls verdicts / chain params / chain
// vars / last reports out of the active env cache into engine + local
// mirrors so the UI reflects persisted state after boot. Caller must
// hold a.mu.
func (a *AppService) hydrateSessionFromEnvLocked() {
	a.verdicts = map[int]map[int]Verdict{}
	a.lastReports = map[int]map[int]json.RawMessage{}
	if a.envs == nil || a.eng == nil {
		return
	}
	act := a.envs.Active()
	if act == nil {
		return
	}
	// Verdicts.
	for ci, m := range act.Verdicts {
		nm := make(map[int]Verdict, len(m))
		for ti, v := range m {
			nm[ti] = Verdict{Value: v.Value, Note: v.Note, At: v.At}
		}
		a.verdicts[ci] = nm
	}
	// Chain params overrides — seed engine so the next Run picks them up.
	for ci, m := range act.ChainParams {
		for name, value := range m {
			a.eng.SetChainParamOverride(ci, name, value)
		}
	}
	// Chain vars snapshot — restore so Run-from-here reuses tokens.
	for ci, v := range act.Vars {
		a.eng.SeedChainVars(ci, v)
	}
	// Last reports (raw JSON blobs — Frontend renders them via same
	// TestReport shape).
	for ci, m := range act.LastReports {
		nm := make(map[int]json.RawMessage, len(m))
		for ti, blob := range m {
			// Defensive copy so future mutations of the underlying env
			// slice don't leak into our mirror.
			b := make(json.RawMessage, len(blob))
			copy(b, blob)
			nm[ti] = b
		}
		a.lastReports[ci] = nm
	}
}

func cloneAnyMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func emitEnvChanged(view EnvView) {
	if app := application.Get(); app != nil {
		app.Event.Emit(EventEnvChanged, view)
	}
}

// WatchYAML starts watching a uat.yml file and emits EventUATChanged
// whenever it changes on disk.
func (a *AppService) WatchYAML(path string) error {
	if path == "" {
		return errors.New("path required")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.watcher != nil {
		_ = a.watcher.Close()
		a.watcher = nil
	}
	w, err := watcher.Start(path, func() {
		if app := application.Get(); app != nil {
			app.Event.Emit(EventUATChanged, path)
		}
	})
	if err != nil {
		return err
	}
	a.watcher = w
	a.watchedPath = path
	return nil
}

// UnwatchYAML stops the current watcher if any.
func (a *AppService) UnwatchYAML() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.watcher == nil {
		return nil
	}
	err := a.watcher.Close()
	a.watcher = nil
	a.watchedPath = ""
	return err
}

// SessionState returns the current UI seed.
func (a *AppService) SessionState() *SessionState {
	a.mu.Lock()
	defer a.mu.Unlock()
	state := &SessionState{
		ChainParams: map[int]map[string]any{},
		Verdicts:    map[int]map[int]Verdict{},
		Vars:        map[int]map[string]any{},
		Reports:     map[int]map[int]json.RawMessage{},
		Global:      map[string]any{},
		EnvName:     "default",
		Envs:        []EnvView{},
		GlobalDecl:  map[string]model.Input{},
		CachedIn:    environment.CacheInProject,
	}
	if a.eng == nil {
		return state
	}
	// Verdicts mirror.
	for ci, m := range a.verdicts {
		nm := make(map[int]Verdict, len(m))
		for ti, v := range m {
			nm[ti] = v
		}
		state.Verdicts[ci] = nm
	}
	// Last reports mirror.
	for ci, m := range a.lastReports {
		nm := make(map[int]json.RawMessage, len(m))
		for ti, blob := range m {
			b := make(json.RawMessage, len(blob))
			copy(b, blob)
			nm[ti] = b
		}
		state.Reports[ci] = nm
	}
	if a.doc != nil {
		cfg := a.doc.Model()
		if cfg != nil {
			state.GlobalDecl = cfg.Config.Global
			for ci := range cfg.Chains {
				state.Vars[ci] = a.eng.VarsOf(ci)
				state.ChainParams[ci] = a.eng.ChainParamOverrides(ci)
			}
		}
		state.Path = a.doc.Path()
		state.Dirty = a.doc.IsDirty()
	}
	if a.envs != nil {
		state.Envs = toEnvViews(a.envs.List())
		state.EnvID = a.envs.ActiveID()
		state.CachedIn = a.envs.Location()
		if act := a.envs.Active(); act != nil {
			state.EnvName = act.Name
			state.Global = cloneAnyMap(act.Global)
		}
	}
	state.Layout = loadLayoutPrefs()
	return state
}

// loadLayoutPrefs reads the persisted layout, silently falling back
// to defaults if the state file is missing or unreadable.
func loadLayoutPrefs() LayoutPrefs {
	l, _ := prefs.Load()
	return LayoutPrefs{
		BuildLeftFrac: l.BuildLeftFrac,
		RunLeftFrac:   l.RunLeftFrac,
		DrawerHeight:  l.DrawerHeight,
	}
}

// LayoutPrefs returns the persisted split-pane fractions.
func (a *AppService) LayoutPrefs() LayoutPrefs {
	return loadLayoutPrefs()
}

// SaveLayoutPrefs persists new split-pane fractions + drawer height.
// Fractions outside [0.15, 0.85] and heights outside [60, 720] are
// clamped by the prefs package.
func (a *AppService) SaveLayoutPrefs(p LayoutPrefs) error {
	return prefs.Save(prefs.Layout{
		BuildLeftFrac: p.BuildLeftFrac,
		RunLeftFrac:   p.RunLeftFrac,
		DrawerHeight:  p.DrawerHeight,
	})
}

// --- Environment methods ---------------------------------------------------

func (a *AppService) Environments() []EnvView {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.envs == nil {
		return []EnvView{}
	}
	return toEnvViews(a.envs.List())
}

func (a *AppService) ActiveEnvID() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.envs == nil {
		return ""
	}
	return a.envs.ActiveID()
}

// SetActiveEnv switches env; rebuilds engine + re-hydrates persisted
// state (each env has its own verdicts/params/reports).
func (a *AppService) SetActiveEnv(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.envs == nil {
		return errors.New("no document loaded")
	}
	if err := a.envs.SetActive(id); err != nil {
		return err
	}
	a.rebuildEngineLocked()
	a.hydrateSessionFromEnvLocked()
	emitEnvChanged(toEnvView(a.envs.Active()))
	return nil
}

func (a *AppService) CreateEnv(name string) (*EnvView, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.envs == nil {
		return nil, errors.New("no document loaded")
	}
	e, err := a.envs.Create(name)
	if err != nil {
		return nil, err
	}
	view := toEnvView(e)
	emitEnvChanged(toEnvView(a.envs.Active()))
	return &view, nil
}

func (a *AppService) RenameEnv(id, name string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.envs == nil {
		return errors.New("no document loaded")
	}
	if err := a.envs.Rename(id, name); err != nil {
		return err
	}
	emitEnvChanged(toEnvView(a.envs.Active()))
	return nil
}

func (a *AppService) DeleteEnv(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.envs == nil {
		return errors.New("no document loaded")
	}
	prevActive := a.envs.ActiveID()
	if err := a.envs.Delete(id); err != nil {
		return err
	}
	if a.envs.ActiveID() != prevActive {
		a.rebuildEngineLocked()
		a.hydrateSessionFromEnvLocked()
	}
	emitEnvChanged(toEnvView(a.envs.Active()))
	return nil
}

func (a *AppService) SetEnvGlobal(id, key string, value any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.envs == nil {
		return errors.New("no document loaded")
	}
	if err := a.envs.SetValue(id, key, value); err != nil {
		return err
	}
	if a.envs.ActiveID() == id {
		a.rebuildEngineLocked()
	}
	emitEnvChanged(toEnvView(a.envs.Active()))
	return nil
}

// --- Chain params + verdict (now persisted to env cache) ------------------

func (a *AppService) SetChainParam(chainIdx int, name string, value any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng == nil || a.envs == nil {
		return errors.New("no document loaded")
	}
	if name == "" {
		return errors.New("param name required")
	}
	a.eng.SetChainParamOverride(chainIdx, name, value)
	return a.envs.SetChainParamOverride(a.envs.ActiveID(), chainIdx, name, value)
}

func (a *AppService) SetVerdict(chainIdx, testIdx int, value, note string) error {
	if !isValidVerdict(value) {
		return fmt.Errorf("verdict %q not in {pass,failed,skip,\"\"}", value)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng == nil || a.envs == nil {
		return errors.New("no document loaded")
	}
	if value == "" && note == "" {
		if m, ok := a.verdicts[chainIdx]; ok {
			delete(m, testIdx)
		}
	} else {
		m, ok := a.verdicts[chainIdx]
		if !ok {
			m = map[int]Verdict{}
			a.verdicts[chainIdx] = m
		}
		m[testIdx] = Verdict{Value: value, Note: note, At: time.Now().UTC()}
	}
	entry := environment.VerdictEntry{Value: value, Note: note, At: time.Now().UTC()}
	return a.envs.SetVerdict(a.envs.ActiveID(), chainIdx, testIdx, entry)
}

func isValidVerdict(v string) bool {
	switch v {
	case "", "pass", "failed", "skip":
		return true
	}
	return false
}

// --- Run methods (persist reports + vars snapshot after each run) ---------

func (a *AppService) RunTest(chainIdx, testIdx int) *engine.TestReport {
	a.mu.Lock()
	e := a.eng
	a.mu.Unlock()
	if e == nil {
		return nil
	}
	rep := e.RunTest(context.Background(), chainIdx, testIdx)
	a.persistTestOutcome(chainIdx, testIdx, rep)
	a.persistChainVars(chainIdx)
	return rep
}

func (a *AppService) RunChain(chainIdx int) *engine.ChainReport {
	a.mu.Lock()
	e := a.eng
	a.mu.Unlock()
	if e == nil {
		return nil
	}
	rep := e.RunChain(context.Background(), chainIdx)
	if rep != nil {
		for _, t := range rep.Tests {
			a.persistTestOutcome(t.ChainIndex, t.TestIndex, t)
		}
		a.persistChainVars(chainIdx)
	}
	return rep
}

func (a *AppService) RunFrom(chainIdx, testIdx int) *engine.ChainReport {
	a.mu.Lock()
	e := a.eng
	a.mu.Unlock()
	if e == nil {
		return nil
	}
	rep := e.RunFrom(context.Background(), chainIdx, testIdx)
	if rep != nil {
		for _, t := range rep.Tests {
			a.persistTestOutcome(t.ChainIndex, t.TestIndex, t)
		}
		a.persistChainVars(chainIdx)
	}
	return rep
}

func (a *AppService) RunAll() *engine.RunReport {
	a.mu.Lock()
	e := a.eng
	a.mu.Unlock()
	if e == nil {
		return nil
	}
	rep := e.RunAll(context.Background())
	if rep != nil {
		for _, chain := range rep.Chains {
			for _, t := range chain.Tests {
				a.persistTestOutcome(t.ChainIndex, t.TestIndex, t)
			}
			a.persistChainVars(chain.ChainIndex)
		}
	}
	return rep
}

func (a *AppService) ResetChain(chainIdx int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng == nil || a.envs == nil {
		return
	}
	a.eng.ResetChain(chainIdx)
	a.eng.ResetChainParamOverrides(chainIdx)
	_ = a.envs.ClearChainParamOverrides(a.envs.ActiveID(), chainIdx)
	_ = a.envs.StoreVarsSnapshot(a.envs.ActiveID(), chainIdx, nil)
}

func (a *AppService) ResetAll() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng == nil || a.envs == nil {
		return
	}
	a.eng.ResetAll()
	if a.doc != nil {
		for ci := range a.doc.Model().Chains {
			a.eng.ResetChainParamOverrides(ci)
			_ = a.envs.ClearChainParamOverrides(a.envs.ActiveID(), ci)
			_ = a.envs.StoreVarsSnapshot(a.envs.ActiveID(), ci, nil)
		}
	}
}

// persistTestOutcome mirrors a report into the in-memory cache and the
// active env cache. Called after each Run* so verdict-worthy runs
// survive restarts.
func (a *AppService) persistTestOutcome(ci, ti int, rep *engine.TestReport) {
	if rep == nil {
		return
	}
	blob, err := json.Marshal(rep)
	if err != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.lastReports == nil {
		a.lastReports = map[int]map[int]json.RawMessage{}
	}
	if a.lastReports[ci] == nil {
		a.lastReports[ci] = map[int]json.RawMessage{}
	}
	a.lastReports[ci][ti] = blob
	if a.envs != nil {
		_ = a.envs.StoreReport(a.envs.ActiveID(), ci, ti, blob)
	}
}

func (a *AppService) persistChainVars(ci int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng == nil || a.envs == nil {
		return
	}
	_ = a.envs.StoreVarsSnapshot(a.envs.ActiveID(), ci, a.eng.VarsOf(ci))
}

// blankTemplate is the minimal yaml a New project starts from. Values
// use block-style empty scalars so goccy parse + lint pass; the Build
// editor (Step 11) will actually populate it.
const blankTemplate = `version: "1"
name: UAT baru
config:
  http:
    timeout: 30s
  global:
chains:
  - name: skenario 1
    tests:
`

// NewProject writes a minimal template yml to path (if it doesn't
// already exist) and loads it. Returns the same LoadResult LoadYAML
// would produce so the frontend can display parse errors uniformly.
func (a *AppService) NewProject(path string) *LoadResult {
	if path == "" {
		return &LoadResult{
			Path: path,
			Lint: []yamlstore.LintIssue{},
			Error: &yamlstore.ParseError{
				Path:   path,
				Reason: "path kosong",
			},
		}
	}
	// Refuse to clobber an existing file — user should Open instead.
	if _, err := osStat(path); err == nil {
		return &LoadResult{
			Path: path,
			Lint: []yamlstore.LintIssue{},
			Error: &yamlstore.ParseError{
				Path:   path,
				Reason: "file sudah ada — gunakan Open",
			},
		}
	}
	if err := osWriteFile(path, []byte(blankTemplate), 0o644); err != nil {
		return &LoadResult{
			Path: path,
			Lint: []yamlstore.LintIssue{},
			Error: &yamlstore.ParseError{
				Path:   path,
				Reason: "gagal menulis template: " + err.Error(),
			},
		}
	}
	return a.LoadYAML(path)
}

// --- YAML save / dirty ----------------------------------------------------

func (a *AppService) SaveYAML() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return errors.New("no document loaded")
	}
	return a.doc.Save()
}

func (a *AppService) SaveYAMLAs(path string) error {
	if path == "" {
		return errors.New("path required")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return errors.New("no document loaded")
	}
	return a.doc.SaveAs(path)
}

func (a *AppService) DocDirty() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return false
	}
	return a.doc.IsDirty()
}

// ParseBuffer parses arbitrary yaml bytes without touching disk, the
// env store, or the engine. The Build editor calls this per keystroke
// (debounced) so the Preview stays live while the file on disk still
// reflects the last saved state.
func (a *AppService) ParseBuffer(source string) *LoadResult {
	a.mu.Lock()
	currentPath := ""
	if a.doc != nil {
		currentPath = a.doc.Path()
	}
	a.mu.Unlock()

	res := &LoadResult{Path: currentPath, Lint: []yamlstore.LintIssue{}}
	doc, err := yamlstore.Parse([]byte(source), currentPath)
	if err != nil {
		if pe, ok := err.(*yamlstore.ParseError); ok {
			res.Error = pe
			return res
		}
		res.Error = &yamlstore.ParseError{Path: currentPath, Reason: err.Error()}
		return res
	}
	res.Model = doc.Model()
	res.Source = string(doc.Source())
	res.Lint = yamlstore.Lint(doc)
	return res
}

// SaveSource replaces the on-disk yaml with source verbatim, refreshes
// the in-memory Doc, and rebuilds the engine + env store so subsequent
// Run* calls see the new decls. Refuses to write if the buffer doesn't
// parse — Build editor toasts the user in that case.
//
// Returns *yamlstore.ErrReadOnly when the target is read-only so the
// frontend can prompt Save As.
func (a *AppService) SaveSource(source string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return errors.New("no document loaded")
	}
	path := a.doc.Path()
	if path == "" {
		return errors.New("no path — use SaveYAMLAs first")
	}
	// Parse first so a malformed source never touches disk.
	newDoc, err := yamlstore.Parse([]byte(source), path)
	if err != nil {
		return fmt.Errorf("parse: %w", err)
	}
	// Atomic write.
	tmp := path + ".tmp"
	if werr := os.WriteFile(tmp, []byte(source), 0o644); werr != nil {
		if isReadOnlyErr(werr) {
			return &yamlstore.ErrReadOnly{Path: path, Cause: werr}
		}
		return werr
	}
	if rerr := os.Rename(tmp, path); rerr != nil {
		_ = os.Remove(tmp)
		if isReadOnlyErr(rerr) {
			return &yamlstore.ErrReadOnly{Path: path, Cause: rerr}
		}
		return rerr
	}
	// Adopt the new Doc + refresh downstream.
	a.doc = newDoc
	if a.envs != nil {
		a.envs.Reseed(newDoc.Model().Config.Global)
	}
	a.rebuildEngineLocked()
	a.hydrateSessionFromEnvLocked()
	return nil
}

// testFieldPathWhitelist restricts what the Form editor may
// mutate. The subPath is appended to `$.chains[N].tests[M].`
// before goccy resolves it, so anything outside a single test
// (config.global, chain-level fields, other chains) can't be
// touched via this method — those need dedicated methods later.
var testFieldPathWhitelist = map[string]struct{}{
	"name":          {},
	"id":            {},
	"module":        {},
	"description":   {},
	"expected":      {},
	"preconditions": {},
	"steps":         {},
	"params":        {},
	"mode":          {},
	"http":          {},
	"http.method":   {},
	"http.url":      {},
	"http.headers":  {},
	"http.body":     {},
	"command":       {},
	"command.exec":  {},
	"command.args":  {},
	"command.cwd":   {},
	"command.env":   {},
	"command.stdin": {},
	"pre_script":    {},
	"post_script":   {},
}

// PatchTestField mutates one field on chains[chainIdx].tests[testIdx]
// via goccy path-based AST replacement. Preserves comments attached
// to the parent MappingValueNode (best-effort for children of a
// replaced map / sequence, per plan §15). Persists to disk on
// success — same read-only fallback path as SaveSource.
//
// valueJSON is a JSON-encoded value ("42", "\"foo\"", "{\"a\":1}",
// etc.) — kept as string so any goccy-marshalable shape can pass
// through unopinionated.
func (a *AppService) PatchTestField(chainIdx, testIdx int, subPath, valueJSON string) *LoadResult {
	if _, ok := testFieldPathWhitelist[subPath]; !ok {
		return &LoadResult{
			Lint: []yamlstore.LintIssue{},
			Error: &yamlstore.ParseError{
				Reason: fmt.Sprintf("subPath %q not allowed", subPath),
			},
		}
	}
	var value any
	if err := json.Unmarshal([]byte(valueJSON), &value); err != nil {
		return &LoadResult{
			Lint: []yamlstore.LintIssue{},
			Error: &yamlstore.ParseError{
				Reason: "invalid JSON: " + err.Error(),
			},
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.patchAndPersistLocked(fmt.Sprintf("$.chains[%d].tests[%d].%s", chainIdx, testIdx, subPath), value)
}

// PatchTestMode switches the test's mode plus seeds the target
// section (http/command) with a minimal skeleton if it doesn't yet
// exist. This is what the Form's mode toggle calls — the frontend
// gets back a LoadResult already carrying the new model + source
// so both Preview and Code editor re-render consistently.
func (a *AppService) PatchTestMode(chainIdx, testIdx int, newMode string) *LoadResult {
	if newMode != "http" && newMode != "command" {
		return &LoadResult{
			Lint: []yamlstore.LintIssue{},
			Error: &yamlstore.ParseError{
				Reason: fmt.Sprintf("mode %q not in {http,command}", newMode),
			},
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return &LoadResult{
			Lint:  []yamlstore.LintIssue{},
			Error: &yamlstore.ParseError{Reason: "no document loaded"},
		}
	}
	basePath := fmt.Sprintf("$.chains[%d].tests[%d]", chainIdx, testIdx)
	// 1. Replace mode scalar.
	if err := a.doc.SetPath(basePath+".mode", newMode); err != nil {
		return errResult(err)
	}
	// 2. Seed the target block with a minimal skeleton if the current
	// model doesn't already carry one. We look at the just-refreshed
	// model to decide.
	if err := a.doc.Refresh(); err != nil {
		return errResult(err)
	}
	tests := a.doc.Model().Chains[chainIdx].Tests
	if testIdx < len(tests) {
		test := tests[testIdx]
		switch newMode {
		case "http":
			if test.HTTP == nil {
				// SetOrInsertMapKey — not SetPath — because the http:
				// key doesn't exist yet when switching from command.
				// SetPath would silently fail (goccy requires the leaf
				// key to already be present) and subsequent
				// PatchTestField calls on http.method would then error
				// out because http: still doesn't exist.
				if err := a.doc.SetOrInsertMapKey(basePath, "http", map[string]any{
					"method": "GET",
					"url":    "",
				}); err != nil {
					return errResult(err)
				}
			}
		case "command":
			if test.Command == nil {
				if err := a.doc.SetOrInsertMapKey(basePath, "command", map[string]any{
					"exec": "",
				}); err != nil {
					return errResult(err)
				}
			}
		}
	}
	return a.finishPatchLocked()
}

// patchAndPersistLocked runs SetPath + Refresh + Save + engine
// rebuild + env reseed. Caller holds a.mu.
func (a *AppService) patchAndPersistLocked(path string, value any) *LoadResult {
	if a.doc == nil {
		return &LoadResult{
			Lint:  []yamlstore.LintIssue{},
			Error: &yamlstore.ParseError{Reason: "no document loaded"},
		}
	}
	if err := a.doc.SetPath(path, value); err != nil {
		return errResult(err)
	}
	return a.finishPatchLocked()
}

// finishPatchLocked completes the shared tail: Refresh model, save
// to disk (with ErrReadOnly bubbled), reseed env store, rebuild
// engine, hydrate session — same pattern as SaveSource. Caller
// holds a.mu.
func (a *AppService) finishPatchLocked() *LoadResult {
	if err := a.doc.Refresh(); err != nil {
		return errResult(err)
	}
	if err := a.doc.Save(); err != nil {
		return errResult(err)
	}
	if a.envs != nil {
		a.envs.Reseed(a.doc.Model().Config.Global)
	}
	a.rebuildEngineLocked()
	a.hydrateSessionFromEnvLocked()
	return &LoadResult{
		Path:   a.doc.Path(),
		Model:  a.doc.Model(),
		Source: string(a.doc.Source()),
		Lint:   yamlstore.Lint(a.doc),
	}
}

// errResult wraps a Go error into a LoadResult whose Error field the
// frontend can display without treating the whole call as an
// exception.
func errResult(err error) *LoadResult {
	return &LoadResult{
		Lint:  []yamlstore.LintIssue{},
		Error: &yamlstore.ParseError{Reason: err.Error()},
	}
}

// chainFieldPathWhitelist restricts what PatchChainField may
// mutate. The subPath is appended to `$.chains[N].` before goccy
// resolves it. Kept narrow so structural edits (adding/removing
// tests) must go through the dedicated add/delete methods.
var chainFieldPathWhitelist = map[string]struct{}{
	"name":   {},
	"params": {},
	"vars":   {},
}

// PatchChainField renames or updates a chain-scope field (name,
// params, vars). Same shape and semantics as PatchTestField —
// comments on parent MappingValueNode survive, disk persisted,
// engine + env store re-hydrated on success.
func (a *AppService) PatchChainField(chainIdx int, subPath, valueJSON string) *LoadResult {
	if _, ok := chainFieldPathWhitelist[subPath]; !ok {
		return &LoadResult{
			Lint: []yamlstore.LintIssue{},
			Error: &yamlstore.ParseError{
				Reason: fmt.Sprintf("subPath %q not allowed at chain scope", subPath),
			},
		}
	}
	var value any
	if err := json.Unmarshal([]byte(valueJSON), &value); err != nil {
		return &LoadResult{
			Lint: []yamlstore.LintIssue{},
			Error: &yamlstore.ParseError{
				Reason: "invalid JSON: " + err.Error(),
			},
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.patchAndPersistLocked(fmt.Sprintf("$.chains[%d].%s", chainIdx, subPath), value)
}

// AddChain appends a fresh chain skeleton {name, tests: null} at the
// end of the chains sequence.
func (a *AppService) AddChain(name string) *LoadResult {
	name = strings.TrimSpace(name)
	if name == "" {
		return errResult(errors.New("chain name kosong"))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return errResult(errors.New("no document loaded"))
	}
	cfg := a.doc.Model()
	skeleton := map[string]any{"name": name, "tests": nil}
	if err := a.doc.InsertSequenceItem("$.chains", len(cfg.Chains), skeleton); err != nil {
		return errResult(err)
	}
	return a.finishPatchLocked()
}

// DeleteChain removes chains[chainIdx]. Refuses to reduce the chain
// count below 1 — deleting the last chain would leave the document
// without any executable content and force the user to Code-edit
// their way back.
func (a *AppService) DeleteChain(chainIdx int) *LoadResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return errResult(errors.New("no document loaded"))
	}
	cfg := a.doc.Model()
	if len(cfg.Chains) <= 1 {
		return errResult(errors.New("tidak bisa menghapus chain terakhir"))
	}
	if chainIdx < 0 || chainIdx >= len(cfg.Chains) {
		return errResult(fmt.Errorf("chain %d out of range", chainIdx))
	}
	if err := a.doc.RemoveSequenceItem("$.chains", chainIdx); err != nil {
		return errResult(err)
	}
	return a.finishPatchLocked()
}

// AddTest appends a test skeleton (mode: http, GET, empty URL) to
// chains[chainIdx].tests. Special-cases an empty tests: null block
// by SetPath-replacing the whole tests sequence with a 1-item list,
// since InsertSequenceItem requires an existing SequenceNode.
func (a *AppService) AddTest(chainIdx int, id, name string) *LoadResult {
	id = strings.TrimSpace(id)
	name = strings.TrimSpace(name)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return errResult(errors.New("no document loaded"))
	}
	cfg := a.doc.Model()
	if chainIdx < 0 || chainIdx >= len(cfg.Chains) {
		return errResult(fmt.Errorf("chain %d out of range", chainIdx))
	}
	// Auto-generate a chain-scoped id when the frontend didn't supply
	// one — user-facing "New test" prompt only asks for a name now.
	if id == "" {
		id = fmt.Sprintf("TC-%d-%02d", chainIdx+1, len(cfg.Chains[chainIdx].Tests)+1)
	}
	skeleton := map[string]any{
		"id":   id,
		"name": name,
		"mode": "http",
		"http": map[string]any{"method": "GET", "url": ""},
	}
	tests := cfg.Chains[chainIdx].Tests
	testsPath := fmt.Sprintf("$.chains[%d].tests", chainIdx)
	if len(tests) == 0 {
		// tests: null → wholesale-replace with a fresh 1-item
		// sequence. InsertSequenceItem would fail because the current
		// node isn't a SequenceNode.
		if err := a.doc.SetPath(testsPath, []map[string]any{skeleton}); err != nil {
			return errResult(err)
		}
	} else {
		if err := a.doc.InsertSequenceItem(testsPath, len(tests), skeleton); err != nil {
			return errResult(err)
		}
	}
	return a.finishPatchLocked()
}

// DeleteTest removes chains[chainIdx].tests[testIdx].
func (a *AppService) DeleteTest(chainIdx, testIdx int) *LoadResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return errResult(errors.New("no document loaded"))
	}
	cfg := a.doc.Model()
	if chainIdx < 0 || chainIdx >= len(cfg.Chains) {
		return errResult(fmt.Errorf("chain %d out of range", chainIdx))
	}
	tests := cfg.Chains[chainIdx].Tests
	if testIdx < 0 || testIdx >= len(tests) {
		return errResult(fmt.Errorf("test %d out of range", testIdx))
	}
	testsPath := fmt.Sprintf("$.chains[%d].tests", chainIdx)
	if err := a.doc.RemoveSequenceItem(testsPath, testIdx); err != nil {
		return errResult(err)
	}
	return a.finishPatchLocked()
}

// --- Snippet library (Step 13) --------------------------------------------

// SnippetView is the JSON-friendly shape sent to the frontend for
// palette listing. The raw test blob stays on disk — Insert reads it
// straight through, no need to shuttle the whole test through the UI.
type SnippetView struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

func toSnippetView(s snippet.Snippet) SnippetView {
	return SnippetView{
		ID:          s.ID,
		Name:        s.Name,
		Description: s.Description,
		CreatedAt:   s.CreatedAt,
	}
}

// Snippets lists all saved snippets (newest first). Errors bubble as
// an empty list so the frontend can render without special-casing.
func (a *AppService) Snippets() []SnippetView {
	list, err := snippet.List()
	if err != nil {
		return []SnippetView{}
	}
	out := make([]SnippetView, 0, len(list))
	for _, s := range list {
		out = append(out, toSnippetView(s))
	}
	return out
}

// SaveTestAsSnippet freezes chains[chainIdx].tests[testIdx] as a
// snippet. Both name and (optional) description come from the form.
func (a *AppService) SaveTestAsSnippet(chainIdx, testIdx int, name, description string) (*SnippetView, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return nil, errors.New("no document loaded")
	}
	cfg := a.doc.Model()
	if chainIdx < 0 || chainIdx >= len(cfg.Chains) {
		return nil, fmt.Errorf("chain %d out of range", chainIdx)
	}
	tests := cfg.Chains[chainIdx].Tests
	if testIdx < 0 || testIdx >= len(tests) {
		return nil, fmt.Errorf("test %d out of range", testIdx)
	}
	blob, err := json.Marshal(tests[testIdx])
	if err != nil {
		return nil, err
	}
	s, err := snippet.Save(name, description, blob)
	if err != nil {
		return nil, err
	}
	view := toSnippetView(*s)
	return &view, nil
}

// InsertSnippet reads snippetID's stored test and appends a copy to
// chains[chainIdx].tests. The inserted test always gets a fresh
// chain-scoped id via the same "TC-{ci}-{seq}" scheme as AddTest,
// regardless of what the snippet blob carried — so re-inserting the
// same snippet never causes id collisions.
func (a *AppService) InsertSnippet(chainIdx int, snippetID string) *LoadResult {
	s, err := snippet.Get(snippetID)
	if err != nil {
		return errResult(err)
	}
	var testMap map[string]any
	if err := json.Unmarshal(s.Test, &testMap); err != nil {
		return errResult(fmt.Errorf("snippet payload: %w", err))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return errResult(errors.New("no document loaded"))
	}
	cfg := a.doc.Model()
	if chainIdx < 0 || chainIdx >= len(cfg.Chains) {
		return errResult(fmt.Errorf("chain %d out of range", chainIdx))
	}
	// Rewrite the id so re-insert never collides.
	testMap["id"] = fmt.Sprintf("TC-%d-%02d",
		chainIdx+1, len(cfg.Chains[chainIdx].Tests)+1)
	testsPath := fmt.Sprintf("$.chains[%d].tests", chainIdx)
	if len(cfg.Chains[chainIdx].Tests) == 0 {
		if err := a.doc.SetPath(testsPath, []map[string]any{testMap}); err != nil {
			return errResult(err)
		}
	} else {
		if err := a.doc.InsertSequenceItem(testsPath,
			len(cfg.Chains[chainIdx].Tests), testMap); err != nil {
			return errResult(err)
		}
	}
	return a.finishPatchLocked()
}

// DeleteSnippet removes a snippet from disk. Missing = no error.
func (a *AppService) DeleteSnippet(id string) error {
	return snippet.Delete(id)
}

// --- Export deliverable (Step 14) --------------------------------------

// ExportResult carries the rendered HTML plus a suggested filename
// so the frontend can trigger a browser download without a native
// file dialog (Wails v3 alpha's dialogs are still shaky per-platform).
type ExportResult struct {
	Filename string `json:"filename"`
	Content  string `json:"content"`
}

// Export renders the current session — model + active env values +
// verdicts + last-run reports — as a self-contained HTML report.
// redact=true masks any global whose declaration has Sensitive=true.
func (a *AppService) Export(redact bool) (*ExportResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return nil, errors.New("no document loaded")
	}
	cfg := a.doc.Model()
	var envName string
	var envGlobals map[string]any
	if a.envs != nil {
		if act := a.envs.Active(); act != nil {
			envName = act.Name
			envGlobals = act.Global
		}
	}
	// Convert AppService verdicts to the export shape.
	verdicts := map[int]map[int]export.VerdictEntry{}
	for ci, m := range a.verdicts {
		row := map[int]export.VerdictEntry{}
		for ti, v := range m {
			row[ti] = export.VerdictEntry{Value: v.Value, Note: v.Note, At: v.At}
		}
		verdicts[ci] = row
	}
	html, err := export.Render(cfg, envName, envGlobals, verdicts,
		a.lastReports, redact)
	if err != nil {
		return nil, err
	}
	filename := fmt.Sprintf("%s-uat-report-%s.html",
		sanitizeFilename(cfg.Name),
		time.Now().UTC().Format("20060102-150405"))
	return &ExportResult{Filename: filename, Content: html}, nil
}

// sanitizeFilename keeps ASCII alphanumeric + dash/underscore; every
// other rune becomes a dash. Empty input → "uat".
func sanitizeFilename(s string) string {
	if s == "" {
		return "uat"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "uat"
	}
	return out
}

// isReadOnlyErr recognises the same signals as
// yamlstore.isReadOnly — kept in app.go because that helper is
// unexported. Frontend switches on the error string, so either wins.
func isReadOnlyErr(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, syscall.EROFS) ||
		errors.Is(err, syscall.EACCES) ||
		errors.Is(err, os.ErrPermission)
}

// --- Toolbar helpers (native dialogs, devtools, quit) ------------------

// OpenFileDialog shows the native "Open" picker filtered to yaml files
// and returns the chosen path. Empty string = user cancelled.
func (a *AppService) OpenFileDialog() (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("application not running")
	}
	d := app.Dialog.OpenFileWithOptions(&application.OpenFileDialogOptions{
		Title:          "Open uat.yml",
		CanChooseFiles: true,
		Window:         app.Window.Current(),
		Filters: []application.FileFilter{
			{DisplayName: "UAT scenario (yaml)", Pattern: "*.yml;*.yaml"},
			{DisplayName: "All files", Pattern: "*.*"},
		},
	})
	path, err := d.PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	return path, nil
}

// SaveFileDialogAs shows the native "Save As" picker filtered to yaml
// files and returns the chosen path. Empty string = user cancelled.
func (a *AppService) SaveFileDialogAs() (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("application not running")
	}
	d := app.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title:                "Save uat.yml as",
		Filename:             "uat.yml",
		CanCreateDirectories: true,
		Window:               app.Window.Current(),
		Filters: []application.FileFilter{
			{DisplayName: "UAT scenario (yaml)", Pattern: "*.yml;*.yaml"},
		},
	})
	path, err := d.PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	return path, nil
}

// OpenDevTools flips the webview inspector open — for the toolbar
// "Inspect element" button. No-op if no window is current.
func (a *AppService) OpenDevTools() {
	if app := application.Get(); app != nil {
		if w := app.Window.Current(); w != nil {
			w.OpenDevTools()
		}
	}
}

// Quit terminates the app — called from the toolbar Exit button.
func (a *AppService) Quit() {
	if app := application.Get(); app != nil {
		app.Quit()
	}
}

// --- Recent files ---------------------------------------------------------

func (a *AppService) RecentFiles() []RecentFile {
	entries, err := recent.Load()
	if err != nil {
		return []RecentFile{}
	}
	out := make([]RecentFile, 0, len(entries))
	for _, e := range entries {
		out = append(out, RecentFile{Path: e.Path, OpenedAt: e.OpenedAt})
	}
	return out
}

func (a *AppService) ForgetRecent(path string) error {
	return recent.Forget(path)
}

// wailsLogger fans engine log calls to the Wails event bus.
type wailsLogger struct{}

func (wailsLogger) Log(ci, ti int, phase, kind, message string) {
	app := application.Get()
	if app == nil {
		return
	}
	app.Event.Emit(EventRunLog, LogEvent{
		ChainIndex: ci,
		TestIndex:  ti,
		Phase:      phase,
		Kind:       kind,
		Message:    message,
		TS:         time.Now().UnixMilli(),
	})
}
