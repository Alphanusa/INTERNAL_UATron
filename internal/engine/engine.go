// Package engine orchestrates the seven-step per-test cycle
// (plan §8) and the vars flow between tests inside a chain. It sits
// between the frontend (via app.go) and the low-level runners in
// internal/exec / internal/script / internal/templating.
//
// Invariants:
//   - Sequential within a chain — tests run one at a time, vars flow
//     top-to-bottom.
//   - Chain isolation — each chain's vars is independent; no runtime
//     handoff between chains (plan §3).
//   - No verdict inference — engine only records what happened; humans
//     rate the outcome (plan §7).
package engine

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/alphanusa/uatron/internal/exec"
	"github.com/alphanusa/uatron/internal/model"
	"github.com/alphanusa/uatron/internal/script"
	"github.com/alphanusa/uatron/internal/templating"
)

// DefaultScriptTimeout mirrors script.DefaultTimeout so a caller that
// doesn't set Options.ScriptTimeout still gets a sane cap.
const DefaultScriptTimeout = 2 * time.Second

// Logger receives per-phase log entries emitted while runOneTest runs.
// Implementations must be non-blocking (or fire-and-forget) — the engine
// calls Log inline during test execution. Kind is one of "info", "warn",
// "error"; Phase is one of "pre", "request", "response", "stdout",
// "stderr", "console", "post", "vars", "error".
type Logger interface {
	Log(chainIdx, testIdx int, phase, kind, message string)
}

// Options configures a new Engine.
//
//   - EnvName is exposed to scripts and templating as `${env.name}`.
//   - Global holds the env-supplied values for `${global.X}`. If nil,
//     the engine falls back to each Config.Global input's Default —
//     enough for headless tests before the environment system (Step 9)
//     lands.
//   - OSGet resolves `${os.X}` / `os.X`; nil disables the namespace.
//   - BaseDir anchors relative command.cwd; empty means process cwd.
//   - HTTPTimeout defaults from cfg.Config.HTTP.Timeout when zero.
//   - Logger, if set, receives per-phase log lines from runOneTest.
type Options struct {
	EnvName       string
	Global        map[string]any
	OSGet         func(string) (string, bool)
	BaseDir       string
	HTTPTimeout   time.Duration
	ScriptTimeout time.Duration
	Logger        Logger
}

// Engine holds the running state: per-chain vars maps plus the frozen
// config and the environment view.
type Engine struct {
	cfg           *model.Config
	envName       string
	envGlobal     map[string]any
	osGet         func(string) (string, bool)
	baseDir       string
	httpTimeout   time.Duration
	scriptTimeout time.Duration
	logger        Logger

	mu             sync.Mutex
	chainVars      map[int]map[string]any
	chainParamOver map[int]map[string]any
}

// New builds an engine over cfg. Callers reuse a single engine across
// test runs — chain vars persist between calls so `Run per-test` can
// see vars set by earlier tests in the same session.
func New(cfg *model.Config, opts Options) *Engine {
	if cfg == nil {
		cfg = &model.Config{}
	}
	global := opts.Global
	if global == nil {
		global = inputDefaults(cfg.Config.Global)
	}
	httpTimeout := opts.HTTPTimeout
	if httpTimeout <= 0 {
		httpTimeout = cfg.Config.HTTP.Timeout
	}
	scriptTimeout := opts.ScriptTimeout
	if scriptTimeout <= 0 {
		scriptTimeout = DefaultScriptTimeout
	}
	return &Engine{
		cfg:            cfg,
		envName:        opts.EnvName,
		envGlobal:      global,
		osGet:          opts.OSGet,
		baseDir:        opts.BaseDir,
		httpTimeout:    httpTimeout,
		scriptTimeout:  scriptTimeout,
		logger:         opts.Logger,
		chainVars:      map[int]map[string]any{},
		chainParamOver: map[int]map[string]any{},
	}
}

// SetChainParamOverride records an override for a chain-scope param the
// UI form set. The value replaces the yaml default before mergeParams
// stacks test-scope defaults on top. Passing a nil or empty name is a
// no-op.
func (e *Engine) SetChainParamOverride(chainIdx int, name string, value any) {
	if name == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	m, ok := e.chainParamOver[chainIdx]
	if !ok {
		m = map[string]any{}
		e.chainParamOver[chainIdx] = m
	}
	m[name] = value
}

