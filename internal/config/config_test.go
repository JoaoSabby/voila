package config

import (
	"os"
	"path/filepath"
	"testing"
)

// writeConfig grava um voila.yaml numa pasta temporária e devolve o caminho.
func writeConfig(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "voila.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadDefaultsAndRelativePaths(t *testing.T) {
	path := writeConfig(t, "voila_historical_dir: /h\nvoila_log_file: log\n")
	dir := filepath.Dir(path)
	cfg, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HistoryDir != "/h" || cfg.Host != "127.0.0.1" || cfg.Port != 8765 || cfg.HistoryRuns != 50 || cfg.TokenFile != "" || cfg.HasTLS() ||
		cfg.PIDFile() != filepath.Join(dir, "log", "voila.pid") || cfg.LogFile() != filepath.Join(dir, "log", "voila.log") {
		t.Fatalf("config inesperada: %+v", cfg)
	}
}

func TestReadRejects(t *testing.T) {
	cases := map[string]string{
		"sem historico":          "voila_log_file: /l\n",
		"historico negativo":     "voila_historical_dir: /h\nvoila_log_file: /l\nvoila_history_runs: -1\n",
		"porta":                  "voila_historical_dir: /h\nvoila_log_file: /l\nport: 70000\n",
		"rede sem segredo":       "voila_historical_dir: /h\nvoila_log_file: /l\nhost: 0.0.0.0\nvoila_tls_cert_file: c\nvoila_tls_key_file: k\n",
		"rede sem TLS":           "voila_historical_dir: /h\nvoila_log_file: /l\nhost: 0.0.0.0\nvoila_api_token_file: t\n",
		"certificado sem chave":  "voila_historical_dir: /h\nvoila_log_file: /l\nvoila_tls_cert_file: c\n",
		"log no historico":       "voila_historical_dir: /h\nvoila_log_file: /h/log\n",
		"log igual ao historico": "voila_historical_dir: /h\nvoila_log_file: /h\n",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Read(writeConfig(t, text)); err == nil {
				t.Fatal("esperava erro")
			}
		})
	}
}

// Fora do loopback, com segredo e TLS, o servidor sobe; os caminhos ficam relativos ao arquivo
func TestReadNetworkWithCredential(t *testing.T) {
	path := writeConfig(t, "voila_historical_dir: /h\nvoila_log_file: /l\nhost: 0.0.0.0\nvoila_api_token_file: segredo\nvoila_tls_cert_file: c.pem\nvoila_tls_key_file: k.pem\n")
	cfg, err := Read(path)
	if err != nil || cfg.TokenFile != filepath.Join(filepath.Dir(path), "segredo") || !cfg.HasTLS() {
		t.Fatalf("%+v %v", cfg, err)
	}
	for host, want := range map[string]bool{"127.0.0.1": true, "::1": true, "localhost": true, "0.0.0.0": false, "10.0.0.5": false} {
		if IsLoopback(host) != want {
			t.Errorf("%s: esperado %v", host, want)
		}
	}
}
