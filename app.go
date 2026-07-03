package main

import (
	"errors"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/alphanusa/uatron/internal/model"
	"github.com/alphanusa/uatron/internal/watcher"
	"github.com/alphanusa/uatron/internal/yamlstore"
)

// EventUATChanged is the Wails event name emitted when the currently
// watched uat.yml is modified on disk. Keeping it a package constant so
// registrator (main.go) and emitter (this file) stay in sync.
const EventUATChanged = "uat:changed"

// AppService binds Go methods callable from the frontend via Wails.
// Keep it thin: each method delegates to internal packages so the
// boundary between UI and engine stays clear.
type AppService struct {
	mu      sync.Mutex
	watcher *watcher.Watcher
	// watchedPath is set only when a watcher is active; UnwatchYAML
	// resets it. Used to build the event payload without racing.
	watchedPath string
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
	return res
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
