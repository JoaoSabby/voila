package monitor

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/JoaoSabby/voila/internal/config"
	"github.com/JoaoSabby/voila/internal/host"
	"github.com/JoaoSabby/voila/internal/source"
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

func TestStatus(t *testing.T) {
	plan := source.Plan{Steps: []source.Step{{Step: "a"}, {Step: "b"}}}
	alive, dead := os.Getpid(), 1<<30
	cases := []struct {
		name  string
		steps map[string]string
		pid   int
		quiet bool
		want  string
	}{
		{"rodando", map[string]string{"a": "dispatched"}, alive, false, StatusRunning},
		{"processo morreu no meio", map[string]string{"a": "dispatched"}, dead, false, StatusInterrupted},
		{"erro", map[string]string{"a": "completed", "b": "errored"}, dead, false, StatusError},
		{"erro com worker encerrado", map[string]string{"a": "dispatched", "b": "errored"}, dead, false, StatusError},
		{"erro com outro no rodando", map[string]string{"a": "dispatched", "b": "errored"}, alive, false, StatusRunning},
		{"concluido com pulo", map[string]string{"a": "skipped", "b": "canceled"}, dead, false, StatusDone},
		{"entre nos", map[string]string{"a": "completed"}, alive, false, StatusRunning},
		{"parado sem processo", map[string]string{"a": "completed"}, dead, false, StatusInterrupted},
		{"sem atividade", map[string]string{}, 0, true, StatusInterrupted},
		{"eventos rodando", map[string]string{"a": "dispatched"}, 0, false, StatusRunning},
		{"eventos caiu no meio", map[string]string{"a": "dispatched"}, 0, true, StatusInterrupted},
		{"targets com passo longo e processo vivo", map[string]string{"a": "dispatched"}, alive, true, StatusRunning},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := status(plan, c.steps, c.pid, 0, c.quiet); got != c.want {
				t.Fatalf("status %q, esperado %q", got, c.want)
			}
		})
	}
}

// O plano fixo aponta primeiro para um store concluido e depois para outro em execucao;
// o monitor segue o plano e grava no historico o retrato de cada um quando acaba.
func TestMonitorFollowsPlanFileAndSavesSnapshot(t *testing.T) {
	root, history := t.TempDir(), t.TempDir()
	planFile := filepath.Join(root, "voila", "voila_pipeline_plan.json")
	cfg := config.Config{PlanFile: planFile, HistoryDir: history}
	write(t, filepath.Join(root, "fake", "proc", "stat"), "cpu0 1 0 0 1 0\n")
	write(t, filepath.Join(root, "fake", "proc", "cpuinfo"), "processor : 0\nphysical id : 0\ncore id : 0\n")
	write(t, filepath.Join(root, "fake", "proc", "meminfo"), "MemTotal: 1048576 kB\nMemAvailable: 524288 kB\n")
	sampler, err := host.NewSampler(filepath.Join(root, "fake"))
	if err != nil {
		t.Fatal(err)
	}
	m := New(cfg, sampler)
	newStore := func(name, run, progress string, age time.Duration) string {
		store := filepath.Join(root, name, "20261201")
		write(t, filepath.Join(store, "meta", "progress"), "name|type|parent|branches|progress\na|stem|a|0|"+progress+"\n")
		write(t, filepath.Join(store, "meta", "process"), "name|value\npid|"+strconv.Itoa(os.Getpid())+"\n")
		write(t, filepath.Join(store, "logger", "pipeline.log"), `{"LOG_TIME":"2026-12-15 07:00:00","OPERATION":"A","BLOCK":"faz"}`+"\n")
		write(t, planFile, `{"RUN":"`+run+`","PROCESS":"Teste","PIPELINE":"`+name+`","DETAIL":"2026-12-01","STORE":"`+store+`","STEPS":[{"STEP":"a","OPERATION":"A","PHASE":"F","STAGE":"E"}]}`)
		when := time.Now().Add(-age)
		os.Chtimes(planFile, when, when)
		return store
	}
	newStore("old", "r1", "completed", time.Hour)
	m.scan()
	m.refresh(time.Now())
	st := m.State()
	if st.Pipeline == nil || st.Pipeline.Plan.Pipeline != "old" || st.Pipeline.Status != StatusDone {
		t.Fatalf("esperava old concluido: %+v", st.Pipeline)
	}
	if _, err := os.Stat(filepath.Join(history, "r1", "old_2026-12-01.json")); err != nil {
		t.Fatalf("retrato nao gravado: %v", err)
	}
	if len(st.History) != 1 || st.History[0].Status != StatusDone {
		t.Fatalf("historico: %+v", st.History)
	}
	newStore("new", "r1", "dispatched", 0)
	m.scan()
	m.refresh(time.Now())
	st = m.State()
	if st.Pipeline.Plan.Pipeline != "new" || st.Pipeline.Status != StatusRunning || len(st.Pipeline.Log) != 1 {
		t.Fatalf("esperava new em execucao: %+v", st.Pipeline)
	}
	if _, err := m.Object("a", 5); err == nil {
		t.Fatal("passo sem meta parquet nao tem retorno")
	}
	// Store destruido com o plano ainda apontando para ele: o monitor larga o pipeline e
	// nao volta a pega-lo enquanto o plano nao mudar
	os.RemoveAll(filepath.Join(root, "new"))
	m.refresh(time.Now().Add(time.Hour))
	m.scan()
	m.refresh(time.Now().Add(time.Hour))
	if st = m.State(); st.Pipeline != nil {
		t.Fatalf("store apagado ainda acompanhado: %+v", st.Pipeline)
	}
	if st.History[0].Status != StatusDone {
		t.Fatalf("retrato sobrescrito: %+v", st.History)
	}
	// Plano novo volta a ser acompanhado; plano apagado larga o pipeline
	newStore("old", "r2", "completed", 0)
	m.scan()
	if m.current == nil {
		t.Fatal("plano novo nao acompanhado")
	}
	os.Remove(planFile)
	m.scan()
	if m.current != nil {
		t.Fatal("plano apagado ainda acompanhado")
	}
}

