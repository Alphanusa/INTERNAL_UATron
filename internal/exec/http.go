package exec

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/alphanusa/uatron/internal/model"
	"github.com/alphanusa/uatron/internal/templating"
)

// HTTPResult is what post_script sees as `response` (plan §6). Headers
// come from Go's http.Header (canonicalised) so downstream code should
// use http.CanonicalHeaderKey when reading a specific one.
type HTTPResult struct {
	Status     int                 `json:"status"`
	StatusText string              `json:"status_text"`
	Headers    map[string][]string `json:"headers"`
	Body       string              `json:"body"`
	JSON       any                 `json:"json,omitempty"`
	DurationMs int64               `json:"duration_ms"`
}

// maxHTTPBodyBytes caps the response body we hold in memory. A rogue
// server streaming forever would otherwise blow the process — 10 MiB is
// generous for anything a tester would want to eyeball.
const maxHTTPBodyBytes = 10 << 20

// RunHTTP sends spec after interpolating URL / method / headers / body
// against tctx. timeout <= 0 disables the client-side deadline; the
// caller passes model.HTTPConfig.Timeout in the common case. cancelCtx
// bounds the whole request so "Stop" from the UI kills in-flight work.
//
// Non-2xx replies still come back as *HTTPResult — the tester judges.
// Only "we didn't reach the point of reading a response" surfaces as
// *RunError.
func RunHTTP(cancelCtx context.Context, spec *model.HTTPSpec, tctx templating.Context, timeout time.Duration) (*HTTPResult, *RunError) {
	if spec == nil {
		return nil, &RunError{Stage: "template", Reason: "http spec is nil"}
	}

	method, rerr := resolveHTTPString(spec.Method, tctx, "http.method")
	if rerr != nil {
		return nil, rerr
	}
	method = strings.TrimSpace(method)
	if method == "" {
		method = http.MethodGet
	}
	method = strings.ToUpper(method)

	url, rerr := resolveHTTPString(spec.URL, tctx, "http.url")
	if rerr != nil {
		return nil, rerr
	}
	if strings.TrimSpace(url) == "" {
		return nil, &RunError{Stage: "template", Reason: "http.url is empty"}
	}

	var (
		bodyReader io.Reader
		hasBody    bool
	)
	if spec.Body != nil {
		resolved, err := resolveBody(spec.Body, tctx)
		if err != nil {
			return nil, err
		}
		payload, jerr := json.Marshal(resolved)
		if jerr != nil {
			return nil, &RunError{Stage: "template", Reason: "http.body marshal: " + jerr.Error(), Wrapped: jerr}
		}
		bodyReader = bytes.NewReader(payload)
		hasBody = true
	}

	req, err := http.NewRequestWithContext(cancelCtx, method, url, bodyReader)
	if err != nil {
		return nil, &RunError{Stage: "start", Reason: "build request: " + err.Error(), Wrapped: err}
	}

	// Headers: interpolated as strings. If a body is present and the
	// user didn't set Content-Type, fall back to application/json since
	// that's what resolveBody produced.
	for k, raw := range spec.Headers {
		v, rerr := resolveHTTPString(raw, tctx, "http.headers."+k)
		if rerr != nil {
			return nil, rerr
		}
		req.Header.Set(k, v)
	}
	if hasBody && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	client := &http.Client{Timeout: timeout}

	t0 := time.Now()
	resp, err := client.Do(req)
	dur := time.Since(t0)

	if err != nil {
		return nil, classifyHTTPError(err)
	}
	defer resp.Body.Close()

	// Cap read; anything past the limit is silently dropped so the
	// tester at least sees what fit.
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxHTTPBodyBytes))
	if readErr != nil {
		return nil, &RunError{Stage: "io", Reason: "read response body: " + readErr.Error(), Wrapped: readErr}
	}

	res := &HTTPResult{
		Status:     resp.StatusCode,
		StatusText: statusText(resp),
		Headers:    map[string][]string(resp.Header.Clone()),
		Body:       string(body),
		DurationMs: dur.Milliseconds(),
	}

	if isJSONContentType(resp.Header.Get("Content-Type")) {
		var parsed any
		if err := json.Unmarshal(body, &parsed); err == nil {
			res.JSON = parsed
		}
		// Non-JSON despite header: leave res.JSON == nil, keep raw Body.
	}
	return res, nil
}

// resolveBody walks the free-form body value hydrated from yaml,
// interpolating any embedded ${…} while keeping types.
//   - string leaves go through templating.Resolve so a single-token
//     ${params.amount} stays int64/float64 in JSON (Cek Step 5 #4).
//   - map[string]any / []any recurse.
//   - Everything else (already-typed number / bool / nil) passes through.
func resolveBody(v any, tctx templating.Context) (any, *RunError) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		out, err := templating.Resolve(x, tctx)
		if err != nil {
			return nil, &RunError{Stage: "template", Reason: "http.body: " + err.Error(), Wrapped: err}
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, child := range x {
			r, err := resolveBody(child, tctx)
			if err != nil {
				err.Reason = strings.Replace(err.Reason, "http.body: ", "http.body."+k+": ", 1)
				return nil, err
			}
			out[k] = r
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, child := range x {
			r, err := resolveBody(child, tctx)
			if err != nil {
				err.Reason = strings.Replace(err.Reason, "http.body: ", fmt.Sprintf("http.body[%d]: ", i), 1)
				return nil, err
			}
			out[i] = r
		}
		return out, nil
	}
	return v, nil
}

// resolveHTTPString mirrors command.go's resolveString but labels errors
// with an http.* path so the UI can pinpoint the offending field.
func resolveHTTPString(s string, tctx templating.Context, where string) (string, *RunError) {
	if s == "" {
		return "", nil
	}
	v, err := templating.ResolveString(s, tctx)
	if err != nil {
		return "", &RunError{Stage: "template", Reason: where + ": " + err.Error(), Wrapped: err}
	}
	return v, nil
}

// classifyHTTPError distinguishes timeout / cancellation (wait) from
// generic transport failures (network). The Wait stage lines up with
// what command.go reports for context.DeadlineExceeded, so callers can
// treat "timed out" uniformly across modes.
func classifyHTTPError(err error) *RunError {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return &RunError{Stage: "wait", Reason: "http timeout / dibatalkan", Wrapped: err}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &RunError{Stage: "wait", Reason: "http timeout", Wrapped: err}
	}
	return &RunError{Stage: "network", Reason: err.Error(), Wrapped: err}
}

// isJSONContentType decides whether the response body should be tried
// through json.Unmarshal. Covers "application/json", "application/…+json"
// (JSON API dialects), and any charset param.
func isJSONContentType(ct string) bool {
	if ct == "" {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil {
		mediaType = ct
	}
	mediaType = strings.ToLower(mediaType)
	if mediaType == "application/json" || mediaType == "text/json" {
		return true
	}
	if strings.HasSuffix(mediaType, "+json") {
		return true
	}
	return false
}

// statusText strips the "200 " prefix from resp.Status so callers get
// just "OK". Falls back to the raw string when the prefix format is
// unexpected.
func statusText(resp *http.Response) string {
	s := resp.Status
	if i := strings.IndexByte(s, ' '); i >= 0 && i+1 < len(s) {
		return s[i+1:]
	}
	return s
}
