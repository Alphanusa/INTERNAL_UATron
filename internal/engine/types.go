package engine

import (
	"github.com/alphanusa/uatron/internal/exec"
)

// TestReport carries everything that happened during one test run — the
// executor result, both script phases, the vars snapshot after post, and
// timing. Verdict lives elsewhere (plan §7); this struct just describes
// what actually ran.
type TestReport struct {
	ChainIndex int    `json:"chain_index"`
	TestIndex  int    `json:"test_index"`
	TestID     string `json:"test_id"`
	TestName   string `json:"test_name"`
	Mode       string `json:"mode"`

	HTTP      *exec.HTTPResult    `json:"http,omitempty"`
	Command   *exec.CommandResult `json:"command,omitempty"`
	ExecError *exec.RunError      `json:"exec_error,omitempty"`

	PreScript  *ScriptReport `json:"pre_script,omitempty"`
	PostScript *ScriptReport `json:"post_script,omitempty"`

	// Params actually used for this run (post-merge, post-default).
	// Handy for the inspector: shows tester what was fed in.
	Params map[string]any `json:"params"`

	// VarsAfter captures the chain's vars snapshot after this test —
	// everything the next test would see. Sensitive filtering happens
	// at the UI edge, not here.
	VarsAfter  map[string]any `json:"vars_after"`
	DurationMs int64          `json:"duration_ms"`
}

// ScriptReport is a Wails-friendly slice of script.Result. It drops the
// live vars map (that's on TestReport already) and reduces the Err to
// a string so the frontend can render it directly.
type ScriptReport struct {
	LogLines []string `json:"log_lines"`
	Threw    bool     `json:"threw,omitempty"`
	Err      string   `json:"err,omitempty"`
}

// ChainReport is the ordered list of TestReports produced by RunChain,
// RunAll (per chain), or RunFrom. VarsAfter is the chain's vars after
// the last test that ran.
type ChainReport struct {
	ChainIndex int            `json:"chain_index"`
	Name       string         `json:"name"`
	Tests      []*TestReport  `json:"tests"`
	VarsAfter  map[string]any `json:"vars_after"`
}

// RunReport is what RunAll returns — one entry per chain, in
// definition order.
type RunReport struct {
	Chains []*ChainReport `json:"chains"`
}
