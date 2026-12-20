package source

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WorkerLine é uma linha da saída de um worker do crew.
type WorkerLine struct {
	Worker  string
	Message string
}

// CrewLog acompanha a pasta de log dos workers do crew (crew_options_local): um arquivo de
// texto livre por worker.
type CrewLog struct {
	dir   string
	since time.Time
	tails map[string]*Tail
}

// NewCrewLog cria o leitor da pasta. Arquivos sem gravação desde since são de execuções
// anteriores e ficam de fora.
func NewCrewLog(dir string, since time.Time) *CrewLog {
	return &CrewLog{dir: dir, since: since, tails: map[string]*Tail{}}
}

// Read devolve as linhas gravadas desde a leitura anterior; o worker é o nome do arquivo sem
// a extensão.
func (c *CrewLog) Read() ([]WorkerLine, error) {
	entries, err := os.ReadDir(c.dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lendo log do crew %s: %w", c.dir, err)
	}
	var out []WorkerLine
	for _, e := range entries {
		path := filepath.Join(c.dir, e.Name())
		if c.tails[path] == nil {
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() || info.ModTime().Before(c.since) {
				continue
			}
			c.tails[path] = NewTail(path)
		}
		lines, _, err := c.tails[path].Lines()
		if err != nil {
			return nil, err
		}
		worker := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		for _, line := range lines {
			out = append(out, WorkerLine{Worker: worker, Message: string(line)})
		}
	}
	return out, nil
}
