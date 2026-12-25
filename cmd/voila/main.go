// Comando voila: painel de pipelines DAG e agente que envia o andamento ao painel.
//
//	voila [serve|start|stop|status|version] [-config voila.yaml]
//	voila agent -plan <arquivo> -store <pasta> -url <url> [fontes] [-token-file <arquivo>]
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/JoaoSabby/voila/internal/agent"
	"github.com/JoaoSabby/voila/internal/config"
	"github.com/JoaoSabby/voila/internal/daemon"
	"github.com/JoaoSabby/voila/internal/host"
	"github.com/JoaoSabby/voila/internal/monitor"
	"github.com/JoaoSabby/voila/internal/web"
)

// version é a versão do Voilà, gravada na compilação da release com
// -ldflags "-X main.version=1.2.0".
var version = "dev"

const usage = `uso: voila [comando] [-config voila.yaml]
     voila agent -plan <arquivo> -store <pasta> -url <url> [opções do agente]

comandos:
  serve    roda o painel em primeiro plano (padrão)
  start    roda o painel como serviço permanente do usuário, desligado do terminal
  stop     para o serviço
  status   diz se o serviço está rodando
  agent    acompanha um pipeline do targets e envia o andamento ao painel
  version  mostra a versão

opções do agente (caminho omitido desliga a fonte):
  -plan           plano do pipeline (JSON do protocolo v1, com PLAN_ID)
  -store          store do targets
  -log-file       log do pipeline (JSON Lines)
  -telemetry-dir  pasta de telemetria do crew (crew_options_metrics)
  -crew-log-dir   pasta de log dos workers do crew (crew_options_local)
  -url            endereço do painel
  -token-file     arquivo com o segredo da API
`

// main executa o comando pedido e encerra com o código de saída do resultado.
func main() {
	monitor.Version = version
	err := dispatch(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(0)
	}
	var usageErr *usageError
	if errors.As(err, &usageErr) {
		fmt.Fprintf(os.Stderr, "voila: %v\n\n%s", err, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "voila:", err)
		os.Exit(1)
	}
}

// usageError é um erro na linha de comando, mostrado junto com o uso.
type usageError struct{ err error }

// Error devolve a mensagem do erro.
func (e *usageError) Error() string { return e.err.Error() }

// Unwrap devolve o erro original.
func (e *usageError) Unwrap() error { return e.err }

// dispatch separa o comando dos argumentos e o executa.
func dispatch(args []string) error {
	if len(args) > 0 && args[0] == "agent" {
		opt, err := parseAgentArgs(args[1:])
		if err != nil {
			return wrapUsage(err)
		}
		return runAgent(opt)
	}
	command, configPath, err := parseArgs(args)
	if err != nil {
		return wrapUsage(err)
	}
	return run(command, configPath)
}

// wrapUsage marca o erro de linha de comando; o pedido de ajuda passa como está.
func wrapUsage(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return err
	}
	return &usageError{err}
}

// parseArgs separa o comando, que vem antes das flags, do caminho do voila.yaml. Sobra de
// argumento é erro: "voila -config x.yaml stop" não pode virar serve.
func parseArgs(args []string) (command, configPath string, err error) {
	command = "serve"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		command, args = args[0], args[1:]
	}
	flags := newFlags()
	config := flags.String("config", "voila.yaml", "arquivo de configuração")
	if err := parseAll(flags, args); err != nil {
		return "", "", err
	}
	return command, *config, nil
}

// parseAgentArgs lê as opções do comando agent.
func parseAgentArgs(args []string) (agent.Options, error) {
	var opt agent.Options
	flags := newFlags()
	flags.StringVar(&opt.PlanFile, "plan", "", "plano do pipeline")
	flags.StringVar(&opt.Store, "store", "", "store do targets")
	flags.StringVar(&opt.LogFile, "log-file", "", "log do pipeline")
	flags.StringVar(&opt.TelemetryDir, "telemetry-dir", "", "pasta de telemetria do crew")
	flags.StringVar(&opt.CrewLogDir, "crew-log-dir", "", "pasta de log dos workers do crew")
	flags.StringVar(&opt.URL, "url", "", "endereço do painel")
	flags.StringVar(&opt.TokenFile, "token-file", "", "arquivo com o segredo da API")
	if err := parseAll(flags, args); err != nil {
		return agent.Options{}, err
	}
	if opt.PlanFile == "" || opt.Store == "" || opt.URL == "" {
		return agent.Options{}, errors.New("o agente precisa de -plan, -store e -url")
	}
	return opt, nil
}

