// Package web serve a página do Voilà, as rotas que ela consulta e a API de entrada v1.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/JoaoSabby/voila/internal/monitor"
)

//go:embed assets
var assets embed.FS

// heartbeat e o intervalo do comentario de vida no SSE, para o proxy nao fechar a conexao.
const heartbeat = 15 * time.Second

// NewHandler monta as rotas da página (a tela, /api/state, /api/events, /api/object e
// /api/history) e as do protocolo de entrada (/v1/). Com token, as rotas /v1/ exigem o segredo.
func NewHandler(m *monitor.Monitor, historyDir, token string) http.Handler {
	static, _ := fs.Sub(assets, "assets")
	history := os.DirFS(historyDir)
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(static))
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, m.State())
	})
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		streamState(w, r, m)
	})
	mux.HandleFunc("GET /api/object", func(w http.ResponseWriter, r *http.Request) {
		obj, err := m.Object(r.URL.Query().Get("step"))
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
	handleAPI(mux, m, token)
	return mux
}

// writeJSON responde v em JSON, sem cache.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("resposta", "erro", err)
	}
}

// streamState envia o estado por Server-Sent Events: um evento a cada troca do estado e um
// comentario de vida quando nada muda, ate o cliente desconectar.
func streamState(w http.ResponseWriter, r *http.Request, m *monitor.Monitor) {
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	// Sem buffer no proxy do RStudio Server e em nginx
	h.Set("X-Accel-Buffering", "no")
	beat := time.NewTicker(heartbeat)
	defer beat.Stop()
	for {
		state, changed := m.Changes()
		data, err := json.Marshal(state)
		if err != nil {
			slog.Warn("evento", "erro", err)
			return
		}
		if !send(w, rc, "data: "+string(data)+"\n\n") {
			return
		}
		beat.Reset(heartbeat)
		for wait := true; wait; {
			select {
			case <-r.Context().Done():
				return
			case <-changed:
				wait = false
			case <-beat.C:
				if !send(w, rc, ": vivo\n\n") {
					return
				}
			}
		}
	}
}

// send escreve um trecho do SSE e o entrega na hora; falso quando o cliente nao recebe mais.
func send(w io.Writer, rc *http.ResponseController, text string) bool {
	if _, err := io.WriteString(w, text); err != nil {
		return false
	}
	return rc.Flush() == nil
}
