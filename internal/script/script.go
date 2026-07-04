// Package script wraps github.com/dop251/goja so the rest of UATron
// doesn't need to know how goja binds values into JS. Two phases per
// test call this package (plan §6):
//
//   - pre_script: prepares vars from params/global/os before templating
//     runs against the http/command spec.
//   - post_script: reads response (http) or result (command) and writes
//     back to vars for the next test in the chain.
//
// Both phases hand back a Result with LogLines (console.log output) and
// VarsAfter (the vars map after script mutations). Timeouts land as
// ErrScriptTimeout — verdict stays human (plan §7), the engine surfaces
// this as an execution error rather than a fail.
package script

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dop251/goja"
)

// DefaultTimeout is the ceiling a script can run without a Context
// budget. 2s is long enough for a Date.now() + one JSON extraction,
// short enough that a stray while(true) doesn't wedge the UI.
const DefaultTimeout = 2 * time.Second

// Context is what the caller binds into the runtime for one Run. Fields
// left nil are simply not bound (a pre_script never sees response or
// result).
type Context struct {
	Vars     map[string]any
	Params   map[string]any
	Global   map[string]any
	OSGet    func(string) (string, bool)
	Response *HTTPBinding
	Result   *CommandBinding
	Timeout  time.Duration
}

// Result carries everything a caller needs after a Run.
type Result struct {
	LogLines  []string
	VarsAfter map[string]any
	// Threw is true when the script executed a `throw`. Err carries the
	// message (Value().String()). Distinguished from timeout / parse
	// errors so the caller can label them differently.
	Threw bool
	Err   error
}

// Run compiles & executes source under sctx. Never panics on a script
// bug — parse errors, throws, timeouts, and cancellations all funnel
// into Result.Err.
func Run(ctx context.Context, source string, sctx *Context) *Result {
	if sctx == nil {
		sctx = &Context{}
	}
	res := &Result{VarsAfter: sctx.Vars}
	if strings.TrimSpace(source) == "" {
		// Empty script is a no-op; nothing changes. Return the caller's
		// vars untouched (still a fresh map for consistency).
		res.VarsAfter = copyMap(sctx.Vars)
		return res
	}

	runtime := goja.New()
	// Match Node's field visibility for plain map/slice conversions: the
	// JS side sees actual objects/arrays rather than opaque handles.
	runtime.SetFieldNameMapper(nil)

	// --- vars: mutable object ---
	vars := runtime.NewObject()
	for k, v := range sctx.Vars {
		_ = vars.Set(k, runtime.ToValue(v))
	}
	if err := runtime.Set("vars", vars); err != nil {
		res.Err = err
		return res
	}

	// --- params / global: frozen objects ---
	if err := setFrozen(runtime, "params", sctx.Params); err != nil {
		res.Err = err
		return res
	}
	if err := setFrozen(runtime, "global", sctx.Global); err != nil {
		res.Err = err
		return res
	}

	// --- os: dynamic object, on-demand lookup, non-enumerable ---
	if sctx.OSGet != nil {
		osObj := runtime.NewDynamicObject(&osHandler{runtime: runtime, getFn: sctx.OSGet})
		_ = runtime.Set("os", osObj)
	}

	// --- response / result: plain map with spec-exact keys ---
	if sctx.Response != nil {
		_ = runtime.Set("response", map[string]any{
			"status":      sctx.Response.Status,
			"status_text": sctx.Response.StatusText,
			"headers":     sctx.Response.Headers,
			"body":        sctx.Response.Body,
			"json":        sctx.Response.JSON,
			"duration_ms": sctx.Response.DurationMs,
		})
	}
	if sctx.Result != nil {
		_ = runtime.Set("result", map[string]any{
			"exit_code":   sctx.Result.ExitCode,
			"stdout":      sctx.Result.Stdout,
			"stderr":      sctx.Result.Stderr,
			"duration_ms": sctx.Result.DurationMs,
		})
	}

	// --- console: capture into res.LogLines ---
	installConsole(runtime, res)

	// --- interrupt wiring: per-script timeout + parent ctx cancel ---
	timeout := sctx.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	timer := time.AfterFunc(timeout, func() {
		runtime.Interrupt(ErrScriptTimeout)
	})
	defer timer.Stop()

	// Parent-ctx watcher: only spawn if the context could actually
	// cancel (Done() is nil on context.Background).
	var stopCtxWatch chan struct{}
	if ctx != nil && ctx.Done() != nil {
		stopCtxWatch = make(chan struct{})
		go func() {
			select {
			case <-ctx.Done():
				runtime.Interrupt(ErrScriptCanceled)
			case <-stopCtxWatch:
			}
		}()
		defer close(stopCtxWatch)
	}

	// Pre-compile so parse errors surface distinctly from runtime
	// throws — goja wraps CompilerSyntaxError into an Exception at
	// RunString time, which would otherwise flag Threw=true for a
	// syntax mistake.
	program, cerr := goja.Compile("script", source, false)
	if cerr != nil {
		res.Err = fmt.Errorf("script parse error: %s", cerr.Error())
		res.VarsAfter = exportVars(runtime)
		return res
	}
	_, err := runtime.RunProgram(program)
	if err != nil {
		classifyRunError(err, res)
		// Fall through and still export vars — a partial mutation before
		// the throw is worth surfacing to the tester.
	}

	// --- export vars back to a Go map ---
	res.VarsAfter = exportVars(runtime)

	return res
}

