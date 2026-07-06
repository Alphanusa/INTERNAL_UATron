package yamlstore

import (
	"fmt"

	"github.com/goccy/go-yaml/ast"

	"github.com/alphanusa/uatron/internal/templating"
)

// Lint walks the doc's AST and returns problems the user should see.
// Rules today:
//
//   - flow-style (error): a mapping or sequence uses `[..]` / `{..}` —
//     block style is required so comments survive round-trip (plan §15).
//   - missing-mode / unknown-mode (error): a test has no `mode` or a mode
//     other than "http" / "command".
//   - http-without-http, command-without-command (error): a mode is set
//     but its spec block is absent.
//   - unknown-field (warning): a key at a known scope that we don't
//     recognise — helps catch typos.
//
// Returning an empty slice means the doc parses clean.
func Lint(d *Doc) []LintIssue {
	if d == nil || d.file == nil || len(d.file.Docs) == 0 {
		return nil
	}
	var issues []LintIssue

	// 1. Flow style: single Walk pass over the whole AST.
	ast.Walk(&flowStyleVisitor{issues: &issues}, d.file.Docs[0].Body)

	// 2. Structural rules: recurse from the known top-level shape.
	root, ok := d.file.Docs[0].Body.(*ast.MappingNode)
	if !ok {
		return issues
	}
	lintRoot(root, &issues)
	return issues
}

// --- flow-style walker -------------------------------------------------

type flowStyleVisitor struct{ issues *[]LintIssue }

func (v *flowStyleVisitor) Visit(n ast.Node) ast.Visitor {
	switch node := n.(type) {
	case *ast.MappingNode:
		if node.IsFlowStyle {
			addFlowIssue(v.issues, n, "mapping")
			// stop descending: everything under is flow-style too, no
			// point piling on duplicate reports.
			return nil
		}
	case *ast.SequenceNode:
		if node.IsFlowStyle {
			addFlowIssue(v.issues, n, "sequence")
			return nil
		}
	}
	return v
}

func addFlowIssue(issues *[]LintIssue, n ast.Node, kind string) {
	line, col := tokenPos(n)
	*issues = append(*issues, LintIssue{
		Line:     line,
		Col:      col,
		Severity: LintError,
		Rule:     "flow-style",
		Message:  fmt.Sprintf("gaya flow (%s inline) tidak diperbolehkan; tulis dengan block style", kind),
	})
}

// --- structural walker -------------------------------------------------

var (
	knownRootKeys   = set("version", "name", "config", "chains")
	knownConfigKeys = set("http", "global")
	knownChainKeys  = set("name", "params", "vars", "tests")
	knownTestKeys   = set(
		"id", "name", "module", "description",
		"preconditions", "steps", "expected",
		"params", "mode", "http", "command",
		"pre_script", "post_script",
	)
)

func lintRoot(root *ast.MappingNode, issues *[]LintIssue) {
	seen := map[string]bool{}
	for _, kv := range root.Values {
		k := keyText(kv.Key)
		seen[k] = true
		if !knownRootKeys[k] {
			addUnknownKey(issues, kv.Key, "$", k)
			continue
		}
		switch k {
		case "config":
			if m, ok := kv.Value.(*ast.MappingNode); ok {
				lintConfig(m, issues)
			}
		case "chains":
			if s, ok := kv.Value.(*ast.SequenceNode); ok {
				for i, item := range s.Values {
					if cm, ok := item.(*ast.MappingNode); ok {
						lintChain(cm, i, issues)
					}
				}
			}
		}
	}
}

func lintConfig(m *ast.MappingNode, issues *[]LintIssue) {
	for _, kv := range m.Values {
		k := keyText(kv.Key)
		if !knownConfigKeys[k] {
			addUnknownKey(issues, kv.Key, "$.config", k)
		}
	}
	// Every string value under $.config.* is resolved at env-load time,
	// before params/vars exist (plan §5). Reject any ${…} token whose
	// namespace isn't `global`, `os`, or `env`.
	lintConfigScopeRefs(m, "$.config", issues)
}

// configScopeAllowed is the whitelist of namespaces permitted inside
// any string value under $.config.*. Keep it small — anything runtime
// (params/vars) is dead on arrival at this scope.
var configScopeAllowed = map[string]bool{
	"global": true,
	"os":     true,
	"env":    true,
}

