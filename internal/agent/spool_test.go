package agent

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JoaoSabby/voila/internal/protocol"
)

// Lote de muitas linhas grandes: o envio é dividido por tamanho e o servidor aceita tudo
func TestSendSplitsBatchBySize(t *testing.T) {
	srv := &server{history: t.TempDir()}
	srv.restart()
	http := httptest.NewServer(srv)
	defer http.Close()
	plan, body := readPlanText(t, planText)
	q, err := openSpool(filepath.Join(t.TempDir(), "voila"), plan.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	defer q.close()
	sql := strings.Repeat("x", 3000)
	for range 600 {
		if err := q.add(protocol.Record{Kind: protocol.KindLog, Time: stamp(time.Now()), Line: map[string]any{"SQL": sql}}); err != nil {
			t.Fatal(err)
		}
	}
	if batch := q.batch(); len(batch) >= protocol.MaxBatch || len(batch) == 0 {
		t.Fatalf("lote de %d registros deveria caber em 1 MiB", len(batch))
	}
	a := &agent{plan: plan, body: body, client: newClient(http.URL, ""), spool: q}
	if err := a.send(context.Background()); err != nil {
		t.Fatal(err)
	}
	if status, _ := srv.monitor.PlanStatus(plan.PlanID); status.LastSeq != 600 {
		t.Fatalf("aplicados %d de 600", status.LastSeq)
	}
}

// Registro acima do limite: a prévia vai sem as linhas, os textos são cortados, e o que
// continua grande demais (aqui, as colunas) é descartado
func TestAddLimitsRecordSize(t *testing.T) {
	q, err := openSpool(filepath.Join(t.TempDir(), "voila"), "3f6c1b2e-8d4a-4c7f-9e21-5a0b7d3c9f18")
	if err != nil {
		t.Fatal(err)
	}
	defer q.close()
	big := strings.Repeat("x", maxRecord)
	now := stamp(time.Now())
	q.add(protocol.Record{Kind: protocol.KindObject, Time: now, Step: "a", Columns: []string{"c"}, Rows: [][]string{{big}}, NumRows: 9})
	q.add(protocol.Record{Kind: protocol.KindStep, Time: now, Step: "b", State: protocol.StepErrored, Error: big})
	q.add(protocol.Record{Kind: protocol.KindLog, Time: now, Line: map[string]any{"SQL": big}})
	q.add(protocol.Record{Kind: protocol.KindObject, Time: now, Step: "c", Columns: []string{big}})
	if len(q.pending) != 3 || strings.Contains(string(q.pending[0]), `"ROWS":`) || !strings.Contains(string(q.pending[0]), `"NUM_ROWS":9`) ||
		!strings.Contains(string(q.pending[1]), `"STATE":"errored"`) || !strings.Contains(string(q.pending[2]), "[cortado]") {
		t.Fatalf("fila %q", q.pending)
	}
}

// Linha cortada no fim da fila (gravação interrompida) sai na retomada
func TestOpenSpoolDropsPartialLine(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "voila")
	id := "3f6c1b2e-8d4a-4c7f-9e21-5a0b7d3c9f18"
	write(t, filepath.Join(dir, "spool.id"), id+"\n")
	write(t, filepath.Join(dir, "spool.jsonl"), `{"SEQ":1,"KIND":"alive","TIME":"2026-12-20T08:00:00Z"}`+"\n"+`{"SEQ":2,"KI`)
	q, err := openSpool(dir, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.add(protocol.Record{Kind: protocol.KindAlive, Time: stamp(time.Now())}); err != nil {
		t.Fatal(err)
	}
	q.close()
	text, _ := os.ReadFile(filepath.Join(dir, "spool.jsonl"))
	if lines := strings.Split(strings.TrimSpace(string(text)), "\n"); len(lines) != 2 || !strings.Contains(lines[1], `"SEQ":2,"KIND":"alive"`) {
		t.Fatalf("fila %q", text)
	}
}
