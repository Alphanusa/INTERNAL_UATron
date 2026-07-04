package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/alphanusa/uatron/internal/engine"
	"github.com/alphanusa/uatron/internal/environment"
	"github.com/alphanusa/uatron/internal/model"
	"github.com/alphanusa/uatron/internal/watcher"
	"github.com/alphanusa/uatron/internal/yamlstore"
)

// EventUATChanged is the Wails event name emitted when the currently
// watched uat.yml is modified on disk. Keeping it a package constant so
// registrator (main.go) and emitter (this file) stay in sync.
const EventUATChanged = "uat:changed"

// EventRunLog carries per-phase log entries out of the engine so the
// Run UI's Log panel can stream them.
const EventRunLog = "run:log"

// EventEnvChanged fires whenever the active environment or its stored
// values change so the frontend can refresh SessionState without polling.
const EventEnvChanged = "env:changed"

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

// Verdict is the human's rating of a single test run. Value is one of
// "" (empty — not yet judged), "pass", "failed", "skip". Note is free
// text. At is set by the AppService when the verdict is stored so the
// UI can show "just updated" or sort chronologically.
type Verdict struct {
	Value string    `json:"value"`
	Note  string    `json:"note"`
	At    time.Time `json:"at"`
}

// SessionState is the snapshot the frontend uses to seed the Run UI on
// mount (mode toggle Preview→Run). Fields are keyed by chain/test index
// to keep JSON parseable without post-processing.
type SessionState struct {
	ChainParams map[int]map[string]any  `json:"chain_params"`
	Verdicts    map[int]map[int]Verdict `json:"verdicts"`
	Vars        map[int]map[string]any  `json:"vars"`
	Global      map[string]any          `json:"global"`
	EnvName     string                  `json:"env_name"`
	EnvID       string                  `json:"env_id"`
	Envs        []EnvView               `json:"envs"`
	GlobalDecl  map[string]model.Input  `json:"global_decl"`
}

// AppService binds Go methods callable from the frontend via Wails.
// Keep it thin: each method delegates to internal packages so the
// boundary between UI and engine stays clear.
type AppService struct {
	mu          sync.Mutex
	watcher     *watcher.Watcher
	watchedPath string

	// Loaded document + engine. Rebuilt on every successful LoadYAML
	// and every time the active environment changes.
	doc  *yamlstore.Doc
	envs *environment.Store
	eng  *engine.Engine

	// Verdicts are keyed [chainIdx][testIdx]. In-memory only for Step 8;
	// persistence to env cache lands in Step 10.
	verdicts map[int]map[int]Verdict
}

func (a *AppService) Ping() string {
	return "pong"
}

// LoadResult is what the frontend gets from LoadYAML — either a parsed
// document with lint findings, or a ParseError with line/col pointing at
// the bad token. Success and hard-failure are mutually exclusive: on
// success Error is nil; on hard failure Model/Source are nil.
type LoadResult struct {
	Path   string                `json:"path"`
	Model  *model.Config         `json:"model,omitempty"`
	Source string                `json:"source,omitempty"`
	Lint   []yamlstore.LintIssue `json:"lint"`
	Error  *yamlstore.ParseError `json:"error,omitempty"`
}

// LoadYAML reads a uat.yml from disk, parses it via yamlstore, and
// returns the model + source + lint issues. Parse failures come back in
// Error rather than as a Go error so the UI can render position info.
// On success, it also boots/refreshes the env store (Step 9) and
// rebuilds the engine so subsequent Run* calls see the current model
// with the active env's Global values.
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

	// Boot or refresh the env store. If the yaml moved to a new dir we
	// start a new store; otherwise Reseed applies key drift.
	decl := doc.Model().Config.Global
	if a.envs == nil || !sameDir(a.watchedPath, path) {
		store, err := environment.Open(path, decl)
		if err != nil {
			// Env system failure shouldn't kill parse — surface a lint-
			// style warning through Error and continue.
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
	a.verdicts = map[int]map[int]Verdict{}
	return res
}

// sameDir reports whether the two paths sit in the same directory.
// Used to decide whether to reuse the existing env store.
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
// whenever it changes on disk. Replaces any previously started watcher —
// the UI is expected to watch exactly one file at a time.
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

// UnwatchYAML stops the current watcher, if any. Safe to call even when
// no watcher is running.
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

// SessionState returns the current Run-UI seed: chain-param overrides,
// verdicts, per-chain vars, the active env's global map, and the env
// name. Empty maps are returned when nothing is loaded — the frontend
// should still be able to render (empty state).
func (a *AppService) SessionState() *SessionState {
	a.mu.Lock()
	defer a.mu.Unlock()
	state := &SessionState{
		ChainParams: map[int]map[string]any{},
		Verdicts:    map[int]map[int]Verdict{},
		Vars:        map[int]map[string]any{},
		Global:      map[string]any{},
		EnvName:     "default",
		Envs:        []EnvView{},
		GlobalDecl:  map[string]model.Input{},
	}
	if a.eng == nil {
		return state
	}
	// Copy verdicts.
	for ci, m := range a.verdicts {
		nm := make(map[int]Verdict, len(m))
		for ti, v := range m {
			nm[ti] = v
		}
		state.Verdicts[ci] = nm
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
	}
	if a.envs != nil {
		state.Envs = toEnvViews(a.envs.List())
		state.EnvID = a.envs.ActiveID()
		if act := a.envs.Active(); act != nil {
			state.EnvName = act.Name
			state.Global = cloneAnyMap(act.Global)
		}
	}
	return state
}

// --- Environment methods --------------------------------------------------

// Environments returns the list of environments (default first).
func (a *AppService) Environments() []EnvView {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.envs == nil {
		return []EnvView{}
	}
	return toEnvViews(a.envs.List())
}

// ActiveEnvID returns the active env's stable id.
func (a *AppService) ActiveEnvID() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.envs == nil {
		return ""
	}
	return a.envs.ActiveID()
}

