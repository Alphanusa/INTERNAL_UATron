package templating

import (
	"errors"
	"testing"
)

func mkCtx() Context {
	return Context{
		Global: map[string]any{
			"base_url": "https://api.example.com",
			"port":     int64(8080),
			"tls":      true,
		},
		Params: map[string]any{
			"amount": int64(50000),
			"n":      float64(3.14),
			"active": false,
		},
		Vars: map[string]any{
			"token": "abc123",
		},
		OSGet: func(name string) (string, bool) {
			if name == "HOME" {
				return "/root", true
			}
			return "", false
		},
		EnvName: "staging",
	}
}

func TestResolve_StringInterpolation(t *testing.T) {
	got, err := Resolve("hello ${vars.token}!", mkCtx())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got != "hello abc123!" {
		t.Errorf("got %q", got)
	}
}

func TestResolve_TypedNumberPassthrough(t *testing.T) {
	// A single token with a number stays a number.
	got, err := Resolve("${params.amount}", mkCtx())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if v, ok := got.(int64); !ok || v != 50000 {
		t.Errorf("got %#v, want int64(50000)", got)
	}
}

func TestResolve_TypedBoolPassthrough(t *testing.T) {
	got, err := Resolve("${global.tls}", mkCtx())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if v, ok := got.(bool); !ok || v != true {
		t.Errorf("got %#v, want bool(true)", got)
	}
}

func TestResolve_NumberInMixedStringGetsStringified(t *testing.T) {
	// Same number but embedded → the whole thing is a string, and the
	// number renders without a decimal.
	got, err := Resolve("pay-${params.amount}", mkCtx())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got != "pay-50000" {
		t.Errorf("got %q", got)
	}
}

func TestResolve_EscapeLiteralDollarBrace(t *testing.T) {
	got, err := Resolve("$${vars.token} keeps the token literal", mkCtx())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	// `$${` → `${`, then `vars.token}` is plain text.
	if got != "${vars.token} keeps the token literal" {
		t.Errorf("got %q", got)
	}
}

func TestResolve_EscapeThenRealToken(t *testing.T) {
	got, err := Resolve("$${a} vs ${vars.token}", mkCtx())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got != "${a} vs abc123" {
		t.Errorf("got %q", got)
	}
}

func TestResolve_UnknownKey(t *testing.T) {
	_, err := Resolve("${global.missing}", mkCtx())
	if err == nil {
		t.Fatal("expected error")
	}
	var ue *UnresolvedError
	if !errors.As(err, &ue) {
		t.Fatalf("want *UnresolvedError, got %T (%v)", err, err)
	}
	if ue.Namespace != "global" || ue.Key != "missing" {
		t.Errorf("wrong ref: %+v", ue)
	}
}

func TestResolve_MalformedUnclosed(t *testing.T) {
	_, err := Resolve("${vars.token", mkCtx())
	if err == nil {
		t.Fatal("expected error")
	}
	var se *SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("want *SyntaxError, got %T", err)
	}
	if se.Pos != 0 {
		t.Errorf("want pos 0, got %d", se.Pos)
	}
}

func TestResolve_MalformedNoNamespace(t *testing.T) {
	_, err := Resolve("${token}", mkCtx())
	if err == nil {
		t.Fatal("expected error")
	}
	var se *SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("want *SyntaxError, got %T", err)
	}
}

func TestResolve_MalformedUnknownNamespace(t *testing.T) {
	_, err := Resolve("${weird.token}", mkCtx())
	if err == nil {
		t.Fatal("expected error")
	}
	var se *SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("want *SyntaxError, got %T", err)
	}
}

func TestResolve_EnvName(t *testing.T) {
	got, err := Resolve("--env ${env.name}", mkCtx())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got != "--env staging" {
		t.Errorf("got %q", got)
	}
}

func TestResolve_EnvOnlyName(t *testing.T) {
	_, err := Resolve("${env.other}", mkCtx())
	if err == nil {
		t.Fatal("expected error for env.other")
	}
	var se *SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("want *SyntaxError, got %T", err)
	}
}

func TestResolve_OS_Present(t *testing.T) {
	got, err := Resolve("${os.HOME}", mkCtx())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got != "/root" {
		t.Errorf("got %q", got)
	}
}

func TestResolve_OS_Missing(t *testing.T) {
	_, err := Resolve("${os.NOT_SET}", mkCtx())
	var ue *UnresolvedError
	if !errors.As(err, &ue) {
		t.Fatalf("want *UnresolvedError, got %T", err)
	}
}

func TestResolve_MultipleTokens(t *testing.T) {
	got, err := Resolve("${global.base_url}/orders/${vars.token}", mkCtx())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got != "https://api.example.com/orders/abc123" {
		t.Errorf("got %q", got)
	}
}

func TestResolve_NoTokens(t *testing.T) {
	got, err := Resolve("plain text", mkCtx())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got != "plain text" {
		t.Errorf("got %q", got)
	}
}

func TestResolveString_TypedValuesStringified(t *testing.T) {
	got, err := ResolveString("${params.amount}", mkCtx())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got != "50000" {
		t.Errorf("got %q", got)
	}
}

func TestResolveString_BoolStringified(t *testing.T) {
	got, err := ResolveString("${params.active}", mkCtx())
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got != "false" {
		t.Errorf("got %q", got)
	}
}

func TestExtractRefs(t *testing.T) {
	refs, err := ExtractRefs("${global.base_url}/x/${vars.y} plain")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if len(refs) != 2 {
		t.Fatalf("got %d refs, want 2: %+v", len(refs), refs)
	}
	if refs[0].Namespace != "global" || refs[0].Key != "base_url" {
		t.Errorf("ref0: %+v", refs[0])
	}
	if refs[1].Namespace != "vars" || refs[1].Key != "y" {
		t.Errorf("ref1: %+v", refs[1])
	}
}
