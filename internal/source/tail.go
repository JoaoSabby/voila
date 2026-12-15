package source

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// Tail acumula as linhas completas de um arquivo que so cresce, lendo a cada chamada
// apenas o que foi acrescentado. Se o arquivo encolher, recomeca do inicio.
type Tail struct {
	path   string
	offset int64
	rest   []byte
	lines  [][]byte
	resets int // quantas vezes o arquivo encolheu e a leitura recomecou
}

// NewTail cria o leitor de um arquivo, que pode ainda nao existir.
func NewTail(path string) *Tail {
	return &Tail{path: path}
}

// Path devolve o caminho lido.
func (t *Tail) Path() string {
	return t.path
}

// Lines devolve todas as linhas completas lidas ate agora.
func (t *Tail) Lines() ([][]byte, error) {
	file, err := os.Open(t.path)
	if errors.Is(err, fs.ErrNotExist) {
		return t.lines, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lendo %s: %w", t.path, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("lendo %s: %w", t.path, err)
	}
	if info.Size() < t.offset {
		t.offset, t.rest, t.lines = 0, nil, nil
		t.resets++
	}
	if info.Size() == t.offset {
		return t.lines, nil
	}
	chunk, err := io.ReadAll(io.NewSectionReader(file, t.offset, info.Size()-t.offset))
	if err != nil {
		return nil, fmt.Errorf("lendo %s: %w", t.path, err)
	}
	t.offset += int64(len(chunk))
	chunk = append(t.rest, chunk...)
	last := bytes.LastIndexByte(chunk, '\n')
	t.rest = append([]byte(nil), chunk[last+1:]...)
	for _, line := range bytes.Split(chunk[:last+1], []byte{'\n'}) {
		if line = bytes.TrimSpace(line); len(line) > 0 {
			t.lines = append(t.lines, line)
		}
	}
	return t.lines, nil
}
