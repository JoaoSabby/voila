package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/JoaoSabby/voila/internal/config"
	"github.com/JoaoSabby/voila/internal/monitor"
)

// streamRecorder guarda o que o SSE escreveu; a leitura e a escrita correm em goroutines
// diferentes.
type streamRecorder struct {
	mu     sync.Mutex
	header http.Header
	body   strings.Builder
}

func (s *streamRecorder) Header() http.Header { return s.header }
func (s *streamRecorder) WriteHeader(int)     {}
func (s *streamRecorder) Flush()              {}

func (s *streamRecorder) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.body.Write(p)
}

func (s *streamRecorder) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.body.String()
}

// O SSE envia o estado ao conectar, um comentario de vida a cada 15 s sem mudanca e encerra
// quando o cliente desconecta.
func TestEventsStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		history := t.TempDir()
		h := NewHandler(monitor.New(config.Config{HistoryDir: history}, nil), history, "")
		ctx, cancel := context.WithCancel(t.Context())
		rec := &streamRecorder{header: http.Header{}}
		done := make(chan struct{})
		go func() {
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/events", nil).WithContext(ctx))
			close(done)
		}()
		synctest.Wait()
		if got := rec.String(); !strings.HasPrefix(got, `data: {"voila":"dev"`) || !strings.HasSuffix(got, "\n\n") {
			t.Fatalf("primeiro evento: %q", got)
		}
		if rec.header.Get("Content-Type") != "text/event-stream" || rec.header.Get("X-Accel-Buffering") != "no" {
			t.Errorf("cabecalhos: %v", rec.header)
		}
		time.Sleep(heartbeat - time.Second)
		synctest.Wait()
		if strings.Contains(rec.String(), ": vivo") {
			t.Fatal("sinal de vida antes de 15 s")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if strings.Count(rec.String(), ": vivo\n\n") != 1 {
			t.Fatalf("sinal de vida: %q", rec.String())
		}
		cancel()
		<-done
	})
}
