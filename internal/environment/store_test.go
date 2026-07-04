package environment

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alphanusa/uatron/internal/model"
)

func makeDecl(keys ...string) map[string]model.Input {
	m := map[string]model.Input{}
	for _, k := range keys {
		m[k] = model.Input{Type: "text", Default: "default-" + k}
	}
	return m
}

// writeYml creates a stub uat.yml so Open has a real path to work
// with. The file's contents are irrelevant — the store only uses the
// path to derive dir + base.
func writeYml(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "uat.yml")
	if err := os.WriteFile(path, []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpen_BootstrapsDefault(t *testing.T) {
	dir := t.TempDir()
	path := writeYml(t, dir)
	decl := makeDecl("base_url", "user")
	s, err := Open(path, decl)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	envs := s.List()
	if len(envs) != 1 {
		t.Fatalf("got %d envs, want 1", len(envs))
	}
	e := envs[0]
	if e.Name != "default" {
		t.Errorf("name=%q, want default", e.Name)
	}
	if e.Global["base_url"] != "default-base_url" {
		t.Errorf("base_url=%v", e.Global["base_url"])
	}
	if s.ActiveID() != e.ID {
		t.Errorf("active=%q, want %q", s.ActiveID(), e.ID)
	}
	// Cache file exists + hidden.
	files, _ := os.ReadDir(dir)
	var envFile string
	for _, f := range files {
		if strings.HasPrefix(f.Name(), ".uat.") && strings.HasSuffix(f.Name(), ".uatrun") {
			envFile = f.Name()
			break
		}
	}
	if envFile == "" {
		t.Fatal("no env cache file created")
	}
}

func TestOpen_RestoresFromCache(t *testing.T) {
	dir := t.TempDir()
	path := writeYml(t, dir)
	// Hand-craft two env files.
	e1 := &Env{ID: "aaaa1111", Name: "default", Global: map[string]any{"base_url": "x"}}
	e2 := &Env{ID: "bbbb2222", Name: "staging", Global: map[string]any{"base_url": "y"}}
	for _, e := range []*Env{e1, e2} {
		b, _ := json.Marshal(e)
		p := filepath.Join(dir, ".uat."+e.ID+".uatrun")
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Active marker → e2.
	if err := os.WriteFile(filepath.Join(dir, ".uat.uatrun-active"), []byte(e2.ID), 0o600); err != nil {
		t.Fatal(err)
	}

	s, err := Open(path, makeDecl("base_url"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(s.List()) != 2 {
		t.Fatalf("envs=%d", len(s.List()))
	}
	if s.ActiveID() != e2.ID {
		t.Errorf("active=%q, want %q", s.ActiveID(), e2.ID)
	}
	if s.Active().Global["base_url"] != "y" {
		t.Errorf("active.base_url=%v", s.Active().Global["base_url"])
	}
}

func TestCreate_SeedsFromDefaults(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(writeYml(t, dir), makeDecl("base_url", "user"))
	e, err := s.Create("staging")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if e.Global["base_url"] != "default-base_url" {
		t.Errorf("seed base_url=%v", e.Global["base_url"])
	}
	if e.Global["user"] != "default-user" {
		t.Errorf("seed user=%v", e.Global["user"])
	}
}

func TestRename_KeepsIDAndFilename(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(writeYml(t, dir), makeDecl("base_url"))
	def := s.Active()
	oldPath := filepath.Join(dir, ".uat."+def.ID+".uatrun")
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatal("cache file missing before rename")
	}
	// Add a second env so uniqueness has something to bounce off.
	if _, err := s.Create("staging"); err != nil {
		t.Fatal(err)
	}
	// Duplicate (case-insensitive) rejected.
	if err := s.Rename(def.ID, "STAGING"); err == nil {
		t.Fatal("expected rename to reject duplicate")
	}
	// Legit rename.
	if err := s.Rename(def.ID, "prod"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatalf("cache file moved on rename: %v", err)
	}
	envs := s.List()
	found := false
	for _, e := range envs {
		if e.ID == def.ID && e.Name == "prod" {
			found = true
		}
	}
	if !found {
		t.Fatalf("rename didn't stick: %+v", envs)
	}
}

func TestDelete_LastAutoRecreatesDefault(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(writeYml(t, dir), makeDecl("base_url"))
	def := s.Active()
	if err := s.Delete(def.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	envs := s.List()
	if len(envs) != 1 {
		t.Fatalf("after delete-last, envs=%d", len(envs))
	}
	if envs[0].Name != "default" {
		t.Errorf("recreated env name=%q", envs[0].Name)
	}
	if envs[0].ID == def.ID {
		t.Errorf("recreated env re-used old ID %q", def.ID)
	}
}

func TestDelete_SwitchesActive(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(writeYml(t, dir), makeDecl("base_url"))
	e2, _ := s.Create("staging")
	if err := s.SetActive(e2.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(e2.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if s.ActiveID() == e2.ID {
		t.Errorf("active still points to deleted env")
	}
	if s.Active() == nil {
		t.Errorf("no active env after delete")
	}
}

func TestSetValue_Persists(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(writeYml(t, dir), makeDecl("base_url"))
	def := s.Active()
	if err := s.SetValue(def.ID, "base_url", "https://prod"); err != nil {
		t.Fatalf("SetValue: %v", err)
	}
	// Reopen and check.
	s2, err := Open(filepath.Join(dir, "uat.yml"), makeDecl("base_url"))
	if err != nil {
		t.Fatalf("Reopen: %v", err)
	}
	got := s2.Active().Global["base_url"]
	if got != "https://prod" {
		t.Errorf("after reopen base_url=%v", got)
	}
}

func TestSetValue_UnknownKey(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(writeYml(t, dir), makeDecl("base_url"))
	err := s.SetValue(s.ActiveID(), "not_declared", "x")
	if err == nil {
		t.Fatal("expected error on unknown key")
	}
}

func TestOpen_EnsuresGitignore(t *testing.T) {
	dir := t.TempDir()
	_, _ = Open(writeYml(t, dir), makeDecl("base_url"))
	gi, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	if !strings.Contains(string(gi), ".*.uatrun") {
		t.Errorf(".gitignore lacks pattern:\n%s", gi)
	}
	if !strings.Contains(string(gi), ".*.uatrun-active") {
		t.Errorf(".gitignore lacks active pattern:\n%s", gi)
	}
	// Re-Open — no duplication.
	_, _ = Open(filepath.Join(dir, "uat.yml"), makeDecl("base_url"))
	gi2, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	// Count occurrences.
	if strings.Count(string(gi2), ".*.uatrun\n") > 1 {
		t.Errorf(".gitignore duplicated pattern:\n%s", gi2)
	}
}

func TestReseed_DropsRemovedGlobals(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(writeYml(t, dir), makeDecl("base_url", "user"))
	def := s.Active()
	_ = s.SetValue(def.ID, "user", "alice")
	// Reseed with just base_url — user should disappear; a new key
	// "token" appears with its default.
	newDecl := makeDecl("base_url", "token")
	s.Reseed(newDecl)
	envs := s.List()
	got := envs[0].Global
	if _, has := got["user"]; has {
		t.Errorf("Reseed didn't drop stale key user; got=%v", got)
	}
	if got["token"] != "default-token" {
		t.Errorf("Reseed didn't seed new key token; got=%v", got)
	}
}

func TestSetVerdict_Persists(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(writeYml(t, dir), makeDecl("base_url"))
	id := s.ActiveID()
	entry := VerdictEntry{Value: "pass", Note: "manual OK", At: time.Now().UTC()}
	if err := s.SetVerdict(id, 0, 1, entry); err != nil {
		t.Fatalf("SetVerdict: %v", err)
	}
	// Reopen — verdict must still be there.
	s2, _ := Open(filepath.Join(dir, "uat.yml"), makeDecl("base_url"))
	got := s2.Active().Verdicts[0][1]
	if got.Value != "pass" || got.Note != "manual OK" {
		t.Errorf("after reopen verdict=%+v", got)
	}

	// Empty value + note deletes.
	if err := s2.SetVerdict(id, 0, 1, VerdictEntry{}); err != nil {
		t.Fatalf("SetVerdict (delete): %v", err)
	}
	s3, _ := Open(filepath.Join(dir, "uat.yml"), makeDecl("base_url"))
	if _, ok := s3.Active().Verdicts[0][1]; ok {
		t.Errorf("verdict didn't delete on reopen: %+v", s3.Active().Verdicts)
	}
}

func TestChainParams_Persist(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(writeYml(t, dir), makeDecl("base_url"))
	id := s.ActiveID()
	if err := s.SetChainParamOverride(id, 0, "who", "ui"); err != nil {
		t.Fatalf("SetChainParamOverride: %v", err)
	}
	s2, _ := Open(filepath.Join(dir, "uat.yml"), makeDecl("base_url"))
	if s2.Active().ChainParams[0]["who"] != "ui" {
		t.Errorf("after reopen chain params=%v", s2.Active().ChainParams)
	}
	// Clear.
	if err := s2.ClearChainParamOverrides(id, 0); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	s3, _ := Open(filepath.Join(dir, "uat.yml"), makeDecl("base_url"))
	if _, ok := s3.Active().ChainParams[0]; ok {
		t.Errorf("clear didn't stick: %v", s3.Active().ChainParams)
	}
}

func TestStoreReport_Persists(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(writeYml(t, dir), makeDecl("base_url"))
	id := s.ActiveID()
	blob := json.RawMessage(`{"status":200,"body":"ok"}`)
	if err := s.StoreReport(id, 0, 1, blob); err != nil {
		t.Fatalf("StoreReport: %v", err)
	}
	s2, _ := Open(filepath.Join(dir, "uat.yml"), makeDecl("base_url"))
	got := s2.Active().LastReports[0][1]
	// MarshalIndent reformats the embedded RawMessage — compare
	// structurally instead of byte-for-byte.
	var origParsed, gotParsed any
	if err := json.Unmarshal(blob, &origParsed); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got, &gotParsed); err != nil {
		t.Fatalf("unmarshal round-trip: %v; raw=%s", err, got)
	}
	if fmt.Sprintf("%v", origParsed) != fmt.Sprintf("%v", gotParsed) {
		t.Errorf("after reopen report=%v want %v", gotParsed, origParsed)
	}
	// nil drops.
	if err := s2.StoreReport(id, 0, 1, nil); err != nil {
		t.Fatalf("StoreReport nil: %v", err)
	}
	s3, _ := Open(filepath.Join(dir, "uat.yml"), makeDecl("base_url"))
	if _, ok := s3.Active().LastReports[0][1]; ok {
		t.Errorf("nil didn't drop")
	}
}

func TestStoreVarsSnapshot_Persists(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(writeYml(t, dir), makeDecl("base_url"))
	id := s.ActiveID()
	if err := s.StoreVarsSnapshot(id, 0, map[string]any{"token": "abc"}); err != nil {
		t.Fatalf("StoreVarsSnapshot: %v", err)
	}
	s2, _ := Open(filepath.Join(dir, "uat.yml"), makeDecl("base_url"))
	if s2.Active().Vars[0]["token"] != "abc" {
		t.Errorf("after reopen vars=%v", s2.Active().Vars)
	}
	// Empty map drops.
	if err := s2.StoreVarsSnapshot(id, 0, map[string]any{}); err != nil {
		t.Fatalf("StoreVarsSnapshot empty: %v", err)
	}
	s3, _ := Open(filepath.Join(dir, "uat.yml"), makeDecl("base_url"))
	if _, ok := s3.Active().Vars[0]; ok {
		t.Errorf("empty didn't drop: %v", s3.Active().Vars)
	}
}

func TestPerEnvIsolation_Verdicts(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(writeYml(t, dir), makeDecl("base_url"))
	staging, _ := s.Create("staging")
	_ = s.SetVerdict(s.ActiveID(), 0, 0, VerdictEntry{Value: "pass"})
	_ = s.SetVerdict(staging.ID, 0, 0, VerdictEntry{Value: "failed"})
	envs := s.List()
	var def, stg *Env
	for _, e := range envs {
		if e.Name == "default" {
			def = e
		} else if e.Name == "staging" {
			stg = e
		}
	}
	if def.Verdicts[0][0].Value != "pass" {
		t.Errorf("default verdict polluted: %+v", def.Verdicts)
	}
	if stg.Verdicts[0][0].Value != "failed" {
		t.Errorf("staging verdict polluted: %+v", stg.Verdicts)
	}
}

func TestOpen_UserdataFallbackWhenProjectReadOnly(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("running as root can write everywhere; test only meaningful for a non-root uid")
	}
	// Point the fake config dir at t.TempDir() so we don't touch the
	// user's real ~/.config on this test.
	userdata := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", userdata)

	proj := t.TempDir()
	ymlPath := writeYml(t, proj)
	// Make project dir read-only for its owner. Restore in cleanup so
	// t.TempDir() can nuke it.
	if err := os.Chmod(proj, 0o500); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(proj, 0o700) })

	s, err := Open(ymlPath, makeDecl("base_url"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if s.Location() != CacheInUserdata {
		t.Fatalf("location=%q, want userdata", s.Location())
	}
	// Cache file must exist under userdata, not project.
	projFiles, _ := os.ReadDir(proj)
	for _, f := range projFiles {
		if strings.HasSuffix(f.Name(), ".uatrun") {
			t.Errorf("stray cache in read-only project: %s", f.Name())
		}
	}
}

// Bonus: existing gitignore is preserved (no clobber).
func TestOpen_KeepsExistingGitignore(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("node_modules/\ndist/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = Open(writeYml(t, dir), makeDecl("base_url"))
	gi, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if !strings.Contains(string(gi), "node_modules/") {
		t.Errorf("Open clobbered existing .gitignore:\n%s", gi)
	}
	if !strings.Contains(string(gi), ".*.uatrun") {
		t.Errorf("Open didn't append env pattern:\n%s", gi)
	}
}
