package web

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/JoaoSabby/voila/internal/monitor"
	"github.com/JoaoSabby/voila/internal/protocol"
)

// readLimit é o tempo para ler o corpo de uma requisição da API.
const readLimit = 10 * time.Second

// Tipos de conteúdo aceitos pela API.
const (
	contentPlan    = "application/json"
	contentRecords = "application/jsonl"
)

// handleAPI registra as rotas do protocolo v1; o segredo é conferido por requireToken, em
// volta de todas as rotas.
func handleAPI(mux *http.ServeMux, m *monitor.Monitor) {
	route := mux.HandleFunc
	route("GET /v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, protocol.Health{Version: monitor.Version, Protocols: []string{protocol.Version}, Ignored: m.Ignored()})
	})
	route("GET /v1/plans/{id}", func(w http.ResponseWriter, r *http.Request) {
		status, err := m.PlanStatus(r.PathValue("id"))
		if err != nil {
			fail(w, http.StatusNotFound, err.Error())
			return
		}
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		status.URL = scheme + "://" + r.Host + "/"
		writeJSON(w, status)
	})
	route("PUT /v1/plans/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := openBody(w, r, contentPlan)
		if !ok {
			return
		}
		plan, err := protocol.DecodePlan(r.Body, id)
		if err != nil {
			failBody(w, err)
			return
		}
		if err := m.PutPlan(id, plan); err != nil {
			fail(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, map[string]string{"PLAN_ID": id})
	})
	route("POST /v1/plans/{id}/records", func(w http.ResponseWriter, r *http.Request) {
		id, ok := openBody(w, r, contentRecords)
		if !ok {
			return
		}
		records, err := protocol.DecodeRecords(r.Body)
		if err != nil {
			failBody(w, err)
			return
		}
		var gap *monitor.SeqGapError
		switch err := m.Apply(id, records); {
		case errors.Is(err, monitor.ErrUnknownPlan):
			fail(w, http.StatusNotFound, err.Error())
		case errors.As(err, &gap):
			respond(w, http.StatusConflict, protocol.Failure{Error: err.Error(), NextSeq: gap.Next})
		case err != nil:
			fail(w, http.StatusBadRequest, err.Error())
		default:
			w.WriteHeader(http.StatusAccepted)
		}
	})
}

// requireToken recusa com 401 a requisição sem o segredo; sem token configurado, deixa passar.
// O agente manda "Authorization: Bearer <token>"; o navegador usa HTTP Basic, com o segredo
// como senha e qualquer usuário, pedido pela janela de login do próprio navegador.
func requireToken(token string, next http.Handler) http.Handler {
	if token == "" {
		return next
	}
	bearer, secret := []byte("Bearer "+token), []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, password, basic := r.BasicAuth()
		okBearer := subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), bearer) == 1
		okBasic := basic && subtle.ConstantTimeCompare([]byte(password), secret) == 1
		if !okBearer && !okBasic {
			w.Header().Set("WWW-Authenticate", `Basic realm="Voila", charset="UTF-8"`)
			fail(w, http.StatusUnauthorized, "credencial ausente ou inválida")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// openBody confere o PLAN_ID da rota e o tipo de conteúdo e limita o corpo em tamanho e em
// tempo de leitura. Devolve falso depois de responder o erro.
func openBody(w http.ResponseWriter, r *http.Request, content string) (string, bool) {
	id := r.PathValue("id")
	if !protocol.ValidPlanID(id) {
		fail(w, http.StatusBadRequest, "PLAN_ID deve ser um UUID versão 4")
		return "", false
	}
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != content {
		fail(w, http.StatusUnsupportedMediaType, "o corpo deve ser "+content)
		return "", false
	}
	// O prazo vale só para estas rotas: no SSE, um prazo de leitura encerraria a conexão
	if err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(readLimit)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.Warn("prazo de leitura", "erro", err)
	}
	r.Body = http.MaxBytesReader(w, r.Body, protocol.MaxBody)
	return id, true
}

// failBody responde o erro de leitura do corpo: 413 acima do limite, 400 nos demais.
func failBody(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		fail(w, http.StatusRequestEntityTooLarge, "corpo acima de 1 MiB")
		return
	}
	fail(w, http.StatusBadRequest, err.Error())
}

// fail responde {"ERROR": message} com o código informado.
func fail(w http.ResponseWriter, code int, message string) {
	respond(w, code, protocol.Failure{Error: message})
}

// respond envia o corpo de erro com o código informado.
func respond(w http.ResponseWriter, code int, body protocol.Failure) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("resposta", "erro", err)
	}
}
