package monitor

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JoaoSabby/voila/internal/config"
	"github.com/JoaoSabby/voila/internal/protocol"
)

const (
	idA = "3f6c1b2e-8d4a-4c7f-9e21-5a0b7d3c9f18"
	idB = "9a1d2c3b-4e5f-4a6b-8c7d-0e1f2a3b4c5d"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// plan devolve um plano de dois passos, b dependente de a.
func plan(pipeline string) protocol.Plan {
	return protocol.Plan{PlanVersion: 1, Run: "r1", Process: "Teste", Pipeline: pipeline, Workers: 1,
		Steps: []protocol.Step{{Step: "a", Operation: "A"}, {Step: "b", Operation: "B", Depends: []string{"a"}}}}
}

// records monta um lote em JSON Lines a partir do SEQ first, um registro por texto.
func records(t *testing.T, first int64, lines ...string) []protocol.Record {
	t.Helper()
	var text strings.Builder
	for k, line := range lines {
		rec := map[string]any{"SEQ": first + int64(k), "TIME": "2026-12-20T08:00:0" + string(rune('0'+k%10)) + "-03:00"}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(rec)
		text.Write(append(b, '\n'))
	}
	out, err := protocol.DecodeRecords(strings.NewReader(text.String()))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestStatus(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name   string
		steps  map[string]string
		end    string
		silent bool
		want   string
	}{
		{"rodando", map[string]string{"a": "dispatched"}, "", false, StatusRunning},
		{"entre nos", map[string]string{"a": "completed"}, "", false, StatusRunning},
		{"concluido com pulo", map[string]string{"a": "skipped", "b": "canceled"}, "", false, StatusDone},
		{"erro", map[string]string{"a": "completed", "b": "errored"}, "", false, StatusError},
		{"erro com outro no rodando", map[string]string{"a": "dispatched", "b": "errored"}, "", false, StatusRunning},
		{"erro com worker encerrado", map[string]string{"a": "dispatched", "b": "errored"}, "interrupted", false, StatusError},
		{"processo morreu no meio", map[string]string{"a": "dispatched"}, "interrupted", false, StatusInterrupted},
		{"agente sumiu", map[string]string{"a": "dispatched"}, "", true, StatusInterrupted},
		{"fim antes de todos os passos", map[string]string{"a": "completed"}, "finished", false, StatusInterrupted},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := newTracked(idA, plan("p"), nil, now)
			tr.steps, tr.end = c.steps, c.end
			if c.silent {
				tr.lastRecord = now.Add(-protocol.SilenceLimit - time.Second)
			}
			if got := tr.status(now); got != c.want {
				t.Fatalf("status %q, esperado %q", got, c.want)
			}
		})
	}
}

// Repetir o plano ou um lote não muda nada; outro corpo com o mesmo PLAN_ID e lote que pula
// um SEQ são recusados; KIND desconhecido é contado e ignorado
func TestPutAndApplyAreIdempotent(t *testing.T) {
	m := New(config.Config{HistoryDir: t.TempDir()}, nil)
	if err := m.PutPlan(idA, plan("p")); err != nil {
		t.Fatal(err)
	}
	if err := m.PutPlan(idA, plan("p")); err != nil {
		t.Fatalf("mesmo plano repetido: %v", err)
	}
	if err := m.PutPlan(idA, plan("outro")); !errors.Is(err, ErrPlanConflict) {
		t.Fatalf("plano diferente: %v", err)
	}
	batch := records(t, 1, `{"KIND":"step","STEP":"a","STATE":"dispatched"}`, `{"KIND":"lineage"}`, `{"KIND":"log","LINE":{"BLOCK":"x"}}`)
	for range 2 {
		if err := m.Apply(idA, batch); err != nil {
			t.Fatal(err)
		}
	}
	var gap *SeqGapError
	if err := m.Apply(idA, records(t, 5, `{"KIND":"alive"}`)); !errors.As(err, &gap) || gap.Next != 4 {
		t.Fatalf("lote com buraco: %v", err)
	}
	if err := m.Apply(idB, batch); !errors.Is(err, ErrUnknownPlan) {
		t.Fatalf("plano desconhecido: %v", err)
	}
	s, _ := m.PlanStatus(idA)
	if s.LastSeq != 3 || s.State != "running" || m.Ignored() != 1 || len(m.plans[idA].log) != 1 {
		t.Fatalf("status %+v, ignorados %d", s, m.Ignored())
	}
}

