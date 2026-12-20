package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadDefaultsAndRelativePaths(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "voila.yaml")
	text := "voila_pipeline_plan_file: plano.json\nvoila_historical_dir: /h\nvoila_log_file: log\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PlanFile != filepath.Join(dir, "plano.json") || cfg.HistoryDir != "/h" || cfg.Port != 8765 || cfg.HistoryRuns != 50 ||
		cfg.PIDFile() != filepath.Join(dir, "log", "voila.pid") || cfg.LogFile() != filepath.Join(dir, "log", "voila.log") {
		t.Fatalf("config inesperada: %+v", cfg)
	}
}

func TestReadRejectsMissingPlanFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "voila.yaml")
	if err := os.WriteFile(path, []byte("voila_historical_dir: /h\nvoila_log_file: /l\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); err == nil {
		t.Fatal("esperava erro sem voila_pipeline_plan_file")
	}
}

func TestReadRejectsNegativeHistoryRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "voila.yaml")
	text := "voila_pipeline_plan_file: p\nvoila_historical_dir: /h\nvoila_log_file: /l\nvoila_history_runs: -1\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); err == nil {
		t.Fatal("esperava erro com voila_history_runs negativo")
	}
}
