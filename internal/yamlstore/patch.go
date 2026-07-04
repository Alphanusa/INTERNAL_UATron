// Path-based mutation surface for the Form editor (Step 12). Every
// exported Doc method here goes through goccy's Path.ReplaceWithNode
// so comments attached to the parent MappingValueNode survive the
// edit. Comments *inside* a wholesale-replaced mapping/sequence are
// best-effort per plan.md §15.
package yamlstore

import (
	"bytes"
	"fmt"

	yaml "github.com/goccy/go-yaml"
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
