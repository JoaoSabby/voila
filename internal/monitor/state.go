// Package monitor acompanha o pipeline ativo: acha o plano mais recente, le as fontes,
// calcula o estado para a tela e grava o retrato no historico quando o pipeline acaba.
package monitor

import (
	"os"
	"path/filepath"
	"time"

	"github.com/JoaoSabby/voila/internal/host"
	"github.com/JoaoSabby/voila/internal/source"
)

// Version e a versao do Voilà.
const Version = "0.1.0"

// Estados do pipeline.
const (
	StatusRunning     = "running"
	StatusError       = "error"
	StatusDone        = "done"
	StatusInterrupted = "interrupted"
)

// maxLogLines limita o log enviado a tela.
// atalho: so as ultimas linhas vao para a tela; paginar o log se um pipeline passar disso.
const maxLogLines = 2000

// telemetryPoints limita as amostras de cada passo enviadas a tela (pico e media usam todas).
const telemetryPoints = 300

// State e o que a tela recebe a cada segundo.
type State struct {
	Voila    string         `json:"voila"`
	Now      int64          `json:"now"`
	Host     host.Snapshot  `json:"host"`
	Pipeline *Pipeline      `json:"pipeline"`
	History  []HistoryEntry `json:"history"`
}

// Pipeline e o estado de um pipeline; e tambem o conteudo do retrato no historico.
type Pipeline struct {
	Status    string                   `json:"status"`
	Started   int64                    `json:"started"`
	Ended     int64                    `json:"ended,omitempty"`
	Elapsed   float64                  `json:"elapsed"`
	PlanPath  string                   `json:"planPath"`
	LogFile   string                   `json:"logFile"`
	Plan      source.Plan              `json:"plan"`
	Steps     map[string]string        `json:"steps"`
	Meta      map[string]source.Meta   `json:"meta"`
	Log       []source.LogLine         `json:"log"`
	Telemetry map[string]source.Series `json:"telemetry"`
}

// active guarda os leitores incrementais do pipeline em acompanhamento.
type active struct {
	planPath  string
	planMod   time.Time
	plan      source.Plan
	log       *source.Tail
	events    *source.Tail
	telemetry *source.Telemetry
	saved     string
}

func newActive(path string, mod time.Time, plan source.Plan) *active {
	return &active{
		planPath:  path,
		planMod:   mod,
		plan:      plan,
		log:       source.NewTail(plan.Path(plan.Sources.Logger)),
		events:    source.NewTail(plan.Path(plan.Sources.Events)),
		telemetry: source.NewTelemetry(plan.Path(plan.Sources.Telemetry)),
	}
}

// read le todas as fontes e monta o estado.
func (a *active) read(now time.Time, inactive time.Duration) (*Pipeline, error) {
	p := &Pipeline{Plan: a.plan, PlanPath: a.planPath, LogFile: a.log.Path()}
	var err error
	pid := 0
	if a.plan.Sources.Adapter == source.AdapterEvents {
		p.Steps, p.Meta, err = source.ReadEvents(a.events)
	} else {
		p.Steps, err = source.ReadProgress(a.plan.Store)
		if err == nil {
			p.Meta, err = source.ReadMeta(a.plan.Store)
		}
		if err == nil {
			pid, err = source.ReadProcessID(a.plan.Store)
		}
	}
	if err != nil {
		return nil, err
	}
	if p.Log, err = source.ReadLog(a.log); err != nil {
		return nil, err
	}
	if len(p.Log) > maxLogLines {
		p.Log = p.Log[len(p.Log)-maxLogLines:]
	}
	if p.Telemetry, err = a.telemetry.Read(telemetryPoints); err != nil {
		return nil, err
	}
	last := a.lastActivity()
	p.Status = status(a.plan, p.Steps, pid, now.Sub(last) > inactive)
	p.Started = a.started(p)
	end := now
	if p.Status != StatusRunning {
		end = last
		p.Ended = last.UnixMilli()
	}
	p.Elapsed = max(0, float64(end.UnixMilli()-p.Started)/1000)
	return p, nil
}

// status decide o estado do pipeline pelos estados dos passos.
func status(plan source.Plan, steps map[string]string, pid int, isQuiet bool) string {
	final, running, errored := 0, false, false
	for _, s := range plan.Steps {
		switch steps[s.Step] {
		case "dispatched":
			running = true
		case "errored":
			errored = true
			final++
		case "completed", "skipped", "canceled":
			final++
		}
	}
	switch {
	case running && pid > 0 && !source.IsProcessAlive(pid):
		return StatusInterrupted
	case running:
		return StatusRunning
	case errored:
		return StatusError
	case final == len(plan.Steps):
		return StatusDone
	case pid > 0 && !source.IsProcessAlive(pid), isQuiet:
		return StatusInterrupted
	}
	return StatusRunning
}

// started e o primeiro instante conhecido: log, telemetria ou o proprio plano.
func (a *active) started(p *Pipeline) int64 {
	first := a.planMod.UnixMilli()
	for _, l := range p.Log {
		if t, ok := l["_t"].(int64); ok && t < first {
			first = t
		}
	}
	for _, s := range p.Telemetry {
		first = min(first, s.Start)
	}
	return first
}

// lastActivity e a gravacao mais recente em qualquer fonte do pipeline.
func (a *active) lastActivity() time.Time {
	last := a.planMod
	paths := []string{
		a.log.Path(),
		a.events.Path(),
		a.plan.Path(a.plan.Sources.Telemetry),
		filepath.Join(a.plan.Store, "meta", "progress"),
		filepath.Join(a.plan.Store, "meta", "meta"),
	}
	files, _ := filepath.Glob(filepath.Join(a.plan.Path(a.plan.Sources.Telemetry), "*.log"))
	for _, path := range append(paths, files...) {
		if info, err := os.Stat(path); err == nil && info.ModTime().After(last) {
			last = info.ModTime()
		}
	}
	return last
}
