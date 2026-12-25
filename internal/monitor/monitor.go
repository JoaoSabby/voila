package monitor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/JoaoSabby/voila/internal/config"
	"github.com/JoaoSabby/voila/internal/host"
	"github.com/JoaoSabby/voila/internal/protocol"
)

// Erros devolvidos às rotas da API.
var (
	// ErrNoObject indica que o passo não tem prévia de retorno recebida.
	ErrNoObject = errors.New("retorno indisponível")
	// ErrUnknownPlan indica um PLAN_ID que o servidor não conhece (por exemplo, depois de reiniciar).
	ErrUnknownPlan = errors.New("plano desconhecido")
	// ErrPlanConflict indica o mesmo PLAN_ID com outro corpo.
	ErrPlanConflict = errors.New("PLAN_ID já usado por outro plano")
)

// SeqGapError recusa um lote que pula um número de sequência; Next é o SEQ esperado.
type SeqGapError struct {
	Next int64
}

// Error descreve o SEQ esperado.
func (e *SeqGapError) Error() string {
	return fmt.Sprintf("sequência fora de ordem; o próximo SEQ esperado é %d", e.Next)
}

// maxPlans limita os planos lembrados para GET /v1/plans/{PLAN_ID}; os mais antigos saem.
const maxPlans = 500

// Monitor guarda os planos recebidos pela API e o último estado calculado para a página.
type Monitor struct {
	cfg     config.Config
	sampler *host.Sampler
	history *historyIndex
	failed  failures
	ignored atomic.Int64

	mu      sync.Mutex
	plans   map[string]*tracked
	order   []string // PLAN_ID na ordem de chegada
	current string   // plano em destaque na página
	stale   bool     // pede nova leitura do histórico: na partida, a cada plano novo e a cada retrato
	state   State
	data    []byte // state em JSON, serializado uma vez para todas as abas
	changed chan struct{}
}

// New prepara o monitor; o estado começa a ser calculado em Run.
func New(cfg config.Config, sampler *host.Sampler) *Monitor {
	m := &Monitor{
		cfg:     cfg,
		sampler: sampler,
		history: newHistoryIndex(cfg.HistoryDir),
		failed:  failures{},
		plans:   map[string]*tracked{},
		stale:   true,
		state:   State{Voila: Version, History: []HistoryEntry{}},
		changed: make(chan struct{}),
	}
	m.data, _ = json.Marshal(m.state)
	return m
}

// State devolve o último estado calculado.
func (m *Monitor) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// Changes devolve o último estado calculado, já em JSON, e um canal que fecha quando ele for
// trocado.
func (m *Monitor) Changes() ([]byte, <-chan struct{}) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.data, m.changed
}

// Ignored devolve quantos registros de KIND desconhecido foram ignorados desde a partida.
func (m *Monitor) Ignored() int64 {
	return m.ignored.Load()
}

// Run recalcula o estado a cada segundo até o contexto acabar.
func (m *Monitor) Run(ctx context.Context) error {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	safely("estado", func() { m.refresh(time.Now()) })
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			// Só o relógio mede: a carga dos núcleos é a diferença entre duas leituras
			safely("estado", func() { m.refresh(time.Now()) })
		}
	}
}

// safely roda uma etapa do ciclo; um pânico inesperado vira erro no log e o serviço segue no
// ar com o último estado.
func safely(step string, run func()) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("falha inesperada", "etapa", step, "erro", r)
		}
	}()
	run()
}