// ResetChainParamOverrides drops every override for a chain (form
// "Reset" button).
func (e *Engine) ResetChainParamOverrides(chainIdx int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.chainParamOver, chainIdx)
}

// ChainParamOverrides returns a snapshot of the overrides so the UI can
// re-hydrate its form after reload.
func (e *Engine) ChainParamOverrides(chainIdx int) map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneMap(e.chainParamOver[chainIdx])
}

// VarsOf returns a snapshot of the chain's current vars — safe to
// hand to the frontend inspector.
func (e *Engine) VarsOf(chainIdx int) map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneMap(e.chainVars[chainIdx])
}

// ResetChain wipes vars for chainIdx. Called implicitly by RunChain
// and RunAll; exposed so the UI can offer "Reset chain vars" too.
func (e *Engine) ResetChain(chainIdx int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.chainVars, chainIdx)
}

// SeedChainVars pre-populates the vars map for chainIdx. AppService
// calls this at LoadYAML / SetActiveEnv time to restore the vars
// snapshot persisted in the env cache — so a "Run from here" after
// restart still sees the tokens the earlier session collected.
func (e *Engine) SeedChainVars(chainIdx int, vars map[string]any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(vars) == 0 {
		delete(e.chainVars, chainIdx)
		return
	}
	e.chainVars[chainIdx] = cloneMap(vars)
}

// ResetAll wipes vars for every chain.
func (e *Engine) ResetAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.chainVars = map[int]map[string]any{}
}

// --- Run entry points --------------------------------------------------

// RunTest executes one test in-place, using (and updating) the chain's
// current vars. Does NOT reset the chain — this is the "just this test"
// button in the UI.
func (e *Engine) RunTest(ctx context.Context, chainIdx, testIdx int) *TestReport {
	if !e.validIndex(chainIdx, testIdx) {
		return e.badIndex(chainIdx, testIdx)
	}
	return e.runOneTest(ctx, chainIdx, testIdx)
}

// RunChain resets the chain's vars then runs every test in order. Errors
// mid-chain don't stop execution — a cascade (test B fails because A
// didn't set vars.token) is useful signal for the tester (plan §8).
func (e *Engine) RunChain(ctx context.Context, chainIdx int) *ChainReport {
	if chainIdx < 0 || chainIdx >= len(e.cfg.Chains) {
		return &ChainReport{ChainIndex: chainIdx}
	}
	e.ResetChain(chainIdx)
	return e.runChainFrom(ctx, chainIdx, 0)
}

// RunFrom keeps existing vars and starts at testIdx. Handy when a tester
// wants to re-run from the middle after fixing something upstream (Run
// from here in plan §3).
func (e *Engine) RunFrom(ctx context.Context, chainIdx, testIdx int) *ChainReport {
	if !e.validIndex(chainIdx, testIdx) {
		cr := &ChainReport{ChainIndex: chainIdx}
		if chainIdx >= 0 && chainIdx < len(e.cfg.Chains) {
			cr.Name = e.cfg.Chains[chainIdx].Name
		}
		return cr
	}
	return e.runChainFrom(ctx, chainIdx, testIdx)
}

// RunAll resets every chain then runs them in order. Chains stay
// isolated: each starts with empty vars.
func (e *Engine) RunAll(ctx context.Context) *RunReport {
	e.ResetAll()
	rr := &RunReport{Chains: make([]*ChainReport, 0, len(e.cfg.Chains))}
	for i := range e.cfg.Chains {
		if err := ctx.Err(); err != nil {
			break
		}
		rr.Chains = append(rr.Chains, e.runChainFrom(ctx, i, 0))
	}
	return rr
}

// --- inner helpers -----------------------------------------------------

func (e *Engine) runChainFrom(ctx context.Context, ci, startIdx int) *ChainReport {
	chain := e.cfg.Chains[ci]
	cr := &ChainReport{
		ChainIndex: ci,
		Name:       chain.Name,
		Tests:      make([]*TestReport, 0, len(chain.Tests)-startIdx),
	}
	for i := startIdx; i < len(chain.Tests); i++ {
		if err := ctx.Err(); err != nil {
			break
		}
		cr.Tests = append(cr.Tests, e.runOneTest(ctx, ci, i))
	}
	cr.VarsAfter = e.VarsOf(ci)
	return cr
}

