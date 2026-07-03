// Package yamlstore wraps github.com/goccy/go-yaml so the rest of UATron
// only talks to Doc — never to the goccy AST directly. This keeps two
// invariants that plan.md §15 depends on:
//
//   - AST is the source of truth. Editor Form (Step 12) will mutate the
//     AST and refresh the model snapshot; nothing else stores a copy of
//     the file's shape.
//   - Comments survive round-trips. Because comments are attached to AST
//     nodes, we serialize with (*ast.File).String() and never round-trip
//     through Marshal/Unmarshal on structs.
package yamlstore

import (
	"os"

	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"

	"github.com/alphanusa/uatron/internal/model"
)

// Doc holds a parsed uat.yml: the AST (source of truth), the original
// bytes, the file path, and a hydrated model snapshot ready for Preview
// and the engine.
type Doc struct {
	file  *ast.File
	src   []byte
	path  string
	model *model.Config
}

// Open reads a yaml file from disk and parses it. A read failure returns
// a stdlib error; a parse or hydrate failure returns *ParseError so the
// UI can pinpoint the bad line.
func Open(path string) (*Doc, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(src, path)
}

// Parse parses raw yaml bytes. path is only used for error reporting.
func Parse(src []byte, path string) (*Doc, error) {
	file, err := parser.ParseBytes(src, parser.ParseComments)
	if err != nil {
		return nil, wrapParseError(err, path)
	}
	m, herr := hydrate(file)
	if herr != nil {
		herr.Path = path
		return nil, herr
	}
	return &Doc{file: file, src: src, path: path, model: m}, nil
}

// Model returns the last hydrated snapshot. Callers must not mutate it —
// re-parse or Refresh() to change shape.
func (d *Doc) Model() *model.Config { return d.model }

// AST returns the raw goccy AST. Editor code (Step 12) will edit through
// this then call Refresh().
func (d *Doc) AST() *ast.File { return d.file }

// Source returns the yaml text as the AST would emit it (comments
// preserved). Equals the original bytes for a fresh Parse; changes after
// AST edits.
func (d *Doc) Source() []byte {
	if d.file == nil {
		return d.src
	}
	return []byte(d.file.String())
}

func (d *Doc) Path() string { return d.path }

// Refresh re-hydrates the model snapshot from the current AST. Call after
// mutating the AST.
func (d *Doc) Refresh() error {
	m, err := hydrate(d.file)
	if err != nil {
		err.Path = d.path
		return err
	}
	d.model = m
	return nil
}
