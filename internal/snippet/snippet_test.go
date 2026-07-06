package snippet

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func setup(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	SetBaseDirForTest(dir)
	t.Cleanup(func() { SetBaseDirForTest("") })
	return dir
}

func TestSaveReadsBack(t *testing.T) {
	setup(t)
	blob := json.RawMessage(`{"id":"TC-1","name":"foo","mode":"http"}`)
	s, err := Save("Login", "test snippet", blob)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if s.ID == "" {
		t.Fatal("Save returned empty id")
	}
	got, err := Get(s.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Login" || got.Description != "test snippet" {
		t.Errorf("round-trip mismatch: %+v", got)
	}
	// MarshalIndent re-formats the embedded RawMessage, so compare
	// structurally rather than byte-for-byte.
	var wantParsed, gotParsed any
	if err := json.Unmarshal(blob, &wantParsed); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got.Test, &gotParsed); err != nil {
		t.Fatalf("unmarshal round-trip: %v", err)
	}
	if !reflect.DeepEqual(wantParsed, gotParsed) {
		t.Errorf("test blob differs: got=%v want=%v", gotParsed, wantParsed)
	}
}

func TestListSortsByCreatedAt(t *testing.T) {
	setup(t)
	first, _ := Save("older", "", json.RawMessage(`{"id":"A"}`))
	// Bump the mtime-ish: sleep a tick so second CreatedAt differs.
	time.Sleep(2 * time.Millisecond)
	second, _ := Save("newer", "", json.RawMessage(`{"id":"B"}`))
	got, err := List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("List len=%d, want 2", len(got))
	}
	if got[0].ID != second.ID {
		t.Errorf("expected newer first; got %+v", got)
	}
	_ = first
}

func TestDeleteRemoves(t *testing.T) {
	setup(t)
	s, _ := Save("gone", "", json.RawMessage(`{}`))
	if err := Delete(s.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	got, err := List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty; got %+v", got)
	}
	// Second delete = no-op.
	if err := Delete(s.ID); err != nil {
		t.Errorf("second Delete errored: %v", err)
	}
}

func TestListCorruptSkipped(t *testing.T) {
	dir := setup(t)
	// Prepare directory + a real snippet + a corrupt one.
	s, _ := Save("good", "", json.RawMessage(`{"id":"A"}`))
	corruptPath := filepath.Join(dir, "uatron", "snippets", "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	// Only the good one should survive; corrupt silently skipped.
	if len(got) != 1 || got[0].ID != s.ID {
		t.Errorf("expected 1 good snippet; got %+v", got)
	}
}
