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
	"errors"
	"os"
	"syscall"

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
	dirty bool
}

// ErrReadOnly is returned by Save/SaveAs when the target path can't
// be written because the filesystem or file is read-only. The frontend
// uses this signal to fall back to a Save-As dialog (plan §12).
type ErrReadOnly struct {
	Path  string
	Cause error
}

func (e *ErrReadOnly) Error() string {
	return "yaml file read-only: " + e.Path + ": " + e.Cause.Error()
}

func (e *ErrReadOnly) Unwrap() error { return e.Cause }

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

// IsDirty reports whether the AST has unsaved edits.
func (d *Doc) IsDirty() bool { return d.dirty }

// MarkDirty flags the document as having unsaved edits. Called by the
// Build editor (Step 11+) after each AST mutation.
func (d *Doc) MarkDirty() { d.dirty = true }

// Save writes the current AST back to d.path via an atomic .tmp+rename
// and clears the dirty flag. Read-only targets return *ErrReadOnly so
// the caller can fall back to a Save-As dialog.
func (d *Doc) Save() error {
	return d.saveTo(d.path)
}

// SaveAs writes the current AST to newPath and takes it as the new
// canonical path.
func (d *Doc) SaveAs(newPath string) error {
	if err := d.saveTo(newPath); err != nil {
		return err
	}
	d.path = newPath
	return nil
}

func (d *Doc) saveTo(path string) error {
	if path == "" {
		return errors.New("yamlstore: empty path")
	}
	bytes := d.Source()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, bytes, 0o644); err != nil {
		if isReadOnly(err) {
			return &ErrReadOnly{Path: path, Cause: err}
		}
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		if isReadOnly(err) {
			return &ErrReadOnly{Path: path, Cause: err}
		}
		return err
	}
	d.src = bytes
	d.dirty = false
	return nil
}

// isReadOnly recognises the common filesystem "read-only" signals
// (EROFS = filesystem mounted ro, EACCES = permission denied — the
// user-visible experience the frontend Save-As dialog handles is the
// same for both).
func isReadOnly(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.EROFS) {
		return true
	}
	if errors.Is(err, syscall.EACCES) {
		return true
	}
	if errors.Is(err, os.ErrPermission) {
		return true
	}
	return false
}
