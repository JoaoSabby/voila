package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadDefaultsAndRelativePaths(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "voila.yaml")
	if err := os.WriteFile(path, []byte("root: stores\nhistory: /h\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Root != filepath.Join(dir, "stores") || cfg.History != "/h" || cfg.Port != 8765 || cfg.Plan == "" {
		t.Fatalf("config inesperada: %+v", cfg)
	}
}

func TestReadRejectsMissingRoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "voila.yaml")
	if err := os.WriteFile(path, []byte("history: /h\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); err == nil {
		t.Fatal("esperava erro sem root")
	}
}
