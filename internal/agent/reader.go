package agent

import (
	"cmp"
	"path/filepath"
	"time"

	"github.com/JoaoSabby/voila/internal/protocol"
	"github.com/JoaoSabby/voila/internal/source"
)

// reader transforma o que mudou no store, no log, na telemetria e no log dos workers em
// registros. Uma fonte com caminho vazio fica desligada.
type reader struct {
	store     string
	steps     map[string]bool   // passos do plano
	branches  map[string]string // passo do plano de cada ramo dinâmico
	log       *source.Log
	telemetry *source.Telemetry
	crew      *source.CrewLog
	since     time.Time         // início do tar_make: o que for anterior é de outra execução
	sent      map[string]string // assinatura do último registro de cada passo
	states    map[string]string // último estado de cada passo
	warned    map[string]string // última falha avisada de cada fonte
}

// newReader prepara os leitores das fontes do pipeline.
func newReader(opt Options, plan protocol.Plan, started time.Time) *reader {
	r := &reader{store: opt.Store, steps: map[string]bool{}, sent: map[string]string{}, states: map[string]string{}, warned: map[string]string{}}
	for _, s := range plan.Steps {
		r.steps[s.Step] = true
	}
	if opt.LogFile != "" {
		r.log = source.NewLog(opt.LogFile)
	}
	if opt.TelemetryDir != "" {
		r.telemetry = source.NewTelemetry(opt.TelemetryDir)
	}
	if opt.CrewLogDir != "" {
		r.crew = source.NewCrewLog(opt.CrewLogDir, started)
	}
	return r
}

// read lê cada fonte em separado: a que falha fica para a próxima leitura sem parar as outras.
func (r *reader) read(now time.Time) []protocol.Record {
	var out []protocol.Record
	out = append(out, r.readSteps(now)...)
	out = append(out, r.readLog(now)...)
	out = append(out, r.readTelemetry()...)
	return append(out, r.readCrew(now)...)
}

// readSteps devolve um registro para cada passo cujo estado ou metadado mudou; o passo
// concluído em parquet leva também a prévia do retorno.
func (r *reader) readSteps(now time.Time) []protocol.Record {
	progress, branches, err := source.ReadProgress(r.store)
	if r.check("progresso", err) {
		return nil
	}
	r.branches = branches
	meta, err := source.ReadMeta(r.store)
	r.check("metadados", err)
	// O targets grava o erro no ramo que falhou; quem está no plano é o passo dele
	branchError := map[string]string{}
	for branch, step := range branches {
		if progress[branch] == protocol.StepErrored && meta[branch].Error != "" {
			branchError[step] = meta[branch].Error
		}
	}
	stamp := now.Format(time.RFC3339Nano)
	var out []protocol.Record
	for step, state := range progress {
		// Estado fora do protocolo (linha ainda sendo gravada, estado novo do targets): o servidor
		// recusaria o lote e o agente sairia
		if !r.steps[step] || !protocol.IsStepState(state) {
			continue
		}
		rec := protocol.Record{Kind: protocol.KindStep, Time: stamp, Step: step, State: state}
		signature := state
		if m, ok := meta[step]; ok && protocol.IsFinal(state) {
			rec.Seconds, rec.Bytes, rec.Format, rec.Warnings, rec.Error = m.Seconds, m.Bytes, m.Format, m.Warnings, m.Error
			signature += "|" + m.Time + "|" + m.Error
		}
		if state == protocol.StepErrored && rec.Error == "" && branchError[step] != "" {
			rec.Error = branchError[step]
			signature += "|ramo"
		}
		if r.sent[step] == signature {
			continue
		}
		r.sent[step], r.states[step] = signature, state
		out = append(out, rec)
		if state == protocol.StepCompleted && rec.Format == "parquet" {
			obj, err := source.ReadObject(filepath.Join(r.store, "objects", step), protocol.MaxObjectRows)
			if !r.check("retorno de "+step, err) {
				out = append(out, protocol.Record{Kind: protocol.KindObject, Time: stamp, Step: step, Columns: obj.Columns, Rows: obj.Rows, NumRows: obj.NumRows})
			}
		}
	}
	return out
}

// readLog devolve as linhas novas do log; a linha anterior ao início do tar_make fica de fora.
// O LOG_TIME tem só segundos, por isso o corte é no segundo do início.
func (r *reader) readLog(now time.Time) []protocol.Record {
	if r.log == nil {
		return nil
	}
	lines, err := r.log.Read()
	if r.check("log", err) {
		return nil
	}
	cut := r.since.Truncate(time.Second)
	var out []protocol.Record
	for _, line := range lines {
		at, ok := line.Instant()
		if !ok {
			at = now
		}
		if at.Before(cut) {
			continue
		}
		out = append(out, protocol.Record{Kind: protocol.KindLog, Time: at.Format(time.RFC3339Nano), Line: line})
	}
	return out
}

// readTelemetry devolve as amostras novas de CPU e memória, cada uma no passo da sua fase. A
// amostra de um ramo vai para o passo dele, e a de quem não está no plano fica de fora.
func (r *reader) readTelemetry() []protocol.Record {
	if r.telemetry == nil {
		return nil
	}
	samples, err := r.telemetry.Read()
	if r.check("telemetria", err) {
		return nil
	}
	var out []protocol.Record
	for _, s := range samples {
		at := time.UnixMilli(int64(s.Time * 1000))
		if at.Before(r.since.Truncate(time.Second)) {
			continue
		}
		step := cmp.Or(r.branches[s.Step], s.Step)
		if !r.steps[step] {
			continue
		}
		out = append(out, protocol.Record{Kind: protocol.KindTelemetry, Time: at.Format(time.RFC3339Nano), Step: step, PID: s.PID, CPU: s.Core, RSS: s.RSS})
	}
	return out
}

// readCrew devolve as linhas novas da saída dos workers.
func (r *reader) readCrew(now time.Time) []protocol.Record {
	if r.crew == nil {
		return nil
	}
	lines, err := r.crew.Read()
	if r.check("log do crew", err) {
		return nil
	}
	out := make([]protocol.Record, 0, len(lines))
	for _, l := range lines {
		out = append(out, protocol.Record{Kind: protocol.KindWorkerLog, Time: now.Format(time.RFC3339Nano), Worker: l.Worker, Stream: "output", Message: l.Message})
	}
	return out
}

// allFinal diz se todo passo do plano chegou a um estado final.
func (r *reader) allFinal() bool {
	for step := range r.steps {
		if !protocol.IsFinal(r.states[step]) {
			return false
		}
	}
	return true
}

// check avisa a falha de uma fonte quando ela aparece ou muda; devolve verdadeiro com falha.
func (r *reader) check(name string, err error) bool {
	if err == nil {
		if r.warned[name] != "" {
			logf("leitura de %s voltou ao normal", name)
			delete(r.warned, name)
		}
		return false
	}
	if r.warned[name] != err.Error() {
		logf("falha na leitura de %s: %v", name, err)
		r.warned[name] = err.Error()
	}
	return true
}
