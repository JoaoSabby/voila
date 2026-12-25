// Package agent é o voila agent: roda na máquina do pipeline, lê o store do targets, o log, a
// telemetria e o log dos workers, guarda o que mudou numa fila local e envia ao servidor pelo
// protocolo v1, junto com o sinal de vida. Nenhuma falha do agente interrompe o pipeline.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JoaoSabby/voila/internal/protocol"
	"github.com/JoaoSabby/voila/internal/source"
)

// Prazos do agente.
const (
	startLimit  = 10 * time.Minute // espera pelo tar_make
	drainLimit  = 10 * time.Minute // tentativas de envio depois do fim
	stopLimit   = 8 * time.Second  // envio final depois de SIGTERM
	maxBackoff  = 30 * time.Second
	readEvery   = time.Second
	clockSlack  = time.Second // tolerância entre o relógio do agente e a data do meta/process
	agentLogTag = "voila agent"
)

// Options são os caminhos e o servidor informados ao comando voila agent. Caminho vazio desliga
// a fonte.
type Options struct {
	PlanFile     string
	Store        string
	LogFile      string
	TelemetryDir string
	CrewLogDir   string
	URL          string
	TokenFile    string
}

// agent guarda o andamento de uma execução do voila agent.
type agent struct {
	plan     protocol.Plan
	body     []byte
	client   *client
	spool    *spool
	reader   *reader
	store    string
	begun    time.Time // subida do agente
	pid      int       // processo do tar_make; zero enquanto ele não começa
	created  int64
	final    bool // todos os passos em estado final na leitura anterior
	ended    time.Time
	alive    time.Time
	sent     bool // plano aceito pelo servidor
	backoff  time.Duration
	retryAt  time.Time
	lastFail string
}

// Run acompanha o pipeline até o fim, até o contexto acabar (SIGTERM) ou até uma recusa
// definitiva do servidor, que volta como erro.
func Run(ctx context.Context, opt Options) error {
	plan, body, err := readPlan(opt.PlanFile)
	if err != nil {
		return err
	}
	token := ""
	if opt.TokenFile != "" {
		text, err := os.ReadFile(opt.TokenFile)
		if err != nil {
			return fmt.Errorf("lendo o segredo: %w", err)
		}
		token = strings.TrimSpace(string(text))
	}
	q, err := openSpool(filepath.Join(opt.Store, "voila"), plan.PlanID)
	if err != nil {
		return err
	}
	defer q.close()
	now := time.Now()
	a := &agent{plan: plan, body: body, client: newClient(opt.URL, token), spool: q, store: opt.Store, begun: now,
		reader: newReader(opt, plan, now.Add(-clockSlack))}
	slog.Info("acompanhando o pipeline", "plano", plan.PlanID, "pipeline", plan.Pipeline, "servidor", opt.URL)
	tick := time.NewTicker(readEvery)
	defer tick.Stop()
	for {
		if a.spool.isReplaced(plan.PlanID) {
			slog.Info("outro agente assumiu o store; encerrando", "plano", plan.PlanID)
			return nil
		}
		if err := a.cycle(ctx, time.Now()); err != nil {
			return err
		}
		if !a.ended.IsZero() && (len(a.spool.pending) == 0 || time.Since(a.ended) > drainLimit) {
			return a.report()
		}
		select {
		case <-ctx.Done():
			return a.stop()
		case <-tick.C:
		}
	}
}

// readPlan lê e valida o plano gravado por quem subiu o agente.
func readPlan(path string) (protocol.Plan, []byte, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return protocol.Plan{}, nil, fmt.Errorf("lendo o plano: %w", err)
	}
	var probe struct {
		PlanID string `json:"PLAN_ID"`
	}
	if err := json.Unmarshal(body, &probe); err != nil || !protocol.ValidPlanID(probe.PlanID) {
		return protocol.Plan{}, nil, fmt.Errorf("plano %s: PLAN_ID deve ser um UUID versão 4", path)
	}
	plan, err := protocol.DecodePlan(bytes.NewReader(body), probe.PlanID)
	if err != nil {
		return protocol.Plan{}, nil, fmt.Errorf("plano %s: %w", path, err)
	}
	return plan, body, nil
}

// cycle lê as fontes, grava o que mudou na fila e tenta enviar.
func (a *agent) cycle(ctx context.Context, now time.Time) error {
	if a.ended.IsZero() {
		if err := a.observe(now); err != nil {
			return err
		}
	}
	return a.flush(ctx, now)
}

// observe espera o tar_make começar, lê as fontes, manda o sinal de vida e decide o fim.
func (a *agent) observe(now time.Time) error {
	if a.pid == 0 {
		a.findProcess()
	}
	if a.pid == 0 && now.Sub(a.begun) > startLimit {
		logf("o tar_make não começou em %v", startLimit)
		return a.finish(now, protocol.EndInterrupted)
	}
	if a.pid != 0 {
		for _, r := range a.reader.read(now) {
			if err := a.spool.add(r); err != nil {
				return err
			}
		}
	}
	if now.Sub(a.alive) >= protocol.AliveInterval {
		a.alive = now
		if err := a.spool.add(protocol.Record{Kind: protocol.KindAlive, Time: stamp(now), PID: a.pid}); err != nil {
			return err
		}
	}
	if a.pid == 0 {
		return nil
	}
	// Todos os passos finais em duas leituras seguidas: a segunda pega o metadado atrasado
	allFinal := a.reader.allFinal()
	switch {
	case allFinal && a.final:
		return a.finish(now, protocol.EndFinished)
	case !source.IsProcessAlive(a.pid, a.created):
		state := protocol.EndInterrupted
		if allFinal {
			state = protocol.EndFinished
		}
		return a.finish(now, state)
	}
	a.final = allFinal
	return nil
}

