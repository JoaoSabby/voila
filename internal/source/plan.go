// Package source le as fontes de um pipeline: o plano, o store do targets (ou o
// contrato neutro events.jsonl), o log, a telemetria e o retorno dos nos.
package source

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Plan e o JSON gravado pelo primeiro no do pipeline. Descreve o que o store nao diz:
// a hierarquia fase > etapa > operacao, as dependencias e onde ler cada fonte.
type Plan struct {
	PlanVersion int       `json:"PLAN_VERSION"`
	Run         string    `json:"RUN,omitempty"`
	Process     string    `json:"PROCESS"`
	Pipeline    string    `json:"PIPELINE"`
	Detail      string    `json:"DETAIL"`
	Store       string    `json:"STORE"`
	Workers     int       `json:"WORKERS"`
	Services    []Service `json:"SERVICES"`
	Sources     Sources   `json:"SOURCES"`
	Steps       []Step    `json:"STEPS"`
}

// Service e um servico usado pelo pipeline, mostrado no cabecalho.
type Service struct {
	Name    string `json:"NAME"`
	Version string `json:"VERSION"`
	Kind    string `json:"KIND"`
	State   string `json:"STATE"`
}

// Sources diz de onde vem o estado dos passos e onde ficam o log e a telemetria,
// relativos ao store.
type Sources struct {
	Adapter   string `json:"ADAPTER"`
	Logger    string `json:"LOGGER"`
	Telemetry string `json:"TELEMETRY"`
	Events    string `json:"EVENTS"`
}

// Step e um no do DAG.
type Step struct {
	Step      string   `json:"STEP"`
	Operation string   `json:"OPERATION"`
	Phase     string   `json:"PHASE"`
	Stage     string   `json:"STAGE"`
	Depends   []string `json:"DEPENDS"`
}

// Adaptadores aceitos no plano.
const (
	AdapterTargets = "targets"
	AdapterEvents  = "events"
)

// ReadPlan le e valida o plano; campos de fonte ausentes recebem o padrao.
func ReadPlan(path string) (Plan, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return Plan{}, fmt.Errorf("lendo plano %s: %w", path, err)
	}
	var p Plan
	if err := json.Unmarshal(text, &p); err != nil {
		return Plan{}, fmt.Errorf("lendo plano %s: %w", path, err)
	}
	if p.Store == "" {
		p.Store = filepath.Dir(filepath.Dir(path))
	}
	if p.Workers < 1 {
		p.Workers = 1
	}
	setDefault(&p.Sources.Adapter, AdapterTargets)
	setDefault(&p.Sources.Logger, "logger/pipeline.log")
	setDefault(&p.Sources.Telemetry, "telemetry")
	setDefault(&p.Sources.Events, "events.jsonl")
	if err := validatePlan(p); err != nil {
		return Plan{}, fmt.Errorf("plano %s: %w", path, err)
	}
	return p, nil
}

func setDefault(field *string, value string) {
	if *field == "" {
		*field = value
	}
}

func validatePlan(p Plan) error {
	if p.Sources.Adapter != AdapterTargets && p.Sources.Adapter != AdapterEvents {
		return fmt.Errorf("SOURCES.ADAPTER %q desconhecido", p.Sources.Adapter)
	}
	if len(p.Steps) == 0 {
		return fmt.Errorf("STEPS vazio")
	}
	seen := make(map[string]bool, len(p.Steps))
	for _, s := range p.Steps {
		if s.Step == "" || seen[s.Step] {
			return fmt.Errorf("STEP vazio ou repetido: %q", s.Step)
		}
		seen[s.Step] = true
	}
	for _, s := range p.Steps {
		for _, d := range s.Depends {
			if !seen[d] {
				return fmt.Errorf("STEP %q depende de %q, que não está no plano", s.Step, d)
			}
		}
	}
	return nil
}

// Path resolve um caminho de fonte relativo ao store.
func (p Plan) Path(rel string) string {
	if filepath.IsAbs(rel) {
		return rel
	}
	return filepath.Join(p.Store, rel)
}
