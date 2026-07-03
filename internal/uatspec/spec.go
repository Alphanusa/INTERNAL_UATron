// Package uatspec models the on-disk uat.yml document — the shared
// definition of a UAT run. See docs/PLAN.md §2 for the shape and §3 for the
// four-layer variable model (global / params / vars / os).
//
// The Load function parses YAML bytes into an in-memory tree that both the
// executor and the frontend consume. This slice supports the fields needed
// to render the preview and run one HTTP test end-to-end; script hooks,
// templating, and env resolution land in later slices.
package uatspec

// Spec is the parsed uat.yml document.
type Spec struct {
	Version string  `yaml:"version"`
	Name    string  `yaml:"name"`
	Config  Config  `yaml:"config"`
	Chains  []Chain `yaml:"chains"`
}

// Config holds the app-level settings and the global input declarations.
// The plan calls out that values for globals live in per-environment cache
// files, not in the yaml — this struct is the declaration only.
type Config struct {
	HTTP   HTTPConfig            `yaml:"http"`
	Global map[string]InputDecl `yaml:"global"`
}

type HTTPConfig struct {
	Timeout string `yaml:"timeout"`
}

// InputDecl describes a typed user input — used for both `config.global`
// (env-level) and `params` (chain- or test-level). Type controls the form
// control the UI renders and how ${...} interpolation resolves.
type InputDecl struct {
	Type        string   `yaml:"type"`
	Default     any      `yaml:"default"`
	Description string   `yaml:"description"`
	Required    bool     `yaml:"required"`
	Sensitive   bool     `yaml:"sensitive"`
	Options     []string `yaml:"options"`
}

// Chain is one scenario — an ordered list of tests that share a `vars`
// namespace and (optionally) chain-scoped params. Chains are isolated: no
// runtime state leaks between them.
type Chain struct {
	Name   string                `yaml:"name"`
	Params map[string]InputDecl  `yaml:"params"`
	Vars   map[string]VarDecl    `yaml:"vars"`
	Tests  []Test                `yaml:"tests"`
}

// VarDecl is optional documentation for a runtime var. The runtime `vars`
// map is otherwise dynamic — script may create keys that aren't declared.
type VarDecl struct {
	Description string `yaml:"description"`
	Sensitive   bool   `yaml:"sensitive"`
}

// Test is one step. Mode selects which of HTTP or Command is used.
type Test struct {
	ID            string               `yaml:"id"`
	Name          string               `yaml:"name"`
	Module        string               `yaml:"module"`
	Description   string               `yaml:"description"`
	Preconditions []string             `yaml:"preconditions"`
	Steps         []string             `yaml:"steps"`
	Expected      string               `yaml:"expected"`
	Mode          string               `yaml:"mode"`
	Params        map[string]InputDecl `yaml:"params"`
	PreScript     string               `yaml:"pre_script"`
	PostScript    string               `yaml:"post_script"`
	HTTP          *HTTPSpec            `yaml:"http"`
	Command       *CommandSpec         `yaml:"command"`
}

// HTTPSpec is the machine part of an http-mode test. url/headers/body still
// contain ${...} tokens at this stage — they are interpolated at run time,
// see docs/PLAN.md §5 and §8.
type HTTPSpec struct {
	Method  string            `yaml:"method"`
	URL     string            `yaml:"url"`
	Headers map[string]string `yaml:"headers"`
	Body    any               `yaml:"body"`
}

// CommandSpec is the machine part of a command-mode test.
type CommandSpec struct {
	Exec  string            `yaml:"exec"`
	Args  []string          `yaml:"args"`
	Cwd   string            `yaml:"cwd"`
	Env   map[string]string `yaml:"env"`
	Stdin string            `yaml:"stdin"`
}
