package script

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func run(t *testing.T, source string, sctx *Context) *Result {
	t.Helper()
	res := Run(context.Background(), source, sctx)
	if res == nil {
		t.Fatal("Run returned nil result")
	}
	return res
}

// --- pre_script style tests ------------------------------------------

func TestPreScript_WritesVars(t *testing.T) {
	res := run(t, `vars.x = 42;`, &Context{Vars: map[string]any{}})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if v, ok := res.VarsAfter["x"].(int64); !ok || v != 42 {
		t.Errorf("vars.x = %#v", res.VarsAfter["x"])
	}
}

func TestPreScript_ReadsParams(t *testing.T) {
	res := run(t, `vars.n = params.amount * 2;`, &Context{
		Vars:   map[string]any{},
		Params: map[string]any{"amount": int64(3)},
	})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if v, ok := res.VarsAfter["n"].(int64); !ok || v != 6 {
		t.Errorf("vars.n = %#v", res.VarsAfter["n"])
	}
}

func TestPreScript_ReadsGlobal(t *testing.T) {
	res := run(t, `vars.u = global.url + '/x';`, &Context{
		Vars:   map[string]any{},
		Global: map[string]any{"url": "https://a.example"},
	})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if v, ok := res.VarsAfter["u"].(string); !ok || v != "https://a.example/x" {
		t.Errorf("vars.u = %#v", res.VarsAfter["u"])
	}
}

func TestPreScript_ReadsOS(t *testing.T) {
	res := run(t, `vars.h = os.HOME;`, &Context{
		Vars: map[string]any{},
		OSGet: func(k string) (string, bool) {
			if k == "HOME" {
				return "/root", true
			}
			return "", false
		},
	})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if v, ok := res.VarsAfter["h"].(string); !ok || v != "/root" {
		t.Errorf("vars.h = %#v", res.VarsAfter["h"])
	}
}

func TestPreScript_OSNotEnumerable(t *testing.T) {
	// Object.keys(os) must be empty so a rogue script can't enumerate
	// the whole environment.
	res := run(t, `vars.n = Object.keys(os).length;`, &Context{
		Vars: map[string]any{},
		OSGet: func(k string) (string, bool) {
			return "leak", true
		},
	})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if v, ok := res.VarsAfter["n"].(int64); !ok || v != 0 {
		t.Errorf("Object.keys(os).length = %#v, want 0", res.VarsAfter["n"])
	}
}

func TestPreScript_ParamsFrozen(t *testing.T) {
	// Under strict mode ("use strict"), writing a frozen property throws
	// TypeError. Under sloppy mode it's silently ignored. Either way,
	// params.x must remain 1 after the script.
	src := `"use strict"; try { params.x = 999; vars.ok = false; } catch (e) { vars.ok = true; }`
	res := run(t, src, &Context{
		Vars:   map[string]any{},
		Params: map[string]any{"x": int64(1)},
	})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if res.VarsAfter["ok"] != true {
		t.Errorf("expected strict-mode throw on params write; ok=%#v", res.VarsAfter["ok"])
	}
}

func TestPreScript_DateNowAvailable(t *testing.T) {
	res := run(t, `vars.now = Date.now();`, &Context{Vars: map[string]any{}})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if v, ok := res.VarsAfter["now"].(int64); !ok || v <= 0 {
		t.Errorf("Date.now() = %#v", res.VarsAfter["now"])
	}
}

// --- post_script style tests -----------------------------------------

func TestPostScriptHTTP_ReadsResponse(t *testing.T) {
	res := run(t, `vars.token = response.json.token;`, &Context{
		Vars: map[string]any{},
		Response: &HTTPBinding{
			Status: 200,
			JSON:   map[string]any{"token": "abc123"},
		},
	})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if v, _ := res.VarsAfter["token"].(string); v != "abc123" {
		t.Errorf("vars.token = %#v", res.VarsAfter["token"])
	}
}

func TestPostScriptHTTP_ReadsHeaders(t *testing.T) {
	res := run(t, `vars.ct = response.headers['Content-Type'][0];`, &Context{
		Vars: map[string]any{},
		Response: &HTTPBinding{
			Status:  200,
			Headers: map[string][]string{"Content-Type": {"application/json"}},
		},
	})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if v, _ := res.VarsAfter["ct"].(string); v != "application/json" {
		t.Errorf("vars.ct = %#v", res.VarsAfter["ct"])
	}
}

