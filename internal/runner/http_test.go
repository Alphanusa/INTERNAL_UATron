package runner

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"uatron/internal/uatspec"
)

func TestRunHTTP_JSONBody(t *testing.T) {
	var gotBody map[string]any
	var gotCT string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("X-Test", "yes")
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"id":"PAY-1"}`))
	}))
	defer srv.Close()

	res := RunHTTP(context.Background(), uatspec.HTTPSpec{
		Method: "POST",
		URL:    srv.URL + "/payments",
		Body:   map[string]any{"amount": 50000},
	}, 5*time.Second)

	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}
	if res.Status != 201 {
		t.Errorf("status = %d, want 201", res.Status)
	}
	if res.Headers["X-Test"] != "yes" {
		t.Errorf("X-Test header missing: %+v", res.Headers)
	}
	if !strings.Contains(res.Body, "PAY-1") {
		t.Errorf("body missing PAY-1: %q", res.Body)
	}
	if gotCT != "application/json" {
		t.Errorf("server saw Content-Type = %q, want application/json", gotCT)
	}
	if amt, _ := gotBody["amount"].(float64); amt != 50000 {
		t.Errorf("server saw amount = %v, want 50000", gotBody["amount"])
	}
}

func TestRunHTTP_ExplicitHeaderNotOverwritten(t *testing.T) {
	var gotCT string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		w.WriteHeader(200)
	}))
	defer srv.Close()
	RunHTTP(context.Background(), uatspec.HTTPSpec{
		Method:  "POST",
		URL:     srv.URL,
		Headers: map[string]string{"Content-Type": "text/plain"},
		Body:    map[string]any{"x": 1},
	}, 5*time.Second)
	if gotCT != "text/plain" {
		t.Errorf("Content-Type was overwritten: got %q, want text/plain", gotCT)
	}
}

func TestRunHTTP_NetworkError(t *testing.T) {
	res := RunHTTP(context.Background(), uatspec.HTTPSpec{
		Method: "GET",
		URL:    "http://127.0.0.1:1", // nothing listening
	}, 500*time.Millisecond)
	if res.Error == "" {
		t.Error("expected error, got none")
	}
	if res.Status != 0 {
		t.Errorf("status = %d on network error, want 0", res.Status)
	}
}

func TestRunHTTP_DefaultsToGET(t *testing.T) {
	var gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
	}))
	defer srv.Close()
	RunHTTP(context.Background(), uatspec.HTTPSpec{URL: srv.URL}, time.Second)
	if gotMethod != "GET" {
		t.Errorf("method = %q, want GET (blank should default)", gotMethod)
	}
}
