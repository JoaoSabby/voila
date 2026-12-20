package source

import (
	"path/filepath"
	"testing"
)

// O log e os eventos chegam em JSON Lines (https://jsonlines.org): UTF-8, um valor JSON
// valido por linha, linhas separadas por \n. Cada caso diz quantos registros cada leitor
// aproveita; linha fora do formato e ignorada nos dois.
func TestJSONLinesInput(t *testing.T) {
	const a = `{"STEP":"a","STATE":"completed","ERROR":"não\nachou"}`
	const b = `{"STEP":"b","STATE":"skipped"}`
	cases := []struct {
		name  string
		text  string
		lines int
	}{
		{"uma linha por objeto", a + "\n" + b + "\n", 2},
		{"separador CRLF", a + "\r\n" + b + "\r\n", 2},
		{"ultima linha ainda sem separador", a + "\n" + b, 1},
		{"linha em branco", a + "\n\n" + b + "\n", 2},
		{"valor null", a + "\nnull\n" + b + "\n", 2},
		{"arquivo vazio", "", 0},
		{"JSON formatado em varias linhas", "{\n  \"STEP\": \"a\"\n}\n", 0},
		{"lista JSON numa linha so", "[" + a + "," + b + "]\n", 0},
		{"dois objetos na mesma linha", a + b + "\n", 0},
		{"texto comum", "carregando pacotes\n" + a + "\n", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "entrada.jsonl")
			write(t, path, c.text)
			log, err := NewLog(path, 100).Read()
			if err != nil || len(log) != c.lines {
				t.Errorf("log: %d linhas, esperava %d (erro %v)", len(log), c.lines, err)
			}
			states, _, err := NewEvents(path).Read()
			if err != nil || len(states) != c.lines {
				t.Errorf("eventos: %v, esperava %d passos (erro %v)", states, c.lines, err)
			}
		})
	}
}
