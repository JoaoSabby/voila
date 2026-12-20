package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JoaoSabby/voila/internal/config"
	"github.com/JoaoSabby/voila/internal/monitor"
)

const planID = "3f6c1b2e-8d4a-4c7f-9e21-5a0b7d3c9f18"

// example lê um exemplo de referência do protocolo.
func example(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("..", "protocol", "testdata", "v1", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// call faz uma requisição ao handler e devolve o código e o corpo.
func call(h http.Handler, method, url, content, token, body string) (int, string) {
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	if content != "" {
		req.Header.Set("Content-Type", content)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// O percurso do agente: saúde, plano, lote, repetição, buraco na sequência e situação
func TestAPIFlow(t *testing.T) {
	history := t.TempDir()
	h := NewHandler(monitor.New(config.Config{HistoryDir: history}, nil), history, "")
	plans, records := "/v1/plans/"+planID, "/v1/plans/"+planID+"/records"
	jsonl := "application/jsonl"
	cases := []struct {
		name, method, url, content, body string
		code                             int
		want                             string
	}{
		{"saude", "GET", "/v1/health", "", "", 200, `"PROTOCOLS":["v1"]`},
		{"plano desconhecido", "GET", plans, "", "", 404, `"ERROR"`},
		{"registros sem plano", "POST", records, jsonl, example(t, "records_valid.jsonl"), 404, `"ERROR"`},
		{"PLAN_ID invalido", "PUT", "/v1/plans/123", "application/json", example(t, "plan_valid.json"), 400, "UUID"},
		{"tipo de conteudo", "PUT", plans, "text/plain", example(t, "plan_valid.json"), 415, "application/json"},
		{"plano invalido", "PUT", plans, "application/json", example(t, "plan_invalid_depends.json"), 400, "depende"},
		{"plano", "PUT", plans, "application/json; charset=utf-8", example(t, "plan_valid.json"), 200, planID},
		{"plano repetido", "PUT", plans, "application/json", example(t, "plan_valid.json"), 200, planID},
		{"outro plano no mesmo id", "PUT", plans, "application/json", strings.Replace(example(t, "plan_valid.json"), "vendas", "outro", 1), 409, "PLAN_ID"},
		{"lote invalido", "POST", records, jsonl, example(t, "records_invalid_state.jsonl"), 400, "linha 1"},
		{"lote", "POST", records, jsonl, example(t, "records_valid.jsonl"), 202, ""},
		{"lote repetido", "POST", records, jsonl, example(t, "records_valid.jsonl"), 202, ""},
		{"buraco na sequencia", "POST", records, jsonl, `{"SEQ":20,"KIND":"alive","TIME":"2026-12-20T08:00:00Z"}`, 409, `"NEXT_SEQ":12`},
		{"corpo grande", "POST", records, jsonl, strings.Repeat(`{"SEQ":12,"KIND":"alive","TIME":"2026-12-20T08:00:00Z"}`+"\n", 1<<20/50), 413, "1 MiB"},
		{"situacao", "GET", plans, "", "", 200, `"STATE":"finished","LAST_SEQ":11`},
		{"saude conta o tipo ignorado", "GET", "/v1/health", "", "", 200, `"IGNORED":1`},
	}
	for _, c := range cases {
		code, body := call(h, c.method, c.url, c.content, "", c.body)
		if code != c.code || !strings.Contains(body, c.want) {
			t.Errorf("%s: %d %q", c.name, code, body)
		}
	}
	code, body := call(h, "GET", "/v1/plans/"+planID, "", "", "")
	if code != 200 || !strings.Contains(body, `"STEPS_DONE":2`) || !strings.Contains(body, `"URL":"http://example.com/"`) {
		t.Errorf("situacao: %s", body)
	}
}

// Com segredo, toda rota exige a credencial: Bearer para o agente, HTTP Basic para o navegador
func TestAPIToken(t *testing.T) {
	history := t.TempDir()
	h := NewHandler(monitor.New(config.Config{HistoryDir: history}, nil), history, "s3gredo")
	if code, _ := call(h, "GET", "/v1/health", "", "", ""); code != 401 {
		t.Errorf("sem credencial: %d", code)
	}
	if code, _ := call(h, "GET", "/v1/health", "", "errado", ""); code != 401 {
		t.Errorf("credencial errada: %d", code)
	}
	if code, _ := call(h, "GET", "/v1/health", "", "s3gredo", ""); code != 200 {
		t.Errorf("credencial certa: %d", code)
	}
	if code, _ := call(h, "GET", "/api/state", "", "", ""); code != 401 {
		t.Errorf("pagina sem credencial: %d", code)
	}
	for password, want := range map[string]int{"s3gredo": 200, "errado": 401} {
		req := httptest.NewRequest("GET", "/api/state", nil)
		req.SetBasicAuth("qualquer", password)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want || want == 401 && rec.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("pagina com senha %q: %d", password, rec.Code)
		}
	}
}
