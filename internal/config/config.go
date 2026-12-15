// Package config le o arquivo voila.yaml.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Config descreve onde o Voilà procura os pipelines e como serve a tela.
type Config struct {
	Root            string `yaml:"root"`
	Plan            string `yaml:"plan"`
	History         string `yaml:"history"`
	Host            string `yaml:"host"`
	Port            int    `yaml:"port"`
	ScanSeconds     int    `yaml:"scan_seconds"`
	InactiveMinutes int    `yaml:"inactive_minutes"`
	IdleExitMinutes int    `yaml:"idle_exit_minutes"`
	PIDFile         string `yaml:"pid_file"`
	LogFile         string `yaml:"log_file"`
}

// Read le e valida o voila.yaml; caminhos relativos ficam relativos ao proprio arquivo.
func Read(path string) (Config, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("lendo %s: %w", path, err)
	}
	cfg := Config{
		Plan:            "*/*/logger/monitor_plan.json",
		Host:            "127.0.0.1",
		Port:            8765,
		ScanSeconds:     2,
		InactiveMinutes: 30,
		PIDFile:         "voila.pid",
		LogFile:         "voila.log",
	}
	if err := yaml.Unmarshal(text, &cfg); err != nil {
		return Config{}, fmt.Errorf("lendo %s: %w", path, err)
	}
	if cfg.Root == "" || cfg.History == "" {
		return Config{}, errors.New("voila.yaml: root e history são obrigatórios")
	}
	if _, err := filepath.Match(cfg.Plan, ""); err != nil {
		return Config{}, fmt.Errorf("voila.yaml: plan inválido: %w", err)
	}
	if cfg.Port < 1 || cfg.Port > 65535 || cfg.ScanSeconds < 1 || cfg.InactiveMinutes < 1 || cfg.IdleExitMinutes < 0 {
		return Config{}, errors.New("voila.yaml: port, scan_seconds, inactive_minutes ou idle_exit_minutes fora do intervalo")
	}
	base := filepath.Dir(path)
	for _, p := range []*string{&cfg.Root, &cfg.History, &cfg.PIDFile, &cfg.LogFile} {
		if !filepath.IsAbs(*p) {
			*p = filepath.Join(base, *p)
		}
	}
	return cfg, nil
}
