package export

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/alphanusa/uatron/internal/model"
)

func makeCfg() *model.Config {
	return &model.Config{
		Version: "1",
		Name:    "Surveilance API UAT",
		Config: model.ConfigBlock{
			Global: map[string]model.Input{
				"base_url": {
					Type: "text", Default: "https://api.example",
					Description: "Base URL",
				},
				"admin_password": {
					Type: "password", Default: "", Sensitive: true,
					Description: "Password admin",
				},
			},
		},
		Chains: []model.Chain{
			{
				Name: "Auth",
				Tests: []model.Test{
					{
						ID: "TC-A01", Name: "Login", Mode: "http",
						Expected: "200 OK",
						HTTP:     &model.HTTPSpec{Method: "POST", URL: "${global.base_url}/login"},
					},
					{
						ID: "TC-A02", Name: "Me", Mode: "http",
						Expected: "profile",
						HTTP:     &model.HTTPSpec{Method: "GET", URL: "${global.base_url}/me"},
					},
				},
			},
		},
	}
}

func TestRender_ContainsAllTests(t *testing.T) {
	cfg := makeCfg()
	html, err := Render(cfg, "default", nil, nil, nil, false)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	for _, want := range []string{"TC-A01", "TC-A02", "Login", "Me", "Auth", "Surveilance API UAT"} {
		if !strings.Contains(html, want) {
			t.Errorf("output missing %q", want)
		}
	}
}

func TestRender_RedactSensitive(t *testing.T) {
	cfg := makeCfg()
	envGlobals := map[string]any{
		"base_url":       "https://prod.example",
		"admin_password": "super-secret-123",
	}
	html, err := Render(cfg, "prod", envGlobals, nil, nil, true)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(html, "super-secret-123") {
		t.Errorf("redact=true but plaintext password leaked")
	}
	if !strings.Contains(html, redactedMark) {
		t.Errorf("redact bullet mark missing")
	}
	if !strings.Contains(html, "sensitive values redacted") {
		t.Errorf("redact banner missing")
	}
	// Non-sensitive value must still appear.
	if !strings.Contains(html, "https://prod.example") {
		t.Errorf("non-sensitive base_url dropped")
	}
}

func TestRender_NoRedact_ShowsPlaintext(t *testing.T) {
	cfg := makeCfg()
	envGlobals := map[string]any{
		"admin_password": "super-secret-123",
	}
	html, err := Render(cfg, "prod", envGlobals, nil, nil, false)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(html, "super-secret-123") {
		t.Errorf("redact=false but plaintext missing")
	}
	if strings.Contains(html, "sensitive values redacted") {
		t.Errorf("redact banner shown when redact=false")
	}
}

func TestRender_VerdictColumns(t *testing.T) {
	cfg := makeCfg()
	verdicts := map[int]map[int]VerdictEntry{
		0: {
			0: {Value: "pass", Note: "OK response"},
			1: {Value: "failed", Note: "500 error"},
		},
	}
	html, err := Render(cfg, "default", nil, verdicts, nil, false)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	for _, want := range []string{"✓ Pass", "✗ Failed", "OK response", "500 error"} {
		if !strings.Contains(html, want) {
			t.Errorf("verdict output missing %q", want)
		}
	}
}

func TestRender_Summary(t *testing.T) {
	cfg := &model.Config{
		Name: "Sum test",
		Chains: []model.Chain{{
			Name: "c",
			Tests: []model.Test{
				{ID: "A", Mode: "command"},
				{ID: "B", Mode: "command"},
				{ID: "C", Mode: "command"},
				{ID: "D", Mode: "command"},
			},
		}},
	}
	verdicts := map[int]map[int]VerdictEntry{
		0: {
			0: {Value: "pass"},
			1: {Value: "pass"},
			2: {Value: "failed"},
			// index 3 = unjudged
		},
	}
	html, err := Render(cfg, "default", nil, verdicts, nil, false)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	for _, want := range []string{"Total: 4", "Pass: 2", "Failed: 1", "Skip: 0", "Unjudged: 1"} {
		if !strings.Contains(html, want) {
			t.Errorf("summary missing %q", want)
		}
	}
}

func TestRender_DurationFromReportBlob(t *testing.T) {
	cfg := &model.Config{
		Name: "d",
		Chains: []model.Chain{{
			Name: "c",
			Tests: []model.Test{
				{ID: "A", Mode: "command"},
			},
		}},
	}
	blob := json.RawMessage(`{"duration_ms":142}`)
	reports := map[int]map[int]json.RawMessage{0: {0: blob}}
	html, err := Render(cfg, "default", nil, nil, reports, false)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(html, "142ms") {
		t.Errorf("duration column missing 142ms")
	}
}

// Bonus: ExportedAt uses current time — smoke check formatting.
func TestRender_ExportedAtFormatted(t *testing.T) {
	cfg := makeCfg()
	html, err := Render(cfg, "default", nil, nil, nil, false)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(html, time.Now().UTC().Format("2006-01-02")) {
		t.Errorf("exported-at date missing from output")
	}
}