// lintConfigScopeRefs walks every string value reachable from `node`
// (recursing into mappings and sequences) and reports out-of-scope
// namespaces or malformed tokens.
func lintConfigScopeRefs(node ast.Node, path string, issues *[]LintIssue) {
	switch n := node.(type) {
	case *ast.MappingNode:
		for _, kv := range n.Values {
			childPath := path + "." + keyText(kv.Key)
			lintConfigScopeRefs(kv.Value, childPath, issues)
		}
	case *ast.SequenceNode:
		for i, item := range n.Values {
			lintConfigScopeRefs(item, fmt.Sprintf("%s[%d]", path, i), issues)
		}
	case *ast.StringNode:
		refs, err := templating.ExtractRefs(n.Value)
		if err != nil {
			addIssue(issues, n, LintIssue{
				Path:     path,
				Severity: LintError,
				Rule:     "bad-template",
				Message:  fmt.Sprintf("template rusak: %s", err.Error()),
			})
			return
		}
		for _, r := range refs {
			if !configScopeAllowed[r.Namespace] {
				addIssue(issues, n, LintIssue{
					Path:     path,
					Severity: LintError,
					Rule:     "config-scope-ref",
					Message: fmt.Sprintf(
						"%s hanya boleh reference `${global.…}`, `${os.…}`, atau `${env.name}` (bukan `${%s.%s}`)",
						path, r.Namespace, r.Key,
					),
				})
			}
		}
	}
}

func lintChain(m *ast.MappingNode, idx int, issues *[]LintIssue) {
	path := fmt.Sprintf("$.chains[%d]", idx)
	for _, kv := range m.Values {
		k := keyText(kv.Key)
		if !knownChainKeys[k] {
			addUnknownKey(issues, kv.Key, path, k)
			continue
		}
		if k == "tests" {
			s, ok := kv.Value.(*ast.SequenceNode)
			if !ok {
				continue
			}
			for i, item := range s.Values {
				if tm, ok := item.(*ast.MappingNode); ok {
					lintTest(tm, path, i, issues)
				}
			}
		}
	}
}

func lintTest(m *ast.MappingNode, chainPath string, idx int, issues *[]LintIssue) {
	path := fmt.Sprintf("%s.tests[%d]", chainPath, idx)
	var (
		mode       string
		hasMode    bool
		hasHTTP    bool
		hasCommand bool
	)
	// unknown keys + collect mode presence
	for _, kv := range m.Values {
		k := keyText(kv.Key)
		if !knownTestKeys[k] {
			addUnknownKey(issues, kv.Key, path, k)
			continue
		}
		switch k {
		case "mode":
			hasMode = true
			mode, _ = scalarString(kv.Value)
		case "http":
			hasHTTP = true
		case "command":
			hasCommand = true
		}
	}
	if !hasMode {
		addIssue(issues, m, LintIssue{
			Path:     path + ".mode",
			Severity: LintError,
			Rule:     "missing-mode",
			Message:  "test tanpa field `mode`; wajib `http` atau `command`",
		})
		return
	}
	if mode != "http" && mode != "command" {
		addIssue(issues, m, LintIssue{
			Path:     path + ".mode",
			Severity: LintError,
			Rule:     "unknown-mode",
			Message:  fmt.Sprintf("mode %q tidak dikenal; harus `http` atau `command`", mode),
		})
		return
	}
	if mode == "http" && !hasHTTP {
		addIssue(issues, m, LintIssue{
			Path:     path,
			Severity: LintError,
			Rule:     "http-without-http",
			Message:  "mode=http tapi blok `http` tidak ada",
		})
	}
	if mode == "command" && !hasCommand {
		addIssue(issues, m, LintIssue{
			Path:     path,
			Severity: LintError,
			Rule:     "command-without-command",
			Message:  "mode=command tapi blok `command` tidak ada",
		})
	}
}

func addUnknownKey(issues *[]LintIssue, keyNode ast.Node, parentPath, key string) {
	addIssue(issues, keyNode, LintIssue{
		Path:     parentPath + "." + key,
		Severity: LintWarning,
		Rule:     "unknown-field",
		Message:  fmt.Sprintf("field %q tidak dikenal di %s", key, parentPath),
	})
}

func addIssue(issues *[]LintIssue, n ast.Node, iss LintIssue) {
	line, col := tokenPos(n)
	iss.Line = line
	iss.Col = col
	*issues = append(*issues, iss)
}

func tokenPos(n ast.Node) (int, int) {
	if n == nil {
		return 0, 0
	}
	tok := n.GetToken()
	if tok == nil || tok.Position == nil {
		return 0, 0
	}
	return tok.Position.Line, tok.Position.Column
}

func set(keys ...string) map[string]bool {
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out
}
