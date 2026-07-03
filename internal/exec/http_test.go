package exec

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alphanusa/uatron/internal/model"
	"github.com/alphanusa/uatron/internal/templating"
)

func TestRunHTTP_Simple(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "pong")
	}))
	defer srv.Close()

	spec := &model.HTTPSpec{Method: "GET", URL: srv.URL + "/"}
	res, rerr := RunHTTP(context.Background(), spec, templating.Context{}, 5*time.Second)
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if res.Status != 200 {
		t.Errorf("status=%d", res.Status)
	}
	if res.Body != "pong" {
		t.Errorf("body=%q", res.Body)
	}
	if res.JSON != nil {
		t.Errorf("json=%v, want nil for text/plain", res.JSON)
	}
	if res.DurationMs < 0 {
		t.Errorf("duration_ms=%d", res.DurationMs)
	}
}

func TestRunHTTP_URLInterpolated(t *testing.T) {
	var seenPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		w.WriteHeader(200)
	}))
	defer srv.Close()

	tctx := templating.Context{
		Vars: map[string]any{"id": "abc123"},
	}
	spec := &model.HTTPSpec{Method: "GET", URL: srv.URL + "/orders/${vars.id}"}
	_, rerr := RunHTTP(context.Background(), spec, tctx, 5*time.Second)
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if seenPath != "/orders/abc123" {
		t.Errorf("server saw %q", seenPath)
	}
}

func TestRunHTTP_HeadersInterpolated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer tok-42" {
			w.WriteHeader(400)
			_, _ = io.WriteString(w, "wrong auth: "+got)
			return
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()

	tctx := templating.Context{Vars: map[string]any{"token": "tok-42"}}
	spec := &model.HTTPSpec{
		Method:  "GET",
		URL:     srv.URL,
		Headers: map[string]string{"Authorization": "Bearer ${vars.token}"},
	}
	res, rerr := RunHTTP(context.Background(), spec, tctx, 5*time.Second)
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if res.Status != 200 {
		t.Errorf("status=%d body=%q", res.Status, res.Body)
	}
}

func TestRunHTTP_JSONBodyKeepsNumberType(t *testing.T) {
	var seenBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&seenBody)
		w.WriteHeader(201)
	}))
	defer srv.Close()

	tctx := templating.Context{
		Params: map[string]any{"amount": int64(50000)},
		Vars:   map[string]any{"pid": "prod-1"},
	}
	spec := &model.HTTPSpec{
		Method: "POST",
		URL:    srv.URL,
		Body: map[string]any{
			// String tokens: whole-token typed passthrough should give
			// a JSON number, not a JSON string.
			"amount":     "${params.amount}",
			"product_id": "${vars.pid}",
			// Nested map + array to exercise the walker.
			"meta": map[string]any{
				"tags": []any{"a", "${vars.pid}"},
			},
		},
	}
	_, rerr := RunHTTP(context.Background(), spec, tctx, 5*time.Second)
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	// JSON round-trip through map[string]any renders numbers as float64.
	if v, ok := seenBody["amount"].(float64); !ok || v != 50000 {
		t.Errorf("amount=%#v, want float64(50000)", seenBody["amount"])
	}
	if v, ok := seenBody["product_id"].(string); !ok || v != "prod-1" {
		t.Errorf("product_id=%#v", seenBody["product_id"])
	}
	meta, _ := seenBody["meta"].(map[string]any)
	tags, _ := meta["tags"].([]any)
	if len(tags) != 2 || tags[0] != "a" || tags[1] != "prod-1" {
		t.Errorf("meta.tags=%#v", tags)
	}
}

func TestRunHTTP_JSONResponseParsed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = io.WriteString(w, `{"ok":true,"id":42}`)
	}))
	defer srv.Close()

	spec := &model.HTTPSpec{Method: "GET", URL: srv.URL}
	res, rerr := RunHTTP(context.Background(), spec, templating.Context{}, 5*time.Second)
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	m, ok := res.JSON.(map[string]any)
	if !ok {
		t.Fatalf("JSON=%#v", res.JSON)
	}
	if m["ok"] != true {
		t.Errorf("ok=%v", m["ok"])
	}
	if id, _ := m["id"].(float64); id != 42 {
		t.Errorf("id=%v", m["id"])
	}
}

