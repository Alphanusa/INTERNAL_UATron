package templating

import "fmt"

// SyntaxError describes a malformed ${...} token — an unclosed brace, an
// empty namespace, an unknown namespace, or a bad `namespace.key` split.
// Pos is a byte offset into the input string; caller can turn it into a
// line/col using the surrounding yaml node position.
type SyntaxError struct {
	Reason string
	Pos    int
	Raw    string // full offending token, if we managed to bound it
}

func (e *SyntaxError) Error() string {
	if e.Raw != "" {
		return fmt.Sprintf("templating: %s (at pos %d, in %q)", e.Reason, e.Pos, e.Raw)
	}
	return fmt.Sprintf("templating: %s (at pos %d)", e.Reason, e.Pos)
}

// UnresolvedError is returned when a token refers to a key that isn't
// present in the namespace at resolve time. Distinguishing it from
// SyntaxError lets the caller decide policy: a missing global might
// prompt the user, while a missing var mid-run is an engine error.
type UnresolvedError struct {
	Namespace string
	Key       string
}

func (e *UnresolvedError) Error() string {
	return fmt.Sprintf("templating: ${%s.%s} tidak ditemukan", e.Namespace, e.Key)
}
