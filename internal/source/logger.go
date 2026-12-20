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

// Log le o pipeline.log pelo tail, converte cada linha uma unica vez e guarda so as
// ultimas, para a memoria nao crescer com o tamanho do log.
type Log struct {
	tail   *Tail
	keep   int
	read   int
	lines  []LogLine
	warned bool // o aviso de linha fora do formato sai uma vez por arquivo
}

// NewLog cria o leitor do log, que pode ainda nao existir, guardando as ultimas keep linhas.
func NewLog(path string, keep int) *Log {
	return &Log{tail: NewTail(path), keep: keep}
}

// Path devolve o caminho lido.
func (l *Log) Path() string {
	return l.tail.Path()
}

// Read devolve as ultimas linhas lidas ate agora, numa copia que o chamador pode alterar.
// A entrada e JSON Lines (https://jsonlines.org). Linha que nao e um objeto JSON e ignorada,
// com um aviso por arquivo: o log pode receber texto de outras bibliotecas.
func (l *Log) Read() ([]LogLine, error) {
	raw, reset, err := l.tail.Lines()
	if err != nil {
		return nil, err
	}
	if reset {
		l.read, l.lines, l.warned = 0, nil, false
	}
	// Linhas anteriores as ultimas keep sairiam no corte abaixo; nem sao convertidas
	skip := max(0, len(raw)-l.keep)
	for k, text := range raw[skip:] {
		n := l.read + skip + k
		var line LogLine
		// null e JSON valido e deixa line nil
		if json.Unmarshal(text, &line) != nil || line == nil {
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
	l.read += len(raw)
	if over := len(l.lines) - l.keep; over > 0 {
		l.lines = slices.Delete(l.lines, 0, over)
	}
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
