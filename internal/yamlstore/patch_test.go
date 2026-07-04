package yamlstore

import (
	"strings"
	"testing"
)

const patchFixture = `version: "1"
name: "surveilance"
config:
  http:
    timeout: 30s
  global:
    base_url:
      type: text
      default: "https://old.example"
chains:
  - name: "Auth"
    # tests di chain ini adalah alur login
    tests:
      - id: TC-A01
        name: "Login"
        mode: http
        # baseline URL ke endpoint login
        http:
          method: POST
          url: "${global.base_url}/v1/auth/login"
          headers:
            Content-Type: "application/json"
          body:
            Email: "${global.admin_email}"
`

func TestSetPath_ReplacesScalar_PreservesLineComment(t *testing.T) {
	doc, err := Parse([]byte(patchFixture), "fixture.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := doc.SetPath("$.chains[0].tests[0].http.url", "${global.base_url}/v2/login"); err != nil {
		t.Fatalf("SetPath: %v", err)
	}
	out := string(doc.Source())
	if !strings.Contains(out, "/v2/login") {
		t.Errorf("URL not replaced:\n%s", out)
	}
	// The line comment above http: — "# baseline URL ke endpoint
	// login" — must survive a nested-scalar replace.
	if !strings.Contains(out, "# baseline URL ke endpoint login") {
		t.Errorf("baseline-URL comment dropped:\n%s", out)
	}
	// Sibling comment on the tests list header must also survive.
	if !strings.Contains(out, "# tests di chain ini adalah alur login") {
		t.Errorf("tests-list comment dropped:\n%s", out)
	}
	if !doc.IsDirty() {
		t.Errorf("SetPath didn't mark dirty")
	}
}

func TestSetPath_MutatesModel_AfterRefresh(t *testing.T) {
	doc, err := Parse([]byte(patchFixture), "fixture.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := doc.SetPath("$.chains[0].tests[0].name", "Login edited"); err != nil {
		t.Fatalf("SetPath: %v", err)
	}
	if err := doc.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	got := doc.Model().Chains[0].Tests[0].Name
	if got != "Login edited" {
		t.Errorf("model.Test.Name = %q, want %q", got, "Login edited")
	}
}

func TestSetPath_ReplacesMap(t *testing.T) {
	doc, err := Parse([]byte(patchFixture), "fixture.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	newHeaders := map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer ${vars.access_token}",
	}
	if err := doc.SetPath("$.chains[0].tests[0].http.headers", newHeaders); err != nil {
		t.Fatalf("SetPath: %v", err)
	}
	out := string(doc.Source())
	if !strings.Contains(out, "Authorization") {
		t.Errorf("headers not replaced:\n%s", out)
	}
	// The baseline-URL line comment must survive a *sibling* map
	// replace (they share the http parent).
	if !strings.Contains(out, "# baseline URL ke endpoint login") {
		t.Errorf("nearby comment dropped when replacing sibling map:\n%s", out)
	}
}

func TestSetPath_UnknownPath(t *testing.T) {
	doc, _ := Parse([]byte(patchFixture), "fixture.yml")
	err := doc.SetPath("$.chains[0].tests[999].http.url", "nope")
	if err == nil {
		t.Fatal("expected error on unknown index")
	}
}

func TestSetPath_ReplacesMode(t *testing.T) {
	doc, _ := Parse([]byte(patchFixture), "fixture.yml")
	if err := doc.SetPath("$.chains[0].tests[0].mode", "command"); err != nil {
		t.Fatalf("SetPath mode: %v", err)
	}
	if err := doc.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if doc.Model().Chains[0].Tests[0].Mode != "command" {
		t.Errorf("mode not switched: %+v", doc.Model().Chains[0].Tests[0].Mode)
	}
}
