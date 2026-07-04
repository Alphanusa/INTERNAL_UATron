// Path-based mutation surface for the Form editor (Step 12). Every
// exported Doc method here goes through goccy's Path.ReplaceWithNode
// so comments attached to the parent MappingValueNode survive the
// edit. Comments *inside* a wholesale-replaced mapping/sequence are
// best-effort per plan.md §15.
package yamlstore

import (
	"bytes"
	"fmt"
	"slices"

	yaml "github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

// SetPath resolves a goccy YAML path (e.g.
// "$.chains[0].tests[1].http.url") and replaces the target node with
// a fresh node serialised from value. Comments attached to the parent
// MappingValueNode's key survive because goccy's ReplaceWithNode only
// swaps the value node.
//
// value can be any yaml.Marshal-able Go value — string, int, bool,
// nil, map, or slice. When you pass a map or slice, comments inside
// the previous subtree are dropped (best-effort per plan §15).
func (d *Doc) SetPath(path string, value any) error {
	if d.file == nil {
		return fmt.Errorf("yamlstore: empty document")
	}
	p, err := yaml.PathString(path)
	if err != nil {
		return fmt.Errorf("yamlstore: bad path %q: %w", path, err)
	}
	// Serialize the replacement value to YAML bytes. yaml.Marshal on
	// a bare scalar emits `<value>\n`; ReplaceWithReader wraps that in
	// a parse and grabs the root document body.
	bytes, err := yaml.Marshal(value)
	if err != nil {
		return fmt.Errorf("yamlstore: marshal value: %w", err)
	}
	if err := p.ReplaceWithReader(d.file, byteReader(bytes)); err != nil {
		return fmt.Errorf("yamlstore: replace %q: %w", path, err)
	}
	d.dirty = true
	return nil
}

func byteReader(b []byte) *bytes.Reader {
	return bytes.NewReader(b)
}

// InsertSequenceItem menyisipkan value baru ke posisi index di
// sequence yang path menunjuk. Path harus resolve ke
// *ast.SequenceNode (mis. "$.chains" atau "$.chains[0].tests").
// index == len(Values) → append. Comment pada tetangga tetap.
// Comment pada item yang baru dibuat tidak muncul.
func (d *Doc) InsertSequenceItem(path string, index int, value any) error {
	if d.file == nil {
		return fmt.Errorf("yamlstore: empty document")
	}
	seq, err := d.resolveSequence(path)
	if err != nil {
		return err
	}
	if index < 0 || index > len(seq.Values) {
		return fmt.Errorf("yamlstore: index %d out of range [0,%d]", index, len(seq.Values))
	}
	// Parse the new item as a fresh yaml fragment; take its top-level
	// node as our sequence item.
	bytes, err := yaml.Marshal(value)
	if err != nil {
		return fmt.Errorf("yamlstore: marshal value: %w", err)
	}
	frag, err := parser.ParseBytes(bytes, 0)
	if err != nil {
		return fmt.Errorf("yamlstore: parse fragment: %w", err)
	}
	if len(frag.Docs) == 0 || frag.Docs[0].Body == nil {
		return fmt.Errorf("yamlstore: empty fragment")
	}
	newNode := frag.Docs[0].Body
	seq.Values = slices.Insert(seq.Values, index, newNode)
	// Keep ValueHeadComments aligned when non-empty — a nil slot
	// means "no head comment for this item".
	if len(seq.ValueHeadComments) > 0 {
		seq.ValueHeadComments = slices.Insert(seq.ValueHeadComments, index, (*ast.CommentGroupNode)(nil))
	}
	d.dirty = true
	return nil
}

// RemoveSequenceItem menghapus node di index dari sequence pada
// path. Comment yang menempel pada item itu ikut hilang (plan §15
// best-effort). Comment tetangga tetap.
func (d *Doc) RemoveSequenceItem(path string, index int) error {
	if d.file == nil {
		return fmt.Errorf("yamlstore: empty document")
	}
	seq, err := d.resolveSequence(path)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(seq.Values) {
		return fmt.Errorf("yamlstore: index %d out of range [0,%d)", index, len(seq.Values))
	}
	seq.Values = slices.Delete(seq.Values, index, index+1)
	if index < len(seq.ValueHeadComments) {
		seq.ValueHeadComments = slices.Delete(seq.ValueHeadComments, index, index+1)
	}
	d.dirty = true
	return nil
}

func (d *Doc) resolveSequence(path string) (*ast.SequenceNode, error) {
	p, err := yaml.PathString(path)
	if err != nil {
		return nil, fmt.Errorf("yamlstore: bad path %q: %w", path, err)
	}
	node, err := p.FilterFile(d.file)
	if err != nil {
		return nil, fmt.Errorf("yamlstore: resolve %q: %w", path, err)
	}
	seq, ok := node.(*ast.SequenceNode)
	if !ok {
		return nil, fmt.Errorf("yamlstore: path %q not a sequence (got %T)", path, node)
	}
	return seq, nil
}

// SetOrInsertMapKey upserts a (key, value) pair on the mapping node
// at mapPath. Missing key → appended; existing key → its value node
// replaced. Uses goccy's MappingNode.Merge so comments attached to
// existing MappingValueNode key hosts survive the replace, while a
// newly-inserted key just doesn't have any (nothing to migrate).
//
// This is what SetPath can't do: SetPath needs the whole path
// (including the leaf key) to resolve — for missing keys it errors.
func (d *Doc) SetOrInsertMapKey(mapPath, key string, value any) error {
	if d.file == nil {
		return fmt.Errorf("yamlstore: empty document")
	}
	p, err := yaml.PathString(mapPath)
	if err != nil {
		return fmt.Errorf("yamlstore: bad path %q: %w", mapPath, err)
	}
	node, err := p.FilterFile(d.file)
	if err != nil {
		return fmt.Errorf("yamlstore: resolve %q: %w", mapPath, err)
	}
	target, ok := node.(*ast.MappingNode)
	if !ok {
		return fmt.Errorf("yamlstore: path %q not a mapping (got %T)", mapPath, node)
	}
	fragBytes, err := yaml.Marshal(map[string]any{key: value})
	if err != nil {
		return fmt.Errorf("yamlstore: marshal fragment: %w", err)
	}
	frag, err := parser.ParseBytes(fragBytes, 0)
	if err != nil {
		return fmt.Errorf("yamlstore: parse fragment: %w", err)
	}
	if len(frag.Docs) == 0 {
		return fmt.Errorf("yamlstore: empty fragment")
	}
	src, ok := frag.Docs[0].Body.(*ast.MappingNode)
	if !ok {
		return fmt.Errorf("yamlstore: fragment root not a mapping (got %T)", frag.Docs[0].Body)
	}
	target.Merge(src)
	d.dirty = true
	return nil
}
