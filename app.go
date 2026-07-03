package main

import (
	"github.com/alphanusa/uatron/internal/model"
	"github.com/alphanusa/uatron/internal/yamlstore"
)

// AppService binds Go methods callable from the frontend via Wails.
// Keep it thin: each method delegates to internal packages so the
// boundary between UI and engine stays clear.
type AppService struct{}

func (a *AppService) Ping() string {
	return "pong"
}

// LoadResult is what the frontend gets from LoadYAML — either a parsed
// document with lint findings, or a ParseError with line/col pointing at
// the bad token. Success and hard-failure are mutually exclusive: on
// success Error is nil; on hard failure Model/Source are nil.
type LoadResult struct {
	Path   string                 `json:"path"`
	Model  *model.Config          `json:"model,omitempty"`
	Source string                 `json:"source,omitempty"`
	Lint   []yamlstore.LintIssue  `json:"lint"`
	Error  *yamlstore.ParseError  `json:"error,omitempty"`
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
