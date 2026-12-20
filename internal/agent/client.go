package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/JoaoSabby/voila/internal/protocol"
)

// requestTimeout limita cada chamada ao servidor.
const requestTimeout = 10 * time.Second

// fatalError é uma recusa que reenviar não resolve (credencial, formato, protocolo); o agente
// sai com o motivo.
type fatalError struct{ reason string }

// Error devolve o motivo.
func (e *fatalError) Error() string { return e.reason }

// Respostas do servidor que pedem uma ação do agente.
var errUnknownPlan = errors.New("o servidor não conhece o plano")

// seqGap pede o reenvio a partir de next.
type seqGap struct{ next int64 }

// Error descreve o SEQ esperado.
func (e *seqGap) Error() string { return fmt.Sprintf("o servidor espera o SEQ %d", e.next) }

// client fala com o servidor do Voilà pelo protocolo v1.
type client struct {
	base  string
	token string
	http  *http.Client
}

// newClient prepara o cliente do servidor em base (sem a barra final).
func newClient(base, token string) *client {
	return &client{base: strings.TrimRight(base, "/"), token: token, http: &http.Client{Timeout: requestTimeout}}
}

// health confere se o servidor atende o protocolo v1.
func (c *client) health(ctx context.Context) error {
	body, err := c.do(ctx, http.MethodGet, "/v1/health", "", nil)
	if err != nil {
		return err
	}
	var h protocol.Health
	if err := json.Unmarshal(body, &h); err != nil || !slices.Contains(h.Protocols, protocol.Version) {
		return &fatalError{"o servidor não atende o protocolo " + protocol.Version}
	}
	return nil
}

// putPlan envia o plano.
func (c *client) putPlan(ctx context.Context, id string, plan []byte) error {
	_, err := c.do(ctx, http.MethodPut, "/v1/plans/"+id, "application/json", plan)
	return err
}

// postRecords envia um lote de registros já em JSON, uma linha por registro.
func (c *client) postRecords(ctx context.Context, id string, lines [][]byte) error {
	body := append(bytes.Join(lines, []byte{'\n'}), '\n')
	_, err := c.do(ctx, http.MethodPost, "/v1/plans/"+id+"/records", "application/jsonl", body)
	return err
}

// do faz a chamada e classifica a resposta: nil no sucesso, errUnknownPlan no 404, *seqGap no
// conflito de sequência, *fatalError nas recusas definitivas e erro comum no que vale reenviar.
func (c *client) do(ctx context.Context, method, path, content string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, &fatalError{"endereço do servidor inválido: " + err.Error()}
	}
	if content != "" {
		req.Header.Set("Content-Type", content)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	text, err := io.ReadAll(io.LimitReader(resp.Body, protocol.MaxBody))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 300 {
		return text, nil
	}
	var failure protocol.Failure
	// Corpo fora do formato deixa a mensagem vazia; o código basta para decidir
	_ = json.Unmarshal(text, &failure)
	reason := fmt.Sprintf("%s %s: HTTP %d %s", method, path, resp.StatusCode, failure.Error)
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, errUnknownPlan
	case resp.StatusCode == http.StatusConflict && failure.NextSeq > 0:
		return nil, &seqGap{failure.NextSeq}
	case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests:
		return nil, errors.New(reason)
	}
	return nil, &fatalError{reason}
}
