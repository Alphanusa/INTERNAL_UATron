package yamlstore

import (
	"errors"
	"fmt"

	yaml "github.com/goccy/go-yaml"
)

// ParseError is a human-friendly wrapper around a YAML parse or hydrate
// failure: it carries the offending file path, position, and (when
// available) an annotated source excerpt with a caret at the bad token.
type ParseError struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Col       int    `json:"col"`
	Reason    string `json:"reason"`
	Annotated string `json:"annotated,omitempty"`
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("%s:%d:%d: %s", e.Path, e.Line, e.Col, e.Reason)
}

// wrapParseError converts a goccy yaml error (SyntaxError or friends) into
// a ParseError. Falls back to path:0:0 with just err.Error() if no token
// position can be recovered.
func wrapParseError(err error, path string) *ParseError {
	pe := &ParseError{Path: path, Reason: err.Error()}
	var se *yaml.SyntaxError
	if errors.As(err, &se) && se.Token != nil {
		pe.Line = se.Token.Position.Line
		pe.Col = se.Token.Position.Column
		pe.Reason = se.GetMessage()
		pe.Annotated = se.FormatError(false, true)
	}
	return pe
}

// LintSeverity distinguishes hard errors (block-style violation, unknown
// mode) from soft warnings (unknown key).
type LintSeverity int

const (
	LintError LintSeverity = iota
	LintWarning
)

func (s LintSeverity) String() string {
	if s == LintWarning {
		return "warning"
	}
	return "error"
}

// MarshalJSON so the frontend gets "error"/"warning" strings, not a
// numeric enum.
func (s LintSeverity) MarshalJSON() ([]byte, error) {
	return []byte(`"` + s.String() + `"`), nil
}

// LintIssue is one problem found by Lint. Path is a JSONPath-ish
// breadcrumb like "$.chains[0].tests[1].http.body" when it can be
// determined; empty otherwise.
type LintIssue struct {
	Path     string       `json:"path"`
	Line     int          `json:"line"`
	Col      int          `json:"col"`
	Message  string       `json:"message"`
	Severity LintSeverity `json:"severity"`
	Rule     string       `json:"rule"`
}