func (e *Engine) runOneTest(ctx context.Context, ci, ti int) *TestReport {
	chain := e.cfg.Chains[ci]
	test := chain.Tests[ti]

	report := &TestReport{
		ChainIndex: ci,
		TestIndex:  ti,
		TestID:     test.ID,
		TestName:   test.Name,
		Mode:       test.Mode,
	}
	start := time.Now()
	defer func() {
		report.DurationMs = time.Since(start).Milliseconds()
	}()

	// Load chain vars — start empty on first touch.
	vars := e.takeVars(ci)

	// 1. Resolve params: test scope wins over chain scope; UI overrides
	// win over chain-scope defaults.
	params := mergeParams(chain.Params, test.Params, e.takeChainParamOver(ci))
	report.Params = cloneMap(params)

	// 2. pre_script (optional).
	if test.PreScript != "" {
		e.emit(ci, ti, "pre", "info", "running pre_script")
		pre := script.Run(ctx, test.PreScript, &script.Context{
			Vars:    vars,
			Params:  params,
			Global:  e.envGlobal,
			OSGet:   e.osGet,
			Timeout: e.scriptTimeout,
		})
		vars = pre.VarsAfter
		report.PreScript = summarizeScript(pre)
		for _, ln := range pre.LogLines {
			e.emit(ci, ti, "console", "info", ln)
		}
		if pre.Err != nil {
			e.emit(ci, ti, "error", "error", "pre_script: "+pre.Err.Error())
		}
		if pre.Err != nil && !pre.Threw {
			// Timeout / parse / cancel — hard error, skip execution. Set
			// ExecError so the Run UI shows a banner instead of silently
			// leaving the tester without a signal (only log lines).
			report.ExecError = &exec.RunError{Stage: "pre_script", Reason: pre.Err.Error()}
			e.storeVars(ci, vars)
			report.VarsAfter = cloneMap(vars)
			return report
		}
	}

	// 3+4+5. Execute — executor performs its own interpolation via
	// templating with the context we build here.
	tctx := templating.Context{
		Global:  e.envGlobal,
		Params:  params,
		Vars:    vars,
		OSGet:   e.osGet,
		EnvName: e.envName,
	}
	var (
		httpRes *exec.HTTPResult
		cmdRes  *exec.CommandResult
		execErr *exec.RunError
	)
	switch test.Mode {
	case "http":
		if test.HTTP != nil {
			e.emit(ci, ti, "request", "info", fmt.Sprintf("%s %s", strOr(test.HTTP.Method, "GET"), test.HTTP.URL))
		}
		httpRes, execErr = exec.RunHTTP(ctx, test.HTTP, tctx, e.httpTimeout)
		if httpRes != nil {
			e.emit(ci, ti, "response", "info", fmt.Sprintf("%d %s (%dms)", httpRes.Status, httpRes.StatusText, httpRes.DurationMs))
		}
	case "command":
		if test.Command != nil {
			e.emit(ci, ti, "request", "info", strings.TrimSpace(test.Command.Exec+" "+strings.Join(test.Command.Args, " ")))
		}
		cmdRes, execErr = exec.RunCommand(ctx, test.Command, tctx, e.baseDir)
		if cmdRes != nil {
			e.emit(ci, ti, "response", "info", fmt.Sprintf("exit=%d (%dms)", cmdRes.ExitCode, cmdRes.DurationMs))
			if s := truncate(cmdRes.Stdout, 512); s != "" {
				e.emit(ci, ti, "stdout", "info", s)
			}
			if s := truncate(cmdRes.Stderr, 512); s != "" {
				e.emit(ci, ti, "stderr", "warn", s)
			}
		}
	default:
		execErr = &exec.RunError{Stage: "template", Reason: fmt.Sprintf("unknown mode %q", test.Mode)}
	}
	if execErr != nil {
		e.emit(ci, ti, "error", "error", execErr.Stage+": "+execErr.Reason)
	}
	report.HTTP = httpRes
	report.Command = cmdRes
	report.ExecError = execErr

	// 6. post_script (only if execution produced a result).
	if test.PostScript != "" && execErr == nil {
		e.emit(ci, ti, "post", "info", "running post_script")
		sctx := &script.Context{
			Vars:    vars,
			Params:  params,
			Global:  e.envGlobal,
			OSGet:   e.osGet,
			Timeout: e.scriptTimeout,
		}
		if httpRes != nil {
			sctx.Response = &script.HTTPBinding{
				Status:     httpRes.Status,
				StatusText: httpRes.StatusText,
				Headers:    httpRes.Headers,
				Body:       httpRes.Body,
				JSON:       httpRes.JSON,
				DurationMs: httpRes.DurationMs,
			}
		}
		if cmdRes != nil {
			sctx.Result = &script.CommandBinding{
				ExitCode:   cmdRes.ExitCode,
				Stdout:     cmdRes.Stdout,
				Stderr:     cmdRes.Stderr,
				DurationMs: cmdRes.DurationMs,
			}
		}
		post := script.Run(ctx, test.PostScript, sctx)
		vars = post.VarsAfter
		report.PostScript = summarizeScript(post)
		for _, ln := range post.LogLines {
			e.emit(ci, ti, "console", "info", ln)
		}
		if post.Err != nil {
			e.emit(ci, ti, "error", "error", "post_script: "+post.Err.Error())
		}
	}

	// Snapshot & persist.
	e.storeVars(ci, vars)
	report.VarsAfter = cloneMap(vars)
	return report
}

