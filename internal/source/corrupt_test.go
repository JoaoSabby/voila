package source

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/parquet-go/parquet-go"
)

// Arquivo corrompido ou fora do formato nunca derruba a leitura: vira erro ou fica de fora
func TestReadersSurviveCorruptFiles(t *testing.T) {
	samples := []string{"", "|", "||||", "name|x\n|\n", "\x00\xff\xfe", "{", "null", "[]", `{"STEPS":null}`, `{"STEPS":[null]}`, `{"STEPS":[{"STEP":"a","DEPENDS":[null]}]}`,
		"__AUTOMETRIC__|0.1|1|a|0|x|y|z|w|9|p|__AUTOMETRIC__\n", "__AUTOMETRIC__|||||||||\n", "a|stem|a|0\n", "pid|\ncreated|\n", "pid|-5\ncreated|9999-99-99\n", "x)", "1 (a) S"}
	r := rand.New(rand.NewSource(1))
	for k := 0; k < 300; k++ {
		b := make([]byte, r.Intn(400))
		r.Read(b)
		samples = append(samples, string(b))
	}
	dir := t.TempDir()
	for _, s := range samples {
		for _, f := range []string{"meta/progress", "meta/meta", "meta/process", "logger/monitor_plan.json", "logger/pipeline.log", "events.jsonl", "telemetry/a_20261215T080000.log", "objects/a"} {
			p := filepath.Join(dir, f)
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte(s), 0o644)
		}
		ReadProgress(dir)
		ReadMeta(dir)
		ReadProcess(dir)
		ReadPlan(filepath.Join(dir, "logger/monitor_plan.json"))
		NewLog(filepath.Join(dir, "logger/pipeline.log"), 100).Read()
		NewEvents(filepath.Join(dir, "events.jsonl")).Read()
		NewTelemetry(filepath.Join(dir, "telemetry")).Read(300)
		ReadObject(filepath.Join(dir, "objects/a"), 20)
		processStart(s)
		ParseLogTime(s)
	}
}

// Parquet truncado ou com bytes trocados vira erro, nao panico
func TestReadObjectCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "obj")
	note := "ok"
	rows := []returned{{"t1", 10, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), &note}, {"t2", 20, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), nil}}
	if err := parquet.WriteFile(path, rows); err != nil {
		t.Fatal(err)
	}
	good, _ := os.ReadFile(path)
	r := rand.New(rand.NewSource(2))
	panics := 0
	defer func() {
		if panics > 0 {
			t.Fatalf("%d leituras em panico", panics)
		}
	}()
	for k := 0; k < 3000; k++ {
		b := append([]byte(nil), good...)
		switch k % 3 {
		case 0:
			b = b[:r.Intn(len(b))]
		default:
			for j := 0; j < 1+r.Intn(8); j++ {
				b[r.Intn(len(b))] = byte(r.Intn(256))
			}
		}
		bad := path + "x"
		os.WriteFile(bad, b, 0o644)
		func() {
			defer func() {
				if e := recover(); e != nil {
					panics++
					if panics <= 3 {
						t.Logf("panic: %v", e)
					}
				}
			}()
			ReadObject(bad, 20)
		}()
	}
}
