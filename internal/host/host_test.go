package host

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Dois sockets, um nucleo fisico cada, com dois threads (hyperthreading).
func TestSamplerPhysicalCoresByNode(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "proc", "cpuinfo"),
		"processor : 0\nphysical id : 0\ncore id : 0\n\nprocessor : 1\nphysical id : 1\ncore id : 0\n\n"+
			"processor : 2\nphysical id : 0\ncore id : 0\n\nprocessor : 3\nphysical id : 1\ncore id : 0\n")
	write(t, filepath.Join(root, "sys", "devices", "system", "node", "node0", "cpulist"), "0,2\n")
	write(t, filepath.Join(root, "sys", "devices", "system", "node", "node1", "cpulist"), "1,3\n")
	write(t, filepath.Join(root, "proc", "meminfo"), "MemTotal: 2097152 kB\nMemAvailable: 1048576 kB\n")
	stat := filepath.Join(root, "proc", "stat")
	write(t, stat, "cpu 0 0 0 0 0\ncpu0 0 0 0 100 0\ncpu1 0 0 0 100 0\ncpu2 0 0 0 100 0\ncpu3 0 0 0 100 0\n")
	s, err := NewSampler(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sample(); err != nil {
		t.Fatal(err)
	}
	// cpu0 100% ocupado, cpu3 50%, demais ociosos
	write(t, stat, "cpu 0 0 0 0 0\ncpu0 100 0 0 100 0\ncpu1 0 0 0 200 0\ncpu2 0 0 0 200 0\ncpu3 50 0 0 150 0\n")
	snap, err := s.Sample()
	if err != nil {
		t.Fatal(err)
	}
	if snap.PhysicalCores != 2 || snap.Threads != 4 || len(snap.Nodes) != 2 {
		t.Fatalf("topologia inesperada: %+v", snap)
	}
	if snap.Nodes[0][0] != 100 || snap.Nodes[1][0] != 50 || snap.CoresInUse != 1.5 {
		t.Fatalf("carga inesperada: %+v", snap)
	}
	if snap.MemoryGB != 2 || snap.MemoryUsedGB != 1 {
		t.Fatalf("memoria inesperada: %+v", snap)
	}
}

func TestParseList(t *testing.T) {
	got := parseList("0-2,5,7-8")
	want := []int{0, 1, 2, 5, 7, 8}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for k := range want {
		if got[k] != want[k] {
			t.Fatalf("%v", got)
		}
	}
}
