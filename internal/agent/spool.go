package agent

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/JoaoSabby/voila/internal/protocol"
)

// maxRecord é o maior registro aceito na fila: metade do corpo, para todo registro caber num lote.
const maxRecord = protocol.MaxBody / 2

// maxText é o tamanho a que um texto longo é cortado num registro grande demais.
const maxText = 64 << 10

// spool é a fila local: cada registro é gravado em spool.jsonl, na linha do seu SEQ, antes do
// envio; spool.ack guarda o último SEQ confirmado pelo servidor e spool.id o PLAN_ID da fila.
type spool struct {
	dir     string
	file    *os.File
	next    int64    // SEQ do próximo registro
	ack     int64    // último SEQ confirmado
	pending [][]byte // registros depois de ack, em ordem
}

// openSpool abre a fila do plano em dir. A fila de outro plano é apagada; a do mesmo plano
// continua de onde parou.
func openSpool(dir, planID string) (*spool, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("criando a fila: %w", err)
	}
	s := &spool{dir: dir}
	id, _ := os.ReadFile(s.path("spool.id"))
	if strings.TrimSpace(string(id)) != planID {
		for _, name := range []string{"spool.jsonl", "spool.ack"} {
			if err := os.Remove(s.path(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("limpando a fila: %w", err)
			}
		}
		if err := writeAtomic(s.path("spool.id"), planID+"\n"); err != nil {
			return nil, err
		}
	}
	if err := dropPartial(s.path("spool.jsonl")); err != nil {
		return nil, err
	}
	if text, err := os.ReadFile(s.path("spool.ack")); err == nil {
		s.ack, _ = strconv.ParseInt(strings.TrimSpace(string(text)), 10, 64)
	}
	lines, err := s.lines(1)
	if err != nil {
		return nil, err
	}
	s.next = int64(len(lines)) + 1
	s.ack = min(max(s.ack, 0), s.next-1)
	s.pending = lines[s.ack:]
	s.file, err = os.OpenFile(s.path("spool.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("abrindo a fila: %w", err)
	}
	return s, nil
}

// path devolve o caminho de um arquivo da fila.
func (s *spool) path(name string) string { return filepath.Join(s.dir, name) }

// isReplaced diz se um agente mais novo, de outro plano, assumiu a fila deste store.
func (s *spool) isReplaced(planID string) bool {
	id, err := os.ReadFile(s.path("spool.id"))
	return err == nil && strings.TrimSpace(string(id)) != planID
}

// lines lê os registros da fila a partir do SEQ from.
func (s *spool) lines(from int64) ([][]byte, error) {
	file, err := os.Open(s.path("spool.jsonl"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lendo a fila: %w", err)
	}
	defer file.Close()
	var out [][]byte
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), protocol.MaxBody)
	for n := int64(1); scanner.Scan(); n++ {
		if n >= from {
			out = append(out, append([]byte(nil), scanner.Bytes()...))
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("lendo a fila: %w", err)
	}
	return out, nil
}

// add numera o registro, grava na fila e o deixa pendente de envio.
func (s *spool) add(r protocol.Record) error {
	r.Seq = s.next
	line, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("gravando na fila: %w", err)
	}
	if len(line) > maxRecord {
		if line, err = json.Marshal(shrink(r)); err != nil {
			return fmt.Errorf("gravando na fila: %w", err)
		}
	}
	if len(line) > maxRecord {
		logf("registro %s de %d bytes acima do limite de %d; descartado", r.Kind, len(line), maxRecord)
		return nil
	}
	if _, err := s.file.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("gravando na fila: %w", err)
	}
	s.next++
	s.pending = append(s.pending, line)
	return nil
}

// confirm registra que o servidor aplicou os count primeiros pendentes.
func (s *spool) confirm(count int) error {
	s.ack += int64(count)
	s.pending = s.pending[count:]
	return writeAtomic(s.path("spool.ack"), strconv.FormatInt(s.ack, 10)+"\n")
}

// resendFrom volta a fila para reenviar a partir do SEQ seq.
func (s *spool) resendFrom(seq int64) error {
	seq = min(max(seq, 1), s.next)
	lines, err := s.lines(seq)
	if err != nil {
		return err
	}
	s.pending = lines
	s.ack = seq - 1
	return writeAtomic(s.path("spool.ack"), strconv.FormatInt(s.ack, 10)+"\n")
}

// close fecha o arquivo da fila.
func (s *spool) close() error { return s.file.Close() }

// writeAtomic troca o conteúdo de um arquivo de uma vez, para quem lê nunca ver metade.
func writeAtomic(path, text string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		return fmt.Errorf("gravando %s: %w", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("gravando %s: %w", path, err)
	}
	return nil
}

// batch devolve os primeiros pendentes que cabem num lote: até MaxBatch registros e MaxBody
// bytes, contando a quebra de linha de cada um. Sempre leva ao menos um registro.
func (s *spool) batch() [][]byte {
	size := 0
	for k, line := range s.pending {
		size += len(line) + 1
		if k == protocol.MaxBatch || size > protocol.MaxBody {
			return s.pending[:max(k, 1)]
		}
	}
	return s.pending
}

// dropPartial corta a última linha sem quebra de linha, deixada por uma gravação interrompida
// (disco cheio, queda da máquina): reenviada, ela seria recusada pelo servidor.
func dropPartial(path string) error {
	text, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("lendo a fila: %w", err)
	}
	if len(text) == 0 || text[len(text)-1] == '\n' {
		return nil
	}
	if err := os.Truncate(path, int64(bytes.LastIndexByte(text, '\n')+1)); err != nil {
		return fmt.Errorf("limpando a fila: %w", err)
	}
	return nil
}

// shrink encurta o que é opcional num registro grande demais, sem perder o passo nem o estado:
// a prévia vai sem as linhas, e erro, avisos, mensagem e textos do log são cortados.
func shrink(r protocol.Record) protocol.Record {
	r.Rows = nil
	r.Error, r.Warnings, r.Message = cut(r.Error), cut(r.Warnings), cut(r.Message)
	if r.Line != nil {
		line := make(map[string]any, len(r.Line))
		for k, v := range r.Line {
			if text, ok := v.(string); ok {
				v = cut(text)
			}
			line[k] = v
		}
		r.Line = line
	}
	return r
}

// cut corta o texto em maxText bytes, sem partir um caractere, e marca o corte.
func cut(text string) string {
	if len(text) <= maxText {
		return text
	}
	return strings.ToValidUTF8(text[:maxText], "") + " [cortado]"
}
