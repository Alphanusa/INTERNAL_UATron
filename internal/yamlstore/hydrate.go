package yamlstore

import (
	"fmt"
	"strings"
	"time"

	"github.com/goccy/go-yaml/ast"

	"github.com/alphanusa/uatron/internal/model"
)

// hydrate walks the AST and produces a model.Config snapshot. It does not
// modify the AST. Unknown keys are ignored here (lint reports them
// separately); truly malformed values (e.g. a chains value that's not a
// sequence) return a *ParseError with a token position.
func hydrate(file *ast.File) (*model.Config, *ParseError) {
	if file == nil || len(file.Docs) == 0 || file.Docs[0].Body == nil {
		return &model.Config{}, nil
	}
	root, ok := file.Docs[0].Body.(*ast.MappingNode)
	if !ok {
		return nil, parseErrAt(file.Docs[0].Body, "$", "root of uat.yml must be a mapping")
	}

	cfg := &model.Config{}
	for _, kv := range root.Values {
		key := keyText(kv.Key)
		switch key {
		case "version":
			cfg.Version, _ = scalarString(kv.Value)
		case "name":
			cfg.Name, _ = scalarString(kv.Value)
		case "config":
			if err := hydrateConfigBlock(kv.Value, &cfg.Config); err != nil {
				return nil, err
			}
		case "chains":
			chains, err := hydrateChains(kv.Value)
			if err != nil {
				return nil, err
			}
			cfg.Chains = chains
		}
	}
	return cfg, nil
}

// --- config ------------------------------------------------------------

func hydrateConfigBlock(n ast.Node, out *model.ConfigBlock) *ParseError {
	m, ok := n.(*ast.MappingNode)
	if !ok {
		return parseErrAt(n, "$.config", "config must be a mapping")
	}
	for _, kv := range m.Values {
		switch keyText(kv.Key) {
		case "http":
			if err := hydrateHTTPConfig(kv.Value, &out.HTTP); err != nil {
				return err
			}
		case "global":
			globals, err := hydrateInputs(kv.Value, "$.config.global")
			if err != nil {
				return err
			}
			out.Global = globals
		}
	}
	return nil
}

func hydrateHTTPConfig(n ast.Node, out *model.HTTPConfig) *ParseError {
	m, ok := n.(*ast.MappingNode)
	if !ok {
		return parseErrAt(n, "$.config.http", "config.http must be a mapping")
	}
	for _, kv := range m.Values {
		if keyText(kv.Key) == "timeout" {
			s, ok := scalarString(kv.Value)
			if !ok {
				return parseErrAt(kv.Value, "$.config.http.timeout", "timeout must be a duration string like \"30s\"")
			}
			trimmed := strings.TrimSpace(s)
			// Templated timeouts are resolved at env-load time; leave
			// the snapshot's Timeout zero-valued and defer error
			// reporting to the engine (or the config-scope lint rule).
			if strings.Contains(trimmed, "${") {
				continue
			}
			d, err := time.ParseDuration(trimmed)
			if err != nil {
				return parseErrAt(kv.Value, "$.config.http.timeout", fmt.Sprintf("timeout: %s", err))
			}
			out.Timeout = d
		}
	}
	return nil
}

// --- inputs (global / chain params / test params / vars) ---------------

func hydrateInputs(n ast.Node, pathPrefix string) (map[string]model.Input, *ParseError) {
	// A null/absent mapping is legitimate — plan §14 New template writes
	// `global:` with no children, and a user can drop `params: ` on a
	// chain the same way. Return an empty map so downstream code can
	// still range/lookup safely.
	if isNull(n) {
		return map[string]model.Input{}, nil
	}
	m, ok := n.(*ast.MappingNode)
	if !ok {
		return nil, parseErrAt(n, pathPrefix, "expected a mapping of input declarations")
	}
	out := map[string]model.Input{}
	for _, kv := range m.Values {
		name := keyText(kv.Key)
		if name == "" {
			continue
		}
		inp, err := hydrateInput(kv.Value, pathPrefix+"."+name)
		if err != nil {
			return nil, err
		}
		out[name] = inp
	}
	return out, nil
}

func hydrateInput(n ast.Node, path string) (model.Input, *ParseError) {
	inp := model.Input{}
	m, ok := n.(*ast.MappingNode)
	if !ok {
		return inp, parseErrAt(n, path, "input declaration must be a mapping")
	}
	for _, kv := range m.Values {
		switch keyText(kv.Key) {
		case "type":
			inp.Type, _ = scalarString(kv.Value)
		case "default":
			inp.Default = scalarValue(kv.Value)
		case "description":
			inp.Description, _ = scalarString(kv.Value)
		case "sensitive":
			if b, ok := scalarBool(kv.Value); ok {
				inp.Sensitive = b
			}
		case "required":
			if b, ok := scalarBool(kv.Value); ok {
				inp.Required = b
			}
		case "options":
			opts, err := hydrateStringSeq(kv.Value, path+".options")
			if err != nil {
				return inp, err
			}
			inp.Options = opts
		}
	}
	// type=password implies sensitive per plan §3.
	if inp.Type == "password" {
		inp.Sensitive = true
	}
	return inp, nil
}

