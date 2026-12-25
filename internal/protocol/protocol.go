// Package protocol define o protocolo de entrada v1 do Voilà: o plano de um pipeline, os
// registros que contam o andamento dele e as regras de validação de cada um. O servidor e o
// agente usam os mesmos tipos, e os exemplos de referência ficam em testdata/v1.
package protocol

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Version é a versão do protocolo atendida por este pacote; ela também é o prefixo das rotas.
const Version = "v1"

// Constantes do protocolo v1. Não são configuração: agente e servidor precisam concordar.
const (
	// AliveInterval é o intervalo do sinal de vida enviado pelo agente.
	AliveInterval = 10 * time.Second
	// SilenceLimit é o tempo sem registros até o servidor marcar o pipeline como interrompido.
	SilenceLimit = 60 * time.Second
	// MaxBody é o tamanho máximo do corpo de uma requisição.
	MaxBody = 1 << 20
	// MaxBatch é a quantidade máxima de registros que o agente envia em um lote.
	MaxBatch = 500
	// MaxObjectRows é a quantidade máxima de linhas na prévia do retorno de um nó.
	MaxObjectRows = 20
)

// Tipos de registro (campo KIND).
const (
	KindStep      = "step"
	KindLog       = "log"
	KindTelemetry = "telemetry"
	KindObject    = "object"
	KindWorkerLog = "worker_log"
	KindAlive     = "alive"
	KindEnd       = "end"
)

// Estados de um passo, os mesmos do targets.
const (
	StepDispatched = "dispatched"
	StepCompleted  = "completed"
	StepSkipped    = "skipped"
	StepCanceled   = "canceled"
	StepErrored    = "errored"
)

// Estados do registro de fim.
const (
	EndFinished    = "finished"
	EndInterrupted = "interrupted"
)

// Plan é o plano de um pipeline: o que ele vai executar e como os passos se organizam na
// hierarquia fase, etapa e operação. PLAN_ID, quando vem no corpo, precisa ser o mesmo da rota.
type Plan struct {
	PlanID      string    `json:"PLAN_ID,omitempty"`
	PlanVersion int       `json:"PLAN_VERSION"`
	Run         string    `json:"RUN"`
	Process     string    `json:"PROCESS"`
	Pipeline    string    `json:"PIPELINE"`
	Workers     int       `json:"WORKERS"`
	Services    []Service `json:"SERVICES"`
	Steps       []Step    `json:"STEPS"`
}

// Service é um serviço usado pelo pipeline, mostrado no cabeçalho da página.
type Service struct {
	Name    string `json:"NAME"`
	Version string `json:"VERSION"`
	Kind    string `json:"KIND"`
	State   string `json:"STATE"`
}

// Step é um nó do DAG.
type Step struct {
	Step      string   `json:"STEP"`
	Operation string   `json:"OPERATION"`
	Phase     string   `json:"PHASE"`
	Stage     string   `json:"STAGE"`
	Depends   []string `json:"DEPENDS"`
}

// Record é uma linha do lote de registros. SEQ, KIND e TIME são comuns a todos os tipos; os
// demais campos dependem do KIND.
type Record struct {
	Seq      int64          `json:"SEQ"`
	Kind     string         `json:"KIND"`
	Time     string         `json:"TIME"`
	Step     string         `json:"STEP,omitempty"`
	State    string         `json:"STATE,omitempty"`
	Seconds  float64        `json:"SECONDS,omitempty"`
	Bytes    float64        `json:"BYTES,omitempty"`
	Format   string         `json:"FORMAT,omitempty"`
	Warnings string         `json:"WARNINGS,omitempty"`
	Error    string         `json:"ERROR,omitempty"`
	Line     map[string]any `json:"LINE,omitempty"`
	PID      int            `json:"PID,omitempty"`
	CPU      float64        `json:"CPU,omitempty"`
	RSS      float64        `json:"RSS,omitempty"`
	Columns  []string       `json:"COLUMNS,omitempty"`
	Rows     [][]string     `json:"ROWS,omitempty"`
	NumRows  int64          `json:"NUM_ROWS,omitempty"`
	Worker   string         `json:"WORKER,omitempty"`
	Stream   string         `json:"STREAM,omitempty"`
	Message  string         `json:"MESSAGE,omitempty"`
}

// Health é a resposta de GET /v1/health.
type Health struct {
	Version   string   `json:"VERSION"`
	Protocols []string `json:"PROTOCOLS"`
	Ignored   int64    `json:"IGNORED"`
}

// PlanStatus é a resposta de GET /v1/plans/{PLAN_ID}.
type PlanStatus struct {
	PlanID       string `json:"PLAN_ID"`
	Run          string `json:"RUN"`
	Pipeline     string `json:"PIPELINE"`
	State        string `json:"STATE"`
	LastSeq      int64  `json:"LAST_SEQ"`
	LastRecord   string `json:"LAST_RECORD,omitempty"`
	StepsTotal   int    `json:"STEPS_TOTAL"`
	StepsDone    int    `json:"STEPS_DONE"`
	StepsErrored int    `json:"STEPS_ERRORED"`
	// StepsCanceled conta os passos cancelados, que não entram em STEPS_DONE nem em STEPS_ERRORED.
	StepsCanceled int    `json:"STEPS_CANCELED,omitempty"`
	URL           string `json:"URL"`
}

// Failure é o corpo de toda resposta de erro. NextSeq vem só no conflito de sequência.
type Failure struct {
	Error   string `json:"ERROR"`
	NextSeq int64  `json:"NEXT_SEQ,omitempty"`
}

