package exec

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alphanusa/uatron/internal/model"
	"github.com/alphanusa/uatron/internal/templating"
)

func skipWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-dependent test; POSIX only")
	}
}

func TestRunCommand_Simple(t *testing.T) {
	skipWindows(t)
	spec := &model.CommandSpec{
		Exec: "/bin/echo",
		Args: []string{"hello", "uatron"},
	}
	res, rerr := RunCommand(context.Background(), spec, templating.Context{}, "")
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if res.ExitCode != 0 {
		t.Errorf("exit=%d, want 0", res.ExitCode)
	}
	if strings.TrimSpace(res.Stdout) != "hello uatron" {
		t.Errorf("stdout=%q", res.Stdout)
	}
	if res.DurationMs < 0 {
		t.Errorf("duration_ms=%d, want >=0", res.DurationMs)
	}
}

func TestRunCommand_ArgsInterpolated(t *testing.T) {
	skipWindows(t)
	tctx := templating.Context{
		Vars:    map[string]any{"name": "uat"},
		EnvName: "staging",
	}
	spec := &model.CommandSpec{
		Exec: "/bin/echo",
		Args: []string{"--env", "${env.name}", "--name", "${vars.name}"},
	}
	res, rerr := RunCommand(context.Background(), spec, tctx, "")
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if strings.TrimSpace(res.Stdout) != "--env staging --name uat" {
		t.Errorf("stdout=%q", res.Stdout)
	}
}

func TestRunCommand_EnvInterpolated(t *testing.T) {
	skipWindows(t)
	tctx := templating.Context{
		Vars: map[string]any{"tok": "abc123"},
	}
	spec := &model.CommandSpec{
		// /bin/sh -c 'printf %s "$TOKEN"' — a POSIX-portable way to
		// prove the child saw the interpolated env var.
		Exec: "/bin/sh",
		Args: []string{"-c", "printf %s \"$TOKEN\""},
		Env:  map[string]string{"TOKEN": "${vars.tok}"},
	}
	res, rerr := RunCommand(context.Background(), spec, tctx, "")
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if res.Stdout != "abc123" {
		t.Errorf("stdout=%q, want abc123", res.Stdout)
	}
}

func TestRunCommand_NonZeroExit_ReturnsResult(t *testing.T) {
	skipWindows(t)
	spec := &model.CommandSpec{
		Exec: "/bin/sh",
		Args: []string{"-c", "echo out; echo err 1>&2; exit 3"},
	}
	res, rerr := RunCommand(context.Background(), spec, templating.Context{}, "")
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if res.ExitCode != 3 {
		t.Errorf("exit=%d, want 3", res.ExitCode)
	}
	if strings.TrimSpace(res.Stdout) != "out" {
		t.Errorf("stdout=%q", res.Stdout)
	}
	if strings.TrimSpace(res.Stderr) != "err" {
		t.Errorf("stderr=%q", res.Stderr)
	}
}

func TestRunCommand_NotFound(t *testing.T) {
	spec := &model.CommandSpec{Exec: "/definitely/no/such/binary/uatron-xyz-nope"}
	res, rerr := RunCommand(context.Background(), spec, templating.Context{}, "")
	if rerr == nil {
		t.Fatalf("expected RunError, got result: %+v", res)
	}
	if rerr.Stage != "start" {
		t.Errorf("stage=%q, want start", rerr.Stage)
	}
}

func TestRunCommand_StdinPipedThrough(t *testing.T) {
	skipWindows(t)
	spec := &model.CommandSpec{
		Exec:  "/bin/cat",
		Stdin: "line-in\n",
	}
	res, rerr := RunCommand(context.Background(), spec, templating.Context{}, "")
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	if res.Stdout != "line-in\n" {
		t.Errorf("stdout=%q", res.Stdout)
	}
}

func TestRunCommand_TemplateErrorInArgs(t *testing.T) {
	spec := &model.CommandSpec{
		Exec: "/bin/echo",
		Args: []string{"${vars.missing}"},
	}
	_, rerr := RunCommand(context.Background(), spec, templating.Context{}, "")
	if rerr == nil {
		t.Fatal("expected RunError")
	}
	if rerr.Stage != "template" {
		t.Errorf("stage=%q, want template", rerr.Stage)
	}
	if !strings.Contains(rerr.Reason, "command.args[0]") {
		t.Errorf("reason lacks path: %q", rerr.Reason)
	}
}

func TestRunCommand_CWDApplied(t *testing.T) {
	skipWindows(t)
	dir := t.TempDir()
	spec := &model.CommandSpec{
		Exec: "/bin/sh",
		Args: []string{"-c", "pwd"},
		CWD:  dir,
	}
	res, rerr := RunCommand(context.Background(), spec, templating.Context{}, "")
	if rerr != nil {
		t.Fatalf("RunError: %v", rerr)
	}
	// macOS resolves TMPDIR through /private, but /bin/pwd follows the
	// PWD env when we don't override it. Compare with a HasSuffix so
	// symlink noise doesn't matter.
	got := strings.TrimSpace(res.Stdout)
	if !strings.HasSuffix(got, dir) && got != dir {
		t.Errorf("pwd=%q, want suffix %q", got, dir)
	}
}

func TestRunCommand_ContextCancel(t *testing.T) {
	skipWindows(t)
	ctx, cancel := context.WithCancel(context.Background())
	spec := &model.CommandSpec{
		Exec: "/bin/sh",
		Args: []string{"-c", "sleep 30"},
	}
	// Cancel the moment we start; the runner should either surface a
	// RunError (wait stage) or return a killed-by-signal result — both
	// are fine as long as we don't wait 30s.
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	deadline := time.Now().Add(3 * time.Second)
	done := make(chan struct{})
	go func() {
		_, _ = RunCommand(ctx, spec, templating.Context{}, "")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("RunCommand blocked past deadline (%v elapsed)", time.Since(deadline.Add(-3*time.Second)))
	}
	_ = errors.Is // keep the import used across builds
}
