package source

import (
	"encoding/json"
	"log/slog"
	"strings"
	"time"
)

// LogLine é uma linha do log do pipeline (JSON Lines), com os campos originais.
type LogLine map[string]any

// Log lê o log do pipeline pelo tail e devolve, a cada leitura, só as linhas novas.
type Log struct {
	tail   *Tail
	read   int
	warned bool // o aviso de linha fora do formato sai uma vez por arquivo
}

// NewLog cria o leitor do log, que pode ainda não existir.
func NewLog(path string) *Log {
	return &Log{tail: NewTail(path)}
}

// Path devolve o caminho lido.
func (l *Log) Path() string {
	return l.tail.Path()
}

// Read devolve as linhas acrescentadas desde a leitura anterior. A entrada é JSON Lines
// (https://jsonlines.org). Linha que não é um objeto JSON é ignorada, com um aviso por arquivo:
// o log pode receber texto de outras bibliotecas.
func (l *Log) Read() ([]LogLine, error) {
	raw, reset, err := l.tail.Lines()
	if err != nil {
		return nil, err
	}
	if reset {
		l.read, l.warned = 0, false
	}
	lines := make([]LogLine, 0, len(raw))
	for k, text := range raw {
		var line LogLine
		// null é JSON válido e deixa line nil
		if json.Unmarshal(text, &line) != nil || line == nil {
			if !l.warned {
				l.warned = true
				slog.Warn("linha do log não é um objeto JSON Lines; ignorada", "arquivo", l.Path(), "linha", l.read+k+1)
			}
			continue
		}
		lines = append(lines, line)
	}
	l.read += len(raw)
	return lines, nil
}

// Instant devolve o LOG_TIME da linha, se houver e for legível.
func (l LogLine) Instant() (time.Time, bool) {
	text, ok := l["LOG_TIME"].(string)
	if !ok {
		return time.Time{}, false
	}
	return ParseLogTime(text)
}

// ParseLogTime aceita "AAAA-MM-DD HH:MM:SS[.fff]" (hora local, como grava o logger do R) e
// RFC 3339.
func ParseLogTime(text string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339Nano, text); err == nil {
		return t, true
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", strings.Replace(text, "T", " ", 1), time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}
