package yamlstore

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const flowFixture = `version: "1"
name: "flow-style rejection"
config:
  http:
    timeout: 5s
  global:
    base_url:
      type: text
      default: "https://example.test"
chains:
  - name: "one"
    tests:
      - id: TC-1
        name: "flow body"
        mode: http
        http:
          method: POST
          url: "${global.base_url}/x"
          body: [a, b, c]
`

const malformedFixture = `version: "1"
name: "broken
config:
  http:
    timeout: 5s
`

func testdataUatYML(t *testing.T) string {
	t.Helper()
	// yamlstore_test.go lives in .../internal/yamlstore/; the sample
	// uat.yml is three levels up under docs/.
	p, err := filepath.Abs("../../docs/uat.yml")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	return p
}

func TestParse_uatYML(t *testing.T) {
	doc, err := Open(testdataUatYML(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	m := doc.Model()
	if got, want := m.Name, "Surveilance API UAT"; got != want {
		t.Errorf("Name = %q, want %q", got, want)
	}
	if got, want := len(m.Chains), 2; got != want {
		t.Fatalf("len(Chains) = %d, want %d", got, want)
	}
	// Chain 1 (Auth) has 4 tests: Login → Me → Refresh → Me.
	if got, want := len(m.Chains[0].Tests), 4; got != want {
		t.Errorf("chain[0].Tests = %d, want %d", got, want)
	}
	// Chain 2 (Ping) has 1 test.
	if got, want := len(m.Chains[1].Tests), 1; got != want {
		t.Errorf("chain[1].Tests = %d, want %d", got, want)
	}
	// Sanity: sensitive password global is flagged.
	if !m.Config.Global["admin_password"].Sensitive {
		t.Errorf("admin_password should be sensitive")
	}
	// Sanity: http timeout parsed as duration.
	if got, want := m.Config.HTTP.Timeout, 30*time.Second; got != want {
		t.Errorf("timeout = %v, want %v", got, want)
	}
	// TC-A01 post_script must capture the two token assignments.
	if !strings.Contains(m.Chains[0].Tests[0].PostScript, "vars.access_token") ||
		!strings.Contains(m.Chains[0].Tests[0].PostScript, "vars.refresh_token") {
		t.Errorf("TC-A01 post_script missing token assignments; got %q", m.Chains[0].Tests[0].PostScript)
	}
	// TC-P01 command args include the -c 2 8.8.8.8 sequence.
	cmd := m.Chains[1].Tests[0].Command
	if cmd == nil {
		t.Fatal("TC-P01 command nil")
	}
	if strings.Join(cmd.Args, " ") != "-c 2 8.8.8.8" {
		t.Errorf("TC-P01 args = %v", cmd.Args)
	}
}

func TestParse_KeepsComments(t *testing.T) {
	doc, err := Open(testdataUatYML(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	src := string(doc.Source())
	// Comments from the sample fixture must round-trip.
	for _, needle := range []string{
		"UATron — contoh uat.yml untuk Surveilance API",
		"batas waktu setiap request HTTP",
		"global = deklarasi input",
	} {
		if !strings.Contains(src, needle) {
			t.Errorf("Source() missing comment substring %q", needle)
		}
	}
}

func TestLint_FlowStyle_Rejected(t *testing.T) {
	doc, err := Parse([]byte(flowFixture), "flow.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	issues := Lint(doc)
	found := false
	for _, iss := range issues {
		if iss.Rule == "flow-style" && iss.Severity == LintError {
			found = true
			if iss.Line == 0 {
				t.Errorf("flow-style issue has no line: %+v", iss)
			}
		}
	}
	if !found {
		t.Fatalf("expected a flow-style lint issue; got %+v", issues)
	}
}

func TestParse_MalformedYAML(t *testing.T) {
	_, err := Parse([]byte(malformedFixture), "broken.yml")
	if err == nil {
		t.Fatal("expected parse error, got nil")
	}
	pe, ok := err.(*ParseError)
	if !ok {
		t.Fatalf("expected *ParseError, got %T (%v)", err, err)
	}
	if pe.Line == 0 {
		t.Errorf("ParseError.Line should be non-zero: %+v", pe)
	}
}

func TestLint_ConfigScope_RejectsVarsRef(t *testing.T) {
	src := `version: "1"
name: "cfg scope violation"
config:
  http:
    timeout: "${vars.t}"
  global:
    base_url:
      type: text
      default: "${global.base_url}/leak"
chains:
  - name: "one"
    tests:
      - id: TC-x
        name: "x"
        mode: http
        http:
          method: GET
          url: "/x"
`
	doc, err := Parse([]byte(src), "cfg.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	issues := Lint(doc)
	// Expect one config-scope-ref issue for ${vars.t}. ${global.base_url}
	// referenced from config.global.*.default is allowed (namespace
	// `global` is in the whitelist), so it should NOT trigger.
	var scopeIssues []LintIssue
	for _, iss := range issues {
		if iss.Rule == "config-scope-ref" {
			scopeIssues = append(scopeIssues, iss)
		}
	}
	if len(scopeIssues) != 1 {
		t.Fatalf("want 1 config-scope-ref issue, got %d: %+v", len(scopeIssues), issues)
	}
	if scopeIssues[0].Line == 0 {
		t.Errorf("issue has no line: %+v", scopeIssues[0])
	}
}

func TestLint_ConfigScope_AllowsGlobalOsEnv(t *testing.T) {
	src := `version: "1"
name: "cfg scope clean"
config:
  http:
    timeout: "30s"
  global:
    api_key:
      type: password
      default: "${os.API_KEY}"
    label:
      type: text
      default: "${env.name}"
chains:
  - name: "one"
    tests:
      - id: TC-x
        name: "x"
        mode: http
        http:
          method: GET
          url: "/x"
`
	doc, err := Parse([]byte(src), "cfg.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	for _, iss := range Lint(doc) {
		if iss.Rule == "config-scope-ref" {
			t.Errorf("unexpected config-scope-ref: %+v", iss)
		}
	}
}

func TestLint_MissingMode(t *testing.T) {
	src := `version: "1"
name: "no mode"
chains:
  - name: "c1"
    tests:
      - id: TC-x
        name: "orphan"
`
	doc, err := Parse([]byte(src), "no-mode.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	issues := Lint(doc)
	found := false
	for _, iss := range issues {
		if iss.Rule == "missing-mode" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected missing-mode issue; got %+v", issues)
	}
}

func TestSave_WritesAndClearsDirty(t *testing.T) {
	src := `version: "1"
name: "save test"
config:
  http:
    timeout: 5s
chains:
  - name: c1
    tests:
      - id: TC-1
        name: n
        mode: command
        command:
          exec: /bin/echo
`
	dir := t.TempDir()
	path := filepath.Join(dir, "uat.yml")
	doc, err := Parse([]byte(src), path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	doc.MarkDirty()
	if !doc.IsDirty() {
		t.Fatal("MarkDirty didn't stick")
	}
	if err := doc.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if doc.IsDirty() {
		t.Errorf("Save didn't clear dirty flag")
	}
	// Round-trip source matches Source().
	got, _ := os.ReadFile(path)
	if string(got) != string(doc.Source()) {
		t.Errorf("saved bytes differ from Source(); saved=%q source=%q", got, doc.Source())
	}
}

func TestSaveAs_UpdatesPath(t *testing.T) {
	src := `version: "1"
name: "n"
chains:
  - name: c
    tests:
      - id: T
        name: n
        mode: command
        command:
          exec: /bin/echo
`
	dir := t.TempDir()
	doc, _ := Parse([]byte(src), filepath.Join(dir, "orig.yml"))
	newPath := filepath.Join(dir, "renamed.yml")
	if err := doc.SaveAs(newPath); err != nil {
		t.Fatalf("SaveAs: %v", err)
	}
	if doc.Path() != newPath {
		t.Errorf("Path()=%q, want %q", doc.Path(), newPath)
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Errorf("SaveAs didn't create file: %v", err)
	}
}

func TestSave_ReturnsErrReadOnly(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root bypasses read-only")
	}
	src := `version: "1"
name: "n"
chains:
  - name: c
    tests:
      - id: T
        name: n
        mode: command
        command:
          exec: /bin/echo
`
	dir := t.TempDir()
	path := filepath.Join(dir, "uat.yml")
	doc, _ := Parse([]byte(src), path)
	// Write once so file exists, then chmod dir 0500 so tmp+rename
	// fails.
	if err := doc.Save(); err != nil {
		t.Fatalf("initial Save: %v", err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	err := doc.Save()
	if err == nil {
		t.Fatal("Save should have failed on read-only dir")
	}
	var ro *ErrReadOnly
	if !errors.As(err, &ro) {
		t.Errorf("want *ErrReadOnly, got %T: %v", err, err)
	}
}
