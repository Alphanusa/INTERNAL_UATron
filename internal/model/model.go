// Package model holds the domain types for UATron: the shape of a parsed
// uat.yml file. Every value here is a snapshot hydrated from the yaml AST
// (yamlstore is the source of truth); nothing in model points back at nodes.
package model

import "time"

type Config struct {
	Version string       `json:"version"`
	Name    string       `json:"name"`
	Config  ConfigBlock  `json:"config"`
	Chains  []Chain      `json:"chains"`
}

type ConfigBlock struct {
	HTTP   HTTPConfig       `json:"http"`
	Global map[string]Input `json:"global"`
}

type HTTPConfig struct {
	Timeout time.Duration `json:"timeout"`
}

// Input describes one form field: a global variable declared in
// config.global, or a chain/test param. Type governs the form control,
// the validation, and the interpolation type (plan §3, §5).
type Input struct {
	Type        string   `json:"type"`
	Default     any      `json:"default,omitempty"`
	Description string   `json:"description,omitempty"`
	Sensitive   bool     `json:"sensitive,omitempty"`
	Options     []string `json:"options,omitempty"`
	Required    bool     `json:"required,omitempty"`
}

type Chain struct {
	Name   string           `json:"name"`
	Params map[string]Input `json:"params,omitempty"`
	Vars   map[string]Input `json:"vars,omitempty"`
	Tests  []Test           `json:"tests"`
}

type Test struct {
	ID            string           `json:"id"`
	Name          string           `json:"name"`
	Module        string           `json:"module,omitempty"`
	Description   string           `json:"description,omitempty"`
	Preconditions []string         `json:"preconditions,omitempty"`
	Steps         []string         `json:"steps,omitempty"`
	Expected      string           `json:"expected,omitempty"`
	Params        map[string]Input `json:"params,omitempty"`
	Mode          string           `json:"mode"` // "http" | "command"
	HTTP          *HTTPSpec        `json:"http,omitempty"`
	Command       *CommandSpec     `json:"command,omitempty"`
	PreScript     string           `json:"pre_script,omitempty"`
	PostScript    string           `json:"post_script,omitempty"`
}

type HTTPSpec struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    any               `json:"body,omitempty"`
}

type CommandSpec struct {
	Exec  string            `json:"exec"`
	Args  []string          `json:"args,omitempty"`
	CWD   string            `json:"cwd,omitempty"`
	Env   map[string]string `json:"env,omitempty"`
	Stdin string            `json:"stdin,omitempty"`
}
