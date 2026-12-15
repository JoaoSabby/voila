// Package web serve a tela do Voilà e a API que ela consulta.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"

	"github.com/JoaoSabby/voila/internal/monitor"
)

//go:embed assets
var assets embed.FS

// objectRows e quantas linhas do retorno de um no a tela mostra.
const objectRows = 20

// NewHandler monta as rotas: a tela, /api/state, /api/object e /api/history.
func NewHandler(m *monitor.Monitor, historyDir string) http.Handler {
	static, _ := fs.Sub(assets, "assets")
	history := os.DirFS(historyDir)
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, m.State())
	})
	mux.HandleFunc("GET /api/object", func(w http.ResponseWriter, r *http.Request) {
		obj, err := m.Object(r.URL.Query().Get("step"), objectRows)
		if errors.Is(err, monitor.ErrNoObject) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			slog.Warn("retorno do nó", "erro", err)
			http.Error(w, "não foi possível ler o retorno", http.StatusInternalServerError)
			return
		}
		writeJSON(w, obj)
	})
	mux.HandleFunc("GET /api/history", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("file")
		if !fs.ValidPath(name) {
			http.Error(w, "arquivo inválido", http.StatusBadRequest)
			return
		}
		text, err := fs.ReadFile(history, name)
		if err != nil {
			http.Error(w, "retrato não encontrado", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(text)
	})
	return mux
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("resposta", "erro", err)
	}
}
