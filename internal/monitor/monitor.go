package monitor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/JoaoSabby/voila/internal/config"
	"github.com/JoaoSabby/voila/internal/host"
	"github.com/JoaoSabby/voila/internal/source"
)

// ErrNoObject indica que o passo nao tem retorno legivel em parquet.
var ErrNoObject = errors.New("retorno indisponível")

// Intervalo da conferencia do plano e tempo sem atividade ate o pipeline ser interrompido.
const (
	scanInterval  = 2 * time.Second
	inactiveAfter = 30 * time.Minute
)

// Monitor acompanha o arquivo de plano e guarda o ultimo estado calculado.
type Monitor struct {
	cfg     config.Config
	sampler *host.Sampler
	history *historyIndex
	current *active
	ignored time.Time
	failed  failures
	// stale pede nova leitura do historico: na partida, a cada plano novo e a cada retrato
	stale bool

	mu      sync.Mutex
	state   State
	changed chan struct{}
}

// New prepara o monitor; a leitura comeca em Run.
func New(cfg config.Config, sampler *host.Sampler) *Monitor {
	return &Monitor{
		cfg:     cfg,
		sampler: sampler,
		history: newHistoryIndex(cfg.HistoryDir),
		failed:  failures{},
		stale:   true,
		state:   State{Voila: Version, History: []HistoryEntry{}},
		changed: make(chan struct{}),
	}
}

// State devolve o ultimo estado calculado.
func (m *Monitor) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// Changes devolve o ultimo estado calculado e um canal que fecha quando ele for trocado.
func (m *Monitor) Changes() (State, <-chan struct{}) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state, m.changed
}

// Run atualiza o estado a cada segundo e confere o plano pelo inotify e a cada 2 segundos,
// ate o contexto acabar.
func (m *Monitor) Run(ctx context.Context) error {
	var events <-chan fsnotify.Event
	var errs <-chan error
	if watcher := m.watch(); watcher != nil {
		defer watcher.Close()
		events, errs = watcher.Events, watcher.Errors
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	scan := time.NewTicker(scanInterval)
	defer scan.Stop()
	safely("plano", m.scan)
	safely("leitura", func() { m.refresh(time.Now()) })
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			// So o relogio mede: a carga dos nucleos e a diferenca entre duas leituras
			safely("leitura", func() { m.refresh(time.Now()) })
		case <-scan.C:
			safely("plano", m.scan)
		case e := <-events:
			if filepath.Base(e.Name) == filepath.Base(m.cfg.PlanFile) {
				safely("plano", m.scan)
			}
		case err := <-errs:
			slog.Warn("inotify", "erro", err)
		}
	}
}

// safely roda uma etapa do ciclo; um panico inesperado vira erro no log e o servico segue
// no ar com o ultimo estado.
func safely(step string, run func()) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("falha inesperada", "etapa", step, "erro", r)
		}
	}()
	run()
}

// scan troca o pipeline ativo quando o plano muda. Plano apagado ou store destruido largam
// o pipeline: lido sem o store, ele pareceria em execucao.
func (m *Monitor) scan() {
	path := m.cfg.PlanFile
	info, err := os.Stat(path)
	if err != nil {
		m.drop("plano ausente", path)
		return
	}
	mod := info.ModTime()
	if m.ignored.Equal(mod) || m.current != nil && m.current.planMod.Equal(mod) {
		return
	}
	plan, err := source.ReadPlan(path)
	if err != nil {
		slog.Warn("plano inválido ignorado", "erro", err)
		m.ignored = mod
		return
	}
	if _, err := os.Stat(plan.Store); errors.Is(err, fs.ErrNotExist) {
		m.drop("store do plano ausente", plan.Store)
		m.ignored = mod
		return
	}
	slog.Info("pipeline ativo", "plano", path, "pipeline", plan.Pipeline, "detalhe", plan.Detail)
	m.current = newActive(path, mod, plan)
	m.stale = true
}

// drop larga o pipeline ativo, se houver.
func (m *Monitor) drop(reason, path string) {
	if m.current != nil {
		slog.Info(reason, "caminho", path)
		m.current = nil
	}
}

// refresh mede a maquina, le o pipeline ativo e grava o retrato quando ele acaba.
func (m *Monitor) refresh(now time.Time) {
	before := m.State()
	snap, _ := keep(m.failed, "máquina", before.Host, func() (host.Snapshot, error) {
		return asJSON(m.sampler.Sample())
	})
	var p *Pipeline
	if a := m.current; a != nil {
		// Store destruido sem plano novo: larga o pipeline em vez de mostra-lo parado
		if _, err := os.Stat(a.plan.Store); errors.Is(err, fs.ErrNotExist) {
			m.drop("store do plano ausente", a.plan.Store)
			m.ignored = a.planMod
			a = nil
		}
		if a != nil {
			p = a.read(now, inactiveAfter)
			a.last = p
			if p != nil && p.Status != StatusRunning && (a.saved != p.Status || a.isPartial && len(a.failed) == 0) {
				if rel, err := saveSnapshot(m.cfg.HistoryDir, a.runOf(), p); err != nil {
					slog.Warn("retrato", "erro", err)
				} else {
					a.saved, a.isPartial = p.Status, len(a.failed) > 0
					slog.Info("retrato gravado", "arquivo", rel, "estado", p.Status)
					if err := pruneRuns(m.cfg.HistoryDir, m.cfg.HistoryRuns); err != nil {
						slog.Warn("histórico", "erro", err)
					}
					m.stale = true
				}
			}
		}
	}
	history := before.History
	if m.stale {
		history, _ = keep(m.failed, "histórico", before.History, func() ([]HistoryEntry, error) {
			return m.history.list(), nil
		})
		m.stale = false
	}
	failed := maps.Clone(m.failed)
	if m.current != nil {
		maps.Copy(failed, m.current.failed)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = State{Voila: Version, Now: now.UnixMilli(), Host: snap, Pipeline: p, History: history, Failures: slices.Sorted(maps.Keys(failed))}
	close(m.changed)
	m.changed = make(chan struct{})
}

// watch observa a pasta do plano. Sem inotify, a conferencia periodica continua.
func (m *Monitor) watch() *fsnotify.Watcher {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		slog.Warn("inotify indisponível; seguindo só com a conferência periódica", "erro", err)
		return nil
	}
	if err := watcher.Add(filepath.Dir(m.cfg.PlanFile)); err != nil {
		slog.Warn("inotify", "pasta", filepath.Dir(m.cfg.PlanFile), "erro", err)
	}
	return watcher
}

// Object le o retorno em parquet de um passo do pipeline ativo.
func (m *Monitor) Object(step string, limit int) (source.Object, error) {
	m.mu.Lock()
	p := m.state.Pipeline
	m.mu.Unlock()
	if p == nil {
		return source.Object{}, ErrNoObject
	}
	found := false
	for _, s := range p.Plan.Steps {
		found = found || s.Step == step
	}
	meta, ok := p.Meta[step]
	if !found || !ok || meta.Format != "parquet" {
		return source.Object{}, fmt.Errorf("%w: passo %q sem retorno em parquet", ErrNoObject, step)
	}
	return source.ReadObject(filepath.Join(p.Plan.Store, "objects", step), limit)
}
