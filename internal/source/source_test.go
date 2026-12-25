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

func TestReadTargetsStore(t *testing.T) {
	store := t.TempDir()
	write(t, filepath.Join(store, "meta", "progress"), "name|type|parent|branches|progress\na|stem|a|0|dispatched\na|stem|a|0|completed\nb|stem|b|0|errored\n")
	write(t, filepath.Join(store, "meta", "meta"), "name|type|data|command|depend|seed|path|time|size|bytes|format|repository|iteration|parent|children|seconds|warnings|error\n"+
		"a|stem|h|c|d|1|*|t:1|s|1024|parquet|local|vector|||2.5||\n"+
		"b|stem|h|c|d|1|*|t:2|s|0|qs|local|vector|||0.1||falhou | com barra\n")
	write(t, filepath.Join(store, "meta", "process"), "name|value\npid|4242\ncreated|2026-12-15 08:29:03.755003\n")
	progress, _, err := ReadProgress(store)
	if err != nil || progress["a"] != "completed" || progress["b"] != "errored" {
		t.Fatalf("progress %v %v", progress, err)
	}
	meta, err := ReadMeta(store)
	if err != nil || meta["a"].Seconds != 2.5 || meta["a"].Format != "parquet" || meta["a"].Bytes != 1024 || meta["b"].Error != "falhou | com barra" {
		t.Fatalf("meta %+v %v", meta, err)
	}
	// O targets grava o instante em UTC; o fuso da maquina nao pode mudar a leitura
	local := time.Local
	time.Local = time.FixedZone("BRT", -3*3600)
	defer func() { time.Local = local }()
	pid, created, err := ReadProcess(store)
	wantCreated := time.Date(2026, 12, 15, 8, 29, 3, 755e6, time.UTC)
	if err != nil || pid != 4242 || created != wantCreated.UnixMilli() {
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
	empty, _, err := ReadProgress(t.TempDir())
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
	log := NewLog(path)
	lines, err := log.Read()
	if err != nil || len(lines) != 2 {
		t.Fatalf("%v %v", lines, err)
	}
	if at, ok := lines[0].Instant(); !ok || !at.Equal(time.Date(2026, 12, 15, 7, 0, 1, 250e6, time.Local)) {
		t.Fatalf("instante %v", at)
	}
	if at, ok := lines[1].Instant(); !ok || !at.Equal(time.Date(2026, 12, 15, 7, 0, 2, 0, time.UTC)) {
		t.Fatal("RFC 3339 nao lido")
	}
	// So a linha nova volta na leitura seguinte
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"LOG_TIME":"2026-12-15 07:00:03","BLOCK":"c"}` + "\n")
	f.Close()
	if lines, _ = log.Read(); len(lines) != 1 || lines[0]["BLOCK"] != "c" {
		t.Fatalf("incremental: %v", lines)
	}
	if lines, _ = log.Read(); len(lines) != 0 {
		t.Fatalf("sem gravacao nova: %v", lines)
	}
}

// Cada amostra vai para o passo da fase gravada pelo autometric; o worker ocioso fica de fora
func TestTelemetryByPhase(t *testing.T) {
	dir := t.TempDir()
	line := func(pid, at, core, rss, phase string) string {
		return "__AUTOMETRIC__|0.1|" + pid + "|w|0|" + at + "|" + core + "|1|" + rss + "|9|" + phase + "|__AUTOMETRIC__\n"
	}
	write(t, filepath.Join(dir, "worker1.txt"), line("11", "100", "50", "1048576", "extract")+line("11", "101", "0", "1048576", "__DEFAULT__")+"lixo do R\n")
	write(t, filepath.Join(dir, "worker2.txt"), line("12", "100", "nan", "1", "load")+line("12", "101", "20", "2048", "load")+line("12", "102", "20", "2048", ""))
	tm := NewTelemetry(dir)
	samples, err := tm.Read()
	if err != nil || len(samples) != 2 {
		t.Fatalf("%+v %v", samples, err)
	}
	byStep := map[string]Sample{}
	for _, s := range samples {
		byStep[s.Step] = s
	}
	if s := byStep["extract"]; s.PID != 11 || s.Time != 100 || s.Core != 50 || s.RSS != 1048576 {
		t.Fatalf("extract %+v", s)
	}
	if s := byStep["load"]; s.PID != 12 || s.Core != 20 {
		t.Fatalf("load %+v", s)
	}
	if again, _ := tm.Read(); len(again) != 0 {
		t.Fatalf("amostras repetidas: %+v", again)
	}
}

// O log do crew traz uma linha por gravacao, com o worker pelo nome do arquivo; arquivo antigo
// e de outra execucao
func TestCrewLog(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "antigo.log"), "de ontem\n")
	old := time.Now().Add(-time.Hour)
	os.Chtimes(filepath.Join(dir, "antigo.log"), old, old)
	write(t, filepath.Join(dir, "voila_test-1.log"), "carregando\npronto\n")
	lines, err := NewCrewLog(dir, time.Now().Add(-time.Minute)).Read()
	if err != nil || len(lines) != 2 || lines[0] != (WorkerLine{"voila_test-1", "carregando"}) {
		t.Fatalf("%+v %v", lines, err)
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

// Com ou sem a marca de UTC, o instante aparece na hora local: o arrow do R grava o POSIXct sem
// fuso em UTC e sem a marca
func TestFormatTimestamp(t *testing.T) {
	old := time.Local
	time.Local = time.FixedZone("-03", -3*3600)
	t.Cleanup(func() { time.Local = old })
	at := time.Date(2026, 12, 15, 11, 0, 0, 0, time.UTC)
	value := parquet.Int64Value(at.UnixMilli())
	unit := format.TimeUnit{Value: &format.MilliSeconds{}}
	utc := &format.LogicalType{Value: &format.TimestampType{IsAdjustedToUTC: true, Unit: unit}}
	plain := &format.LogicalType{Value: &format.TimestampType{IsAdjustedToUTC: false, Unit: unit}}
	for name, lt := range map[string]*format.LogicalType{"UTC": utc, "sem marca": plain} {
		if got := formatValue(value, lt); got != "2026-12-15 08:00:00.000" {
			t.Errorf("%s: %s", name, got)
		}
	}
}
