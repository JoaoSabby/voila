// Package monitor acompanha o pipeline ativo: acha o plano mais recente, le as fontes,
// calcula o estado para a tela e grava o retrato no historico quando o pipeline acaba.
package monitor

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/JoaoSabby/voila/internal/host"
	"github.com/JoaoSabby/voila/internal/source"
)

// Version e a versao do Voilà enviada a tela. O comando voila a preenche com main.version.
var Version = "dev"

// Estados do pipeline.
const (
	StatusRunning     = "running"
	StatusError       = "error"
	StatusDone        = "done"
	StatusInterrupted = "interrupted"
)

// maxLogLines limita o log guardado na memoria e enviado a tela.
// atalho: so as ultimas linhas ficam na memoria e vao para a tela; paginar o log lendo o arquivo se a tela precisar de mais.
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
	Failures []string       `json:"failures,omitempty"` // fontes com falha, mostradas com o ultimo valor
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
	log       *source.Log
	events    *source.Events
	telemetry *source.Telemetry
	process   process
	failed    failures
	saved     string
	isPartial bool // retrato gravado com alguma fonte em falha; refeito quando ela volta
	last      *Pipeline
}

// process identifica o processo do targets; created em milissegundos, zero quando nao ha.
type process struct {
	pid     int
	created int64
}

func newActive(path string, mod time.Time, plan source.Plan) *active {
	return &active{
		planPath:  path,
		planMod:   mod,
		plan:      plan,
		log:       source.NewLog(plan.Path(plan.Sources.Logger), maxLogLines),
		events:    source.NewEvents(plan.Path(plan.Sources.Events)),
		telemetry: source.NewTelemetry(plan.Path(plan.Sources.Telemetry)),
		failed:    failures{},
	}
}

// read le cada fonte em separado e monta o estado: a que falha fica com o ultimo valor lido.
// Devolve nil enquanto os estados dos passos nunca foram lidos.
func (a *active) read(now time.Time, inactive time.Duration) *Pipeline {
	before := a.last
	if before == nil {
		before = &Pipeline{Status: StatusRunning}
	}
	p := &Pipeline{Plan: a.plan, PlanPath: a.planPath, LogFile: a.log.Path()}
	isCurrent := false
	if a.plan.Sources.Adapter == source.AdapterEvents {
		// Estados e metadados vem do mesmo arquivo
		p.Meta = before.Meta
		p.Steps, isCurrent = keep(a.failed, "eventos", before.Steps, func() (map[string]string, error) {
			steps, meta, err := a.events.Read()
			if err == nil {
				p.Meta = meta
			}
			return steps, err
		})
	} else {
		a.process, _ = keep(a.failed, "processo", a.process, func() (process, error) {
			pid, created, err := source.ReadProcess(a.plan.Store)
			return process{pid, created}, err
		})
		p.Steps, isCurrent = keep(a.failed, "progresso", before.Steps, func() (map[string]string, error) {
			return source.ReadProgress(a.plan.Store)
		})
		p.Meta, _ = keep(a.failed, "metadados", before.Meta, func() (map[string]source.Meta, error) {
			return asJSON(source.ReadMeta(a.plan.Store))
		})
	}
	if p.Steps == nil {
		return nil
	}
	// Reexecucao no mesmo store: log e telemetria de rodadas anteriores ficam de fora.
	// O LOG_TIME tem so segundos, por isso o corte e no segundo do inicio do processo.
	created := a.process.created
	since := created / 1000 * 1000
	p.Log, _ = keep(a.failed, "log", before.Log, func() ([]source.LogLine, error) {
		lines, err := a.log.Read()
		return slices.DeleteFunc(lines, func(l source.LogLine) bool {
			t, ok := l["_t"].(int64)
			return ok && t < since
		}), err
	})
	p.Telemetry, _ = keep(a.failed, "telemetria", before.Telemetry, func() (map[string]source.Series, error) {
		series, err := asJSON(a.telemetry.Read(telemetryPoints))
		maps.DeleteFunc(series, func(_ string, s source.Series) bool { return s.Start < since })
		return series, err
	})
	last := a.lastActivity()
	p.Status = before.Status
	if isCurrent {
		// Com estados antigos, um processo ja encerrado pareceria interrompido
		p.Status = status(a.plan, p.Steps, a.process.pid, created, now.Sub(last) > inactive)
	}
	p.Started = a.started(p, created)
	end := now
	if p.Status != StatusRunning {
		end = last
		p.Ended = last.UnixMilli()
	}
	p.Elapsed = max(0, float64(end.UnixMilli()-p.Started)/1000)
	return p
}

// status decide o estado do pipeline pelos estados dos passos.
func status(plan source.Plan, steps map[string]string, pid int, created int64, isQuiet bool) string {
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
	// No erro, o targets encerra os outros workers sem gravar o estado final deles
	dead := pid > 0 && !source.IsProcessAlive(pid, created)
	switch {
	case errored && (!running || dead):
		return StatusError
	// Sem pid (contrato events.jsonl), so o silencio mostra que o processo caiu
	case running && (dead || pid <= 0 && isQuiet):
		return StatusInterrupted
	case running:
		return StatusRunning
	case final == len(plan.Steps):
		return StatusDone
	case dead, isQuiet:
		return StatusInterrupted
	}
	return StatusRunning
}

// started e o primeiro instante conhecido: inicio do processo do targets, log, telemetria
// ou o proprio plano.
func (a *active) started(p *Pipeline, created int64) int64 {
	first := a.planMod.UnixMilli()
	if created > 0 {
		first = min(first, created)
	}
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
