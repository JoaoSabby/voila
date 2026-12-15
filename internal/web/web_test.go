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

func TestHandlerRoutes(t *testing.T) {
	history := t.TempDir()
	if err := os.MkdirAll(filepath.Join(history, "r1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(history, "r1", "p.json"), []byte(`{"status":"done"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(monitor.New(config.Config{HistoryDir: history}, nil), history)
	cases := []struct {
		url  string
		code int
		body string
	}{
		{"/", http.StatusOK, "Voil"},
		{"/app.js", http.StatusOK, "api/state"},
		{"/api/state", http.StatusOK, `"voila":"dev"`},
		{"/api/history?file=r1/p.json", http.StatusOK, `"done"`},
		{"/api/history?file=../etc/passwd", http.StatusBadRequest, ""},
		{"/api/history?file=r1/x.json", http.StatusNotFound, ""},
		{"/api/object?step=a", http.StatusNotFound, ""},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.url, nil))
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%s: %d %q", c.url, rec.Code, rec.Body.String())
		}
	}
}