// setFrozen sets a key on the runtime to an object built from src and
// runs Object.freeze on it so scripts can't mutate params/global.
func setFrozen(runtime *goja.Runtime, name string, src map[string]any) error {
	obj := runtime.NewObject()
	for k, v := range src {
		_ = obj.Set(k, runtime.ToValue(v))
	}
	if err := runtime.Set(name, obj); err != nil {
		return err
	}
	// A one-liner freeze via runtime avoids reflect gymnastics.
	_, err := runtime.RunString("Object.freeze(" + name + ");")
	return err
}

// installConsole rigs up log/warn/error/info funnelling into res.LogLines
// with browser-devtools-style formatting (space-joined args, warn/error/
// info prefixed).
func installConsole(runtime *goja.Runtime, res *Result) {
	console := runtime.NewObject()
	appender := func(prefix string) func(call goja.FunctionCall) goja.Value {
		return func(call goja.FunctionCall) goja.Value {
			parts := make([]string, 0, len(call.Arguments))
			for _, a := range call.Arguments {
				parts = append(parts, stringifyForLog(a))
			}
			line := strings.Join(parts, " ")
			if prefix != "" {
				line = prefix + line
			}
			res.LogLines = append(res.LogLines, line)
			return goja.Undefined()
		}
	}
	_ = console.Set("log", appender(""))
	_ = console.Set("info", appender("[info] "))
	_ = console.Set("warn", appender("[warn] "))
	_ = console.Set("error", appender("[error] "))
	_ = runtime.Set("console", console)
}

// stringifyForLog matches how browser consoles render args: strings raw,
// numbers/booleans/null via their default toString, objects via JSON.
// Falls back to Value.String() which handles most primitives sensibly.
func stringifyForLog(v goja.Value) string {
	if v == nil || goja.IsUndefined(v) {
		return "undefined"
	}
	if goja.IsNull(v) {
		return "null"
	}
	exported := v.Export()
	switch x := exported.(type) {
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	}
	// Numbers stringify sanely through Value.String().
	return v.String()
}

// classifyRunError sorts the goja error into (a) timeout, (b) canceled,
// (c) `throw` from the script, (d) parse / other. Res is mutated so the
// caller can inspect Err and Threw.
func classifyRunError(err error, res *Result) {
	var interrupt *goja.InterruptedError
	if errors.As(err, &interrupt) {
		iv := interrupt.Value()
		// Interrupt values placed by our timer/parent-ctx watch keep the
		// sentinels; anything else is treated as a generic interrupt.
		if iv == ErrScriptTimeout {
			res.Err = ErrScriptTimeout
			return
		}
		if iv == ErrScriptCanceled {
			res.Err = ErrScriptCanceled
			return
		}
		res.Err = fmt.Errorf("script interrupted: %v", iv)
		return
	}
	var jsErr *goja.Exception
	if errors.As(err, &jsErr) {
		res.Threw = true
		res.Err = fmt.Errorf("script threw: %s", jsErr.Value().String())
		return
	}
	res.Err = fmt.Errorf("script error: %w", err)
}

// exportVars pulls the current `vars` object out of the runtime as a
// Go map so callers see mutations regardless of goja's underlying
// representation.
func exportVars(runtime *goja.Runtime) map[string]any {
	v := runtime.Get("vars")
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return map[string]any{}
	}
	obj := v.ToObject(runtime)
	out := map[string]any{}
	for _, key := range obj.Keys() {
		out[key] = obj.Get(key).Export()
	}
	return out
}

func copyMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