// Duas unidades do mesmo RUN: a segunda vira destaque, a primeira ainda recebe registros até o
// fim, e cada uma ganha o seu retrato com o estado final
func TestUnitsOfTheSameRun(t *testing.T) {
	history := t.TempDir()
	m := New(config.Config{HistoryDir: history}, nil)
	m.PutPlan(idA, plan("vendas"))
	m.Apply(idA, records(t, 1, `{"KIND":"step","STEP":"a","STATE":"completed","FORMAT":"parquet","BYTES":10}`,
		`{"KIND":"object","STEP":"a","COLUMNS":["X"],"ROWS":[["1"]],"NUM_ROWS":1}`,
		`{"KIND":"telemetry","STEP":"a","PID":7,"CPU":50,"RSS":2097152}`))
	m.PutPlan(idB, plan("clientes"))
	m.Apply(idA, records(t, 4, `{"KIND":"step","STEP":"b","STATE":"completed"}`, `{"KIND":"end","STATE":"finished"}`))
	m.Apply(idB, records(t, 1, `{"KIND":"step","STEP":"a","STATE":"errored","ERROR":"falhou"}`, `{"KIND":"end","STATE":"interrupted"}`))
	m.refresh(time.Now())
	state := m.State()
	if state.Pipeline == nil || state.Pipeline.Plan.Pipeline != "clientes" || state.Pipeline.Status != StatusError {
		t.Fatalf("destaque: %+v", state.Pipeline)
	}
	if len(state.History) != 2 {
		t.Fatalf("historico: %+v", state.History)
	}
	for file, want := range map[string]string{"r1/vendas.json": StatusDone, "r1/clientes.json": StatusError} {
		var p Pipeline
		text, err := os.ReadFile(filepath.Join(history, file))
		if err != nil || json.Unmarshal(text, &p) != nil || p.Status != want {
			t.Errorf("%s: %q %v", file, p.Status, err)
		}
	}
	if _, err := m.Object("a"); !errors.Is(err, ErrNoObject) {
		t.Fatalf("o retorno de a e da unidade anterior: %v", err)
	}
	s, _ := m.PlanStatus(idA)
	if s.State != "finished" || s.StepsDone != 2 {
		t.Fatalf("unidade anterior: %+v", s)
	}
}

// Sem registros por mais de 60 s o pipeline fica interrompido; quando os registros voltam, a
// marca sai e o estado segue
func TestSilenceAndRecovery(t *testing.T) {
	m := New(config.Config{HistoryDir: t.TempDir()}, nil)
	m.PutPlan(idA, plan("p"))
	m.Apply(idA, records(t, 1, `{"KIND":"step","STEP":"a","STATE":"dispatched"}`))
	m.refresh(time.Now().Add(protocol.SilenceLimit + time.Second))
	if got := m.State().Pipeline.Status; got != StatusInterrupted {
		t.Fatalf("depois do silencio: %q", got)
	}
	m.Apply(idA, records(t, 2, `{"KIND":"alive","PID":9}`))
	m.refresh(time.Now())
	if got := m.State().Pipeline.Status; got != StatusRunning {
		t.Fatalf("depois da volta: %q", got)
	}
	tel := m.State().Pipeline
	if tel.Started == 0 || tel.Elapsed < 0 {
		t.Fatalf("instantes: %+v", tel)
	}
}

func TestSeries(t *testing.T) {
	s := series([]sample{{1000, 10, 1}, {2000, 30, 3}, {3000, 20, 2}}, 300)
	if s.Start != 1000 || s.Peak != 3 || s.PeakAt != 1 || s.Mean != 20 || len(s.T) != 3 {
		t.Fatalf("%+v", s)
	}
	if got := reduce([]float64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, 4); len(got) != 4 || got[0] != 0 || got[3] != 9 {
		t.Fatalf("reduce %v", got)
	}
}

func TestChangesClosesOnRefresh(t *testing.T) {
	m := New(config.Config{HistoryDir: t.TempDir()}, nil)
	_, changed := m.Changes()
	m.refresh(time.Now())
	select {
	case <-changed:
	default:
		t.Fatal("o canal deve fechar a cada estado novo")
	}
}

