package yamlstore

import (
	"testing"
)

// This test guards the blank yaml template used by AppService.NewProject
// (app.go). If you change the template shape, mirror it here so a
// linter regression is caught by go test alone.
const blankNewTemplate = `version: "1"
name: UAT baru
config:
  http:
    timeout: 30s
  global:
chains:
  - name: skenario 1
    tests:
`

func TestBlankTemplate_Parses(t *testing.T) {
	doc, err := Parse([]byte(blankNewTemplate), "new.yml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	issues := Lint(doc)
	for _, iss := range issues {
		if iss.Rule == "missing-mode" || iss.Rule == "flow-style" {
			t.Errorf("template tripped %s: %+v", iss.Rule, iss)
		}
	}
}
