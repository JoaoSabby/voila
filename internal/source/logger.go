package source

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
)

// LogLine e uma linha do pipeline.log (JSON Lines) com os campos originais, o instante
// em milissegundos em "_t" e, em "_n", a posicao da linha no arquivo, que identifica a
// linha na tela mesmo quando so as ultimas sao enviadas.
type LogLine map[string]any

// Log le o pipeline.log pelo tail e converte cada linha uma unica vez.
type Log struct {
	tail   *Tail
	resets int
	read   int
	lines  []LogLine
	warned bool // o aviso de linha fora do formato sai uma vez por arquivo
}

// NewLog cria o leitor do log, que pode ainda nao existir.
func NewLog(path string) *Log {
	return &Log{tail: NewTail(path)}
}

// Path devolve o caminho lido.
func (l *Log) Path() string {
	return l.tail.Path()
}

// Read devolve todas as linhas lidas ate agora, numa copia que o chamador pode alterar.
// A entrada e JSON Lines (https://jsonlines.org). Linha que nao e um objeto JSON e ignorada,
// com um aviso por arquivo: o log pode receber texto de outras bibliotecas.
func (l *Log) Read() ([]LogLine, error) {
	raw, err := l.tail.Lines()
	if err != nil {
		return nil, err
	}
	if l.tail.resets != l.resets {
		l.resets, l.read, l.lines, l.warned = l.tail.resets, 0, nil, false
	}
	for n := l.read; n < len(raw); n++ {
		var line LogLine
		// null e JSON valido e deixa line nil
		if json.Unmarshal(raw[n], &line) != nil || line == nil {
			if !l.warned {
				l.warned = true
				slog.Warn("linha do log não é um objeto JSON Lines; ignorada", "arquivo", l.Path(), "linha", n+1)
			}
			continue
		}
		line["_n"] = n
		if ms, ok := ParseLogTime(fmt.Sprint(line["LOG_TIME"])); ok {
			line["_t"] = ms
		}
		l.lines = append(l.lines, line)
	}
	l.read = len(raw)
	return slices.Clone(l.lines), nil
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
