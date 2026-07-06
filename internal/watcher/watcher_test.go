package watcher

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// waitFor spins until check() returns true or timeout hits. Sleep granularity
// stays under 20ms so debounce-scale windows are still measured accurately.
func waitFor(t *testing.T, timeout time.Duration, check func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return check()
}

func TestWatcher_FiresOnWrite(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "uat.yml")
	if err := os.WriteFile(target, []byte("v: 1\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}

	var count int32
	w, err := Start(target, func() { atomic.AddInt32(&count, 1) })
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer w.Close()

	// Give fsnotify a moment to register with the kernel before we write.
	time.Sleep(50 * time.Millisecond)

	if err := os.WriteFile(target, []byte("v: 2\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	if !waitFor(t, 1*time.Second, func() bool { return atomic.LoadInt32(&count) >= 1 }) {
		t.Fatalf("callback never fired; count=%d", atomic.LoadInt32(&count))
	}
}

func TestWatcher_Debounces(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "uat.yml")
	if err := os.WriteFile(target, []byte("v: 1\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}

	var count int32
	w, err := Start(target, func() { atomic.AddInt32(&count, 1) })
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer w.Close()
	time.Sleep(50 * time.Millisecond)

	// Three writes 10ms apart. All should collapse into a single callback
	// because DefaultDebounce (150ms) resets on every event.
	for i := 0; i < 3; i++ {
		if err := os.WriteFile(target, []byte("v: burst\n"), 0o644); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Wait past debounce + a small margin, then assert only one fire.
	time.Sleep(DefaultDebounce + 100*time.Millisecond)
	if got := atomic.LoadInt32(&count); got != 1 {
		t.Errorf("expected 1 callback, got %d", got)
	}
}

func TestWatcher_SurvivesRenameSwap(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "uat.yml")
	if err := os.WriteFile(target, []byte("v: 1\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}

	var count int32
	w, err := Start(target, func() { atomic.AddInt32(&count, 1) })
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer w.Close()
	time.Sleep(50 * time.Millisecond)

	// Simulate an atomic save: write .tmp then rename over the target.
	tmp := filepath.Join(dir, "uat.yml.tmp")
	if err := os.WriteFile(tmp, []byte("v: renamed\n"), 0o644); err != nil {
		t.Fatalf("tmp write: %v", err)
	}
	if err := os.Rename(tmp, target); err != nil {
		t.Fatalf("rename: %v", err)
	}

	if !waitFor(t, 1*time.Second, func() bool { return atomic.LoadInt32(&count) >= 1 }) {
		t.Fatalf("callback never fired after rename-swap; count=%d", atomic.LoadInt32(&count))
	}
}
