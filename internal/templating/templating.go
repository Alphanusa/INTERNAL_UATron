// Package templating resolves `${namespace.key}` tokens embedded in
// yaml string fields. It is a lookup engine, not a mini-language: any
// computation belongs in pre_script (see plan §5).
//
// Two modes:
//
//   - Resolve(s, ctx) returns any. When s is exactly one `${…}` token
//     the token's typed value flows through unchanged (int64, bool,
//     float64, string). When s wraps the token in other characters —
//     "pre-${x}-post" — everything is stringified and joined.
//   - ResolveString(s, ctx) always returns a string; use it for URL
//     paths, header values, command args.
//
// Escape: `$${` produces a literal `${` and does not resolve. So
// `$${vars.x}` is the four literal characters `${vars.x}` followed by
// its trailing `}` — the token machinery never sees them.
//
// Recognised namespaces: `global`, `params`, `vars`, `os`, plus the
// built-in `${env.name}` returning the active environment's name.
package templating

import (
	"fmt"
	"strings"
)

// Context supplies values by namespace. Missing maps are treated as
// empty (a lookup produces UnresolvedError, not a nil-map panic).
// OSGet lets callers inject a fake for tests without touching real
// process env. EnvName is the active environment's name.
type Context struct {
	Global  map[string]any
	Params  map[string]any
	Vars    map[string]any
	OSGet   func(name string) (string, bool)
	EnvName string
}

// Resolve interpolates ${…} tokens in s. See package doc for the typed
// vs. stringified rules. Errors are always *SyntaxError or
// *UnresolvedError so callers can type-assert to distinguish.
func Resolve(s string, ctx Context) (any, error) {
	segs, err := parse(s)
	if err != nil {
		return nil, err
	}
	// Single-token shortcut: exactly one segment and it's a token →
	// preserve the raw typed value.
	if len(segs) == 1 && segs[0].token != nil {
		return lookup(segs[0].token, ctx)
	}
	var sb strings.Builder
	for _, seg := range segs {
		if seg.token != nil {
			v, err := lookup(seg.token, ctx)
			if err != nil {
				return nil, err
			}
			sb.WriteString(stringify(v))
			continue
		}
		sb.WriteString(seg.literal)
	}
	return sb.String(), nil
}

// ResolveString is the string-only variant, convenient for callers that
// don't want to type-assert.
func ResolveString(s string, ctx Context) (string, error) {
	v, err := Resolve(s, ctx)
	if err != nil {
		return "", err
	}
	return stringify(v), nil
}

// --- parse -------------------------------------------------------------

type segment struct {
	literal string // set when this is plain text
	token   *ref   // set when this is a ${…} reference
}

type ref struct {
	ns  string
	key string
	raw string // full "${ns.key}" for diagnostics
	pos int    // start byte offset into the source string
}

// parse breaks s into a sequence of literal segments and ${ns.key}
// tokens. Malformed tokens return *SyntaxError.
func parse(s string) ([]segment, error) {
	var segs []segment
	var buf strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			segs = append(segs, segment{literal: buf.String()})
			buf.Reset()
		}
	}
	i := 0
	for i < len(s) {
		c := s[i]
		// Escape: `$${` → literal `${`. Consume 3 bytes, emit 2.
		if c == '$' && i+2 < len(s) && s[i+1] == '$' && s[i+2] == '{' {
			buf.WriteString("${")
			i += 3
			continue
		}
		if c == '$' && i+1 < len(s) && s[i+1] == '{' {
			flush()
			// Find matching `}`; braces do not nest.
			end := strings.IndexByte(s[i+2:], '}')
			if end < 0 {
				return nil, &SyntaxError{
					Reason: "token `${` tak berujung `}`",
					Pos:    i,
					Raw:    s[i:],
				}
			}
			body := strings.TrimSpace(s[i+2 : i+2+end])
			raw := s[i : i+2+end+1]
			ns, key, err := splitNsKey(body)
			if err != nil {
				return nil, &SyntaxError{Reason: err.Error(), Pos: i, Raw: raw}
			}
			segs = append(segs, segment{token: &ref{ns: ns, key: key, raw: raw, pos: i}})
			i += 2 + end + 1
			continue
		}
		buf.WriteByte(c)
		i++
	}
	flush()
	return segs, nil
}

