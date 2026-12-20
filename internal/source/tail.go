package source

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// Tail le um arquivo que so cresce, devolvendo a cada chamada apenas as linhas completas
// acrescentadas desde a anterior. Se o arquivo encolher, recomeca do inicio.
type Tail struct {
	path   string
	offset int64
	rest   []byte
}

// NewTail cria o leitor de um arquivo, que pode ainda nao existir.
func NewTail(path string) *Tail {
	return &Tail{path: path}
}

// Path devolve o caminho lido.
func (t *Tail) Path() string {
	return t.path
}

// Lines devolve as linhas completas novas desde a chamada anterior; reset indica que o
// arquivo encolheu e a leitura recomecou do inicio, invalidando o que o chamador guardou.
func (t *Tail) Lines() (lines [][]byte, reset bool, err error) {
	file, err := os.Open(t.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("lendo %s: %w", t.path, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, false, fmt.Errorf("lendo %s: %w", t.path, err)
	}
	offset, rest := t.offset, t.rest
	if info.Size() < offset {
		offset, rest, reset = 0, nil, true
	}
	if info.Size() == offset {
		t.offset, t.rest = offset, rest
		return nil, reset, nil
	}
	chunk, err := io.ReadAll(io.NewSectionReader(file, offset, info.Size()-offset))
	if err != nil {
		return nil, false, fmt.Errorf("lendo %s: %w", t.path, err)
	}
	t.offset = offset + int64(len(chunk))
	chunk = append(rest, chunk...)
	last := bytes.LastIndexByte(chunk, '\n')
	t.rest = append([]byte(nil), chunk[last+1:]...)
	for _, line := range bytes.Split(chunk[:last+1], []byte{'\n'}) {
		if line = bytes.TrimSpace(line); len(line) > 0 {
			lines = append(lines, line)
		}
	}
	return lines, reset, nil
}