// ValidPlanID diz se id é um UUID versão 4 no formato canônico de 36 caracteres.
func ValidPlanID(id string) bool {
	if len(id) != 36 || id[14] != '4' || !strings.ContainsRune("89abAB", rune(id[19])) {
		return false
	}
	for k := range len(id) {
		c := id[k]
		switch {
		case k == 8 || k == 13 || k == 18 || k == 23:
			if c != '-' {
				return false
			}
		case !isHex(c):
			return false
		}
	}
	return true
}

// isHex diz se c é um dígito hexadecimal.
func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// DecodePlan lê e valida o plano do corpo de PUT /v1/plans/{PLAN_ID}. WORKERS abaixo de 1
// vira 1, e PLAN_ID ausente recebe o da rota.
func DecodePlan(r io.Reader, id string) (Plan, error) {
	var p Plan
	if err := json.NewDecoder(r).Decode(&p); err != nil {
		return Plan{}, fmt.Errorf("plano fora do formato JSON: %w", err)
	}
	if p.PlanID == "" {
		p.PlanID = id
	}
	if p.PlanID != id {
		return Plan{}, fmt.Errorf("PLAN_ID do corpo (%q) diferente do da rota (%q)", p.PlanID, id)
	}
	if p.Workers < 1 {
		p.Workers = 1
	}
	if err := p.Validate(); err != nil {
		return Plan{}, err
	}
	return p, nil
}

// Validate confere as regras do plano: versão 1, RUN e PIPELINE preenchidos, ao menos um passo,
// passos sem repetição e dependências presentes no plano.
func (p Plan) Validate() error {
	if p.PlanVersion != 1 {
		return fmt.Errorf("PLAN_VERSION %d não atendido; a v1 aceita só 1", p.PlanVersion)
	}
	if p.Run == "" || p.Pipeline == "" {
		return errors.New("RUN e PIPELINE são obrigatórios")
	}
	if len(p.Steps) == 0 {
		return errors.New("STEPS vazio")
	}
	seen := make(map[string]bool, len(p.Steps))
	for _, s := range p.Steps {
		if s.Step == "" || seen[s.Step] {
			return fmt.Errorf("STEP vazio ou repetido: %q", s.Step)
		}
		seen[s.Step] = true
	}
	for _, s := range p.Steps {
		for _, d := range s.Depends {
			if !seen[d] {
				return fmt.Errorf("STEP %q depende de %q, que não está no plano", s.Step, d)
			}
		}
	}
	return nil
}

// LineError é o registro que impediu um lote de ser aplicado; Line conta a partir de 1.
type LineError struct {
	Line int
	Err  error
}

// Error descreve a linha e o motivo.
func (e *LineError) Error() string {
	return fmt.Sprintf("linha %d: %v", e.Line, e.Err)
}

// Unwrap devolve o motivo.
func (e *LineError) Unwrap() error { return e.Err }

// DecodeRecords lê um lote em JSON Lines e valida cada registro. Linhas em branco são puladas;
// a primeira linha inválida recusa o lote inteiro com um *LineError.
func DecodeRecords(r io.Reader) ([]Record, error) {
	// Lido inteiro antes: o erro de tamanho do corpo vem antes da linha cortada no limite
	body, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("lendo o lote: %w", err)
	}
	var out []Record
	scanner := bufio.NewScanner(bytes.NewReader(body))
	scanner.Buffer(make([]byte, 64*1024), len(body)+64*1024)
	for n := 1; scanner.Scan(); n++ {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var rec Record
		if err := json.Unmarshal(line, &rec); err != nil {
			return nil, &LineError{n, fmt.Errorf("fora do formato JSON: %w", err)}
		}
		if err := rec.Validate(); err != nil {
			return nil, &LineError{n, err}
		}
		out = append(out, rec)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("lendo o lote: %w", err)
	}
	return out, nil
}

// Validate confere os campos comuns e os obrigatórios do KIND. Um KIND desconhecido passa:
// quem recebe o ignora, para que um agente novo funcione com um servidor antigo.
func (r Record) Validate() error {
	if r.Seq < 1 {
		return errors.New("SEQ deve ser 1 ou mais")
	}
	if r.Kind == "" {
		return errors.New("KIND vazio")
	}
	if _, err := r.Instant(); err != nil {
		return fmt.Errorf("TIME fora do RFC 3339: %q", r.Time)
	}
	switch r.Kind {
	case KindStep:
		if !IsStepState(r.State) {
			return fmt.Errorf("STATE de passo desconhecido: %q", r.State)
		}
		if r.Step == "" {
			return errors.New("STEP vazio")
		}
	case KindTelemetry, KindObject:
		if r.Step == "" {
			return errors.New("STEP vazio")
		}
	case KindLog:
		if r.Line == nil {
			return errors.New("LINE vazio")
		}
	case KindWorkerLog:
		if r.Worker == "" {
			return errors.New("WORKER vazio")
		}
	case KindEnd:
		if r.State != EndFinished && r.State != EndInterrupted {
			return fmt.Errorf("STATE de fim desconhecido: %q", r.State)
		}
	}
	return nil
}

// Instant devolve o TIME do registro.
func (r Record) Instant() (time.Time, error) {
	return time.Parse(time.RFC3339Nano, r.Time)
}

// IsStepState diz se state é um estado de passo do protocolo.
func IsStepState(state string) bool {
	return state == StepDispatched || IsFinal(state)
}

// IsFinal diz se o estado de um passo é final.
func IsFinal(state string) bool {
	switch state {
	case StepCompleted, StepSkipped, StepCanceled, StepErrored:
		return true
	}
	return false
}
