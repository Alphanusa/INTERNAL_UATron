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
type Options struct {
	EnvName       string
	Global        map[string]any
	OSGet         func(string) (string, bool)
	BaseDir       string
	HTTPTimeout   time.Duration
	ScriptTimeout time.Duration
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

	mu        sync.Mutex
	chainVars map[int]map[string]any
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
		cfg:           cfg,
		envName:       opts.EnvName,
		envGlobal:     global,
		osGet:         opts.OSGet,
		baseDir:       opts.BaseDir,
		httpTimeout:   httpTimeout,
		scriptTimeout: scriptTimeout,
		chainVars:     map[int]map[string]any{},
	}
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

	// 1. Resolve params: test scope wins over chain scope.
	params := mergeParams(chain.Params, test.Params)
	report.Params = cloneMap(params)

	// 2. pre_script (optional).
	if test.PreScript != "" {
		pre := script.Run(ctx, test.PreScript, &script.Context{
			Vars:    vars,
			Params:  params,
			Global:  e.envGlobal,
			OSGet:   e.osGet,
			Timeout: e.scriptTimeout,
		})
		vars = pre.VarsAfter
		report.PreScript = summarizeScript(pre)
		if pre.Err != nil && !pre.Threw {
			// Timeout / parse / cancel — hard error, skip execution.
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
		httpRes, execErr = exec.RunHTTP(ctx, test.HTTP, tctx, e.httpTimeout)
	case "command":
		cmdRes, execErr = exec.RunCommand(ctx, test.Command, tctx, e.baseDir)
	default:
		execErr = &exec.RunError{Stage: "template", Reason: fmt.Sprintf("unknown mode %q", test.Mode)}
	}
	report.HTTP = httpRes
	report.Command = cmdRes
	report.ExecError = execErr

	// 6. post_script (only if execution produced a result).
	if test.PostScript != "" && execErr == nil {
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
	}

	// Snapshot & persist.
	e.storeVars(ci, vars)
	report.VarsAfter = cloneMap(vars)
	return report
}

// takeVars returns a mutable copy of the chain's vars so downstream
// scripts can freely mutate without racing against another goroutine's
// read.
func (e *Engine) takeVars(ci int) map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	return cloneMap(e.chainVars[ci])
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

// mergeParams starts from chain params defaults and overlays test
// params defaults on top (test scope wins on collision — plan §3).
func mergeParams(chain, test map[string]model.Input) map[string]any {
	out := inputDefaults(chain)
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
