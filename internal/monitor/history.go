package monitor

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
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
	Status   string  `json:"status"`
	Started  int64   `json:"started"`
	Elapsed  float64 `json:"elapsed"`
}

// maxHistory limita a lista de processados enviada a tela.
const maxHistory = 200

// maxName limita o nome do retrato em bytes: o limite de 255 do sistema de arquivos, menos
// ".json.tmp" e com folga.
const maxName = 200

// saveSnapshot grava o retrato em <histórico>/<RUN>/<PIPELINE>.json: o conjunto RUN e PIPELINE
// identifica a execução, e repeti-lo substitui o retrato anterior.
func saveSnapshot(dir string, p *Pipeline) (string, error) {
	rel := filepath.Join(safeName(p.Plan.Run), safeName(p.Plan.Pipeline)+".json")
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

// safeName escapa o texto em um nome de arquivo sem "/", como numa URL ("a b" vira "a%20b"):
// nomes diferentes nunca caem no mesmo arquivo, e "." ou ".." não apontam para outra pasta.
func safeName(text string) string {
	name := url.PathEscape(text)
	if name == "." || name == ".." {
		return strings.ReplaceAll(name, ".", "%2E")
	}
	if len(name) > maxName {
		// Nome longo: o começo, para leitura, e um resumo do texto inteiro, para não colidir
		sum := sha256.Sum256([]byte(text))
		name = name[:maxName-17] + "~" + hex.EncodeToString(sum[:8])
	}
	return name
}

// historyIndex guarda o resumo de cada retrato, lido uma vez por arquivo e versao.
type historyIndex struct {
	dir     string
	entries map[string]HistoryEntry
	mods    map[string]time.Time
}

// newHistoryIndex cria o índice da pasta do histórico.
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
			File: filepath.ToSlash(rel), Run: cmp.Or(p.Plan.Run, filepath.Base(filepath.Dir(path))),
			Process: p.Plan.Process, Pipeline: p.Plan.Pipeline,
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

// pruneRuns apaga as pastas de execucao (RUN), as que guardam retratos, mais antigas alem das keep gravadas por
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
		path := filepath.Join(dir, e.Name())
		// Só pasta com retrato é execução: outra pasta posta ali por engano nunca é apagada
		if info, err := e.Info(); err == nil && e.IsDir() && hasSnapshot(path) {
			runs = append(runs, run{path, info.ModTime()})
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

// hasSnapshot diz se a pasta guarda ao menos um retrato (.json).
func hasSnapshot(dir string) bool {
	entries, _ := os.ReadDir(dir)
	return slices.ContainsFunc(entries, func(e os.DirEntry) bool {
		return e.Type().IsRegular() && filepath.Ext(e.Name()) == ".json"
	})
}
