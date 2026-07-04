package script

import "errors"

// ErrScriptTimeout is the sentinel returned in Result.Err when a script
// runs past its Timeout budget (either the per-run one or the parent
// context's). Callers use errors.Is to distinguish it from a script
// `throw` (which sets Threw=true and a different error).
var ErrScriptTimeout = errors.New("script: timeout")

// ErrScriptCanceled is the sentinel for parent-context cancellation
// (e.g. a UI Stop button). Same policy as timeout: run cut short before
// a verdict could be produced.
var ErrScriptCanceled = errors.New("script: canceled")
