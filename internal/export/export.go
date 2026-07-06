// Package export renders a self-contained HTML UAT report from the
// current document + env values + verdicts. The output is a single
// file with inline CSS — no external asset, works in any browser,
// suitable for Print → PDF as a deliverable.
package export

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"sort"
	"strings"
	"time"

	"github.com/alphanusa/uatron/internal/model"
)

//go:embed report.tmpl.html
var reportTmpl string

// VerdictEntry mirrors what the AppService keeps in memory — mini
// type here so this package doesn't import environment (would be
// circular via app.go).
type VerdictEntry struct {
	Value string    `json:"value"`
	Note  string    `json:"note"`
	At    time.Time `json:"at"`
}

// Data is what the template consumes.
type Data struct {
	Title      string
	ExportedAt time.Time
	EnvName    string
	Globals    []GlobalRow
	Chains    []ChainReport
	Summary    Summary
	Redacted   bool
}

type GlobalRow struct {
	Name        string
	Value       string
	Description string
	Sensitive   bool
}

type ChainReport struct {
	Name  string
	Tests []TestReport
}

type TestReport struct {
	ID          string
	Name        string
	Description string
	Expected    string
	Mode        string
	Endpoint    string
	Verdict     string
	Note        string
	DurationMs  int64
}

type Summary struct {
	Total, Pass, Failed, Skip, Unjudged int
}

// reportBlob holds the tiny subset of engine.TestReport we care
// about for the exported summary — Duration + response HTTP status
// (unused in v1 template but read anyway so the JSON structure is
// tolerated).
type reportBlob struct {
	DurationMs int64 `json:"duration_ms"`
	HTTP       *struct {
		Status int `json:"status"`
	} `json:"http,omitempty"`
	Command *struct {
		ExitCode int `json:"exit_code"`
	} `json:"command,omitempty"`
}

const redactedMark = "••••••"

// Render renders the report. When redact is true, any global whose
// declaration in cfg.Config.Global has Sensitive=true has its Value
// replaced with redactedMark.
func Render(
	cfg *model.Config,
	envName string,
	envGlobals map[string]any,
	verdicts map[int]map[int]VerdictEntry,
	reports map[int]map[int]json.RawMessage,
	redact bool,
) (string, error) {
	if cfg == nil {
		return "", fmt.Errorf("export: nil config")
	}
	data := Data{
		Title:      titleOr(cfg.Name),
		ExportedAt: time.Now().UTC(),
		EnvName:    envName,
		Redacted:   redact,
	}

	// Globals — order declaration keys alphabetically so output is
	// stable across runs.
	names := make([]string, 0, len(cfg.Config.Global))
	for k := range cfg.Config.Global {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		decl := cfg.Config.Global[name]
		value := ""
		if envGlobals != nil {
			if v, ok := envGlobals[name]; ok {
				value = fmt.Sprintf("%v", v)
			}
		}
		if value == "" && decl.Default != nil {
			value = fmt.Sprintf("%v", decl.Default)
		}
		if redact && decl.Sensitive && value != "" {
			value = redactedMark
		}
		data.Globals = append(data.Globals, GlobalRow{
			Name:        name,
			Value:       value,
			Description: decl.Description,
			Sensitive:   decl.Sensitive,
		})
	}

	// Chains → tests.
	for ci, chain := range cfg.Chains {
		cr := ChainReport{Name: chain.Name}
		for ti, test := range chain.Tests {
			tr := TestReport{
				ID:          test.ID,
				Name:        test.Name,
				Description: test.Description,
				Expected:    test.Expected,
				Mode:        test.Mode,
				Endpoint:    endpointOf(test),
			}
			if row, ok := verdicts[ci]; ok {
				if v, ok := row[ti]; ok {
					tr.Verdict = v.Value
					tr.Note = v.Note
				}
			}
			if row, ok := reports[ci]; ok {
				if blob, ok := row[ti]; ok {
					var b reportBlob
					if err := json.Unmarshal(blob, &b); err == nil {
						tr.DurationMs = b.DurationMs
					}
				}
			}
			cr.Tests = append(cr.Tests, tr)
			// Tally into summary.
			data.Summary.Total++
			switch tr.Verdict {
			case "pass":
				data.Summary.Pass++
			case "failed":
				data.Summary.Failed++
			case "skip":
				data.Summary.Skip++
			default:
				data.Summary.Unjudged++
			}
		}
		data.Chains = append(data.Chains, cr)
	}

	tmpl, err := template.New("report").Parse(reportTmpl)
	if err != nil {
		return "", fmt.Errorf("export: parse template: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("export: execute template: %w", err)
	}
	return buf.String(), nil
}

func titleOr(name string) string {
	if name == "" {
		return "UAT Report"
	}
	return name
}

func endpointOf(t model.Test) string {
	switch t.Mode {
	case "http":
		if t.HTTP != nil {
			method := t.HTTP.Method
			if method == "" {
				method = "GET"
			}
			return method + " " + t.HTTP.URL
		}
	case "command":
		if t.Command != nil {
			parts := []string{t.Command.Exec}
			parts = append(parts, t.Command.Args...)
			return strings.Join(parts, " ")
		}
	}
	return ""
}
