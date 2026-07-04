package engine

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alphanusa/uatron/internal/model"
)

// buildHTTPServer stands up a tiny HTTP server that returns tokens for
// tests to consume. Handlers per path so a fixture chain can request
// login-then-profile in sequence.
func buildHTTPServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"token": "TKN-" + body["user"].(string),
			"user":  body["user"],
		})
	})
	mux.HandleFunc("/me", func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"auth": auth,
			"role": "admin",
		})
	})
	return httptest.NewServer(mux)
}

func skipWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX-only test (/bin/echo)")
	}
}

// twoChainHTTP builds a Config with:
//   - chain 0: TC-1 login (sets vars.token) → TC-2 GET /me using that token.
//   - chain 1: single test that reads vars.token — must find it empty
//     to prove isolation.
func twoChainHTTP(baseURL string) *model.Config {
	return &model.Config{
		Version: "1",
		Name:    "engine fixture",
		Config: model.ConfigBlock{
			Global: map[string]model.Input{
				"base_url": {Type: "text", Default: baseURL},
				"user":     {Type: "text", Default: "admin"},
			},
		},
		Chains: []model.Chain{
			{
				Name: "auth",
				Tests: []model.Test{
					{
						ID: "TC-1", Name: "login", Mode: "http",
						HTTP: &model.HTTPSpec{
							Method: "POST",
							URL:    "${global.base_url}/login",
							Body:   map[string]any{"user": "${global.user}"},
						},
						PostScript: `vars.token = response.json.token;`,
					},
					{
						ID: "TC-2", Name: "me", Mode: "http",
						HTTP: &model.HTTPSpec{
							Method:  "GET",
							URL:     "${global.base_url}/me",
							Headers: map[string]string{"Authorization": "Bearer ${vars.token}"},
						},
					},
				},
			},
			{
				Name: "isolated",
				Tests: []model.Test{
					{
						ID: "TC-3", Name: "peek", Mode: "command",
						Command: &model.CommandSpec{
							Exec: "/bin/sh",
							Args: []string{"-c", `printf "seen=%s" "$TOKEN"`},
							Env:  map[string]string{"TOKEN": "${vars.token}"},
						},
					},
				},
			},
		},
	}
}

// ---------------------------------------------------------------------

func TestRunChain_VarsFlowWithinChain(t *testing.T) {
	skipWindows(t)
	srv := buildHTTPServer(t)
	defer srv.Close()

	e := New(twoChainHTTP(srv.URL), Options{EnvName: "test"})
	report := e.RunChain(context.Background(), 0)

	if len(report.Tests) != 2 {
		t.Fatalf("got %d tests, want 2", len(report.Tests))
	}
	// TC-1 login succeeded and post_script wrote vars.token.
	tc1 := report.Tests[0]
	if tc1.ExecError != nil {
		t.Fatalf("TC-1 exec error: %v", tc1.ExecError)
	}
	if v, _ := tc1.VarsAfter["token"].(string); v != "TKN-admin" {
		t.Errorf("TC-1 vars.token = %#v", tc1.VarsAfter["token"])
	}
	// TC-2 used ${vars.token} in Authorization header.
	tc2 := report.Tests[1]
	if tc2.ExecError != nil {
		t.Fatalf("TC-2 exec error: %v", tc2.ExecError)
	}
	if tc2.HTTP == nil {
		t.Fatal("TC-2 HTTP nil")
	}
	// Server echoes Authorization; response.json.auth must contain the token.
	body := tc2.HTTP.JSON.(map[string]any)
	if auth, _ := body["auth"].(string); !strings.Contains(auth, "TKN-admin") {
		t.Errorf("TC-2 saw Auth %q, want to contain TKN-admin", auth)
	}
}

func TestRunAll_ChainIsolation(t *testing.T) {
	skipWindows(t)
	srv := buildHTTPServer(t)
	defer srv.Close()

	e := New(twoChainHTTP(srv.URL), Options{EnvName: "test"})
	rep := e.RunAll(context.Background())

	if len(rep.Chains) != 2 {
		t.Fatalf("got %d chains, want 2", len(rep.Chains))
	}
	// Chain 0 succeeds and vars.token holds "TKN-admin" after.
	if v, _ := rep.Chains[0].VarsAfter["token"].(string); v != "TKN-admin" {
		t.Errorf("chain 0 vars.token = %#v", rep.Chains[0].VarsAfter["token"])
	}
	// Chain 1's TC-3 references ${vars.token} in an env var. Because
	// chain isolation gives chain 1 its own empty vars map, the
	// interpolation must fail with an "unresolved" template error —
	// exactly the signal that vars didn't cross chain boundaries.
	tc3 := rep.Chains[1].Tests[0]
	if tc3.ExecError == nil {
		t.Fatalf("TC-3 should have failed template — chain 1 leaked vars from chain 0")
	}
	if tc3.ExecError.Stage != "template" {
		t.Errorf("stage=%q, want template", tc3.ExecError.Stage)
	}
	if !strings.Contains(tc3.ExecError.Reason, "vars.token") {
		t.Errorf("reason=%q, want mention of vars.token", tc3.ExecError.Reason)
	}
	// And chain 1's post-run vars is empty (no leakage).
	if len(rep.Chains[1].VarsAfter) != 0 {
		t.Errorf("chain 1 vars after=%#v, want empty", rep.Chains[1].VarsAfter)
	}
}

