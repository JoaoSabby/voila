// Package monitor guarda o estado dos pipelines montado a partir dos registros recebidos pela
// API, calcula o que a página mostra e grava o retrato no histórico quando um pipeline acaba.
package monitor

import (
	"maps"
	"slices"
	"time"

	"github.com/JoaoSabby/voila/internal/host"
	"github.com/JoaoSabby/voila/internal/protocol"
	"github.com/JoaoSabby/voila/internal/source"
)

// Version é a versão do Voilà enviada à página. O comando voila a preenche com main.version.
var Version = "dev"

// Estados do pipeline.
const (
	StatusRunning     = "running"
	StatusError       = "error"
	StatusDone        = "done"
	StatusInterrupted = "interrupted"
)

// maxLogLines limita as linhas do log e de cada worker guardadas na memória e enviadas à página.
// shortcut: só as últimas linhas ficam na memória; paginar o log se a página precisar de mais.
const maxLogLines = 2000

// telemetryPoints limita as amostras de cada passo enviadas à página (pico e média usam todas).
const telemetryPoints = 300

// State é o que a página recebe a cada segundo.
type State struct {
	Voila    string         `json:"voila"`
	Now      int64          `json:"now"`
	Host     host.Snapshot  `json:"host"`
	Pipeline *Pipeline      `json:"pipeline"`
	History  []HistoryEntry `json:"history"`
	Failures []string       `json:"failures,omitempty"` // fontes com falha, mostradas com o último valor
}

// Pipeline é o estado de um pipeline; é também o conteúdo do retrato no histórico.
type Pipeline struct {
	Status    string                  `json:"status"`
	Started   int64                   `json:"started"`
	Ended     int64                   `json:"ended,omitempty"`
	Elapsed   float64                 `json:"elapsed"`
	PlanID    string                  `json:"planId"`
	Plan      protocol.Plan           `json:"plan"`
	Steps     map[string]string       `json:"steps"`
	Meta      map[string]Meta         `json:"meta"`
	Log       []source.LogLine        `json:"log"`
	Telemetry map[string]Series       `json:"telemetry"`
	WorkerLog map[string][]WorkerLine `json:"workerLog"`
}

// Meta é o resultado de um passo que já terminou, com os campos do meta/meta do targets.
type Meta = source.Meta

// Series é a telemetria de um passo: t em segundos desde start, core em %, rss e peak em MB.
type Series struct {
	Start  int64     `json:"start"`
	T      []float64 `json:"t"`
	Core   []float64 `json:"core"`
	RSS    []float64 `json:"rss"`
	Peak   float64   `json:"peak"`
	PeakAt float64   `json:"peakAt"`
	Mean   float64   `json:"mean"`
}

// WorkerLine é uma linha da saída de um worker do crew; t em milissegundos e time na hora
// local do servidor, para a página não depender do fuso do navegador.
type WorkerLine struct {
	T       int64  `json:"t"`
	Time    string `json:"time"`
	Stream  string `json:"stream"`
	Message string `json:"message"`
}

// Object é a prévia do retorno de um nó: colunas, total de linhas e as primeiras linhas.
type Object = source.Object

// sample é uma amostra de telemetria; at em milissegundos, rss em MB.
type sample struct {
	at   int64
	core float64
	rss  float64
}

// tracked é um pipeline recebido pela API e o que os registros dele contaram até agora.
type tracked struct {
	id         string
	plan       protocol.Plan
	body       []byte // plano canônico, para reconhecer o mesmo PUT repetido
	received   time.Time
	lastSeq    int64
	lastRecord time.Time // chegada do último registro, que mede o silêncio
	first      int64     // primeiro instante do pipeline em milissegundos; zero quando não há
	last       int64     // último instante informado em milissegundos
	end        string
	steps      map[string]string
	meta       map[string]Meta
	log        []source.LogLine
	logCount   int
	samples    map[string][]sample
	objects    map[string]Object
	workers    map[string][]WorkerLine
	saved      string // snapshotKey do último retrato gravado
}

// newTracked começa o acompanhamento de um plano recebido em now.
func newTracked(id string, plan protocol.Plan, body []byte, now time.Time) *tracked {
	return &tracked{
		id: id, plan: plan, body: body, received: now, lastRecord: now,
		steps: map[string]string{}, meta: map[string]Meta{}, samples: map[string][]sample{},
		objects: map[string]Object{}, workers: map[string][]WorkerLine{},
	}
}

// apply aplica um registro já validado; devolve falso quando o KIND é desconhecido.
func (t *tracked) apply(r protocol.Record) bool {
	at, _ := r.Instant()
	ms := at.UnixMilli()
	t.lastSeq = r.Seq
	t.last = max(t.last, ms)
	// O sinal de vida antes do tar_make (PID zero) não marca o início do pipeline
	if r.Kind != protocol.KindAlive || r.PID > 0 {
		if t.first == 0 || ms < t.first {
			t.first = ms
		}
	}
	switch r.Kind {
	case protocol.KindStep:
		t.steps[r.Step] = r.State
		if r.State != protocol.StepDispatched {
			t.meta[r.Step] = Meta{Seconds: r.Seconds, Bytes: r.Bytes, Format: r.Format, Time: r.Time, Warnings: r.Warnings, Error: r.Error}
		}
	case protocol.KindLog:
		line := r.Line
		// LOG_TIME com fuso vai para a hora local, como o que o logger do R grava sem fuso
		if text, ok := line["LOG_TIME"].(string); ok {
			if zoned, err := time.Parse(time.RFC3339Nano, text); err == nil {
				line["LOG_TIME"] = zoned.Local().Format("2006-01-02 15:04:05.000")
			}
		}
		line["_t"], line["_n"] = ms, t.logCount
		t.logCount++
		t.log = appendLast(t.log, line, maxLogLines)
	case protocol.KindTelemetry:
		t.samples[r.Step] = append(t.samples[r.Step], sample{ms, r.CPU, r.RSS / 1048576})
	case protocol.KindObject:
		// Listas vazias em vez de nil: no JSON saem como [], que a página percorre sem erro
		obj := Object{Columns: r.Columns, Rows: r.Rows, NumRows: r.NumRows}
		if obj.Columns == nil {
			obj.Columns = []string{}
		}
		if obj.Rows == nil {
			obj.Rows = [][]string{}
		}
		t.objects[r.Step] = obj
	case protocol.KindWorkerLog:
		t.workers[r.Worker] = appendLast(t.workers[r.Worker], WorkerLine{ms, at.Local().Format(time.TimeOnly), r.Stream, r.Message}, maxLogLines)
	case protocol.KindEnd:
		t.end = r.State
	case protocol.KindAlive:
	default:
		return false
	}
	return true
}

