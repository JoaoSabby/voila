package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JoaoSabby/voila/internal/config"
	"github.com/JoaoSabby/voila/internal/monitor"
	"github.com/JoaoSabby/voila/internal/protocol"
	"github.com/JoaoSabby/voila/internal/web"
)

const planText = `{"PLAN_ID":"3f6c1b2e-8d4a-4c7f-9e21-5a0b7d3c9f18","PLAN_VERSION":1,"RUN":"r1","PIPELINE":"vendas",
"STEPS":[{"STEP":"a","OPERATION":"A"},{"STEP":"b","OPERATION":"B","DEPENDS":["a"]}]}`

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// server é um painel de teste que pode ser reiniciado, perdendo o estado em memória.
type server struct {
	mu      sync.Mutex
	monitor *monitor.Monitor
	handler http.Handler
	history string
}

// restart troca o painel por um novo, vazio.
func (s *server) restart() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.monitor = monitor.New(config.Config{HistoryDir: s.history}, nil)
	s.handler = web.NewHandler(s.monitor, s.history, "")
}

// ServeHTTP repassa ao painel atual.
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	h := s.handler
	s.mu.Unlock()
	h.ServeHTTP(w, r)
}

// pipeline monta um store de teste e devolve as opções do agente.
func pipeline(t *testing.T, url string) Options {
	dir := t.TempDir()
	store := filepath.Join(dir, "_targets")
	write(t, filepath.Join(dir, "plan.json"), planText)
	write(t, filepath.Join(store, "meta", "progress"), "name|type|parent|branches|progress\na|stem|a|0|completed\n")
	return Options{PlanFile: filepath.Join(dir, "plan.json"), Store: store, LogFile: filepath.Join(dir, "pipeline.log"),
		TelemetryDir: filepath.Join(dir, "telemetry"), CrewLogDir: filepath.Join(dir, "crew"), URL: url}
}

// startMake simula o começo do tar_make: o processo de teste faz o papel do pipeline.
func startMake(t *testing.T, opt Options) {
	now := time.Now()
	write(t, filepath.Join(opt.Store, "meta", "process"), "name|value\npid|"+strconv.Itoa(os.Getpid())+"\ncreated|"+now.Add(-time.Second).UTC().Format("2006-01-02 15:04:05")+"\n")
	write(t, filepath.Join(opt.Store, "meta", "progress"), "name|type|parent|branches|progress\na|stem|a|0|dispatched\na|stem|a|0|completed\nb|stem|b|0|dispatched\n")
	write(t, opt.LogFile, `{"LOG_TIME":"2000-01-01 00:00:00","BLOCK":"de outra execucao"}`+"\n"+`{"LOG_TIME":"`+now.Format("2006-01-02 15:04:05")+`","OPERATION":"A","BLOCK":"le"}`+"\n")
	stamp := strconv.FormatInt(now.Unix(), 10)
	write(t, filepath.Join(opt.TelemetryDir, "w1.txt"), "__AUTOMETRIC__|0.1|77|w|0|"+stamp+"|50|1|1048576|9|b|__AUTOMETRIC__\n")
	write(t, filepath.Join(opt.CrewLogDir, "w1.log"), "carregando pacotes\n")
}

// finishMake grava o fim do passo b.
func finishMake(t *testing.T, opt Options) {
	f, err := os.OpenFile(filepath.Join(opt.Store, "meta", "progress"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("b|stem|b|0|completed\n")
	f.Close()
	write(t, filepath.Join(opt.Store, "meta", "meta"), "name|type|data|command|depend|seed|path|time|size|bytes|format|repository|iteration|parent|children|seconds|warnings|error\n"+
		"a|stem|h|c|d|1|*|t:1|s|10|qs|local|vector|||1.5||\nb|stem|h|c|d|1|*|t:2|s|10|qs|local|vector|||2.5||\n")
}

// Teste de contrato: agente e servidor de ponta a ponta, com o servidor reiniciado no meio.
// A página termina com o pipeline concluído, o log da execução, a telemetria no passo da fase,
// a saída do worker e a fila vazia
func TestAgentEndToEnd(t *testing.T) {
	srv := &server{history: t.TempDir()}
	srv.restart()
	http := httptest.NewServer(srv)
	defer http.Close()
	opt := pipeline(t, http.URL)
	done := make(chan error, 1)
	go func() { done <- Run(t.Context(), opt) }()
	time.Sleep(1500 * time.Millisecond)
	startMake(t, opt)
	time.Sleep(2500 * time.Millisecond)
	srv.restart()
	finishMake(t, opt)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("o agente não terminou")
	}
	status, err := srv.monitor.PlanStatus("3f6c1b2e-8d4a-4c7f-9e21-5a0b7d3c9f18")
	if err != nil || status.State != "finished" || status.StepsDone != 2 {
		t.Fatalf("situação %+v %v", status, err)
	}
	pipeline := monitorPipeline(t, srv.monitor)
	if pipeline.Status != monitor.StatusDone || len(pipeline.Log) != 1 || pipeline.Meta["b"].Seconds != 2.5 {
		t.Fatalf("pipeline %+v", pipeline)
	}
	if s, ok := pipeline.Telemetry["b"]; !ok || s.Mean != 50 {
		t.Fatalf("telemetria %+v", pipeline.Telemetry)
	}
	if lines := pipeline.WorkerLog["w1"]; len(lines) != 1 || lines[0].Message != "carregando pacotes" {
		t.Fatalf("worker %+v", pipeline.WorkerLog)
	}
	ack, _ := os.ReadFile(filepath.Join(opt.Store, "voila", "spool.ack"))
	spool, _ := os.ReadFile(filepath.Join(opt.Store, "voila", "spool.jsonl"))
	if strings.TrimSpace(string(ack)) != strconv.Itoa(strings.Count(string(spool), "\n")) {
		t.Fatalf("fila: ack %q de %d", ack, strings.Count(string(spool), "\n"))
	}
}

// monitorPipeline recalcula o estado e devolve o pipeline em destaque.
func monitorPipeline(t *testing.T, m *monitor.Monitor) *monitor.Pipeline {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	m.Run(ctx)
	if p := m.State().Pipeline; p != nil {
		return p
	}
	t.Fatal("sem pipeline")
	return nil
}

// Sem servidor, o agente guarda tudo na fila; no SIGTERM, grava o fim e sai com o aviso
func TestAgentStopWithoutServer(t *testing.T) {
	opt := pipeline(t, "http://127.0.0.1:1")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, opt) }()
	time.Sleep(1200 * time.Millisecond)
	cancel()
	err := <-done
	if err == nil || !strings.Contains(err.Error(), "fila") {
		t.Fatalf("erro %v", err)
	}
	spool, _ := os.ReadFile(filepath.Join(opt.Store, "voila", "spool.jsonl"))
	if !strings.Contains(string(spool), `"KIND":"end","TIME"`) || !strings.Contains(string(spool), `"STATE":"interrupted"`) {
		t.Fatalf("fila %s", spool)
	}
}