func TestRunHTTP_JSONVendorContentTypeParsed(t *testing.T) {
	// application/vnd.api+json should still parse.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/vnd.api+json")
		_, _ = io.WriteString(w, `{"data":"x"}`)
	}))
	defer srv.Close()

	res, rerr := RunHTTP(context.Background(), &model.HTTPSpec{Method: "GET", URL: srv.URL}, templating.Context{}, 5*time.Second)
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if _, ok := res.JSON.(map[string]any); !ok {
		t.Errorf("expected JSON parsed, got %#v", res.JSON)
	}
}

func TestRunHTTP_JSONFieldNilOnPlainText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "hi")
	}))
	defer srv.Close()

	res, rerr := RunHTTP(context.Background(), &model.HTTPSpec{Method: "GET", URL: srv.URL}, templating.Context{}, 5*time.Second)
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if res.JSON != nil {
		t.Errorf("json=%#v, want nil", res.JSON)
	}
	if res.Body != "hi" {
		t.Errorf("body=%q", res.Body)
	}
}

func TestRunHTTP_Non2xxStillReturnsResult(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = io.WriteString(w, "boom")
	}))
	defer srv.Close()

	res, rerr := RunHTTP(context.Background(), &model.HTTPSpec{Method: "GET", URL: srv.URL}, templating.Context{}, 5*time.Second)
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if res.Status != 500 {
		t.Errorf("status=%d", res.Status)
	}
	if !strings.Contains(res.Body, "boom") {
		t.Errorf("body=%q", res.Body)
	}
}

func TestRunHTTP_TimeoutHonored(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		w.WriteHeader(200)
	}))
	defer srv.Close()

	start := time.Now()
	_, rerr := RunHTTP(context.Background(), &model.HTTPSpec{Method: "GET", URL: srv.URL}, templating.Context{}, 100*time.Millisecond)
	elapsed := time.Since(start)
	if rerr == nil {
		t.Fatal("expected timeout RunError, got nil")
	}
	if rerr.Stage != "wait" {
		t.Errorf("stage=%q, want wait", rerr.Stage)
	}
	if elapsed > 400*time.Millisecond {
		t.Errorf("timeout took %v, want <=400ms", elapsed)
	}
}

func TestRunHTTP_UnreachableHost(t *testing.T) {
	// Reserved TEST-NET-1 address that won't respond and (via short
	// context timeout) can't route — matches "network" stage.
	spec := &model.HTTPSpec{Method: "GET", URL: "http://192.0.2.1:1/"}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, rerr := RunHTTP(ctx, spec, templating.Context{}, 300*time.Millisecond)
	if rerr == nil {
		t.Fatal("expected RunError")
	}
	if rerr.Stage != "network" && rerr.Stage != "wait" {
		t.Errorf("stage=%q, want network or wait", rerr.Stage)
	}
}

func TestRunHTTP_TemplateErrorInURL(t *testing.T) {
	spec := &model.HTTPSpec{Method: "GET", URL: "http://x/${vars.missing}"}
	_, rerr := RunHTTP(context.Background(), spec, templating.Context{}, time.Second)
	if rerr == nil {
		t.Fatal("expected RunError")
	}
	if rerr.Stage != "template" {
		t.Errorf("stage=%q, want template", rerr.Stage)
	}
	if !strings.Contains(rerr.Reason, "http.url") {
		t.Errorf("reason lacks path: %q", rerr.Reason)
	}
}

func TestRunHTTP_DefaultMethodIsGET(t *testing.T) {
	var seenMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenMethod = r.Method
		w.WriteHeader(200)
	}))
	defer srv.Close()

	spec := &model.HTTPSpec{Method: "", URL: srv.URL}
	_, rerr := RunHTTP(context.Background(), spec, templating.Context{}, time.Second)
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if seenMethod != http.MethodGet {
		t.Errorf("method=%q, want GET", seenMethod)
	}
}

func TestRunHTTP_ContentTypeDefaultOnJSONBody(t *testing.T) {
	// When body is present and user didn't set Content-Type, expect
	// application/json to be sent.
	var seenCT string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenCT = r.Header.Get("Content-Type")
		w.WriteHeader(200)
	}))
	defer srv.Close()

	spec := &model.HTTPSpec{
		Method: "POST",
		URL:    srv.URL,
		Body:   map[string]any{"k": "v"},
	}
	_, rerr := RunHTTP(context.Background(), spec, templating.Context{}, time.Second)
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if seenCT != "application/json" {
		t.Errorf("content-type=%q", seenCT)
	}
}
