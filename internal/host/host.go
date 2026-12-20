// Package host mede a maquina: carga de cada nucleo fisico, por no NUMA, e memoria.
package host

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Snapshot e a medida da maquina entregue a tela.
type Snapshot struct {
	Name          string      `json:"name"`
	PhysicalCores int         `json:"physicalCores"`
	Threads       int         `json:"threads"`
	MemoryGB      float64     `json:"memoryGB"`
	MemoryUsedGB  float64     `json:"memoryUsedGB"`
	Nodes         [][]float64 `json:"nodes"`
	CoresInUse    float64     `json:"coresInUse"`
}

// Sampler guarda a leitura anterior do /proc/stat para calcular a carga no intervalo.
type Sampler struct {
	root    string
	name    string
	cores   [][]int
	threads int
	prev    map[int][2]uint64
}

// NewSampler le a topologia: threads de cada nucleo fisico, agrupados por no NUMA.
// root e "/" na maquina real; os testes usam uma pasta falsa.
func NewSampler(root string) (*Sampler, error) {
	name, _ := os.Hostname()
	topo, threads, err := readTopology(root)
	if err != nil {
		return nil, err
	}
	return &Sampler{root: root, name: name, cores: topo, threads: threads, prev: map[int][2]uint64{}}, nil
}

// Sample mede a carga desde a chamada anterior (a primeira devolve zero).
func (s *Sampler) Sample() (Snapshot, error) {
	ticks, err := readStat(filepath.Join(s.root, "proc", "stat"))
	if err != nil {
		return Snapshot{}, err
	}
	busy := map[int]float64{}
	for cpu, t := range ticks {
		p, ok := s.prev[cpu]
		if ok && t[1] > p[1] {
			busy[cpu] = float64(t[0]-p[0]) / float64(t[1]-p[1])
		}
	}
	s.prev = ticks
	snap := Snapshot{Name: s.name, Threads: s.threads}
	nodes := map[int][]float64{}
	for _, core := range s.cores {
		node, load := core[0], 0.0
		for _, cpu := range core[1:] {
			load = max(load, busy[cpu])
			snap.CoresInUse += busy[cpu]
		}
		nodes[node] = append(nodes[node], 100*load)
		snap.PhysicalCores++
	}
	for _, k := range sortedKeys(nodes) {
		snap.Nodes = append(snap.Nodes, nodes[k])
	}
	snap.MemoryGB, snap.MemoryUsedGB, err = readMemory(filepath.Join(s.root, "proc", "meminfo"))
	return snap, err
}

// readStat devolve, por cpu, os ticks ocupados e totais.
func readStat(path string) (map[int][2]uint64, error) {
	out := map[int][2]uint64{}
	err := scanLines(path, func(line string) {
		f := strings.Fields(line)
		if len(f) < 5 || !strings.HasPrefix(f[0], "cpu") || f[0] == "cpu" {
			return
		}
		cpu, err := strconv.Atoi(f[0][3:])
		if err != nil {
			return
		}
		var total, idle uint64
		for k, v := range f[1:] {
			n, _ := strconv.ParseUint(v, 10, 64)
			total += n
			if k == 3 || k == 4 { // idle e iowait
				idle += n
			}
		}
		out[cpu] = [2]uint64{total - idle, total}
	})
	return out, err
}

// readMemory devolve memoria total e em uso (total - disponivel), em GB.
func readMemory(path string) (float64, float64, error) {
	kb := map[string]float64{}
	err := scanLines(path, func(line string) {
		f := strings.Fields(line)
		if len(f) >= 2 {
			kb[strings.TrimSuffix(f[0], ":")], _ = strconv.ParseFloat(f[1], 64)
		}
	})
	total := kb["MemTotal"] / 1048576
	return total, total - kb["MemAvailable"]/1048576, err
}

// readTopology devolve cada nucleo fisico como [no, cpu, cpu...] e o total de threads.
// O no NUMA vem de /sys/devices/system/node; sem ele, do "physical id" do cpuinfo.
func readTopology(root string) ([][]int, int, error) {
	nodeOf := readNodes(root)
	type key struct{ socket, core string }
	cores := map[key][]int{}
	var order []key
	cpu, socket, threads := -1, "0", 0
	err := scanLines(filepath.Join(root, "proc", "cpuinfo"), func(line string) {
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			return
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(name) {
		case "processor":
			cpu, _ = strconv.Atoi(value)
			socket = "0"
			threads++
		case "physical id":
			socket = value
		case "core id":
			k := key{socket, value}
			if cores[k] == nil {
				order = append(order, k)
			}
			cores[k] = append(cores[k], cpu)
		}
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([][]int, 0, len(order))
	for _, k := range order {
		cpus := cores[k]
		node, ok := nodeOf[cpus[0]]
		if !ok {
			node, _ = strconv.Atoi(k.socket)
		}
		out = append(out, append([]int{node}, cpus...))
	}
	return out, threads, nil
}

// readNodes le cpulist de cada /sys/devices/system/node/nodeN.
func readNodes(root string) map[int]int {
	out := map[int]int{}
	dirs, _ := filepath.Glob(filepath.Join(root, "sys", "devices", "system", "node", "node[0-9]*"))
	for _, dir := range dirs {
		node, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(dir), "node"))
		text, err2 := os.ReadFile(filepath.Join(dir, "cpulist"))
		if err != nil || err2 != nil {
			continue
		}
		for _, cpu := range parseList(strings.TrimSpace(string(text))) {
			out[cpu] = node
		}
	}
	return out
}

// parseList le listas do kernel como "0-3,8,10-11".
func parseList(text string) []int {
	var out []int
	for _, part := range strings.Split(text, ",") {
		lo, hi, isRange := strings.Cut(part, "-")
		a, err := strconv.Atoi(lo)
		if err != nil {
			continue
		}
		b := a
		if isRange {
			if b, err = strconv.Atoi(hi); err != nil {
				continue
			}
		}
		for k := a; k <= b; k++ {
			out = append(out, k)
		}
	}
	return out
}

// scanLines chama line para cada linha do arquivo.
func scanLines(path string, line func(string)) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("lendo %s: %w", path, err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line(scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("lendo %s: %w", path, err)
	}
	return nil
}

// sortedKeys devolve as chaves do mapa em ordem crescente.
func sortedKeys(m map[int][]float64) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}
