package monitor

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/JoaoSabby/voila/internal/config"
	"github.com/JoaoSabby/voila/internal/host"
)

func TestKeep(t *testing.T) {
	failed := failures{}
	steps := []struct {
		name string
		read func() (float64, error)
		want float64
		ok   bool
	}{
		{"valor lido", func() (float64, error) { return 1, nil }, 1, true},
		{"erro", func() (float64, error) { return 2, errors.New("sem acesso") }, 1, false},
		{"panico", func() (float64, error) { panic("defeito") }, 1, false},
		{"divisao por zero", func() (float64, error) { return asJSON(math.Inf(1), nil) }, 1, false},
		{"volta ao normal", func() (float64, error) { return 3, nil }, 3, true},
	}
	var last float64
	for _, s := range steps {
		var ok bool
		last, ok = keep(failed, "fonte", last, s.read)
		if last != s.want || ok != s.ok || (failed["fonte"] == "") != s.ok {
			t.Errorf("%s: %v %v, falha %q", s.name, last, ok, failed["fonte"])
		}
	}
}

// Cada fonte quebra sozinha: as outras continuam atualizando, a tela recebe o ultimo valor da
// que falhou e tudo volta ao normal quando ela volta
func TestSourceFailureIsContained(t *testing.T) {
	cases := []struct{ name, file string }{
		{"processo", "meta/process"},
		{"progresso", "meta/progress"},
		{"metadados", "meta/meta"},
		{"log", "logger/pipeline.log"},
		{"telemetria", "telemetry"},
		{"máquina", "fake/proc/stat"},
	}
	for _, broken := range cases {
		t.Run(broken.name, func(t *testing.T) {
			root := t.TempDir()
			file := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
			put := func(round string) {
				progress, log := "dispatched", `{"LOG_TIME":"2026-12-15 08:00:05","BLOCK":"bloco 1"}`+"\n"
				if round == "2" {
					progress, log = "completed", log+`{"LOG_TIME":"2026-12-15 08:00:06","BLOCK":"bloco 2"}`+"\n"
				}
				for name, text := range map[string]string{
					"meta/progress":       "name|type|parent|branches|progress\na|stem|a|0|" + progress + "\n",
					"meta/meta":           "a|stem|h|c|d|1|*|t:1|s|1024|parquet|local|vector|||" + round + "||\n",
					"meta/process":        "name|value\npid|0\ncreated|2026-12-15 08:00:0" + round + "\n",
					"logger/pipeline.log": log,
					"telemetry/a_20261215T08000" + round + ".log": "__AUTOMETRIC__|0.1|1|a|0|1897560000|" + round + "|1|1048576|9|p|__AUTOMETRIC__\n",
					"fake/proc/stat":    "cpu0 " + round + " 0 0 1 0\n",
					"fake/proc/cpuinfo": "processor : 0\nphysical id : 0\ncore id : 0\n",
					"fake/proc/meminfo": "MemTotal: " + round + "048576 kB\nMemAvailable: 0 kB\n",
				} {
					write(t, file(name), text)
				}
			}
			put("1")
			write(t, file("plan.json"), `{"PIPELINE":"p","STORE":"`+root+`","STEPS":[{"STEP":"a","OPERATION":"A"}]}`)
			sampler, err := host.NewSampler(file("fake"))
			if err != nil {
				t.Fatal(err)
			}
			m := New(config.Config{PlanFile: file("plan.json"), HistoryDir: file("hist")}, sampler)
			// seen diz de que rodada ("1" ou "2") e o valor de cada fonte que a tela recebe
			seen := func() map[string]string {
				m.scan()
				m.refresh(time.Now())
				st := m.State()
				if _, err := json.Marshal(st); err != nil {
					t.Fatalf("estado fora do JSON: %v", err)
				}
				p := st.Pipeline
				return map[string]string{
					"processo":   fmt.Sprint(m.current.process.created / 1000 % 10),
					"progresso":  map[string]string{"dispatched": "1", "completed": "2"}[p.Steps["a"]],
					"metadados":  fmt.Sprint(p.Meta["a"].Seconds),
					"log":        fmt.Sprint(len(p.Log)),
					"telemetria": fmt.Sprint(p.Telemetry["a"].Mean),
					"máquina":    fmt.Sprint(math.Round(st.Host.MemoryGB)),
				}
			}
			check := func(step, wantBroken string, wantFailures []string) {
				t.Helper()
				for name, got := range seen() {
					want := "2"
					if name == broken.name {
						want = wantBroken
					}
					if got != want {
						t.Errorf("%s: %s na rodada %s, esperava %s", step, name, got, want)
					}
				}
				if got := m.State().Failures; !slices.Equal(got, wantFailures) {
					t.Errorf("%s: falhas %v, esperava %v", step, got, wantFailures)
				}
			}
			seen()
			put("2")
			// Uma pasta no lugar do arquivo, ou um arquivo no lugar da pasta, torna a fonte ilegivel
			path := file(broken.file)
			if err := os.Rename(path, path+".bak"); err != nil {
				t.Fatal(err)
			}
			if broken.name == "telemetria" {
				write(t, path, "x")
			} else if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}
			check("com falha", "1", []string{broken.name})
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path+".bak", path); err != nil {
				t.Fatal(err)
			}
			check("recuperada", "2", nil)
		})
	}
}