// SetActiveEnv switches env; rebuilds the engine so ${global.X}
// resolves from the newly active env's values. Chain vars reset —
// tokens/state from env A shouldn't leak into env B.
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
	emitEnvChanged(toEnvView(a.envs.Active()))
	return nil
}

// CreateEnv adds a new environment seeded from current yaml global
// defaults.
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

// RenameEnv renames an env; ID + cache filename stay stable.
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

// DeleteEnv drops an env; if it was the last, a fresh default is
// recreated. Engine rebuilds if the active env changed.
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
	}
	emitEnvChanged(toEnvView(a.envs.Active()))
	return nil
}

// SetEnvGlobal writes one global value for env id and, when the
// active env changes, rebuilds the engine so the next Run picks it up.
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

// SetChainParam records a form-supplied override for a chain-scope
// param. The value flows into the next Run* through mergeParams.
func (a *AppService) SetChainParam(chainIdx int, name string, value any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng == nil {
		return errors.New("no document loaded")
	}
	if name == "" {
		return errors.New("param name required")
	}
	a.eng.SetChainParamOverride(chainIdx, name, value)
	return nil
}

// SetVerdict stores the tester's rating for a single test. An empty
// value clears the entry so it renders as "belum dinilai" again.
func (a *AppService) SetVerdict(chainIdx, testIdx int, value, note string) error {
	if !isValidVerdict(value) {
		return fmt.Errorf("verdict %q not in {pass,failed,skip,\"\"}", value)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng == nil {
		return errors.New("no document loaded")
	}
	if value == "" && note == "" {
		if m, ok := a.verdicts[chainIdx]; ok {
			delete(m, testIdx)
		}
		return nil
	}
	m, ok := a.verdicts[chainIdx]
	if !ok {
		m = map[int]Verdict{}
		a.verdicts[chainIdx] = m
	}
	m[testIdx] = Verdict{Value: value, Note: note, At: time.Now()}
	return nil
}

func isValidVerdict(v string) bool {
	switch v {
	case "", "pass", "failed", "skip":
		return true
	}
	return false
}

// RunTest executes one test inside its chain, keeping vars around.
func (a *AppService) RunTest(chainIdx, testIdx int) *engine.TestReport {
	a.mu.Lock()
	e := a.eng
	a.mu.Unlock()
	if e == nil {
		return nil
	}
	return e.RunTest(context.Background(), chainIdx, testIdx)
}

// RunChain resets the chain's vars then runs every test in order.
func (a *AppService) RunChain(chainIdx int) *engine.ChainReport {
	a.mu.Lock()
	e := a.eng
	a.mu.Unlock()
	if e == nil {
		return nil
	}
	return e.RunChain(context.Background(), chainIdx)
}

// RunFrom keeps existing vars and starts at testIdx.
func (a *AppService) RunFrom(chainIdx, testIdx int) *engine.ChainReport {
	a.mu.Lock()
	e := a.eng
	a.mu.Unlock()
	if e == nil {
		return nil
	}
	return e.RunFrom(context.Background(), chainIdx, testIdx)
}

// RunAll resets every chain then runs them in order.
func (a *AppService) RunAll() *engine.RunReport {
	a.mu.Lock()
	e := a.eng
	a.mu.Unlock()
	if e == nil {
		return nil
	}
	return e.RunAll(context.Background())
}

// ResetChain wipes a chain's vars without running anything.
func (a *AppService) ResetChain(chainIdx int) {
	a.mu.Lock()
	e := a.eng
	a.mu.Unlock()
	if e != nil {
		e.ResetChain(chainIdx)
	}
}

// ResetAll wipes vars for every chain.
func (a *AppService) ResetAll() {
	a.mu.Lock()
	e := a.eng
	a.mu.Unlock()
	if e != nil {
		e.ResetAll()
	}
}

// wailsLogger fans engine log calls to the Wails event bus as
// EventRunLog. Kept private to app.go so the engine stays Wails-free.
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
