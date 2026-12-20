package monitor

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// HistoryEntry e um pipeline ja processado, guardado como retrato no historico.
type HistoryEntry struct {
	File     string  `json:"file"`
	Run      string  `json:"run"`
	Process  string  `json:"process"`
	Pipeline string  `json:"pipeline"`
	Detail   string  `json:"detail"`
	Status   string  `json:"status"`
	Started  int64   `json:"started"`
	Elapsed  float64 `json:"elapsed"`
}

// maxHistory limita a lista de processados enviada a tela.
const maxHistory = 200

// runOf identifica a execucao: RUN do plano ou o instante do plano.
func (a *active) runOf() string {
	if a.plan.Run != "" {
		return safeName(a.plan.Run)
	}
	return a.planMod.Format("20060102T150405")
}

// saveSnapshot grava o retrato em <historico>/<RUN>/<PIPELINE>_<DETAIL>.json,
// fora do store, porque o tar_destroy de um reprocesso apagaria o store.
func saveSnapshot(dir, run string, p *Pipeline) (string, error) {
	rel := filepath.Join(run, safeName(p.Plan.Pipeline+"_"+p.Plan.Detail)+".json")
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("gravando retrato: %w", err)
	}
	text, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("gravando retrato: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, text, 0o644); err != nil {
		return "", fmt.Errorf("gravando retrato: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return "", fmt.Errorf("gravando retrato: %w", err)
	}
	return rel, nil
}

// safeName deixa so letras, digitos, "-", "_" e "." num nome de arquivo.
func safeName(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || r == '.' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, strings.ReplaceAll(text, "..", "_"))
}

// historyIndex guarda o resumo de cada retrato, lido uma vez por arquivo e versao.
type historyIndex struct {
	dir     string
	entries map[string]HistoryEntry
	mods    map[string]time.Time
}

func newHistoryIndex(dir string) *historyIndex {
	return &historyIndex{dir: dir, entries: map[string]HistoryEntry{}, mods: map[string]time.Time{}}
}

// list devolve os retratos, do mais recente para o mais antigo.
func (h *historyIndex) list() []HistoryEntry {
	files, _ := filepath.Glob(filepath.Join(h.dir, "*", "*.json"))
	seen := map[string]bool{}
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		seen[path] = true
		if h.mods[path].Equal(info.ModTime()) {
			continue
		}
		var p Pipeline
		text, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(text, &p) != nil {
			continue
		}
		rel, _ := filepath.Rel(h.dir, path)
		h.mods[path] = info.ModTime()
		h.entries[path] = HistoryEntry{
			File: filepath.ToSlash(rel), Run: filepath.Base(filepath.Dir(path)),
			Process: p.Plan.Process, Pipeline: p.Plan.Pipeline, Detail: p.Plan.Detail,
			Status: p.Status, Started: p.Started, Elapsed: p.Elapsed,
		}
	}
	out := make([]HistoryEntry, 0, len(h.entries))
	for path, e := range h.entries {
		if !seen[path] {
			delete(h.entries, path)
			delete(h.mods, path)
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started > out[j].Started })
	return out[:min(len(out), maxHistory)]
}

// pruneRuns apaga as pastas de execucao (RUN) mais antigas alem das keep gravadas por
// ultimo; keep zero guarda todas. Cada retrato gravado atualiza a data da pasta do seu RUN,
// por isso a execucao em andamento nunca e apagada.
func pruneRuns(dir string, keep int) error {
	if keep <= 0 {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("limpando histórico: %w", err)
	}
	type run struct {
		path string
		mod  time.Time
	}
	var runs []run
	for _, e := range entries {
		if info, err := e.Info(); err == nil && e.IsDir() {
			runs = append(runs, run{filepath.Join(dir, e.Name()), info.ModTime()})
		}
	}
	if len(runs) <= keep {
		return nil
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].mod.After(runs[j].mod) })
	for _, r := range runs[keep:] {
		if err := os.RemoveAll(r.path); err != nil {
			return fmt.Errorf("limpando histórico: %w", err)
		}
		slog.Info("execução antiga apagada do histórico", "pasta", r.path)
	}
	return nil
}
