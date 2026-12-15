package source

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// LogLine e uma linha do pipeline.log (JSON Lines) com os campos originais, o instante
// em milissegundos em "_t" e, em "_n", a posicao da linha no arquivo, que identifica a
// linha na tela mesmo quando so as ultimas sao enviadas.
type LogLine map[string]any

// ReadLog le o pipeline.log pelo tail. Linha que nao e JSON e ignorada: o log pode
// receber texto de outras bibliotecas.
func ReadLog(t *Tail) ([]LogLine, error) {
	lines, err := t.Lines()
	if err != nil {
		return nil, err
	}
	out := make([]LogLine, 0, len(lines))
	for n, line := range lines {
		var l LogLine
		if json.Unmarshal(line, &l) != nil {
			continue
		}
		l["_n"] = n
		if ms, ok := ParseLogTime(fmt.Sprint(l["LOG_TIME"])); ok {
			l["_t"] = ms
		}
		out = append(out, l)
	}
	return out, nil
}

// ParseLogTime aceita "AAAA-MM-DD HH:MM:SS[.fff]" (hora local, como grava o logger
// do R) e RFC 3339; devolve milissegundos desde 1970.
func ParseLogTime(text string) (int64, bool) {
	if t, err := time.Parse(time.RFC3339Nano, text); err == nil {
		return t.UnixMilli(), true
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", strings.Replace(text, "T", " ", 1), time.Local)
	if err != nil {
		return 0, false
	}
	return t.UnixMilli(), true
}
