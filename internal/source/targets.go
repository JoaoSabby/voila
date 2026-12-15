package source

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Meta e a linha do meta/meta do targets de um passo que ja terminou.
type Meta struct {
	Seconds  float64 `json:"seconds"`
	Bytes    float64 `json:"bytes"`
	Format   string  `json:"format"`
	Time     string  `json:"time"`
	Warnings string  `json:"warnings,omitempty"`
	Error    string  `json:"error,omitempty"`
}

// ReadProgress le meta/progress: a ultima linha de cada passo vale.
func ReadProgress(store string) (map[string]string, error) {
	out := map[string]string{}
	err := readPiped(filepath.Join(store, "meta", "progress"), func(f []string) {
		if len(f) >= 2 {
			out[f[0]] = f[len(f)-1]
		}
	})
	return out, err
}

// ReadMeta le meta/meta. O erro e a ultima coluna e pode conter "|".
func ReadMeta(store string) (map[string]Meta, error) {
	out := map[string]Meta{}
	err := readPiped(filepath.Join(store, "meta", "meta"), func(f []string) {
		if len(f) < 18 {
			return
		}
		seconds, _ := strconv.ParseFloat(f[15], 64)
		bytes, _ := strconv.ParseFloat(f[9], 64)
		out[f[0]] = Meta{
			Seconds:  seconds,
			Bytes:    bytes,
			Format:   f[10],
			Time:     f[7],
			Warnings: f[16],
			Error:    strings.Join(f[17:], "|"),
		}
	})
	return out, err
}

// ReadProcess le em meta/process o pid do tar_make e o instante em que o processo
// comecou, em milissegundos (hora local); zero quando nao ha.
func ReadProcess(store string) (pid int, created int64, err error) {
	err = readPiped(filepath.Join(store, "meta", "process"), func(f []string) {
		if len(f) != 2 {
			return
		}
		switch f[0] {
		case "pid":
			pid, _ = strconv.Atoi(f[1])
		case "created":
			created, _ = ParseLogTime(f[1])
		}
	})
	return pid, created, err
}

// IsProcessAlive diz se o pid ainda existe nesta maquina.
func IsProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	_, err := os.Stat(filepath.Join("/proc", strconv.Itoa(pid)))
	return err == nil
}

// readPiped le um arquivo do targets (separado por "|", com cabecalho "name|...").
// Arquivo ausente nao e erro: o targets ainda nao o criou.
func readPiped(path string, row func([]string)) error {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("lendo %s: %w", path, err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "name|") {
			continue
		}
		row(strings.Split(line, "|"))
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("lendo %s: %w", path, err)
	}
	return nil
}
