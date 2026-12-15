package monitor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/JoaoSabby/voila/internal/config"
	"github.com/JoaoSabby/voila/internal/host"
	"github.com/JoaoSabby/voila/internal/source"
)

// ErrNoObject indica que o passo nao tem retorno legivel em parquet.
var ErrNoObject = errors.New("retorno indisponível")

// Monitor acompanha a raiz dos stores e guarda o ultimo estado calculado.
type Monitor struct {
	cfg     config.Config
	sampler *host.Sampler
	history *historyIndex
	current *active
	invalid map[string]time.Time

	mu    sync.Mutex
	state State
}

// New prepara o monitor; a leitura comeca em Run.
func New(cfg config.Config, sampler *host.Sampler) *Monitor {
	return &Monitor{
		cfg:     cfg,
		sampler: sampler,
		history: newHistoryIndex(cfg.History),
		invalid: map[string]time.Time{},
		state:   State{Voila: Version, History: []HistoryEntry{}},
	}
}

// State devolve o ultimo estado calculado.
func (m *Monitor) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// Run atualiza o estado a cada segundo e procura planos novos pelo inotify e por uma
// varredura periodica, ate o contexto acabar ou o tempo ocioso do voila.yaml passar.
func (m *Monitor) Run(ctx context.Context) error {
	watcher := m.watch()
	var events <-chan fsnotify.Event
	var errs <-chan error
	if watcher != nil {
		defer watcher.Close()
		events, errs = watcher.Events, watcher.Errors
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	scan := time.NewTicker(time.Duration(m.cfg.ScanSeconds) * time.Second)
	defer scan.Stop()
	idleSince := time.Now()
	safely("varredura", m.scan)
	safely("leitura", func() { m.refresh(time.Now()) })
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			// So o relogio mede: a carga dos nucleos e a diferenca entre duas leituras
			safely("leitura", func() { m.refresh(time.Now()) })
			if m.isBusy() {
				idleSince = time.Now()
			}
			if m.cfg.IdleExitMinutes > 0 && time.Since(idleSince) > time.Duration(m.cfg.IdleExitMinutes)*time.Minute {
				slog.Info("encerrando por tempo ocioso", "minutos", m.cfg.IdleExitMinutes)
				return nil
			}
		case <-scan.C:
			safely("varredura", m.scan)
		case e := <-events:
			m.follow(watcher, e)
			// Cada linha de log tambem gera evento: so o plano ou um arquivo novo pedem varredura
			if isPlan, _ := filepath.Match(filepath.Base(m.cfg.Plan), filepath.Base(e.Name)); isPlan || e.Has(fsnotify.Create) {
				safely("varredura", m.scan)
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

func (m *Monitor) isBusy() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state.Pipeline != nil && m.state.Pipeline.Status == StatusRunning
}

// scan troca o pipeline ativo pelo plano gravado mais recentemente. Plano apagado (store
// destruido) larga o pipeline: lido sem o store, ele pareceria em execucao.
func (m *Monitor) scan() {
	if m.current != nil {
		if _, err := os.Stat(m.current.planPath); errors.Is(err, fs.ErrNotExist) {
			slog.Info("plano removido", "plano", m.current.planPath)
			m.current = nil
		}
	}
	paths, _ := filepath.Glob(filepath.Join(m.cfg.Root, m.cfg.Plan))
	var newest string
	var newestMod time.Time
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || m.invalid[path].Equal(info.ModTime()) {
			continue
		}
		if info.ModTime().After(newestMod) {
			newest, newestMod = path, info.ModTime()
		}
	}
	if newest == "" || m.current != nil && m.current.planPath == newest && m.current.planMod.Equal(newestMod) {
		return
	}
	plan, err := source.ReadPlan(newest)
	if err != nil {
		slog.Warn("plano inválido ignorado", "erro", err)
		m.invalid[newest] = newestMod
		return
	}
	slog.Info("pipeline ativo", "plano", newest, "pipeline", plan.Pipeline, "detalhe", plan.Detail)
	m.current = newActive(newest, newestMod, plan)
}

// refresh mede a maquina, le o pipeline ativo e grava o retrato quando ele acaba.
func (m *Monitor) refresh(now time.Time) {
	snap, err := m.sampler.Sample()
	if err != nil {
		slog.Warn("medindo a máquina", "erro", err)
	}
	var p *Pipeline
	if a := m.current; a != nil {
		// Falha de leitura mantem o ultimo estado lido, em vez de mostrar a tela de espera
		if p, err = a.read(now, time.Duration(m.cfg.InactiveMinutes)*time.Minute); err != nil {
			slog.Warn("lendo pipeline", "erro", err)
			p = a.last
		}
		a.last = p
		if p != nil && p.Status != StatusRunning && a.saved != p.Status {
			if rel, err := saveSnapshot(m.cfg.History, a.runOf(), p); err != nil {
				slog.Warn("retrato", "erro", err)
			} else {
				a.saved = p.Status
				slog.Info("retrato gravado", "arquivo", rel, "estado", p.Status)
			}
		}
	}
	history := m.history.list()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = State{Voila: Version, Now: now.UnixMilli(), Host: snap, Pipeline: p, History: history}
}

// watch observa a raiz e as pastas ate a profundidade do padrao do plano.
// Sem inotify, a varredura periodica continua achando os planos.
func (m *Monitor) watch() *fsnotify.Watcher {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		slog.Warn("inotify indisponível; seguindo só com a varredura", "erro", err)
		return nil
	}
	m.addTree(watcher, m.cfg.Root)
	return watcher
}

// depth e quantas pastas o padrao do plano tem abaixo da raiz.
func (m *Monitor) depth() int {
	return strings.Count(filepath.ToSlash(m.cfg.Plan), "/")
}

// addTree observa dir e as subpastas ate a profundidade do padrao.
func (m *Monitor) addTree(watcher *fsnotify.Watcher, dir string) {
	rel, err := filepath.Rel(m.cfg.Root, dir)
	if err != nil {
		return
	}
	level := 0
	if rel != "." {
		level = strings.Count(filepath.ToSlash(rel), "/") + 1
	}
	if level > m.depth() {
		return
	}
	if err := watcher.Add(dir); err != nil {
		slog.Warn("inotify", "pasta", dir, "erro", err)
		return
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() {
			m.addTree(watcher, filepath.Join(dir, e.Name()))
		}
	}
}

// follow passa a observar as pastas novas.
func (m *Monitor) follow(watcher *fsnotify.Watcher, e fsnotify.Event) {
	if !e.Has(fsnotify.Create) {
		return
	}
	if info, err := os.Stat(e.Name); err == nil && info.IsDir() {
		m.addTree(watcher, e.Name)
	}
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
