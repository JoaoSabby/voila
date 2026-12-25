package source

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Sample é uma amostra de CPU e memória gravada pelo autometric, já ligada ao passo pela fase.
type Sample struct {
	Step string
	PID  int
	Time float64 // segundos desde 1970
	Core float64 // % de um núcleo
	RSS  float64 // bytes
}

// Telemetry acompanha a pasta de telemetria do crew (crew_options_metrics): um arquivo do
// autometric por worker, cada amostra com o nome do passo em execução no campo fase.
type Telemetry struct {
	dir   string
	tails map[string]*Tail
}

// NewTelemetry cria o leitor da pasta, que pode ainda não existir.
func NewTelemetry(dir string) *Telemetry {
	return &Telemetry{dir: dir, tails: map[string]*Tail{}}
}

// Read devolve as amostras gravadas desde a leitura anterior, em todos os arquivos da pasta.
// Amostra sem passo (worker ocioso) fica de fora.
func (tm *Telemetry) Read() ([]Sample, error) {
	entries, err := os.ReadDir(tm.dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lendo telemetria %s: %w", tm.dir, err)
	}
	var out []Sample
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		path := filepath.Join(tm.dir, e.Name())
		if tm.tails[path] == nil {
			tm.tails[path] = NewTail(path)
		}
		lines, _, err := tm.tails[path].Lines()
		if err != nil {
			return nil, err
		}
		for _, line := range lines {
			if s, ok := parseAutometric(string(line)); ok {
				out = append(out, s)
			}
		}
	}
	// Um arquivo por worker: ramos em paralelo do mesmo passo saem intercalados no tempo
	slices.SortStableFunc(out, func(a, b Sample) int { return cmp.Compare(a.Time, b.Time) })
	return out, nil
}

// parseAutometric lê uma linha
// __AUTOMETRIC__|versao|pid|nome|status|tempo|core|cpu|rss|virtual|fase|__AUTOMETRIC__
// com tempo em segundos desde 1970, core em % de um núcleo e rss em bytes. A fase vazia ou
// __DEFAULT__ é o worker ocioso.
func parseAutometric(line string) (Sample, bool) {
	f := strings.Split(line, "|")
	if len(f) < 11 || f[0] != "__AUTOMETRIC__" || f[4] != "0" {
		return Sample{}, false
	}
	phase := f[10]
	if phase == "" || phase == "__DEFAULT__" {
		return Sample{}, false
	}
	pid, err0 := strconv.Atoi(f[2])
	at, err1 := strconv.ParseFloat(f[5], 64)
	core, err2 := strconv.ParseFloat(f[6], 64)
	rss, err3 := strconv.ParseFloat(f[8], 64)
	// "nan" e "inf" passam no ParseFloat, mas o JSON não aceita esses valores
	if err0 != nil || err1 != nil || err2 != nil || err3 != nil || !isFinite(at, core, rss) {
		return Sample{}, false
	}
	return Sample{Step: phase, PID: pid, Time: at, Core: core, RSS: rss}, true
}

// isFinite diz se nenhum dos valores é NaN ou infinito.
func isFinite(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}