// PutPlan cria o plano ou aceita o mesmo plano repetido. Um plano novo passa a ser o pipeline
// em destaque; os anteriores continuam recebendo registros até o fim deles.
func (m *Monitor) PutPlan(id string, plan protocol.Plan) error {
	body, err := json.Marshal(plan)
	if err != nil {
		return fmt.Errorf("plano: %w", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.plans[id]; ok {
		if !bytes.Equal(t.body, body) {
			return ErrPlanConflict
		}
		return nil
	}
	m.plans[id] = newTracked(id, plan, body, time.Now())
	m.order = append(m.order, id)
	if over := len(m.order) - maxPlans; over > 0 {
		for _, old := range m.order[:over] {
			delete(m.plans, old)
		}
		m.order = slices.Delete(m.order, 0, over)
	}
	if old, ok := m.plans[m.current]; ok && old.end != "" && old.saved == old.snapshotKey(old.status(time.Now())) {
		old.release()
	}
	m.current = id
	m.stale = true
	slog.Info("pipeline ativo", "plano", id, "run", plan.Run, "pipeline", plan.Pipeline)
	return nil
}

// Apply aplica um lote de registros validados ao plano. Registro com SEQ já aplicado é
// ignorado; um lote que pula um número é recusado inteiro com *SeqGapError.
func (m *Monitor) Apply(id string, records []protocol.Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.plans[id]
	if !ok {
		return ErrUnknownPlan
	}
	next := t.lastSeq + 1
	fresh := slices.DeleteFunc(slices.Clone(records), func(r protocol.Record) bool { return r.Seq < next })
	for k, r := range fresh {
		if r.Seq != next+int64(k) {
			return &SeqGapError{Next: next + int64(k)}
		}
	}
	if len(records) > 0 {
		// Um lote repetido também prova que o agente está vivo
		t.lastRecord = time.Now()
	}
	for _, r := range fresh {
		if !t.apply(r) {
			m.ignored.Add(1)
		}
	}
	return nil
}

// PlanStatus devolve a situação de um plano conhecido.
func (m *Monitor) PlanStatus(id string) (protocol.PlanStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.plans[id]
	if !ok {
		return protocol.PlanStatus{}, ErrUnknownPlan
	}
	return t.planStatus(time.Now()), nil
}

// Object devolve a prévia do retorno de um passo do pipeline em destaque.
func (m *Monitor) Object(step string) (Object, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.plans[m.current]; ok {
		if obj, ok := t.objects[step]; ok {
			return obj, nil
		}
	}
	return Object{}, fmt.Errorf("%w: passo %q sem prévia de retorno", ErrNoObject, step)
}

// refresh mede a máquina, monta o estado de cada plano, grava o retrato dos que acabaram e
// troca o estado enviado à página.
func (m *Monitor) refresh(now time.Time) {
	before := m.State()
	snap, _ := keep(m.failed, "máquina", before.Host, func() (host.Snapshot, error) {
		return asJSON(m.sampler.Sample())
	})
	m.mu.Lock()
	defer m.mu.Unlock()
	var shown *Pipeline
	for id, t := range m.plans {
		isCurrent := id == m.current
		// Plano parado e já gravado não é remontado; se os registros voltarem, o estado muda
		if status := t.status(now); !isCurrent && status != StatusRunning && t.saved == t.snapshotKey(status) {
			continue
		}
		p := t.pipeline(now)
		if isCurrent {
			shown = p
		}
		if p.Status != StatusRunning && t.saved != t.snapshotKey(p.Status) {
			m.save(t, p)
		}
	}
	history := before.History
	if m.stale {
		history, _ = keep(m.failed, "histórico", before.History, func() ([]HistoryEntry, error) {
			return m.history.list(), nil
		})
		m.stale = false
	}
	m.state = State{Voila: Version, Now: now.UnixMilli(), Host: snap, Pipeline: shown, History: history, Failures: slices.Sorted(maps.Keys(m.failed))}
	data, err := json.Marshal(m.state)
	if err != nil {
		slog.Warn("estado", "erro", err)
		return
	}
	m.data = data
	close(m.changed)
	m.changed = make(chan struct{})
}

// save grava o retrato de um pipeline que acabou e apaga as execuções antigas do histórico.
func (m *Monitor) save(t *tracked, p *Pipeline) {
	rel, err := saveSnapshot(m.cfg.HistoryDir, p)
	if err != nil {
		slog.Warn("retrato", "erro", err)
		return
	}
	t.saved = t.snapshotKey(p.Status)
	slog.Info("retrato gravado", "arquivo", rel, "estado", p.Status)
	if err := pruneRuns(m.cfg.HistoryDir, m.cfg.HistoryRuns); err != nil {
		slog.Warn("histórico", "erro", err)
	}
	if t.end != "" && t.id != m.current {
		t.release()
	}
	m.stale = true
}