// appendLast acrescenta v e guarda só os últimos keep valores.
func appendLast[T any](list []T, v T, keep int) []T {
	list = append(list, v)
	if over := len(list) - keep; over > 0 {
		list = slices.Delete(list, 0, over)
	}
	return list
}

// status decide o estado do pipeline pelos estados dos passos, pelo registro de fim e pelo
// silêncio além do limite do protocolo.
func (t *tracked) status(now time.Time) string {
	final, running, errored := 0, false, false
	for _, s := range t.plan.Steps {
		switch state := t.steps[s.Step]; {
		case state == protocol.StepDispatched:
			running = true
		case state == protocol.StepErrored:
			errored = true
			final++
		case protocol.IsFinal(state):
			final++
		}
	}
	stopped := t.end != "" || now.Sub(t.lastRecord) > protocol.SilenceLimit
	switch {
	// No erro, o targets encerra os outros workers sem gravar o estado final deles
	case errored && (!running || stopped):
		return StatusError
	case final == len(t.plan.Steps):
		return StatusDone
	case stopped:
		return StatusInterrupted
	}
	return StatusRunning
}

// snapshotKey identifica o retrato de um estado final. O registro de fim entra na chave porque
// chega depois do último passo: o retrato é regravado com o que veio no meio do caminho.
func (t *tracked) snapshotKey(status string) string {
	return status + "|" + t.end
}

// pipeline monta o estado do pipeline para a página e para o retrato.
func (t *tracked) pipeline(now time.Time) *Pipeline {
	p := &Pipeline{
		Status: t.status(now), PlanID: t.id, Plan: t.plan,
		Steps: maps.Clone(t.steps), Meta: maps.Clone(t.meta), Log: slices.Clone(t.log),
		WorkerLog: make(map[string][]WorkerLine, len(t.workers)),
		Telemetry: make(map[string]Series, len(t.samples)),
	}
	// Cópias: a página serializa o estado fora da trava, enquanto novos registros chegam
	for worker, lines := range t.workers {
		p.WorkerLog[worker] = slices.Clone(lines)
	}
	for step, list := range t.samples {
		p.Telemetry[step] = series(list, telemetryPoints)
	}
	p.Started = t.first
	if p.Started == 0 {
		p.Started = t.received.UnixMilli()
	}
	end := now.UnixMilli()
	if p.Status != StatusRunning {
		end = max(t.last, p.Started)
		p.Ended = end
	}
	p.Elapsed = max(0, float64(end-p.Started)/1000)
	return p
}

// series resume as amostras de um passo, reduzidas a no máximo points (pico e média vêm de todas).
func series(list []sample, points int) Series {
	s := Series{Start: list[0].at}
	var sum float64
	for _, v := range list {
		t := float64(v.at-s.Start) / 1000
		s.T, s.Core, s.RSS = append(s.T, t), append(s.Core, v.core), append(s.RSS, v.rss)
		sum += v.core
		if v.rss > s.Peak {
			s.Peak, s.PeakAt = v.rss, t
		}
	}
	s.Mean = sum / float64(len(list))
	s.T, s.Core, s.RSS = reduce(s.T, points), reduce(s.Core, points), reduce(s.RSS, points)
	return s
}

// reduce mantém no máximo n amostras igualmente espaçadas, sempre com a última.
func reduce(values []float64, n int) []float64 {
	if n < 2 || len(values) <= n {
		return values
	}
	out := make([]float64, n)
	for k := range out {
		out[k] = values[k*(len(values)-1)/(n-1)]
	}
	return out
}

// planStatus resume o plano para GET /v1/plans/{PLAN_ID}.
func (t *tracked) planStatus(now time.Time) protocol.PlanStatus {
	s := protocol.PlanStatus{PlanID: t.id, Run: t.plan.Run, Pipeline: t.plan.Pipeline, LastSeq: t.lastSeq, StepsTotal: len(t.plan.Steps)}
	switch t.status(now) {
	case StatusRunning:
		s.State = "running"
	case StatusInterrupted:
		s.State = protocol.EndInterrupted
	default:
		s.State = protocol.EndFinished
	}
	if t.lastSeq > 0 {
		s.LastRecord = t.lastRecord.Format(time.RFC3339)
	}
	for _, step := range t.plan.Steps {
		switch t.steps[step.Step] {
		case protocol.StepCompleted, protocol.StepSkipped:
			s.StepsDone++
		case protocol.StepErrored:
			s.StepsErrored++
		case protocol.StepCanceled:
			s.StepsCanceled++
		}
	}
	return s
}

// release larga o que só a página ao vivo usa, depois que o retrato final foi gravado.
func (t *tracked) release() {
	t.log, t.samples, t.objects, t.workers = nil, map[string][]sample{}, map[string]Object{}, map[string][]WorkerLine{}
}
