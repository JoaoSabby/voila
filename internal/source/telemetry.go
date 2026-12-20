package source

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Series e a telemetria de um passo gravada pelo autometric (uma amostra por segundo).
type Series struct {
	Start  int64     `json:"start"`
	T      []float64 `json:"t"`
	Core   []float64 `json:"core"`
	RSS    []float64 `json:"rss"`
	Peak   float64   `json:"peak"`
	PeakAt float64   `json:"peakAt"`
	Mean   float64   `json:"mean"`
}

// Telemetry acompanha a pasta de telemetria: um arquivo <passo>_<AAAAMMDDTHHMMSS>.log
// por execucao do passo.
type Telemetry struct {
	dir   string
	tails map[string]*Tail
	lines map[string][][]byte // linhas lidas de cada arquivo, pois pico e media usam a serie inteira
}

var telemetryName = regexp.MustCompile(`^(.+)_(\d{8}T\d{6})\.log$`)

// NewTelemetry cria o leitor da pasta.
func NewTelemetry(dir string) *Telemetry {
	return &Telemetry{dir: dir, tails: map[string]*Tail{}, lines: map[string][][]byte{}}
}

// Read devolve a serie de cada passo, da execucao mais recente, reduzida a no
// maximo points amostras (pico e media vem da serie inteira).
func (tm *Telemetry) Read(points int) (map[string]Series, error) {
	entries, err := os.ReadDir(tm.dir)
	if os.IsNotExist(err) {
		return map[string]Series{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lendo telemetria %s: %w", tm.dir, err)
	}
	latest := map[string]string{}
	for _, e := range entries {
		m := telemetryName.FindStringSubmatch(e.Name())
		if m != nil && e.Name() > latest[m[1]] {
			latest[m[1]] = e.Name()
		}
	}
	out := make(map[string]Series, len(latest))
	current := make(map[string]bool, len(latest))
	for step, name := range latest {
		path := filepath.Join(tm.dir, name)
		current[path] = true
		if tm.tails[path] == nil {
			tm.tails[path] = NewTail(path)
		}
		fresh, reset, err := tm.tails[path].Lines()
		if err != nil {
			return nil, err
		}
		if reset {
			tm.lines[path] = nil
		}
		tm.lines[path] = append(tm.lines[path], fresh...)
		if s, ok := parseAutometric(tm.lines[path], points); ok {
			out[step] = s
		}
	}
	// Execucoes antigas de um passo nao sao mais lidas: largam a memoria
	for path := range tm.tails {
		if !current[path] {
			delete(tm.tails, path)
			delete(tm.lines, path)
		}
	}
	return out, nil
}

// parseAutometric le as linhas
// __AUTOMETRIC__|versao|pid|nome|status|tempo|core|cpu|rss|virtual|fase|__AUTOMETRIC__
// com tempo em segundos desde 1970, core em % de um nucleo e rss em bytes.
func parseAutometric(lines [][]byte, points int) (Series, bool) {
	var s Series
	var start float64
	for _, line := range lines {
		f := strings.Split(string(line), "|")
		if len(f) < 10 || f[0] != "__AUTOMETRIC__" || f[4] != "0" {
			continue
		}
		at, err1 := strconv.ParseFloat(f[5], 64)
		core, err2 := strconv.ParseFloat(f[6], 64)
		rss, err3 := strconv.ParseFloat(f[8], 64)
		// "nan" e "inf" passam no ParseFloat, mas o JSON da tela nao aceita esses valores
		if err1 != nil || err2 != nil || err3 != nil || !isFinite(at, core, rss) {
			continue
		}
		if len(s.T) == 0 {
			start = at
			s.Start = int64(at * 1000)
		}
		s.T = append(s.T, at-start)
		s.Core = append(s.Core, core)
		s.RSS = append(s.RSS, rss/1048576)
	}
	if len(s.T) == 0 {
		return s, false
	}
	var sum float64
	for k, v := range s.RSS {
		sum += s.Core[k]
		if v > s.Peak {
			s.Peak, s.PeakAt = v, s.T[k]
		}
	}
	s.Mean = sum / float64(len(s.Core))
	s.T, s.Core, s.RSS = reduce(s.T, points), reduce(s.Core, points), reduce(s.RSS, points)
	return s, true
}

func isFinite(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// reduce mantem no maximo n amostras igualmente espacadas, sempre com a ultima.
func reduce(values []float64, n int) []float64 {
	if n < 2 || len(values) <= n {
		return values
	}
	out := make([]float64, n)
	for k := range out {
		out[k] = values[k*(len(values)-1)/(n-1)]
	}
	return out
}
