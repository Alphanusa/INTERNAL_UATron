package exec

import "fmt"

// RunError is the "execution didn't happen or died catastrophically"
// signal — not a non-zero exit. The frontend surfaces this as an
// execution error, but verdict still stays with the tester (plan §7).
type RunError struct {
	// Stage identifies where things went wrong: "template", "start",
	// "wait", "io". Tester-facing text is Reason.
	Stage  string
	Reason string
	// Wrapped is the underlying Go error, kept for logs/errors.Is.
	Wrapped error
}

func (e *RunError) Error() string {
	if e.Wrapped != nil {
		return fmt.Sprintf("exec[%s]: %s: %v", e.Stage, e.Reason, e.Wrapped)
	}
	return fmt.Sprintf("exec[%s]: %s", e.Stage, e.Reason)
}

func (e *RunError) Unwrap() error { return e.Wrapped }
