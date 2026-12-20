// Package config lê o arquivo voila.yaml.
package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config descreve onde o Voilà guarda o histórico e o log, quantas execuções (RUN) o histórico
// guarda, em que endereço serve a página e a API e, fora do loopback, o segredo e o TLS da API.
type Config struct {
	HistoryDir  string `yaml:"voila_historical_dir"`
	LogDir      string `yaml:"voila_log_file"`
	Host        string `yaml:"host"`
	Port        int    `yaml:"port"`
	HistoryRuns int    `yaml:"voila_history_runs"`
	TokenFile   string `yaml:"voila_api_token_file"`
	TLSCertFile string `yaml:"voila_tls_cert_file"`
	TLSKeyFile  string `yaml:"voila_tls_key_file"`
}

// PIDFile é o arquivo com o pid do serviço, de nome fixo na pasta de log.
func (c Config) PIDFile() string { return filepath.Join(c.LogDir, "voila.pid") }

// LogFile é o log do serviço, de nome fixo na pasta de log.
func (c Config) LogFile() string { return filepath.Join(c.LogDir, "voila.log") }

// HasTLS diz se o servidor responde por HTTPS.
func (c Config) HasTLS() bool { return c.TLSCertFile != "" }

// Read lê e valida o voila.yaml; caminhos relativos ficam relativos ao próprio arquivo.
func Read(path string) (Config, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("lendo %s: %w", path, err)
	}
	cfg := Config{Host: "127.0.0.1", Port: 8765, HistoryRuns: 50}
	if err := yaml.Unmarshal(text, &cfg); err != nil {
		return Config{}, fmt.Errorf("lendo %s: %w", path, err)
	}
	if cfg.HistoryDir == "" || cfg.LogDir == "" {
		return Config{}, errors.New("voila.yaml: voila_historical_dir e voila_log_file são obrigatórios")
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, errors.New("voila.yaml: port fora do intervalo")
	}
	if cfg.HistoryRuns < 0 {
		return Config{}, errors.New("voila.yaml: voila_history_runs negativo")
	}
	if (cfg.TLSCertFile == "") != (cfg.TLSKeyFile == "") {
		return Config{}, errors.New("voila.yaml: voila_tls_cert_file e voila_tls_key_file vão juntos")
	}
	if !IsLoopback(cfg.Host) && (cfg.TokenFile == "" || !cfg.HasTLS()) {
		return Config{}, fmt.Errorf("voila.yaml: com host %q, fora do loopback, a API exige voila_api_token_file, voila_tls_cert_file e voila_tls_key_file", cfg.Host)
	}
	base := filepath.Dir(path)
	for _, p := range []*string{&cfg.HistoryDir, &cfg.LogDir, &cfg.TokenFile, &cfg.TLSCertFile, &cfg.TLSKeyFile} {
		if *p != "" && !filepath.IsAbs(*p) {
			*p = filepath.Join(base, *p)
		}
	}
	// Cada pasta de primeiro nível do histórico é uma execução, apagada quando fica antiga
	if rel, err := filepath.Rel(cfg.HistoryDir, cfg.LogDir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return Config{}, errors.New("voila.yaml: voila_log_file não pode ficar dentro de voila_historical_dir")
	}
	return cfg, nil
}

// IsLoopback diz se o endereço só aceita conexões da própria máquina.
func IsLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
