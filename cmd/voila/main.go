// Comando voila: monitor de pipeline DAG.
//
//	voila [serve|start|stop|status|version] [-config voila.yaml]
package main

import (
	"context"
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
	"syscall"
	"time"

	"github.com/JoaoSabby/voila/internal/config"
	"github.com/JoaoSabby/voila/internal/daemon"
	"github.com/JoaoSabby/voila/internal/host"
	"github.com/JoaoSabby/voila/internal/monitor"
	"github.com/JoaoSabby/voila/internal/web"
)

// version e a versao do Voilà, gravada na compilacao da release com
// -ldflags "-X main.version=1.0.0".
var version = "dev"

const usage = `uso: voila [comando] [-config voila.yaml]

comandos:
  serve    roda em primeiro plano (padrão)
  start    roda como serviço permanente do usuário, desligado do terminal
  stop     para o serviço
  status   diz se o serviço está rodando
  version  mostra a versão
`

func main() {
	monitor.Version = version
	command, configPath, err := parseArgs(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(0)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "voila: %v\n\n%s", err, usage)
		os.Exit(2)
	}
	if err := run(command, configPath); err != nil {
		fmt.Fprintln(os.Stderr, "voila:", err)
		os.Exit(1)
	}
}

// parseArgs separa o comando, que vem antes das flags, do caminho do voila.yaml. Sobra de
// argumento e erro: "voila -config x.yaml stop" nao pode virar serve.
func parseArgs(args []string) (command, configPath string, err error) {
	command = "serve"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		command, args = args[0], args[1:]
	}
	flags := flag.NewFlagSet("voila", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // o erro e o uso saem uma vez so, pelo main
	config := flags.String("config", "voila.yaml", "arquivo de configuração")
	if err := flags.Parse(args); err != nil {
		return "", "", err
	}
	if flags.NArg() > 0 {
		return "", "", fmt.Errorf("argumento fora de lugar %q: o comando vem antes das flags", flags.Arg(0))
	}
	return command, *config, nil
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
			fmt.Printf("Voilà rodando (pid %d) em http://%s; log em %s\n", pid, address(cfg), cfg.LogFile())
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
			fmt.Printf("Voilà rodando (pid %d) em http://%s\n", pid, address(cfg))
			return nil
		}
		return errors.New("o Voilà não está rodando")
	}
	return fmt.Errorf("comando desconhecido %q\n%s", command, usage)
}

// address e o endereco host:porta da pagina.
func address(cfg config.Config) string {
	return net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
}

// serve roda o monitor e o servidor HTTP ate SIGTERM ou SIGINT.
func serve(cfg config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	sampler, err := host.NewSampler("/")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.HistoryDir, 0o755); err != nil {
		return fmt.Errorf("criando o histórico: %w", err)
	}
	m := monitor.New(cfg, sampler)
	server := &http.Server{Addr: address(cfg), Handler: web.NewHandler(m, cfg.HistoryDir), ReadHeaderTimeout: 10 * time.Second}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return fmt.Errorf("abrindo %s: %w", server.Addr, err)
	}
	slog.Info("Voilà no ar", "versão", version, "endereço", "http://"+server.Addr, "plano", cfg.PlanFile)
	go server.Serve(listener)
	err = m.Run(ctx)
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server.Shutdown(shutdown)
	if pid, ok := daemon.Running(cfg.PIDFile()); ok && pid == os.Getpid() {
		os.Remove(cfg.PIDFile())
	}
	return err
}
