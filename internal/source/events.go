package source

import (
	"encoding/json"
	"log/slog"
	"maps"
)

// Event e uma linha do contrato neutro events.jsonl, para pipelines fora do targets.
// STATE usa os mesmos estados do targets: dispatched, completed, skipped, canceled, errored.
type Event struct {
	Time    string  `json:"TIME"`
	Step    string  `json:"STEP"`
	State   string  `json:"STATE"`
	Seconds float64 `json:"SECONDS"`
	Error   string  `json:"ERROR"`
}

// Events le o events.jsonl pelo tail e aplica cada linha uma unica vez: a ultima linha de
// cada passo vale.
type Events struct {
	tail   *Tail
	read   int
	states map[string]string
	metas  map[string]Meta
	warned bool // o aviso de linha fora do formato sai uma vez por arquivo
}

// NewEvents cria o leitor do events.jsonl, que pode ainda nao existir.
func NewEvents(path string) *Events {
	return &Events{tail: NewTail(path), states: map[string]string{}, metas: map[string]Meta{}}
}

// Path devolve o caminho lido.
func (e *Events) Path() string {
	return e.tail.Path()
}

// Read devolve os estados e os metadados de cada passo, em copias que o chamador pode
// alterar. A entrada e JSON Lines (https://jsonlines.org). Linha fora do formato e
// ignorada, com um aviso por arquivo, para nao congelar a leitura das linhas seguintes;
// linha sem passo tambem e ignorada.
func (e *Events) Read() (map[string]string, map[string]Meta, error) {
	lines, reset, err := e.tail.Lines()
	if err != nil {
		return nil, nil, err
	}
	if reset {
		e.read, e.warned = 0, false
		clear(e.states)
		clear(e.metas)
	}
	for k, line := range lines {
		var ev Event
		if err := json.Unmarshal(line, &ev); err != nil {
			if !e.warned {
				e.warned = true
				slog.Warn("linha do events.jsonl fora do formato JSON Lines; ignorada", "arquivo", e.Path(), "linha", e.read+k+1, "erro", err)
			}
			continue
		}
		if ev.Step == "" {
			continue
		}
		e.states[ev.Step] = ev.State
		if ev.State != "dispatched" {
			e.metas[ev.Step] = Meta{Seconds: ev.Seconds, Time: ev.Time, Error: ev.Error}
		}
	}
	e.read += len(lines)
	return maps.Clone(e.states), maps.Clone(e.metas), nil
}
