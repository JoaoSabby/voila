package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/JoaoSabby/voila/internal/config"
	"github.com/JoaoSabby/voila/internal/host"
	"github.com/JoaoSabby/voila/internal/monitor"
	"github.com/JoaoSabby/voila/internal/protocol"
)

func TestHandlerRoutes(t *testing.T) {
	history := t.TempDir()
	if err := os.MkdirAll(filepath.Join(history, "r1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(history, "r1", "p.json"), []byte(`{"status":"done"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(monitor.New(config.Config{HistoryDir: history}, nil), history, "")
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

// Os tipos JSDoc do app.js descrevem o mesmo JSON que o Go envia: campo renomeado, criado ou
// retirado so de um lado quebra este teste
func TestPageTypesMatchState(t *testing.T) {
	script, err := assets.ReadFile("assets/app.js")
	if err != nil {
		t.Fatal(err)
	}
	property := regexp.MustCompile(`(?m)^ +\* @property \{.+\} (\S+)`)
	types := map[string]any{
		"State": monitor.State{}, "Host": host.Snapshot{}, "Pipeline": monitor.Pipeline{},
		"HistoryEntry": monitor.HistoryEntry{}, "Plan": protocol.Plan{}, "Service": protocol.Service{},
		"Step": protocol.Step{}, "Meta": monitor.Meta{}, "Series": monitor.Series{},
		"StepObject": monitor.Object{}, "WorkerLine": monitor.WorkerLine{},
	}
	for name, value := range types {
		_, block, found := strings.Cut(string(script), "@typedef {object} "+name)
		if !found {
			t.Errorf("%s: tipo ausente no app.js", name)
			continue
		}
		block, _, _ = strings.Cut(block, "*/")
		var page, server []string
		for _, m := range property.FindAllStringSubmatch(block, -1) {
			page = append(page, m[1])
		}
		for field := range reflect.TypeOf(value).Fields() {
			tag, options, _ := strings.Cut(field.Tag.Get("json"), ",")
			if options == "omitempty" {
				tag = "[" + tag + "]"
			}
			server = append(server, tag)
		}
		slices.Sort(page)
		slices.Sort(server)
		if !slices.Equal(page, server) {
			t.Errorf("%s: app.js %v, Go %v", name, page, server)
		}
	}
}
