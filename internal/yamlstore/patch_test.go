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

func TestInsertSequenceItem_Append_KeepsComments(t *testing.T) {
	doc, err := Parse([]byte(patchFixture), "fixture.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	// Append a new test to chains[0].tests.
	newTest := map[string]any{
		"id":   "TC-A02",
		"name": "New test",
		"mode": "http",
		"http": map[string]any{"method": "GET", "url": ""},
	}
	if err := doc.InsertSequenceItem("$.chains[0].tests", 1, newTest); err != nil {
		t.Fatalf("InsertSequenceItem: %v", err)
	}
	out := string(doc.Source())
	// The header comment on tests list survives an append.
	if !strings.Contains(out, "# tests di chain ini adalah alur login") {
		t.Errorf("tests-list comment dropped after append:\n%s", out)
	}
	// The baseline-URL comment on the original test survives.
	if !strings.Contains(out, "# baseline URL ke endpoint login") {
		t.Errorf("baseline-URL comment dropped:\n%s", out)
	}
	if !strings.Contains(out, "TC-A02") {
		t.Errorf("new test id missing:\n%s", out)
	}
	// Refresh model to sanity-check hydration.
	if err := doc.Refresh(); err != nil {
		t.Fatalf("Refresh after insert: %v", err)
	}
	tests := doc.Model().Chains[0].Tests
	if len(tests) != 2 {
		t.Fatalf("model tests len=%d, want 2", len(tests))
	}
	if tests[1].ID != "TC-A02" {
		t.Errorf("appended test id=%q", tests[1].ID)
	}
}

func TestInsertSequenceItem_AtMiddle(t *testing.T) {
	// Build a fixture with two tests so we can insert at index 1.
	src := `version: "1"
name: "x"
chains:
  - name: c1
    tests:
      # first
      - id: A
        mode: command
        command:
          exec: /bin/echo
      # second
      - id: B
        mode: command
        command:
          exec: /bin/echo
`
	doc, err := Parse([]byte(src), "fixture.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	newTest := map[string]any{
		"id":   "MID",
		"mode": "command",
		"command": map[string]any{
			"exec": "/bin/echo",
		},
	}
	if err := doc.InsertSequenceItem("$.chains[0].tests", 1, newTest); err != nil {
		t.Fatalf("InsertSequenceItem: %v", err)
	}
	if err := doc.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	ids := []string{}
	for _, t2 := range doc.Model().Chains[0].Tests {
		ids = append(ids, t2.ID)
	}
	if len(ids) != 3 || ids[0] != "A" || ids[1] != "MID" || ids[2] != "B" {
		t.Errorf("insert order = %v, want [A MID B]", ids)
	}
}

func TestRemoveSequenceItem_MiddleItem(t *testing.T) {
	src := `version: "1"
name: "x"
chains:
  - name: c1
    tests:
      # keep-me
      - id: A
        mode: command
        command:
          exec: /bin/echo
      - id: B
        mode: command
        command:
          exec: /bin/echo
      # also-keep
      - id: C
        mode: command
        command:
          exec: /bin/echo
`
	doc, err := Parse([]byte(src), "fixture.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if err := doc.RemoveSequenceItem("$.chains[0].tests", 1); err != nil {
		t.Fatalf("RemoveSequenceItem: %v", err)
	}
	out := string(doc.Source())
	if strings.Contains(out, "id: B") {
		t.Errorf("removed item still present:\n%s", out)
	}
	if !strings.Contains(out, "# keep-me") {
		t.Errorf("neighbor comment (# keep-me) dropped:\n%s", out)
	}
	if !strings.Contains(out, "# also-keep") {
		t.Errorf("neighbor comment (# also-keep) dropped:\n%s", out)
	}
	if err := doc.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if len(doc.Model().Chains[0].Tests) != 2 {
		t.Errorf("post-remove test count = %d, want 2", len(doc.Model().Chains[0].Tests))
	}
}

func TestSetOrInsertMapKey_Insert(t *testing.T) {
	// Test currently mode: http, no `command:` key. Seed a command
	// block via upsert — this is the flow PatchTestMode uses.
	src := `version: "1"
name: "x"
chains:
  - name: c1
    tests:
      # keep this comment above test A
      - id: A
        mode: http
        http:
          method: GET
          url: ""
`
	doc, err := Parse([]byte(src), "fixture.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	err = doc.SetOrInsertMapKey("$.chains[0].tests[0]", "command",
		map[string]any{"exec": ""})
	if err != nil {
		t.Fatalf("SetOrInsertMapKey (insert): %v", err)
	}
	out := string(doc.Source())
	if !strings.Contains(out, "command:") {
		t.Errorf("command key not inserted:\n%s", out)
	}
	if !strings.Contains(out, "exec:") {
		t.Errorf("exec sub-key not present:\n%s", out)
	}
	// Neighbor test comment must survive.
	if !strings.Contains(out, "# keep this comment above test A") {
		t.Errorf("neighbor comment dropped:\n%s", out)
	}
	if err := doc.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if doc.Model().Chains[0].Tests[0].Command == nil {
		t.Fatal("model.Command still nil after upsert")
	}
	// Now the follow-up SetPath("...command.exec", "/bin/echo") that
	// PatchTestField would run should succeed.
	if err := doc.SetPath("$.chains[0].tests[0].command.exec", "/bin/echo"); err != nil {
		t.Fatalf("SetPath command.exec after upsert: %v", err)
	}
	if err := doc.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if doc.Model().Chains[0].Tests[0].Command.Exec != "/bin/echo" {
		t.Errorf("exec = %q, want /bin/echo", doc.Model().Chains[0].Tests[0].Command.Exec)
	}
}

func TestSetOrInsertMapKey_Update(t *testing.T) {
	// Same key present already → value replaced, comment attached
	// to the MappingValueNode key host must survive.
	src := `version: "1"
name: "x"
chains:
  - name: c1
    tests:
      - id: A
        mode: http
        # legacy comment above http block
        http:
          method: GET
          url: "old"
`
	doc, err := Parse([]byte(src), "fixture.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	err = doc.SetOrInsertMapKey("$.chains[0].tests[0]", "http",
		map[string]any{"method": "POST", "url": "new"})
	if err != nil {
		t.Fatalf("SetOrInsertMapKey (update): %v", err)
	}
	out := string(doc.Source())
	if !strings.Contains(out, "method: POST") {
		t.Errorf("method not updated:\n%s", out)
	}
	if !strings.Contains(out, "# legacy comment above http block") {
		t.Errorf("comment on existing key host dropped:\n%s", out)
	}
}

func TestRemoveSequenceItem_ToEmpty(t *testing.T) {
	src := `version: "1"
name: "x"
chains:
  - name: only
    tests:
      - id: A
        mode: command
        command:
          exec: /bin/echo
`
	doc, err := Parse([]byte(src), "fixture.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	// Remove the only chain — chains sequence goes empty. Refresh
	// should still parse (hydrateChains allows an empty sequence
	// because the SequenceNode still exists with zero values).
	if err := doc.RemoveSequenceItem("$.chains", 0); err != nil {
		t.Fatalf("Remove chains[0]: %v", err)
	}
	if err := doc.Refresh(); err != nil {
		t.Fatalf("Refresh with empty chains: %v", err)
	}
	if got := len(doc.Model().Chains); got != 0 {
		t.Errorf("chains len = %d, want 0", got)
	}
}