// Reexecucao no mesmo store: log e telemetria anteriores ao inicio do processo saem
func TestReadDropsPreviousRun(t *testing.T) {
	store := t.TempDir()
	plan := filepath.Join(store, "logger", "monitor_plan.json")
	write(t, plan, `{"PIPELINE":"p","STORE":"`+store+`","STEPS":[{"STEP":"a","OPERATION":"A"}]}`)
	write(t, filepath.Join(store, "meta", "process"),
		"name|value\npid|"+strconv.Itoa(os.Getpid())+"\ncreated|2026-12-15 08:00:00.400\n")
	write(t, filepath.Join(store, "logger", "pipeline.log"),
		`{"LOG_TIME":"2026-12-15 07:59:59","OPERATION":"A","BLOCK":"rodada anterior"}`+"\n"+
			`{"LOG_TIME":"2026-12-15 08:00:02","OPERATION":"A","BLOCK":"esta rodada"}`+"\n")
	start, _ := source.ParseLogTime("2026-12-15 08:00:00")
	line := func(at int64) string {
		return "__AUTOMETRIC__|0.1|1|a|0|" + strconv.FormatInt(at, 10) + "|1|1|1|9|p|__AUTOMETRIC__\n"
	}
	write(t, filepath.Join(store, "telemetry", "a_20261215T075900.log"), line(start/1000-60))
	write(t, filepath.Join(store, "telemetry", "b_20261215T080001.log"), line(start/1000+1))
	p, err := source.ReadPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	got := newActive(plan, time.Now(), p).read(time.Now(), time.Hour)
	if len(got.Log) != 1 || got.Log[0]["BLOCK"] != "esta rodada" {
		t.Fatalf("log: %v", got.Log)
	}
	if _, old := got.Telemetry["a"]; old || len(got.Telemetry) != 1 {
		t.Fatalf("telemetria: %v", got.Telemetry)
	}
	// O tempo conta do inicio do processo, antes do primeiro log e da primeira telemetria
	if got.Started != start+400 {
		t.Fatalf("inicio %d, esperado %d", got.Started, start+400)
	}
}

// Cada leitura troca o estado e fecha o canal entregue antes dela.
func TestChangesClosesOnRefresh(t *testing.T) {
	m := New(config.Config{HistoryDir: t.TempDir()}, nil)
	_, changed := m.Changes()
	select {
	case <-changed:
		t.Fatal("canal fechado antes da leitura")
	default:
	}
	m.refresh(time.Now())
	select {
	case <-changed:
	default:
		t.Fatal("canal aberto depois da leitura")
	}
	if _, next := m.Changes(); next == changed {
		t.Fatal("canal nao foi renovado")
	}
}

// O historico guarda as ultimas execucoes (RUN) gravadas; zero guarda todas
func TestPruneRuns(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	for k, run := range []string{"antigo", "medio", "novo"} {
		path := filepath.Join(dir, run)
		write(t, filepath.Join(path, "p_d.json"), "{}")
		at := now.Add(time.Duration(k-3) * time.Hour)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dir, "solto.json"), "{}")
	if err := pruneRuns(dir, 0); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 4 {
		t.Fatalf("zero deve guardar tudo: %v", entries)
	}
	if err := pruneRuns(dir, 2); err != nil {
		t.Fatal(err)
	}
	for run, kept := range map[string]bool{"antigo": false, "medio": true, "novo": true, "solto.json": true} {
		if _, err := os.Stat(filepath.Join(dir, run)); (err == nil) != kept {
			t.Errorf("%s: mantido %v, esperado %v", run, err == nil, kept)
		}
	}
}

// Ferramenta fora do targets que cai no meio de um passo, deixando uma linha quebrada:
// a leitura segue e, depois do silencio, o pipeline aparece interrompido
func TestEventsPipelineCrashMidStep(t *testing.T) {
	store := t.TempDir()
	plan := filepath.Join(store, "plan.json")
	write(t, plan, `{"PIPELINE":"p","STORE":"`+store+`","SOURCES":{"ADAPTER":"events"},"STEPS":[{"STEP":"a"},{"STEP":"b"}]}`)
	write(t, filepath.Join(store, "events.jsonl"),
		`{"STEP":"a","STATE":"completed"}`+"\n"+`{"STEP":"b","STA`+"\n"+`{"STEP":"b","STATE":"dispatched"}`+"\n")
	p, err := source.ReadPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	a := newActive(plan, time.Now(), p)
	if got := a.read(time.Now(), time.Hour); got.Status != StatusRunning || got.Steps["b"] != "dispatched" {
		t.Fatalf("em execucao: %+v", got)
	}
	if got := a.read(time.Now().Add(2*time.Hour), time.Hour); got.Status != StatusInterrupted {
		t.Fatalf("depois do silencio: %q", got.Status)
	}
}
