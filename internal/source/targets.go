// Package source lê, na máquina do pipeline, o que o targets e as bibliotecas dele gravam: o
// store (estados, metadados e processo), o log, a telemetria do autometric, o log dos workers do
// crew e o retorno dos nós. Quem usa é o agente; o servidor não abre arquivos do pipeline.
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
	"time"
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

// ReadProgress le meta/progress: a ultima linha de cada passo vale. branches liga cada ramo de
// um passo dinamico (pattern do targets) ao passo dele.
func ReadProgress(store string) (progress, branches map[string]string, err error) {
	progress, branches = map[string]string{}, map[string]string{}
	err = readPiped(filepath.Join(store, "meta", "progress"), func(f []string) {
		if len(f) < 2 {
			return
		}
		progress[f[0]] = f[len(f)-1]
		if len(f) >= 5 && f[1] == "branch" {
			branches[f[0]] = f[2]
		}
	})
	return progress, branches, err
}

// ReadMeta le meta/meta. O erro e a ultima coluna e pode conter "|".
func ReadMeta(store string) (map[string]Meta, error) {
	out := map[string]Meta{}
	err := readPiped(filepath.Join(store, "meta", "meta"), func(f []string) {
		if len(f) < 18 {
			return
		}
		out[f[0]] = Meta{
			Seconds:  parseNumber(f[15]),
			Bytes:    parseNumber(f[9]),
			Format:   f[10],
			Time:     f[7],
			Warnings: f[16],
			Error:    strings.Join(f[17:], "|"),
		}
	})
	return out, err
}

// parseNumber devolve zero para "NA", texto, NaN e infinito, que o JSON nao representa.
func parseNumber(text string) float64 {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || !isFinite(value) {
		return 0
	}
	return value
}

// ReadProcess le em meta/process o pid do tar_make e o instante em que o processo
// comecou, em milissegundos; zero quando nao ha. O targets grava esse instante em UTC, sem dizer o fuso.
func ReadProcess(store string) (pid int, created int64, err error) {
	err = readPiped(filepath.Join(store, "meta", "process"), func(f []string) {
		if len(f) != 2 {
			return
		}
		switch f[0] {
		case "pid":
			pid, _ = strconv.Atoi(f[1])
		case "created":
			if t, err := time.Parse(time.DateTime, f[1]); err == nil {
				created = t.UnixMilli()
			}
		}
	})
	return pid, created, err
}

// IsProcessAlive diz se o pid ainda existe nesta maquina e e o mesmo processo: com since
// (inicio do pipeline em milissegundos; zero quando nao se sabe), um processo que nasceu
// mais de 5 s depois e outro programa que herdou o pid.
func IsProcessAlive(pid int, since int64) bool {
	if pid <= 0 {
		return false
	}
	stat, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return false
	}
	started, ok := processStart(string(stat))
	return since <= 0 || !ok || started <= since+5000
}

// processStart devolve, em milissegundos desde 1970, o inicio do processo: campo 22 do
// /proc/<pid>/stat (em centesimos de segundo desde o boot) somado ao btime do /proc/stat.
func processStart(stat string) (int64, bool) {
	_, after, ok := strings.Cut(stat, ") ")
	fields := strings.Fields(after)
	if !ok || len(fields) < 20 {
		return 0, false
	}
	ticks, err := strconv.ParseInt(fields[19], 10, 64)
	if err != nil {
		return 0, false
	}
	var boot int64
	text, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(text), "\n") {
		if value, found := strings.CutPrefix(line, "btime "); found {
			boot, err = strconv.ParseInt(value, 10, 64)
		}
	}
	if err != nil || boot == 0 {
		return 0, false
	}
	return boot*1000 + ticks*10, true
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
