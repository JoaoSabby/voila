package main

import (
	"errors"
	"flag"
	"testing"
)

// O comando vem antes das flags; o que sobra depois delas e erro, nunca um serve silencioso
func TestParseArgs(t *testing.T) {
	cases := []struct {
		args    []string
		command string
		config  string
		fails   bool
	}{
		{nil, "serve", "voila.yaml", false},
		{[]string{"stop", "-config", "x.yaml"}, "stop", "x.yaml", false},
		{[]string{"-config", "x.yaml"}, "serve", "x.yaml", false},
		{[]string{"-config", "x.yaml", "stop"}, "", "", true},
		{[]string{"status", "-config", "x.yaml", "extra"}, "", "", true},
		{[]string{"-desconhecida"}, "", "", true},
	}
	for _, c := range cases {
		command, config, err := parseArgs(c.args)
		if (err != nil) != c.fails || command != c.command || config != c.config {
			t.Errorf("%q: %q %q %v", c.args, command, config, err)
		}
	}
	if _, _, err := parseArgs([]string{"-h"}); !errors.Is(err, flag.ErrHelp) {
		t.Errorf("-h: %v", err)
	}
}

// O agente exige plano, store e servidor; as fontes são opcionais
func TestParseAgentArgs(t *testing.T) {
	opt, err := parseAgentArgs([]string{"-plan", "p.json", "-store", "/s", "-url", "http://127.0.0.1:8765", "-log-file", "/l"})
	if err != nil || opt.PlanFile != "p.json" || opt.Store != "/s" || opt.LogFile != "/l" || opt.TelemetryDir != "" {
		t.Fatalf("%+v %v", opt, err)
	}
	for _, args := range [][]string{{"-plan", "p.json", "-store", "/s"}, {"-plan", "p.json", "-store", "/s", "-url", "u", "solto"}} {
		if _, err := parseAgentArgs(args); err == nil {
			t.Errorf("%q: esperava erro", args)
		}
	}
}