// Recusa definitiva (plano de outro corpo no mesmo PLAN_ID) para o agente com o motivo
func TestAgentFatalRefusal(t *testing.T) {
	srv := &server{history: t.TempDir()}
	srv.restart()
	http := httptest.NewServer(srv)
	defer http.Close()
	opt := pipeline(t, http.URL)
	other, _ := readPlanText(t, strings.Replace(planText, "vendas", "outro", 1))
	if err := srv.monitor.PutPlan(other.PlanID, other); err != nil {
		t.Fatal(err)
	}
	err := Run(t.Context(), opt)
	if err == nil || !strings.Contains(err.Error(), "409") {
		t.Fatalf("erro %v", err)
	}
}

// readPlanText lê um plano a partir do texto, pelo mesmo caminho do agente.
func readPlanText(t *testing.T, text string) (protocol.Plan, []byte) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "plan.json")
	write(t, path, text)
	plan, body, err := readPlan(path)
	if err != nil {
		t.Fatal(err)
	}
	return plan, body
}

// Estado desconhecido no meta/progress (linha lida pela metade ou estado novo do targets) não
// derruba o agente: o passo espera a próxima leitura
func TestReaderSkipsUnknownState(t *testing.T) {
	opt := pipeline(t, "")
	write(t, filepath.Join(opt.Store, "meta", "progress"), "name|type|parent|branches|progress\na|stem|a|0|completed\nb|stem|b|0|compl")
	plan, _ := readPlanText(t, planText)
	for _, r := range newReader(opt, plan, time.Now()).read(time.Now()) {
		r.Seq = 1
		if err := r.Validate(); err != nil {
			t.Errorf("registro recusado pelo servidor: %v", err)
		}
	}
}

// Um agente novo no mesmo store encerra o anterior, que não grava mais na fila
func TestAgentLeavesReplacedSpool(t *testing.T) {
	opt := pipeline(t, "http://127.0.0.1:1")
	done := make(chan error, 1)
	go func() { done <- Run(t.Context(), opt) }()
	time.Sleep(1200 * time.Millisecond)
	next, err := openSpool(filepath.Join(opt.Store, "voila"), "9a1d2c3b-4e5f-4a6b-8c7d-0e1f2a3b4c5d")
	if err != nil {
		t.Fatal(err)
	}
	defer next.close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("o agente anterior continuou no store")
	}
}

// Passo dinâmico: a telemetria e o erro dos ramos vão para o passo do plano, e a amostra de quem
// não está no plano fica de fora
func TestReaderJoinsBranches(t *testing.T) {
	opt := pipeline(t, "")
	now := time.Now()
	write(t, filepath.Join(opt.Store, "meta", "progress"), "name|type|parent|branches|progress\na|stem|a|0|completed\n"+
		"b_1|branch|b|0|completed\nb_2|branch|b|0|errored\nb|pattern|b|2|errored\n")
	write(t, filepath.Join(opt.Store, "meta", "meta"), "b_2|branch|h|c|d|1|*|t:1|s|10|rds|local|vector|||1.5||falhou no ramo\n")
	line := func(second int64, step string) string {
		return "__AUTOMETRIC__|0.1|77|w|0|" + strconv.FormatInt(now.Unix()+second, 10) + "|50|1|1048576|9|" + step + "|__AUTOMETRIC__\n"
	}
	write(t, filepath.Join(opt.TelemetryDir, "w1.txt"), line(1, "b_1")+line(3, "b_1")+line(3, "fora"))
	write(t, filepath.Join(opt.TelemetryDir, "w2.txt"), line(2, "b_2"))
	plan, _ := readPlanText(t, planText)
	failure, samples := "", []string{}
	for _, r := range newReader(opt, plan, now).read(now) {
		switch {
		case r.Kind == protocol.KindTelemetry && r.Step == "b":
			samples = append(samples, r.Time)
		case r.Kind == protocol.KindTelemetry:
			t.Errorf("telemetria fora do plano: %+v", r)
		case r.Step == "b":
			failure = r.Error
		}
	}
	if failure != "falhou no ramo" || len(samples) != 3 || !slices.IsSorted(samples) {
		t.Fatalf("erro %q, amostras %v", failure, samples)
	}
}
