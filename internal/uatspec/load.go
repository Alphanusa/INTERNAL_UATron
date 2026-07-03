package uatspec

import (
	"fmt"

	"github.com/goccy/go-yaml"
)

// Load parses uat.yml bytes into a Spec. It does not resolve ${...} tokens
// or apply environment values — that happens per-run in the executor.
func Load(data []byte) (*Spec, error) {
	var s Spec
	if err := yaml.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("uatspec: parse yaml: %w", err)
	}
	return &s, nil
}

// FindTest locates a test by ID, returning the containing chain index and
// the test index within that chain. Returns (-1, -1, false) if not found.
func (s *Spec) FindTest(id string) (chainIdx, testIdx int, ok bool) {
	for ci, c := range s.Chains {
		for ti, t := range c.Tests {
			if t.ID == id {
				return ci, ti, true
			}
		}
	}
	return -1, -1, false
}
