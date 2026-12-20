package source

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/parquet-go/parquet-go"
	"github.com/parquet-go/parquet-go/format"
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

func TestReadPlanDefaultsAndValidation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "logger", "monitor_plan.json")
	write(t, path, `{"PIPELINE":"p","STORE":"`+dir+`","STEPS":[{"STEP":"a"},{"STEP":"b","DEPENDS":["a"]}]}`)
	p, err := ReadPlan(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Store != dir || p.Sources.Adapter != AdapterTargets || p.Workers != 1 || p.Path(p.Sources.Logger) != filepath.Join(dir, "logger", "pipeline.log") {
		t.Fatalf("padroes inesperados: %+v", p)
	}
	cases := map[string]string{
		"dependencia": `{"STORE":"/s","STEPS":[{"STEP":"a","DEPENDS":["x"]}]}`,
		"repetido":    `{"STORE":"/s","STEPS":[{"STEP":"a"},{"STEP":"a"}]}`,
		"vazio":       `{"STORE":"/s","STEPS":[]}`,
		"store":       `{"STEPS":[{"STEP":"a"}]}`,
		"adaptador":   `{"STORE":"/s","SOURCES":{"ADAPTER":"airflow"},"STEPS":[{"STEP":"a"}]}`,
		"json":        `{`,
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			write(t, path, text)
			if _, err := ReadPlan(path); err == nil {
				t.Fatal("esperava erro")
			}
		})
	}
}

func TestReadTargetsStore(t *testing.T) {
	store := t.TempDir()
	write(t, filepath.Join(store, "meta", "progress"), "name|type|parent|branches|progress\na|stem|a|0|dispatched\na|stem|a|0|completed\nb|stem|b|0|errored\n")
	write(t, filepath.Join(store, "meta", "meta"), "name|type|data|command|depend|seed|path|time|size|bytes|format|repository|iteration|parent|children|seconds|warnings|error\n"+
		"a|stem|h|c|d|1|*|t:1|s|1024|parquet|local|vector|||2.5||\n"+
		"b|stem|h|c|d|1|*|t:2|s|0|qs|local|vector|||0.1||falhou | com barra\n")
	write(t, filepath.Join(store, "meta", "process"), "name|value\npid|4242\ncreated|2026-12-15 08:29:03.755003\n")
	progress, err := ReadProgress(store)
	if err != nil || progress["a"] != "completed" || progress["b"] != "errored" {
		t.Fatalf("progress %v %v", progress, err)
	}
	meta, err := ReadMeta(store)
	if err != nil || meta["a"].Seconds != 2.5 || meta["a"].Format != "parquet" || meta["a"].Bytes != 1024 || meta["b"].Error != "falhou | com barra" {
		t.Fatalf("meta %+v %v", meta, err)
	}
	pid, created, err := ReadProcess(store)
	wantCreated, _ := ParseLogTime("2026-12-15 08:29:03")
	if err != nil || pid != 4242 || created != wantCreated+755 {
		t.Fatalf("pid %d criado %d %v", pid, created, err)
	}
	now := time.Now().UnixMilli()
	if !IsProcessAlive(os.Getpid(), 0) || IsProcessAlive(0, 0) || !IsProcessAlive(os.Getpid(), now) {
		t.Fatal("IsProcessAlive errado")
	}
	// Pid herdado: o processo nasceu bem depois do inicio do pipeline
	if IsProcessAlive(os.Getpid(), now-time.Hour.Milliseconds()) {
		t.Fatal("pid de outro programa tomado como o do pipeline")
	}
	empty, err := ReadProgress(t.TempDir())
	if err != nil || len(empty) != 0 {
		t.Fatal("store sem meta deve ser vazio, sem erro")
	}
}

func TestParseNumber(t *testing.T) {
	for text, want := range map[string]float64{"2.5": 2.5, "NA": 0, "": 0, "NaN": 0, "Inf": 0, "-inf": 0, "1e999": 0} {
		if got := parseNumber(text); got != want {
			t.Errorf("%q: %v, esperava %v", text, got, want)
		}
	}
}