func TestPostScriptCommand_ReadsResult(t *testing.T) {
	res := run(t, `vars.pid = result.stdout.trim();`, &Context{
		Vars: map[string]any{},
		Result: &CommandBinding{
			ExitCode: 0,
			Stdout:   "prod-42\n",
		},
	})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if v, _ := res.VarsAfter["pid"].(string); v != "prod-42" {
		t.Errorf("vars.pid = %#v", res.VarsAfter["pid"])
	}
}

func TestPostScriptCommand_ReadsExitCode(t *testing.T) {
	res := run(t, `vars.code = result.exit_code;`, &Context{
		Vars:   map[string]any{},
		Result: &CommandBinding{ExitCode: 3},
	})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if v, ok := res.VarsAfter["code"].(int64); !ok || v != 3 {
		t.Errorf("vars.code = %#v", res.VarsAfter["code"])
	}
}

// --- console -----------------------------------------------------------

func TestConsoleLog_Captured(t *testing.T) {
	res := run(t, `console.log('hello', 42, true);`, &Context{Vars: map[string]any{}})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if len(res.LogLines) != 1 || res.LogLines[0] != "hello 42 true" {
		t.Errorf("LogLines=%#v", res.LogLines)
	}
}

func TestConsoleWarn_Prefixed(t *testing.T) {
	res := run(t, `console.warn('careful');`, &Context{Vars: map[string]any{}})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if len(res.LogLines) != 1 || res.LogLines[0] != "[warn] careful" {
		t.Errorf("LogLines=%#v", res.LogLines)
	}
}

// --- timeout & throw --------------------------------------------------

func TestInfiniteLoop_Interrupted(t *testing.T) {
	start := time.Now()
	res := run(t, `while(true){}`, &Context{
		Vars:    map[string]any{},
		Timeout: 200 * time.Millisecond,
	})
	elapsed := time.Since(start)
	if !errors.Is(res.Err, ErrScriptTimeout) {
		t.Fatalf("Err=%v, want ErrScriptTimeout", res.Err)
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("interrupt took %v, want <=500ms", elapsed)
	}
}

func TestScriptThrow_ReturnsThrew(t *testing.T) {
	res := run(t, `throw new Error('boom');`, &Context{Vars: map[string]any{}})
	if !res.Threw {
		t.Fatal("Threw should be true")
	}
	if res.Err == nil || !strings.Contains(res.Err.Error(), "boom") {
		t.Errorf("Err=%v, want message containing 'boom'", res.Err)
	}
}

func TestScriptSyntaxError_Returned(t *testing.T) {
	res := run(t, `vars.x =`, &Context{Vars: map[string]any{}})
	if res.Err == nil {
		t.Fatal("expected parse error")
	}
	if res.Threw {
		t.Error("Threw should be false for parse error")
	}
}

// --- sandbox ---------------------------------------------------------

func TestNoFS(t *testing.T) {
	res := run(t, `vars.hasReq = (typeof require);`, &Context{Vars: map[string]any{}})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if v, _ := res.VarsAfter["hasReq"].(string); v != "undefined" {
		t.Errorf("typeof require = %#v, want undefined", res.VarsAfter["hasReq"])
	}
}

func TestNoNetwork(t *testing.T) {
	res := run(t, `vars.hasFetch = (typeof fetch); vars.hasXHR = (typeof XMLHttpRequest);`,
		&Context{Vars: map[string]any{}})
	if res.Err != nil {
		t.Fatalf("Err: %v", res.Err)
	}
	if v, _ := res.VarsAfter["hasFetch"].(string); v != "undefined" {
		t.Errorf("typeof fetch = %#v", res.VarsAfter["hasFetch"])
	}
	if v, _ := res.VarsAfter["hasXHR"].(string); v != "undefined" {
		t.Errorf("typeof XMLHttpRequest = %#v", res.VarsAfter["hasXHR"])
	}
}

func TestParentContextCancel_Interrupts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	res := Run(ctx, `while(true){}`, &Context{
		Vars:    map[string]any{},
		Timeout: 5 * time.Second,
	})
	elapsed := time.Since(start)
	if !errors.Is(res.Err, ErrScriptCanceled) {
		t.Errorf("Err=%v, want ErrScriptCanceled", res.Err)
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("cancel took %v, want <=500ms", elapsed)
	}
}