// Pipeline que acaba com uma fonte em falha: o retrato sai com o que ha e e refeito quando a
// fonte volta
func TestPartialSnapshotIsRewritten(t *testing.T) {
	root := t.TempDir()
	file := func(name string) string { return filepath.Join(root, name) }
	write(t, file("meta/progress"), "name|type|parent|branches|progress\na|stem|a|0|completed\n")
	write(t, file("telemetry"), "x")
	write(t, file("plan.json"), `{"RUN":"r1","PIPELINE":"p","DETAIL":"d","STORE":"`+root+`","STEPS":[{"STEP":"a","OPERATION":"A"}]}`)
	write(t, file("fake/proc/stat"), "cpu0 1 0 0 1 0\n")
	write(t, file("fake/proc/cpuinfo"), "processor : 0\nphysical id : 0\ncore id : 0\n")
	write(t, file("fake/proc/meminfo"), "MemTotal: 1048576 kB\nMemAvailable: 0 kB\n")
	sampler, err := host.NewSampler(file("fake"))
	if err != nil {
		t.Fatal(err)
	}
	m := New(config.Config{PlanFile: file("plan.json"), HistoryDir: file("hist")}, sampler)
	m.scan()
	snapshot := func() Pipeline {
		t.Helper()
		m.refresh(time.Now())
		text, err := os.ReadFile(file("hist/r1/p_d.json"))
		if err != nil {
			t.Fatal(err)
		}
		var p Pipeline
		if err := json.Unmarshal(text, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := snapshot(); p.Status != StatusDone || len(p.Telemetry) != 0 {
		t.Fatalf("retrato parcial: %+v", p)
	}
	if err := os.Remove(file("telemetry")); err != nil {
		t.Fatal(err)
	}
	write(t, file("telemetry/a_20261215T080001.log"), "__AUTOMETRIC__|0.1|1|a|0|1897560000|1|1|1048576|9|p|__AUTOMETRIC__\n")
	if p := snapshot(); len(p.Telemetry) != 1 {
		t.Fatal("retrato nao refeito depois da recuperacao")
	}
	// Refeito uma vez so
	if err := os.Remove(file("hist/r1/p_d.json")); err != nil {
		t.Fatal(err)
	}
	m.refresh(time.Now())
	if _, err := os.Stat(file("hist/r1/p_d.json")); err == nil {
		t.Fatal("retrato completo gravado de novo")
	}
}