// newFlags cria um conjunto de flags que devolve o erro em vez de sair.
func newFlags() *flag.FlagSet {
	flags := flag.NewFlagSet("voila", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // o erro e o uso saem uma vez só, pelo main
	return flags
}

// parseAll lê as flags e recusa argumento solto depois delas.
func parseAll(flags *flag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("argumento fora de lugar %q: o comando vem antes das flags", flags.Arg(0))
	}
	return nil
}

// run executa o comando com o voila.yaml indicado.
func run(command, configPath string) error {
	if command == "version" {
		fmt.Println("Voilà", version)
		return nil
	}
	cfg, err := config.Read(configPath)
	if err != nil {
		return err
	}
	switch command {
	case "serve":
		return serve(cfg)
	case "start":
		pid, err := daemon.Start(cfg.PIDFile(), cfg.LogFile(), []string{"serve", "-config", configPath})
		if err == nil {
			fmt.Printf("Voilà rodando (pid %d) em %s; log em %s\n", pid, pageURL(cfg), cfg.LogFile())
		}
		return err
	case "stop":
		pid, err := daemon.Stop(cfg.PIDFile())
		if err == nil {
			fmt.Printf("Voilà parado (pid %d)\n", pid)
		}
		return err
	case "status":
		if pid, ok := daemon.Running(cfg.PIDFile()); ok {
			fmt.Printf("Voilà rodando (pid %d) em %s\n", pid, pageURL(cfg))
			return nil
		}
		return errors.New("o Voilà não está rodando")
	}
	return &usageError{fmt.Errorf("comando desconhecido %q", command)}
}

// pageURL é o endereço da página.
func pageURL(cfg config.Config) string {
	scheme := "http://"
	if cfg.HasTLS() {
		scheme = "https://"
	}
	return scheme + net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)) + "/"
}

// serve roda o painel e o servidor HTTP até SIGTERM ou SIGINT.
func serve(cfg config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	token := ""
	if cfg.TokenFile != "" {
		text, err := os.ReadFile(cfg.TokenFile)
		if err != nil {
			return fmt.Errorf("lendo o segredo da API: %w", err)
		}
		if token = strings.TrimSpace(string(text)); token == "" {
			return fmt.Errorf("o segredo da API em %s está vazio", cfg.TokenFile)
		}
	}
	sampler, err := host.NewSampler("/")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.HistoryDir, 0o755); err != nil {
		return fmt.Errorf("criando o histórico: %w", err)
	}
	m := monitor.New(cfg, sampler)
	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Handler:           web.NewHandler(m, cfg.HistoryDir, token),
		ReadHeaderTimeout: 10 * time.Second,
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("abrindo %s: %w", server.Addr, err)
	}
	if cfg.HasTLS() {
		cert, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			listener.Close()
			return fmt.Errorf("lendo o certificado TLS: %w", err)
		}
		server.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		listener = tls.NewListener(listener, server.TLSConfig)
	}
	slog.Info("Voilà no ar", "versão", version, "endereço", pageURL(cfg))
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("servidor HTTP", "erro", err)
			stop()
		}
	}()
	err = m.Run(ctx)
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		// Aba aberta mantem o SSE ate o prazo; o processo sai mesmo assim
		slog.Info("conexões abertas no encerramento", "motivo", err)
	}
	if pid, ok := daemon.Running(cfg.PIDFile()); ok && pid == os.Getpid() {
		os.Remove(cfg.PIDFile())
	}
	return err
}

// runAgent roda o agente até o fim do pipeline ou até SIGTERM ou SIGINT.
func runAgent(opt agent.Options) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	return agent.Run(ctx, opt)
}
