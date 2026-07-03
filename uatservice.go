package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"uatron/internal/runner"
	"uatron/internal/uatspec"
)

//go:embed samples/payment.yml
var sampleYAML []byte

// TestResult is what the frontend renders as "Hasil aktual" — enough for
// the tester to reach a verdict. HTTP is the only mode wired in this slice
// (docs/PLAN.md §9); command-mode is a future slice.
type TestResult struct {
	TestID string             `json:"test_id"`
	Mode   string             `json:"mode"`
	HTTP   *runner.HTTPResult `json:"http,omitempty"`
	At     string             `json:"at"`
}

// Verdict is the human judgement recorded per test (§7).
type Verdict struct {
	TestID string `json:"test_id"`
	Value  string `json:"value"` // "pass" | "failed" | "skip" | ""
	Note   string `json:"note"`
	At     string `json:"at"`
}

// SessionState is a snapshot of everything the Run screen needs to
// re-render itself: the loaded spec, per-test last actuals, and per-test
// verdicts. In this slice it's kept in memory only; the per-environment
// cache file (§12) is a later slice.
type SessionState struct {
	Spec     *uatspec.Spec         `json:"spec"`
	Actuals  map[string]TestResult `json:"actuals"`
	Verdicts map[string]Verdict    `json:"verdicts"`
}

// UATService is the service exposed to the frontend via Wails bindings.
type UATService struct {
	mu       sync.RWMutex
	spec     *uatspec.Spec
	actuals  map[string]TestResult
	verdicts map[string]Verdict
}

func NewUATService() *UATService {
	return &UATService{
		actuals:  map[string]TestResult{},
		verdicts: map[string]Verdict{},
	}
}

// LoadSample parses the embedded sample uat.yml and returns the full
// session state. The frontend calls this on mount to seed both screens.
func (s *UATService) LoadSample() (*SessionState, error) {
	spec, err := uatspec.Load(sampleYAML)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.spec = spec
	s.actuals = map[string]TestResult{}
	s.verdicts = map[string]Verdict{}
	s.mu.Unlock()
	return s.snapshot(), nil
}

// RawYAML returns the raw bytes of the loaded uat.yml as a string. The
// Code view uses this as the display source; sync-2-arah via AST goccy
// lands with the editor persistence slice.
func (s *UATService) RawYAML() (string, error) {
	return string(sampleYAML), nil
}

// State returns the current session snapshot without mutating anything.
func (s *UATService) State() (*SessionState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.spec == nil {
		return nil, errors.New("no spec loaded")
	}
	return s.snapshot(), nil
}

// RunTest executes a single test by ID. Templating and env resolution are
// stubbed in this slice: the URL/headers/body from the yaml are sent
// as-is, and any ${global.base_url} in the URL is substituted with the
// yaml `default` value so the sample can hit a real endpoint if the caller
// points base_url at one.
func (s *UATService) RunTest(testID string) (*TestResult, error) {
	s.mu.RLock()
	spec := s.spec
	s.mu.RUnlock()
	if spec == nil {
		return nil, errors.New("no spec loaded")
	}
	_, _, ok := spec.FindTest(testID)
	if !ok {
		return nil, fmt.Errorf("test %q not found", testID)
	}
	var t *uatspec.Test
	for i := range spec.Chains {
		for j := range spec.Chains[i].Tests {
			if spec.Chains[i].Tests[j].ID == testID {
				t = &spec.Chains[i].Tests[j]
				break
			}
		}
	}
	res := &TestResult{TestID: testID, Mode: t.Mode, At: time.Now().Format(time.RFC3339)}
	if t.Mode != "http" || t.HTTP == nil {
		return nil, fmt.Errorf("mode %q not supported in this slice", t.Mode)
	}
	call := *t.HTTP
	call.URL = interpolateBaseURL(call.URL, spec)
	timeout := parseTimeout(spec.Config.HTTP.Timeout, 30*time.Second)
	res.HTTP = runner.RunHTTP(context.Background(), call, timeout)

	s.mu.Lock()
	s.actuals[testID] = *res
	s.mu.Unlock()
	return res, nil
}

// SetVerdict records a tester verdict. An empty value clears it.
func (s *UATService) SetVerdict(testID, value, note string) (*Verdict, error) {
	switch value {
	case "", "pass", "failed", "skip":
	default:
		return nil, fmt.Errorf("invalid verdict %q", value)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if value == "" {
		delete(s.verdicts, testID)
		return &Verdict{TestID: testID}, nil
	}
	v := Verdict{TestID: testID, Value: value, Note: note, At: time.Now().Format(time.RFC3339)}
	s.verdicts[testID] = v
	return &v, nil
}

func (s *UATService) snapshot() *SessionState {
	actuals := make(map[string]TestResult, len(s.actuals))
	for k, v := range s.actuals {
		actuals[k] = v
	}
	verdicts := make(map[string]Verdict, len(s.verdicts))
	for k, v := range s.verdicts {
		verdicts[k] = v
	}
	return &SessionState{Spec: s.spec, Actuals: actuals, Verdicts: verdicts}
}

// interpolateBaseURL is the intentionally-minimal stand-in for the full
// templating engine (docs/PLAN.md §5). It only handles ${global.<key>}
// against yaml defaults — good enough to exercise the run cycle on the
// sample. Real ${...} resolution against env values + params + vars lands
// with the templating slice.
func interpolateBaseURL(url string, spec *uatspec.Spec) string {
	out := url
	for k, decl := range spec.Config.Global {
		token := "${global." + k + "}"
		var val string
		switch d := decl.Default.(type) {
		case string:
			val = d
		default:
			val = fmt.Sprintf("%v", d)
		}
		out = strings.ReplaceAll(out, token, val)
	}
	return out
}

func parseTimeout(s string, fallback time.Duration) time.Duration {
	if s == "" {
		return fallback
	}
	if d, err := time.ParseDuration(s); err == nil {
		return d
	}
	return fallback
}