// emit routes a log entry through the optional Logger. Central helper
// so runOneTest doesn't sprinkle nil checks everywhere.
func (e *Engine) emit(ci, ti int, phase, kind, message string) {
	if e.logger == nil {
		return
	}
	e.logger.Log(ci, ti, phase, kind, message)
}

// takeVars returns a mutable copy of the chain's vars so downstream
// scripts can freely mutate without racing against another goroutine's
// read.
func (e *Engine) takeVars(ci int) map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneMap(e.chainVars[ci])
}

// takeChainParamOver returns a copy of the current override map for
// mergeParams to consult without holding the mutex during merge.
func (e *Engine) takeChainParamOver(ci int) map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneMap(e.chainParamOver[ci])
}

func (e *Engine) storeVars(ci int, v map[string]any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if v == nil {
		v = map[string]any{}
	}
	e.chainVars[ci] = v
}

func (e *Engine) validIndex(ci, ti int) bool {
	if ci < 0 || ci >= len(e.cfg.Chains) {
		return false
	}
	if ti < 0 || ti >= len(e.cfg.Chains[ci].Tests) {
		return false
	}
	return true
}

func (e *Engine) badIndex(ci, ti int) *TestReport {
	return &TestReport{
		ChainIndex: ci,
		TestIndex:  ti,
		ExecError: &exec.RunError{
			Stage:  "template",
			Reason: fmt.Sprintf("indeks tak valid: chain=%d test=%d", ci, ti),
		},
	}
}

// --- pure helpers ------------------------------------------------------

// mergeParams builds the final params map for a test. Order:
//  1. chain-scope defaults from yaml
//  2. UI overrides (form values keyed by chain-scope param name)
//  3. test-scope defaults from yaml
//
// Test scope wins on collision (plan §3). UI overrides only touch
// chain-scope entries — a test-scope default always beats an override
// on the same key.
func mergeParams(chain, test map[string]model.Input, overrides map[string]any) map[string]any {
	out := inputDefaults(chain)
	for k, v := range overrides {
		if _, isChainScope := chain[k]; !isChainScope {
			continue
		}
		out[k] = v
	}
	for k, v := range test {
		out[k] = v.Default
	}
	return out
}

func inputDefaults(m map[string]model.Input) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v.Default
	}
	return out
}

func cloneMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func strOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func truncate(s string, max int) string {
	s = strings.TrimRight(s, "\n")
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

func summarizeScript(r *script.Result) *ScriptReport {
	if r == nil {
		return nil
	}
	sr := &ScriptReport{LogLines: r.LogLines, Threw: r.Threw}
	if r.Err != nil {
		sr.Err = r.Err.Error()
	}
	return sr
}
