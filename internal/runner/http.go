// Package runner executes the machine side of a test. This slice
// implements HTTP execution only; command execution and script hooks
// arrive with subsequent slices.
//
// The plan's execution cycle (docs/PLAN.md §8) has seven steps; this
// package covers 4 (execute) and 5 (capture) — the caller is responsible
// for params resolution, ${...} interpolation, and post_script. The result
// captures enough for the tester to reach a verdict: status + response
// body, plus wall-clock duration.
package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"uatron/internal/uatspec"
)

// HTTPResult is what the executor hands back to the UI so the tester can
// judge Pass / Failed / Skip against the test's `expected`.
type HTTPResult struct {
	Status     int               `json:"status"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
	DurationMs int64             `json:"duration_ms"`
	Error      string            `json:"error,omitempty"`
}

// RunHTTP sends the request described by spec and captures the response.
// A non-2xx response is NOT an error — verdict is human (see plan §7);
// network/transport failures are reported via Result.Error so the tester
// still sees what went wrong.
func RunHTTP(ctx context.Context, spec uatspec.HTTPSpec, timeout time.Duration) *HTTPResult {
	res := &HTTPResult{Headers: map[string]string{}}
	body, ctype, err := encodeBody(spec.Body)
	if err != nil {
		res.Error = fmt.Sprintf("encode body: %v", err)
		return res
	}
	method := strings.ToUpper(strings.TrimSpace(spec.Method))
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, spec.URL, body)
	if err != nil {
		res.Error = fmt.Sprintf("build request: %v", err)
		return res
	}
	for k, v := range spec.Headers {
		req.Header.Set(k, v)
	}
	if ctype != "" && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", ctype)
	}
	client := &http.Client{Timeout: timeout}
	start := time.Now()
	resp, err := client.Do(req)
	res.DurationMs = time.Since(start).Milliseconds()
	if err != nil {
		res.Error = err.Error()
		return res
	}
	defer resp.Body.Close()
	res.Status = resp.StatusCode
	for k, v := range resp.Header {
		if len(v) > 0 {
			res.Headers[k] = v[0]
		}
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		res.Error = fmt.Sprintf("read body: %v", err)
		return res
	}
	res.Body = string(raw)
	return res
}

// encodeBody turns the arbitrary `body:` value from YAML into a request
// body. Maps/slices become JSON; a string is sent verbatim; nil means no
// body. The default content type for JSON-encoded bodies is set on the
// request only when the caller didn't already pin one.
func encodeBody(body any) (io.Reader, string, error) {
	if body == nil {
		return nil, "", nil
	}
	if s, ok := body.(string); ok {
		return strings.NewReader(s), "", nil
	}
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, "", err
	}
	return bytes.NewReader(buf), "application/json", nil
}