// splitNsKey splits "namespace.key" or "namespace.dotted.key" into two
// pieces at the first dot. Both halves must be non-empty; extra dots
// are allowed in the key so the caller could later add nested lookups.
func splitNsKey(body string) (string, string, error) {
	if body == "" {
		return "", "", fmt.Errorf("token kosong")
	}
	dot := strings.IndexByte(body, '.')
	if dot < 0 {
		return "", "", fmt.Errorf("token %q butuh format `namespace.key`", body)
	}
	ns := body[:dot]
	key := body[dot+1:]
	if ns == "" {
		return "", "", fmt.Errorf("namespace kosong di %q", body)
	}
	if key == "" {
		return "", "", fmt.Errorf("key kosong di %q", body)
	}
	return ns, key, nil
}

// --- lookup ------------------------------------------------------------

// lookup resolves a single reference against the context. Recognises
// `global`, `params`, `vars`, `os`, and the pseudo-namespace `env`
// (only `env.name`).
func lookup(r *ref, ctx Context) (any, error) {
	switch r.ns {
	case "global":
		return fromMap(ctx.Global, r)
	case "params":
		return fromMap(ctx.Params, r)
	case "vars":
		return fromMap(ctx.Vars, r)
	case "os":
		if ctx.OSGet == nil {
			return nil, &UnresolvedError{Namespace: "os", Key: r.key}
		}
		v, ok := ctx.OSGet(r.key)
		if !ok {
			return nil, &UnresolvedError{Namespace: "os", Key: r.key}
		}
		return v, nil
	case "env":
		if r.key != "name" {
			return nil, &SyntaxError{
				Reason: fmt.Sprintf("hanya `${env.name}` yang built-in, bukan `${env.%s}`", r.key),
				Pos:    r.pos,
				Raw:    r.raw,
			}
		}
		return ctx.EnvName, nil
	default:
		return nil, &SyntaxError{
			Reason: fmt.Sprintf("namespace `%s` tidak dikenal (harus global/params/vars/os/env)", r.ns),
			Pos:    r.pos,
			Raw:    r.raw,
		}
	}
}

func fromMap(m map[string]any, r *ref) (any, error) {
	if m == nil {
		return nil, &UnresolvedError{Namespace: r.ns, Key: r.key}
	}
	v, ok := m[r.key]
	if !ok {
		return nil, &UnresolvedError{Namespace: r.ns, Key: r.key}
	}
	return v, nil
}

// stringify converts a lookup result to string for concatenation and
// ResolveString. Integers render without decimal noise; booleans as
// "true"/"false"; nil as empty. Anything else falls back to fmt.
func stringify(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int:
		return fmt.Sprintf("%d", x)
	case int64:
		return fmt.Sprintf("%d", x)
	case uint64:
		return fmt.Sprintf("%d", x)
	case float64:
		// Format like YAML would: drop trailing zeros so 50000.0 → "50000".
		s := fmt.Sprintf("%g", x)
		return s
	}
	return fmt.Sprintf("%v", v)
}

// AllowedNamespaces enumerates the namespaces that appear in
// `${namespace.key}` tokens. Exposed so the yaml lint (config scope
// restriction, plan §5) can share the source of truth.
var AllowedNamespaces = []string{"global", "params", "vars", "os", "env"}

// ExtractRefs returns every token found in s together with parse
// errors. Useful for the config-scope lint that walks yaml strings and
// checks each token's namespace against a whitelist without actually
// resolving it.
func ExtractRefs(s string) ([]Reference, error) {
	segs, err := parse(s)
	if err != nil {
		return nil, err
	}
	var refs []Reference
	for _, seg := range segs {
		if seg.token == nil {
			continue
		}
		refs = append(refs, Reference{
			Namespace: seg.token.ns,
			Key:       seg.token.key,
			Raw:       seg.token.raw,
			Pos:       seg.token.pos,
		})
	}
	return refs, nil
}

// Reference is a lint-facing view of a parsed token.
type Reference struct {
	Namespace string
	Key       string
	Raw       string
	Pos       int
}