// --- chains ------------------------------------------------------------

func hydrateChains(n ast.Node) ([]model.Chain, *ParseError) {
	s, ok := n.(*ast.SequenceNode)
	if !ok {
		return nil, parseErrAt(n, "$.chains", "chains must be a sequence")
	}
	out := make([]model.Chain, 0, len(s.Values))
	for i, item := range s.Values {
		ch, err := hydrateChain(item, i)
		if err != nil {
			return nil, err
		}
		out = append(out, ch)
	}
	return out, nil
}

func hydrateChain(n ast.Node, idx int) (model.Chain, *ParseError) {
	path := fmt.Sprintf("$.chains[%d]", idx)
	ch := model.Chain{}
	m, ok := n.(*ast.MappingNode)
	if !ok {
		return ch, parseErrAt(n, path, "chain must be a mapping")
	}
	for _, kv := range m.Values {
		switch keyText(kv.Key) {
		case "name":
			ch.Name, _ = scalarString(kv.Value)
		case "params":
			params, err := hydrateInputs(kv.Value, path+".params")
			if err != nil {
				return ch, err
			}
			ch.Params = params
		case "vars":
			vars, err := hydrateInputs(kv.Value, path+".vars")
			if err != nil {
				return ch, err
			}
			ch.Vars = vars
		case "tests":
			tests, err := hydrateTests(kv.Value, path)
			if err != nil {
				return ch, err
			}
			ch.Tests = tests
		}
	}
	return ch, nil
}

// --- tests -------------------------------------------------------------

