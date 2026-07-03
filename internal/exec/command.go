// Package exec runs the machine side of a UAT test: for now, mode
// `command`. HTTP will land alongside as command.go's sibling.
//
// The runner never decides pass/fail — that's the tester's job (plan
// §7). Non-zero exit codes and stderr traffic still return a Result;
// only "we couldn't get to the point of capturing output" comes back
// as *RunError.
package exec

import (
	"bytes"
	"context"
	"errors"
	"io"
	stdexec "os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/alphanusa/uatron/internal/model"
	"github.com/alphanusa/uatron/internal/templating"
)

// waitDelay is the grace window given to stdio-copy goroutines after
// the child process has exited or been cancelled. It only matters when
// the child spawned a grandchild that inherited stdio and outlives it;
// 500ms is short enough that a cancelled run returns fast, long enough
// that legitimate late writes still make it into the result.
const waitDelay = 500 * time.Millisecond

// CommandResult is what post_script sees as `result` (plan §6).
// DurationMs is a rounded int64 so JSON stays a plain number.
type CommandResult struct {
	ExitCode   int    `json:"exit_code"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	DurationMs int64  `json:"duration_ms"`
}

// RunCommand executes spec after interpolating every user-controlled
// string against tctx. cancelCtx bounds the run — pass context.Background()
// if you don't want a timeout. baseDir is prepended to a relative cwd so
// callers can anchor test dirs to the location of uat.yml; pass "" to
// use the process's own working directory.
func RunCommand(cancelCtx context.Context, spec *model.CommandSpec, tctx templating.Context, baseDir string) (*CommandResult, *RunError) {
	if spec == nil {
		return nil, &RunError{Stage: "template", Reason: "command spec is nil"}
	}
	if strings.TrimSpace(spec.Exec) == "" {
		return nil, &RunError{Stage: "template", Reason: "command.exec is empty"}
	}

	execPath, rerr := resolveString(spec.Exec, tctx, "command.exec")
	if rerr != nil {
		return nil, rerr
	}
	args := make([]string, 0, len(spec.Args))
	for i, raw := range spec.Args {
		v, err := resolveString(raw, tctx, argPath(i))
		if err != nil {
			return nil, err
		}
		args = append(args, v)
	}
	cwd, rerr := resolveString(spec.CWD, tctx, "command.cwd")
	if rerr != nil {
		return nil, rerr
	}
	envMap := make(map[string]string, len(spec.Env))
	for k, raw := range spec.Env {
		v, err := resolveString(raw, tctx, "command.env."+k)
		if err != nil {
			return nil, err
		}
		envMap[k] = v
	}
	stdin, rerr := resolveString(spec.Stdin, tctx, "command.stdin")
	if rerr != nil {
		return nil, rerr
	}

	cmd := stdexec.CommandContext(cancelCtx, execPath, args...)
	cmd.Dir = joinCwd(baseDir, cwd)
	cmd.Env = buildEnv(envMap)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	// If the parent gets killed but spawned a child that inherits stdio
	// (e.g. `sh -c 'sleep 30'` — sleep holds the pipe after sh dies),
	// the stdio-copy goroutines block waiting for the pipe to close.
	// WaitDelay caps that so Cancel actually returns.
	cmd.WaitDelay = waitDelay
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := time.Now()
	runErr := cmd.Run()
	dur := time.Since(start)

	res := &CommandResult{
		Stdout:     stdout.String(),
		Stderr:     stderr.String(),
		DurationMs: dur.Milliseconds(),
	}

	if runErr == nil {
		res.ExitCode = 0
		return res, nil
	}
	// A non-zero exit is a normal outcome — pass it up in the result
	// and let the tester judge. Anything else is an execution error.
	var exitErr *stdexec.ExitError
	if errors.As(runErr, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
		return res, nil
	}
	if errors.Is(runErr, stdexec.ErrNotFound) {
		return nil, &RunError{
			Stage:   "start",
			Reason:  "command tidak ditemukan: " + execPath,
			Wrapped: runErr,
		}
	}
	if errors.Is(runErr, context.DeadlineExceeded) || errors.Is(runErr, context.Canceled) {
		return nil, &RunError{
			Stage:   "wait",
			Reason:  "eksekusi dibatalkan/timeout",
			Wrapped: runErr,
		}
	}
	if errors.Is(runErr, io.ErrClosedPipe) {
		return nil, &RunError{Stage: "io", Reason: "pipe tertutup lebih cepat", Wrapped: runErr}
	}
	return nil, &RunError{Stage: "start", Reason: runErr.Error(), Wrapped: runErr}
}

// resolveString wraps templating.ResolveString and reshapes template
// errors into *RunError so the caller doesn't need to re-classify them.
func resolveString(s string, tctx templating.Context, where string) (string, *RunError) {
	if s == "" {
		return "", nil
	}
	v, err := templating.ResolveString(s, tctx)
	if err != nil {
		return "", &RunError{
			Stage:   "template",
			Reason:  where + ": " + err.Error(),
			Wrapped: err,
		}
	}
	return v, nil
}

// buildEnv turns the interpolated env map into the flat KEY=VALUE slice
// exec expects. Merges with an empty base so tests get a deterministic
// environment — no leakage from the parent process for keys we didn't
// name. `${os.X}` is the way to opt into an OS variable.
func buildEnv(vars map[string]string) []string {
	if len(vars) == 0 {
		return nil
	}
	out := make([]string, 0, len(vars))
	for k, v := range vars {
		out = append(out, k+"="+v)
	}
	return out
}

// joinCwd resolves cwd against baseDir when cwd is relative. Empty cwd
// falls back to the process cwd (empty so os/exec uses its default).
func joinCwd(baseDir, cwd string) string {
	if cwd == "" {
		return ""
	}
	if filepath.IsAbs(cwd) {
		return cwd
	}
	if baseDir == "" {
		return cwd
	}
	return filepath.Join(baseDir, cwd)
}

func argPath(i int) string {
	return "command.args[" + strconvI(i) + "]"
}

// strconvI is strconv.Itoa's job; inlined so the file has one fewer
// import for what's always a small non-negative index.
func strconvI(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [12]byte
	n := len(buf)
	neg := i < 0
	if neg {
		i = -i
	}
	for i > 0 {
		n--
		buf[n] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		n--
		buf[n] = '-'
	}
	return string(buf[n:])
}