func TestTailIncrementalAndTruncate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.log")
	tail := NewTail(path)
	if lines, _, err := tail.Lines(); err != nil || len(lines) != 0 {
		t.Fatal("arquivo ausente deve dar zero linhas")
	}
	write(t, path, "um\ndo")
	lines, _, _ := tail.Lines()
	if len(lines) != 1 {
		t.Fatalf("linha incompleta nao pode entrar: %q", lines)
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("is\ntres\n")
	f.Close()
	lines, reset, _ := tail.Lines()
	if len(lines) != 2 || string(lines[0]) != "dois" || reset {
		t.Fatalf("so as linhas novas: %q %v", lines, reset)
	}
	if lines, _, _ = tail.Lines(); len(lines) != 0 {
		t.Fatalf("sem gravacao nova, nada: %q", lines)
	}
	write(t, path, "novo\n")
	lines, reset, _ = tail.Lines()
	if len(lines) != 1 || string(lines[0]) != "novo" || !reset {
		t.Fatalf("arquivo encolhido deve recomecar: %q %v", lines, reset)
	}
}

func TestReadLogAndTime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipeline.log")
	write(t, path, `{"LOG_TIME":"2026-12-15 07:00:01.250","OPERATION":"A","BLOCK":"b"}`+"\nnao json\n"+`{"LOG_TIME":"2026-12-15T07:00:02Z"}`+"\n")
	log := NewLog(path, 100)
	lines, err := log.Read()
	if err != nil || len(lines) != 2 {
		t.Fatalf("%v %v", lines, err)
	}
	want := time.Date(2026, 12, 15, 7, 0, 1, 250e6, time.Local).UnixMilli()
	if lines[0]["_t"] != want {
		t.Fatalf("instante %v, esperado %d", lines[0]["_t"], want)
	}
	if lines[1]["_t"] != time.Date(2026, 12, 15, 7, 0, 2, 0, time.UTC).UnixMilli() {
		t.Fatal("RFC 3339 nao lido")
	}
	// Linha nova: so ela e convertida; arquivo recriado menor recomeca do zero
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"LOG_TIME":"2026-12-15 07:00:03","BLOCK":"c"}` + "\n")
	f.Close()
	if lines, _ = log.Read(); len(lines) != 3 || lines[2]["_n"] != 3 {
		t.Fatalf("incremental: %v", lines)
	}
	write(t, path, `{"BLOCK":"novo"}`+"\n")
	if lines, _ = log.Read(); len(lines) != 1 || lines[0]["BLOCK"] != "novo" {
		t.Fatalf("recriado: %v", lines)
	}
}

func TestTelemetryLatestRunAndPeak(t *testing.T) {
	dir := t.TempDir()
	line := func(at, core, rss string) string {
		return "__AUTOMETRIC__|0.1|1|a_b|0|" + at + "|" + core + "|1|" + rss + "|9|p|__AUTOMETRIC__\n"
	}
	write(t, filepath.Join(dir, "a_b_20261215T070000.log"), line("100", "50", "1048576"))
	write(t, filepath.Join(dir, "a_b_20261215T080000.log"),
		line("200", "0", "1048576")+line("201", "100", "3145728")+"lixo do R\n"+"__AUTOMETRIC__|0.1|1|a_b|1|202|0|1|0|9|p|__AUTOMETRIC__\n"+line("202", "200", "2097152"))
	series, err := NewTelemetry(dir).Read(300)
	if err != nil {
		t.Fatal(err)
	}
	s, ok := series["a_b"]
	if !ok || len(s.T) != 3 || s.Start != 200000 || s.Peak != 3 || s.PeakAt != 1 || s.Mean != 100 {
		t.Fatalf("serie inesperada: %+v", series)
	}
	// Amostra "nan" fica de fora: o JSON da tela nao aceita NaN
	write(t, filepath.Join(dir, "c_20261215T080000.log"), line("300", "nan", "1048576")+line("301", "10", "1048576"))
	series, err = NewTelemetry(dir).Read(300)
	if err != nil || len(series["c"].T) != 1 || series["c"].Mean != 10 {
		t.Fatalf("serie com nan: %+v %v", series["c"], err)
	}
	if got := reduce([]float64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, 4); len(got) != 4 || got[0] != 0 || got[3] != 9 {
		t.Fatalf("reduce %v", got)
	}
}

func TestReadEvents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	write(t, path, `{"STEP":"a","STATE":"dispatched"}`+"\n"+`{"STEP":"a","STATE":"errored","ERROR":"x","SECONDS":3}`+"\n")
	events := NewEvents(path)
	states, metas, err := events.Read()
	if err != nil || states["a"] != "errored" || metas["a"].Error != "x" || metas["a"].Seconds != 3 {
		t.Fatalf("%v %v %v", states, metas, err)
	}
	// Linha quebrada (gravador caiu no meio) nao congela as seguintes
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"STEP":"b","STA` + "\n" + `{"STEP":"b","STATE":"completed"}` + "\n")
	f.Close()
	if states, _, err = events.Read(); err != nil || states["a"] != "errored" || states["b"] != "completed" {
		t.Fatalf("depois da linha quebrada: %v %v", states, err)
	}
	write(t, path, `{"STEP":"c","STATE":"dispatched"}`+"\n")
	if states, metas, _ = events.Read(); len(states) != 1 || states["c"] != "dispatched" || len(metas) != 0 {
		t.Fatalf("arquivo recriado deve recomecar: %v %v", states, metas)
	}
}