func hydrateTests(n ast.Node, chainPath string) ([]model.Test, *ParseError) {
	// Empty (null) tests block is allowed — the New-project template
	// (plan §14) starts with a chain that has no tests yet.
	if isNull(n) {
		return []model.Test{}, nil
	}
	s, ok := n.(*ast.SequenceNode)
	if !ok {
		return nil, parseErrAt(n, chainPath+".tests", "tests must be a sequence")
	}
	out := make([]model.Test, 0, len(s.Values))
	for i, item := range s.Values {
		t, err := hydrateTest(item, chainPath, i)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func hydrateTest(n ast.Node, chainPath string, idx int) (model.Test, *ParseError) {
	path := fmt.Sprintf("%s.tests[%d]", chainPath, idx)
	t := model.Test{}
	m, ok := n.(*ast.MappingNode)
	if !ok {
		return t, parseErrAt(n, path, "test must be a mapping")
	}
	for _, kv := range m.Values {
		switch keyText(kv.Key) {
		case "id":
			t.ID, _ = scalarString(kv.Value)
		case "name":
			t.Name, _ = scalarString(kv.Value)
		case "module":
			t.Module, _ = scalarString(kv.Value)
		case "description":
			t.Description, _ = scalarString(kv.Value)
		case "expected":
			t.Expected, _ = scalarString(kv.Value)
		case "preconditions":
			pre, err := hydrateStringSeq(kv.Value, path+".preconditions")
			if err != nil {
				return t, err
			}
			t.Preconditions = pre
		case "steps":
			steps, err := hydrateStringSeq(kv.Value, path+".steps")
			if err != nil {
				return t, err
			}
			t.Steps = steps
		case "params":
			params, err := hydrateInputs(kv.Value, path+".params")
			if err != nil {
				return t, err
			}
			t.Params = params
		case "mode":
			t.Mode, _ = scalarString(kv.Value)
		case "http":
			spec, err := hydrateHTTPSpec(kv.Value, path+".http")
			if err != nil {
				return t, err
			}
			t.HTTP = spec
		case "command":
			spec, err := hydrateCommandSpec(kv.Value, path+".command")
			if err != nil {
				return t, err
			}
			t.Command = spec
		case "pre_script":
			t.PreScript = literalOrString(kv.Value)
		case "post_script":
			t.PostScript = literalOrString(kv.Value)
		}
	}
	return t, nil
}

// --- specs -------------------------------------------------------------

func hydrateHTTPSpec(n ast.Node, path string) (*model.HTTPSpec, *ParseError) {
	m, ok := n.(*ast.MappingNode)
	if !ok {
		return nil, parseErrAt(n, path, "http spec must be a mapping")
	}
	spec := &model.HTTPSpec{}
	for _, kv := range m.Values {
		switch keyText(kv.Key) {
		case "method":
			spec.Method, _ = scalarString(kv.Value)
		case "url":
			spec.URL, _ = scalarString(kv.Value)
		case "headers":
			hdrs, err := hydrateStringMap(kv.Value, path+".headers")
			if err != nil {
				return nil, err
			}
			spec.Headers = hdrs
		case "body":
			spec.Body = anyValue(kv.Value)
		}
	}
	return spec, nil
}

func hydrateCommandSpec(n ast.Node, path string) (*model.CommandSpec, *ParseError) {
	m, ok := n.(*ast.MappingNode)
	if !ok {
		return nil, parseErrAt(n, path, "command spec must be a mapping")
	}
	spec := &model.CommandSpec{}
	for _, kv := range m.Values {
		switch keyText(kv.Key) {
		case "exec":
			spec.Exec, _ = scalarString(kv.Value)
		case "args":
			args, err := hydrateStringSeq(kv.Value, path+".args")
			if err != nil {
				return nil, err
			}
			spec.Args = args
		case "cwd":
			spec.CWD, _ = scalarString(kv.Value)
		case "env":
			env, err := hydrateStringMap(kv.Value, path+".env")
			if err != nil {
				return nil, err
			}
			spec.Env = env
		case "stdin":
			spec.Stdin = literalOrString(kv.Value)
		}
	}
	return spec, nil
}

// --- helpers -----------------------------------------------------------

func hydrateStringSeq(n ast.Node, path string) ([]string, *ParseError) {
	if n == nil {
		return nil, nil
	}
	s, ok := n.(*ast.SequenceNode)
	if !ok {
		return nil, parseErrAt(n, path, "expected a sequence")
	}
	out := make([]string, 0, len(s.Values))
	for _, item := range s.Values {
		v, _ := scalarString(item)
		out = append(out, v)
	}
	return out, nil
}

func hydrateStringMap(n ast.Node, path string) (map[string]string, *ParseError) {
	m, ok := n.(*ast.MappingNode)
	if !ok {
		return nil, parseErrAt(n, path, "expected a mapping")
	}
	out := map[string]string{}
	for _, kv := range m.Values {
		k := keyText(kv.Key)
		if k == "" {
			continue
		}
		v, _ := scalarString(kv.Value)
		out[k] = v
	}
	return out, nil
}

// keyText returns the plain string of a mapping key regardless of quote
// style. Returns "" if the key isn't a scalar.
func keyText(k ast.MapKeyNode) string {
	if s, ok := k.(*ast.StringNode); ok {
		return s.Value
	}
	if sc, ok := k.(ast.ScalarNode); ok {
		if v, ok := sc.GetValue().(string); ok {
			return v
		}
		return fmt.Sprintf("%v", sc.GetValue())
	}
	return ""
}

func scalarString(n ast.Node) (string, bool) {
	switch v := n.(type) {
	case *ast.StringNode:
		return v.Value, true
	case *ast.LiteralNode:
		return literalText(v), true
	case ast.ScalarNode:
		return fmt.Sprintf("%v", v.GetValue()), true
	}
	return "", false
}

func scalarBool(n ast.Node) (bool, bool) {
	if b, ok := n.(*ast.BoolNode); ok {
		return b.Value, true
	}
	return false, false
}

func scalarValue(n ast.Node) any {
	if n == nil {
		return nil
	}
	switch v := n.(type) {
	case *ast.StringNode:
		return v.Value
	case *ast.IntegerNode:
		return v.Value
	case *ast.FloatNode:
		return v.Value
	case *ast.BoolNode:
		return v.Value
	case *ast.NullNode:
		return nil
	case *ast.LiteralNode:
		return literalText(v)
	}
	return nil
}

// isNull reports whether n represents a null / absent scalar. Used
// by hydrate helpers that accept optional block-style empty children
// (e.g. `global:` with nothing under it — see the New-project template).
func isNull(n ast.Node) bool {
	if n == nil {
		return true
	}
	_, ok := n.(*ast.NullNode)
	return ok
}

// anyValue is scalarValue for scalars, plus best-effort structural
// recursion for mappings and sequences (used by http.body which is
// free-form).
func anyValue(n ast.Node) any {
	if n == nil {
		return nil
	}
	switch v := n.(type) {
	case *ast.MappingNode:
		out := map[string]any{}
		for _, kv := range v.Values {
			out[keyText(kv.Key)] = anyValue(kv.Value)
		}
		return out
	case *ast.SequenceNode:
		out := make([]any, 0, len(v.Values))
		for _, item := range v.Values {
			out = append(out, anyValue(item))
		}
		return out
	}
	return scalarValue(n)
}

func literalOrString(n ast.Node) string {
	if s, ok := scalarString(n); ok {
		return s
	}
	return ""
}

func literalText(n *ast.LiteralNode) string {
	if n == nil || n.Value == nil {
		return ""
	}
	// n.Value is a *StringNode whose Token.Origin holds the raw block
	// body (with trailing newline); Value is the decoded content.
	return n.Value.Value
}

// parseErrAt builds a ParseError anchored at n's token position (falls
// back to 0/0 if unavailable) with a JSON-path-ish breadcrumb.
func parseErrAt(n ast.Node, path, reason string) *ParseError {
	pe := &ParseError{Reason: reason}
	if n != nil {
		if tok := n.GetToken(); tok != nil && tok.Position != nil {
			pe.Line = tok.Position.Line
			pe.Col = tok.Position.Column
		}
	}
	pe.Reason = path + ": " + reason
	return pe
}
