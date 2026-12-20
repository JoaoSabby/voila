// Package config le o arquivo voila.yaml.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Config descreve qual plano o Voilà acompanha, onde guarda o historico e o log, quantos
// processos (RUN) o historico guarda e como serve a tela.
type Config struct {
	PlanFile    string `yaml:"voila_pipeline_plan_file"`
	HistoryDir  string `yaml:"voila_historical_dir"`
	LogDir      string `yaml:"voila_log_file"`
	Host        string `yaml:"host"`
	Port        int    `yaml:"port"`
	HistoryRuns int    `yaml:"voila_history_runs"`
}

// PIDFile e o arquivo com o pid do servico, de nome fixo na pasta de log.
func (c Config) PIDFile() string { return filepath.Join(c.LogDir, "voila.pid") }

// LogFile e o log do servico, de nome fixo na pasta de log.
func (c Config) LogFile() string { return filepath.Join(c.LogDir, "voila.log") }

// Read le e valida o voila.yaml; caminhos relativos ficam relativos ao proprio arquivo.
func Read(path string) (Config, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("lendo %s: %w", path, err)
	}
	cfg := Config{Host: "127.0.0.1", Port: 8765, HistoryRuns: 50}
	if err := yaml.Unmarshal(text, &cfg); err != nil {
		return Config{}, fmt.Errorf("lendo %s: %w", path, err)
	}
	if cfg.PlanFile == "" || cfg.HistoryDir == "" || cfg.LogDir == "" {
		return Config{}, errors.New("voila.yaml: voila_pipeline_plan_file, voila_historical_dir e voila_log_file são obrigatórios")
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, errors.New("voila.yaml: port fora do intervalo")
	}
	if cfg.HistoryRuns < 0 {
		return Config{}, errors.New("voila.yaml: voila_history_runs negativo")
	}
	base := filepath.Dir(path)
	for _, p := range []*string{&cfg.PlanFile, &cfg.HistoryDir, &cfg.LogDir} {
		if !filepath.IsAbs(*p) {
			*p = filepath.Join(base, *p)
		}
	}
	return cfg, nil
}