// O log guarda so as ultimas linhas, com a posicao original de cada uma no arquivo
func TestLogKeepsLastLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipeline.log")
	write(t, path, `{"B":0}`+"\n"+`{"B":1}`+"\n"+`{"B":2}`+"\n")
	log := NewLog(path, 2)
	if lines, _ := log.Read(); len(lines) != 2 || lines[0]["_n"] != 1 || lines[1]["_n"] != 2 {
		t.Fatalf("primeira leitura: %v", lines)
	}
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"B":3}` + "\n")
	f.Close()
	if lines, _ := log.Read(); len(lines) != 2 || lines[0]["_n"] != 2 || lines[1]["_n"] != 3 {
		t.Fatalf("depois de crescer: %v", lines)
	}
}

type returned struct {
	TableCode string    `parquet:"TABLE_CODE"`
	Rows      int64     `parquet:"ROWS"`
	Day       time.Time `parquet:"DATA_REFERENCIA,date"`
	Note      *string   `parquet:"NOTE,optional"`
}

func TestReadObject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "obj")
	note := "ok"
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	rows := []returned{{"t1", 10, day, &note}, {"t2", 20, day, nil}, {"t3", 30, day, nil}}
	if err := parquet.WriteFile(path, rows); err != nil {
		t.Fatal(err)
	}
	obj, err := ReadObject(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	if obj.NumRows != 3 || len(obj.Rows) != 2 || strings.Join(obj.Columns, ",") != "TABLE_CODE,ROWS,DATA_REFERENCIA,NOTE" {
		t.Fatalf("objeto inesperado: %+v", obj)
	}
	if strings.Join(obj.Rows[0], ",") != "t1,10,2026-12-01,ok" || obj.Rows[1][3] != "NA" {
		t.Fatalf("linhas inesperadas: %q", obj.Rows)
	}
}

// Instante marcado como UTC aparece na hora local, como no log; sem a marca, como gravado
// Retorno sem linhas: o JSON traz [] e nao null, que a tela nao percorre
func TestReadObjectEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "obj")
	if err := parquet.WriteFile(path, []returned{}); err != nil {
		t.Fatal(err)
	}
	obj, err := ReadObject(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	text, err := json.Marshal(obj)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), `"rows":[]`) {
		t.Fatalf("retorno vazio: %s", text)
	}
}

func TestFormatTimestamp(t *testing.T) {
	at := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	value := parquet.Int64Value(at.UnixMilli())
	unit := format.TimeUnit{Value: &format.MilliSeconds{}}
	utc := &format.LogicalType{Value: &format.TimestampType{IsAdjustedToUTC: true, Unit: unit}}
	wall := &format.LogicalType{Value: &format.TimestampType{IsAdjustedToUTC: false, Unit: unit}}
	if got, want := formatValue(value, utc), at.Local().Format("2006-01-02 15:04:05.000"); got != want {
		t.Fatalf("UTC: %s, esperado %s", got, want)
	}
	if got := formatValue(value, wall); got != "2026-12-15 11:00:00.000" {
		t.Fatalf("hora de parede: %s", got)
	}
}
