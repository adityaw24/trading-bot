package tradingbot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	initial := "# comment stays\nEXCHANGE=indodax   # inline\nFEE=0.003\nQUOTED=\"a b\"\n"
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteEnvFile(path, map[string]string{"FEE": "0.001", "NEW_KEY": "x"}); err != nil {
		t.Fatal(err)
	}
	got, err := ReadEnvFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"EXCHANGE": "indodax", "FEE": "0.001", "QUOTED": "a b", "NEW_KEY": "x"}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("%s = %q, want %q", k, got[k], v)
		}
	}
	data, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(data), "# comment stays\n") {
		t.Fatalf("comment not preserved:\n%s", data)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("perm = %v, want 0600", info.Mode().Perm())
	}
}

func TestReadEnvFileMissing(t *testing.T) {
	got, err := ReadEnvFile(filepath.Join(t.TempDir(), "nope"))
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestUpdateSettingsValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := UpdateSettings(path, map[string]string{"POSITION_SIZE": "abc"}); err == nil {
		t.Fatal("expected error for non-numeric POSITION_SIZE")
	}
	if err := UpdateSettings(path, map[string]string{"UNKNOWN": "1"}); err == nil {
		t.Fatal("expected error for unknown key")
	}
	if err := UpdateSettings(path, map[string]string{"POSITION_SIZE": "250000", "API_KEY": ""}); err != nil {
		t.Fatal(err)
	}
	got, _ := ReadEnvFile(path)
	if got["POSITION_SIZE"] != "250000" {
		t.Fatalf("POSITION_SIZE = %q", got["POSITION_SIZE"])
	}
	if _, ok := got["API_KEY"]; ok {
		t.Fatal("empty secret must not be written")
	}
	groups, _ := GetSettings(path)
	for _, g := range groups {
		for _, f := range g.Fields {
			if f.Type == "secret" && f.Value != "" {
				t.Fatalf("secret %s leaked", f.Key)
			}
		}
	}
}
