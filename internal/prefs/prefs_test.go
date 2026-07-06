package prefs

import (
	"os"
	"path/filepath"
	"testing"
)

func withTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	SetBaseDirForTest(dir)
	t.Cleanup(func() { SetBaseDirForTest("") })
	return dir
}

func TestLoad_MissingReturnsDefault(t *testing.T) {
	withTempDir(t)
	l, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	def := Default()
	if l != def {
		t.Errorf("missing file: got %+v, want default %+v", l, def)
	}
}

func TestSave_ReadsBack(t *testing.T) {
	withTempDir(t)
	want := Layout{BuildLeftFrac: 0.4, RunLeftFrac: 0.6, DrawerHeight: 300}
	if err := Save(want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != want {
		t.Errorf("round-trip: got %+v, want %+v", got, want)
	}
}

func TestSave_ClampsFractions(t *testing.T) {
	withTempDir(t)
	if err := Save(Layout{BuildLeftFrac: 0.02, RunLeftFrac: 0.99}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.BuildLeftFrac != minFrac {
		t.Errorf("BuildLeftFrac clamp: got %v, want %v", got.BuildLeftFrac, minFrac)
	}
	if got.RunLeftFrac != maxFrac {
		t.Errorf("RunLeftFrac clamp: got %v, want %v", got.RunLeftFrac, maxFrac)
	}
}

func TestSave_ClampsDrawer(t *testing.T) {
	withTempDir(t)
	if err := Save(Layout{BuildLeftFrac: 0.5, RunLeftFrac: 0.75, DrawerHeight: 30}); err != nil {
		t.Fatalf("Save low: %v", err)
	}
	got, err := Load()
	if err != nil {
		t.Fatalf("Load low: %v", err)
	}
	if got.DrawerHeight != minDrawerHeight {
		t.Errorf("DrawerHeight low clamp: got %v, want %v", got.DrawerHeight, minDrawerHeight)
	}
	if err := Save(Layout{BuildLeftFrac: 0.5, RunLeftFrac: 0.75, DrawerHeight: 900}); err != nil {
		t.Fatalf("Save high: %v", err)
	}
	got, err = Load()
	if err != nil {
		t.Fatalf("Load high: %v", err)
	}
	if got.DrawerHeight != maxDrawerHeight {
		t.Errorf("DrawerHeight high clamp: got %v, want %v", got.DrawerHeight, maxDrawerHeight)
	}
}

func TestLoad_CorruptFallsBackToDefault(t *testing.T) {
	dir := withTempDir(t)
	appPath := filepath.Join(dir, appDir)
	if err := os.MkdirAll(appPath, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(appPath, stateFile),
		[]byte("{not json"), 0o600); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}
	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != Default() {
		t.Errorf("corrupt: got %+v, want default %+v", got, Default())
	}
}
