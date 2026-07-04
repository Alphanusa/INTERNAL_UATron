package recent

import (
	"os"
	"path/filepath"
	"testing"
)

func setup(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	SetBaseDirForTest(dir)
	t.Cleanup(func() { SetBaseDirForTest("") })
	return dir
}

func TestRemember_UpsertsAtTop(t *testing.T) {
	setup(t)
	if err := Remember("/tmp/a.yml"); err != nil {
		t.Fatal(err)
	}
	if err := Remember("/tmp/b.yml"); err != nil {
		t.Fatal(err)
	}
	// Re-remember /tmp/a.yml → should hop to top and drop the older
	// entry.
	if err := Remember("/tmp/a.yml"); err != nil {
		t.Fatal(err)
	}
	list, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("len=%d, want 2 (dedup); got=%+v", len(list), list)
	}
	if !filepath.IsAbs(list[0].Path) {
		t.Errorf("path not absolute: %q", list[0].Path)
	}
	if filepath.Base(list[0].Path) != "a.yml" {
		t.Errorf("top=%q, want a.yml on top", list[0].Path)
	}
}

func TestForget_DropsEntry(t *testing.T) {
	setup(t)
	_ = Remember("/tmp/a.yml")
	_ = Remember("/tmp/b.yml")
	if err := Forget("/tmp/a.yml"); err != nil {
		t.Fatal(err)
	}
	list, _ := Load()
	if len(list) != 1 || filepath.Base(list[0].Path) != "b.yml" {
		t.Fatalf("after forget list=%+v", list)
	}
}

func TestLoad_MissingFileNoError(t *testing.T) {
	setup(t)
	list, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("want empty, got %+v", list)
	}
}

func TestLoad_CorruptFileReturnsEmpty(t *testing.T) {
	dir := setup(t)
	p := filepath.Join(dir, appDir, stateFile)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("corrupt file should be treated as empty; got %+v", list)
	}
}
