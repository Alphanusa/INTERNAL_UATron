package script

import "github.com/dop251/goja"

// HTTPBinding mirrors exec.HTTPResult with the exact JS-side field names
// a post_script sees: response.status, response.status_text,
// response.headers, response.body, response.json, response.duration_ms.
// Kept in this package so callers can build one without importing exec
// (avoids the exec → script → exec cycle).
type HTTPBinding struct {
	Status     int
	StatusText string
	Headers    map[string][]string
	Body       string
	JSON       any
	DurationMs int64
}

// CommandBinding mirrors exec.CommandResult: result.exit_code,
// result.stdout, result.stderr, result.duration_ms.
type CommandBinding struct {
	ExitCode   int
	Stdout     string
	Stderr     string
	DurationMs int64
}

// osHandler is the DynamicObject backing the JS `os` namespace. It
// looks values up on demand via getFn so the script can read exactly
// the env vars it names, but Keys() returns nothing — Object.keys(os)
// stays empty so a rogue script can't enumerate the whole environment.
type osHandler struct {
	runtime *goja.Runtime
	getFn   func(string) (string, bool)
}

func (h *osHandler) Get(key string) goja.Value {
	if h.getFn == nil {
		return goja.Undefined()
	}
	v, ok := h.getFn(key)
	if !ok {
		return goja.Undefined()
	}
	return h.runtime.ToValue(v)
}

// Set / Delete / Has are the standard "read-only namespace" semantics.
// Silently refusing writes is friendlier than throwing since scripts
// often reuse patterns copied from `vars`.
func (h *osHandler) Set(key string, val goja.Value) bool { return false }
func (h *osHandler) Delete(key string) bool              { return false }

func (h *osHandler) Has(key string) bool {
	if h.getFn == nil {
		return false
	}
	_, ok := h.getFn(key)
	return ok
}

// Keys returns nil intentionally. See type comment.
func (h *osHandler) Keys() []string { return nil }
