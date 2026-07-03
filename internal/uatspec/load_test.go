package uatspec

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_Payment(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "payment.yml"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	s, err := Load(data)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Name != "Payment Service UAT" {
		t.Errorf("Name = %q, want %q", s.Name, "Payment Service UAT")
	}
	if s.Config.HTTP.Timeout != "30s" {
		t.Errorf("timeout = %q, want 30s", s.Config.HTTP.Timeout)
	}
	if g, ok := s.Config.Global["base_url"]; !ok || g.Default != "https://api-staging.example.com" {
		t.Errorf("global.base_url missing or wrong default: %+v", g)
	}
	if pw, ok := s.Config.Global["admin_password"]; !ok || !pw.Sensitive {
		t.Errorf("admin_password not marked sensitive: %+v", pw)
	}
	if len(s.Chains) != 2 {
		t.Fatalf("chains = %d, want 2", len(s.Chains))
	}
	tc1 := s.Chains[0].Tests[0]
	if tc1.ID != "TC-001" || tc1.Mode != "http" || tc1.HTTP == nil {
		t.Errorf("TC-001 malformed: %+v", tc1)
	}
	if tc1.HTTP.Method != "POST" || tc1.HTTP.Headers["Content-Type"] != "application/json" {
		t.Errorf("TC-001 http malformed: %+v", tc1.HTTP)
	}
	tc11 := s.Chains[1].Tests[0]
	if tc11.Mode != "command" || tc11.Command == nil {
		t.Errorf("TC-011 not command mode: %+v", tc11)
	}
	if tc11.Command.Exec != "./seed" || len(tc11.Command.Args) != 1 || tc11.Command.Args[0] != "product" {
		t.Errorf("TC-011 command malformed: %+v", tc11.Command)
	}
	if got := tc11.PostScript; got == "" {
		t.Errorf("TC-011 post_script empty")
	}
}

func TestFindTest(t *testing.T) {
	data, _ := os.ReadFile(filepath.Join("testdata", "payment.yml"))
	s, _ := Load(data)
	ci, ti, ok := s.FindTest("TC-011")
	if !ok || ci != 1 || ti != 0 {
		t.Errorf("FindTest(TC-011) = (%d,%d,%v), want (1,0,true)", ci, ti, ok)
	}
	if _, _, ok := s.FindTest("nope"); ok {
		t.Error("FindTest(nope) returned ok=true")
	}
}