// O historico guarda as ultimas execucoes (RUN) gravadas; zero guarda todas
func TestPruneRuns(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	for k, run := range []string{"antigo", "medio", "novo"} {
		path := filepath.Join(dir, run)
		write(t, filepath.Join(path, "p.json"), "{}")
		at := now.Add(time.Duration(k-3) * time.Hour)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dir, "solto.json"), "{}")
	// Pasta sem retrato (por exemplo, a de log) nunca conta como execução
	if err := os.Mkdir(filepath.Join(dir, "log"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(dir, "log"), now.Add(-10*time.Hour), now.Add(-10*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := pruneRuns(dir, 0); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 5 {
		t.Fatalf("zero deve guardar tudo: %v", entries)
	}
	if err := pruneRuns(dir, 2); err != nil {
		t.Fatal(err)
	}
	for run, kept := range map[string]bool{"antigo": false, "medio": true, "novo": true, "solto.json": true, "log": true} {
		if _, err := os.Stat(filepath.Join(dir, run)); (err == nil) != kept {
			t.Errorf("%s: mantido %v, esperado %v", run, err == nil, kept)
		}
	}
}

// Plano anterior interrompido e já gravado deixa de ser remontado, mas volta quando os
// registros voltam, e o retrato passa a ter o estado final
func TestStoppedPlanResumes(t *testing.T) {
	history := t.TempDir()
	m := New(config.Config{HistoryDir: history}, nil)
	m.PutPlan(idA, plan("vendas"))
	m.Apply(idA, records(t, 1, `{"KIND":"step","STEP":"a","STATE":"dispatched"}`))
	m.PutPlan(idB, plan("clientes"))
	m.refresh(time.Now().Add(protocol.SilenceLimit + time.Second))
	m.refresh(time.Now().Add(protocol.SilenceLimit + 2*time.Second))
	m.Apply(idA, records(t, 2, `{"KIND":"step","STEP":"a","STATE":"completed"}`, `{"KIND":"step","STEP":"b","STATE":"completed"}`))
	m.refresh(time.Now())
	var p Pipeline
	text, err := os.ReadFile(filepath.Join(history, "r1", "vendas.json"))
	if err != nil || json.Unmarshal(text, &p) != nil || p.Status != StatusDone {
		t.Fatalf("retrato: %q %v", p.Status, err)
	}
}

// Passo cancelado aparece em STEPS_CANCELED
func TestPlanStatusCountsCanceled(t *testing.T) {
	m := New(config.Config{HistoryDir: t.TempDir()}, nil)
	m.PutPlan(idA, plan("estoque"))
	m.Apply(idA, records(t, 1, `{"KIND":"step","STEP":"a","STATE":"completed"}`, `{"KIND":"step","STEP":"b","STATE":"canceled"}`))
	if s, _ := m.PlanStatus(idA); s.State != "finished" || s.StepsDone != 1 || s.StepsCanceled != 1 {
		t.Fatalf("%+v", s)
	}
}

// Nomes diferentes nunca caem no mesmo arquivo, e "." ou ".." não saem da pasta
func TestSafeName(t *testing.T) {
	cases := map[string]string{"r1": "r1", "2026_12": "2026_12", "2026 12": "2026%2012", "a/b": "a%2Fb", ".": "%2E", "..": "%2E%2E", "a..b": "a..b"}
	for in, want := range cases {
		if got := safeName(in); got != want {
			t.Errorf("%q: %q, esperado %q", in, got, want)
		}
	}
	long := strings.Repeat("é", 100)
	if a, b := safeName(long+"a"), safeName(long+"b"); len(a) != maxName || a == b {
		t.Errorf("nome longo: %d bytes, %q e %q", len(a), a, b)
	}
}

// O retrato gravado quando o último passo termina é regravado no registro de fim, que chega
// depois do metadado e das últimas linhas do log
func TestSnapshotKeepsLateRecords(t *testing.T) {
	for _, next := range []bool{false, true} {
		history := t.TempDir()
		m := New(config.Config{HistoryDir: history}, nil)
		m.PutPlan(idA, plan("vendas"))
		m.Apply(idA, records(t, 1, `{"KIND":"step","STEP":"a","STATE":"completed"}`, `{"KIND":"step","STEP":"b","STATE":"completed"}`))
		m.refresh(time.Now())
		m.Apply(idA, records(t, 3, `{"KIND":"step","STEP":"b","STATE":"completed","SECONDS":2.5}`,
			`{"KIND":"log","LINE":{"BLOCK":"fim"}}`, `{"KIND":"end","STATE":"finished"}`))
		if next {
			// O pipeline seguinte começa antes da regravação
			m.PutPlan(idB, plan("clientes"))
		}
		m.refresh(time.Now())
		var p Pipeline
		text, err := os.ReadFile(filepath.Join(history, "r1", "vendas.json"))
		if err != nil || json.Unmarshal(text, &p) != nil {
			t.Fatalf("retrato: %v", err)
		}
		if p.Meta["b"].Seconds != 2.5 || len(p.Log) != 1 {
			t.Fatalf("plano seguinte %v: retrato sem os últimos registros: %+v %+v", next, p.Meta, p.Log)
		}
	}
}

// A pagina recebe a hora ja no fuso do servidor, venha o registro em UTC ou com outro fuso
func TestTimesFollowServerZone(t *testing.T) {
	zone, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	old := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = old })
	p := newTracked("p", plan("vendas"), nil, time.Now())
	for _, r := range records(t, 1,
		`{"KIND":"log","TIME":"2026-12-15T10:35:05Z","LINE":{"LOG_TIME":"2026-12-15T10:35:05Z","BLOCK":"a"}}`,
		`{"KIND":"log","TIME":"2026-12-15T10:35:05Z","LINE":{"LOG_TIME":"2026-12-15 07:35:05","BLOCK":"b"}}`,
		`{"KIND":"worker_log","TIME":"2026-12-15T10:35:05Z","WORKER":"w1","STREAM":"output","MESSAGE":"m"}`) {
		p.apply(r)
	}
	if got := p.log[0]["LOG_TIME"]; got != "2026-12-15 07:35:05.000" {
		t.Errorf("LOG_TIME em UTC: %v", got)
	}
	if got := p.log[1]["LOG_TIME"]; got != "2026-12-15 07:35:05" {
		t.Errorf("LOG_TIME local: %v", got)
	}
	if got := p.workers["w1"][0].Time; got != "07:35:05" {
		t.Errorf("worker: %v", got)
	}
}