// findProcess reconhece o tar_make pelo meta/process gravado depois da subida do agente; o
// arquivo de uma execução anterior no mesmo store fica de fora.
func (a *agent) findProcess() {
	info, err := os.Stat(filepath.Join(a.store, "meta", "process"))
	if err != nil || info.ModTime().Before(a.begun.Add(-clockSlack)) {
		return
	}
	pid, created, err := source.ReadProcess(a.store)
	if err != nil || pid <= 0 {
		return
	}
	a.pid, a.created = pid, created
	// Processo mais antigo que o agente (tar_make na própria sessão do R): vale a subida do agente
	if at := time.UnixMilli(created); at.After(a.reader.since) {
		a.reader.since = at
	}
	slog.Info("tar_make em execução", "pid", pid)
}

// finish grava o registro de fim; depois dele só resta esvaziar a fila.
func (a *agent) finish(now time.Time, state string) error {
	a.ended = now
	slog.Info("fim do pipeline", "estado", state)
	return a.spool.add(protocol.Record{Kind: protocol.KindEnd, Time: stamp(now), State: state})
}

// flush envia os pendentes em lotes. Falha de rede ou do servidor espera um tempo crescente
// até 30 s e tenta de novo; recusa definitiva volta como erro.
func (a *agent) flush(ctx context.Context, now time.Time) error {
	if now.Before(a.retryAt) {
		return nil
	}
	err := a.send(ctx)
	var fatal *fatalError
	if errors.As(err, &fatal) {
		return fmt.Errorf("o servidor recusou o envio: %w", err)
	}
	if err != nil {
		a.backoff = min(max(2*a.backoff, time.Second), maxBackoff)
		a.retryAt = now.Add(a.backoff)
		if err.Error() != a.lastFail {
			logf("envio adiado (%v); nova tentativa em até %v", err, maxBackoff)
			a.lastFail = err.Error()
		}
		return nil
	}
	if a.lastFail != "" {
		logf("envio retomado")
	}
	a.backoff, a.lastFail = 0, ""
	return nil
}

// send envia o plano, se preciso, e os pendentes até a fila esvaziar ou uma chamada falhar.
func (a *agent) send(ctx context.Context) error {
	if !a.sent {
		if err := a.client.health(ctx); err != nil {
			return err
		}
		if err := a.client.putPlan(ctx, a.plan.PlanID, a.body); err != nil {
			return err
		}
		a.sent = true
	}
	replanned := false
	for len(a.spool.pending) > 0 {
		batch := a.spool.batch()
		err := a.client.postRecords(ctx, a.plan.PlanID, batch)
		var gap *seqGap
		switch {
		case err == nil:
			if err := a.spool.confirm(len(batch)); err != nil {
				return err
			}
		case errors.Is(err, errUnknownPlan) && !replanned:
			// Servidor reiniciado: o plano e a fila inteira vão de novo
			replanned = true
			if err := a.spool.resendFrom(1); err != nil {
				return err
			}
			if err := a.client.putPlan(ctx, a.plan.PlanID, a.body); err != nil {
				a.sent = false
				return err
			}
		case errors.As(err, &gap):
			if err := a.spool.resendFrom(gap.next); err != nil {
				return err
			}
		default:
			return err
		}
	}
	return nil
}

// stop atende o SIGTERM: grava o fim e tenta enviar o que falta por alguns segundos.
func (a *agent) stop() error {
	now := time.Now()
	if a.ended.IsZero() {
		state := protocol.EndInterrupted
		if a.pid != 0 {
			for _, r := range a.reader.read(now) {
				if err := a.spool.add(r); err != nil {
					return err
				}
			}
			if a.reader.allFinal() {
				state = protocol.EndFinished
			}
		}
		if err := a.finish(now, state); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), stopLimit)
	defer cancel()
	for len(a.spool.pending) > 0 && ctx.Err() == nil {
		if err := a.send(ctx); err != nil {
			var fatal *fatalError
			if errors.As(err, &fatal) {
				return err
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	return a.report()
}

// report diz como a fila terminou.
func (a *agent) report() error {
	if n := len(a.spool.pending); n > 0 {
		return fmt.Errorf("%d registros ficaram na fila sem envio", n)
	}
	slog.Info("todos os registros enviados")
	return nil
}

// stamp formata um instante no RFC 3339 do protocolo.
func stamp(t time.Time) string { return t.Format(time.RFC3339Nano) }

// logf escreve um aviso do agente no log.
func logf(format string, args ...any) {
	slog.Warn(fmt.Sprintf(format, args...), "origem", agentLogTag)
}