func TestRunTest_PersistsVarsAcrossCalls(t *testing.T) {
	skipWindows(t)
	srv := buildHTTPServer(t)
	defer srv.Close()

	e := New(twoChainHTTP(srv.URL), Options{EnvName: "test"})
	// First run TC-1 alone; vars.token should stick around for a
	// subsequent RunTest of TC-2 without resetting the chain.
	r1 := e.RunTest(context.Background(), 0, 0)
	if r1.ExecError != nil {
		t.Fatalf("TC-1: %v", r1.ExecError)
	}
	if v, _ := e.VarsOf(0)["token"].(string); v != "TKN-admin" {
		t.Fatalf("engine vars post TC-1: %#v", e.VarsOf(0))
	}
	// Now run TC-2 — it should see vars.token from the earlier call.
	r2 := e.RunTest(context.Background(), 0, 1)
	if r2.ExecError != nil {
		t.Fatalf("TC-2: %v", r2.ExecError)
	}
	auth, _ := r2.HTTP.JSON.(map[string]any)["auth"].(string)
	if !strings.Contains(auth, "TKN-admin") {
		t.Errorf("TC-2 auth=%q", auth)
	}
}

func TestRunChain_ResetsVars(t *testing.T) {
	skipWindows(t)
	srv := buildHTTPServer(t)
	defer srv.Close()

	e := New(twoChainHTTP(srv.URL), Options{EnvName: "test"})
	e.RunTest(context.Background(), 0, 0) // seeds vars.token
	if _, ok := e.VarsOf(0)["token"]; !ok {
		t.Fatal("vars.token not seeded")
	}
	// Now RunChain(0) must wipe vars before iterating. TC-1 will
	// re-seed, then TC-2 uses it. But we assert the reset via the
	// intermediate state: vars should be empty before test 0 runs.
	// Since we can't easily hook mid-run, verify the report at least
	// has the fresh vars trail (VarsAfter TC-1 shows only token, not
	// leftover keys). Seed a stray key first to make the assertion
	// meaningful.
	e.mu.Lock()
	e.chainVars[0]["stray"] = "should-be-wiped"
	e.mu.Unlock()

	rep := e.RunChain(context.Background(), 0)
	if _, hasStray := rep.Tests[0].VarsAfter["stray"]; hasStray {
		t.Error("RunChain didn't reset vars: stray key survived")
	}
	if _, hasToken := rep.Tests[0].VarsAfter["token"]; !hasToken {
		t.Error("vars.token missing after TC-1 in RunChain")
	}
}

func TestRunFrom_KeepsVars(t *testing.T) {
	skipWindows(t)
	srv := buildHTTPServer(t)
	defer srv.Close()

	e := New(twoChainHTTP(srv.URL), Options{EnvName: "test"})
	// Seed vars.token via TC-1.
	e.RunTest(context.Background(), 0, 0)
	// RunFrom starting at index 1 must NOT reset — vars.token needed by TC-2.
	rep := e.RunFrom(context.Background(), 0, 1)
	if len(rep.Tests) != 1 {
		t.Fatalf("got %d tests, want 1", len(rep.Tests))
	}
	tc2 := rep.Tests[0]
	if tc2.ExecError != nil {
		t.Fatalf("TC-2 exec: %v", tc2.ExecError)
	}
	auth, _ := tc2.HTTP.JSON.(map[string]any)["auth"].(string)
	if !strings.Contains(auth, "TKN-admin") {
		t.Errorf("RunFrom lost vars.token; auth=%q", auth)
	}
}

// ---------------------------------------------------------------------
// Order of phases: pre → interpolate → execute → post.

func TestPhaseOrder_PreThenExecuteThenPost(t *testing.T) {
	skipWindows(t)
	var seenBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&seenBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()

	cfg := &model.Config{
		Version: "1",
		Chains: []model.Chain{{
			Name: "phase",
			Tests: []model.Test{{
				ID: "TC-P", Mode: "http",
				HTTP: &model.HTTPSpec{
					Method: "POST",
					URL:    srv.URL,
					// Body carries a value that pre_script wrote — proves
					// interpolation used the post-pre vars.
					Body: map[string]any{"stamp": "${vars.stamp}"},
				},
				PreScript:  `vars.stamp = "before";`,
				PostScript: `vars.after = response.json.ok;`,
			}},
		}},
	}
	e := New(cfg, Options{})
	rep := e.RunChain(context.Background(), 0)
	if rep.Tests[0].ExecError != nil {
		t.Fatalf("exec: %v", rep.Tests[0].ExecError)
	}
	if seenBody["stamp"] != "before" {
		t.Errorf("body.stamp=%#v — pre_script did not run before interpolation", seenBody["stamp"])
	}
	if rep.Tests[0].VarsAfter["after"] != true {
		t.Errorf("vars.after=%#v — post_script did not run after execute", rep.Tests[0].VarsAfter["after"])
	}
}

// ---------------------------------------------------------------------
// RunAll timing

func TestRunAll_ReturnsBothChains(t *testing.T) {
	skipWindows(t)
	srv := buildHTTPServer(t)
	defer srv.Close()
	e := New(twoChainHTTP(srv.URL), Options{EnvName: "test"})
	start := time.Now()
	rep := e.RunAll(context.Background())
	if time.Since(start) > 5*time.Second {
		t.Fatal("RunAll took too long")
	}
	if len(rep.Chains) != 2 {
		t.Fatalf("chains=%d", len(rep.Chains))
	}
}
