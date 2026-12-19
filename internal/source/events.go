package source

import (
	"encoding/json"
	"fmt"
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

// ReadEvents le o events.jsonl pelo tail: a ultima linha de cada passo vale. A entrada e JSON
// Lines (https://jsonlines.org); linha fora do formato e erro, e linha sem passo e ignorada.
func ReadEvents(t *Tail) (map[string]string, map[string]Meta, error) {
	lines, err := t.Lines()
	if err != nil {
		return nil, nil, err
	}
	states := map[string]string{}
	metas := map[string]Meta{}
	for i, line := range lines {
		var e Event
		if err := json.Unmarshal(line, &e); err != nil {
			return nil, nil, fmt.Errorf("%s linha %d fora do formato JSON Lines: %w", t.Path(), i+1, err)
		}
		if e.Step == "" {
			continue
		}
		states[e.Step] = e.State
		if e.State != "dispatched" {
			metas[e.Step] = Meta{Seconds: e.Seconds, Time: e.Time, Error: e.Error}
		}
	}
	return states, metas, nil
}
