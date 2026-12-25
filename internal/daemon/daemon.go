// Package daemon mantem o Voilà como servico permanente do usuario, sem sudo:
// start desliga o processo do terminal e grava o pid; stop e status leem esse pid.
package daemon

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Start executa o proprio binario com args numa nova sessao, com a saida no log.
func Start(pidFile, logFile string, args []string) (int, error) {
	if pid, ok := Running(pidFile); ok {
		return pid, fmt.Errorf("o Voilà já está rodando (pid %d)", pid)
	}
	exe, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("localizando o binário: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(logFile), 0o755); err != nil {
		return 0, fmt.Errorf("criando a pasta de log: %w", err)
	}
	out, err := os.OpenFile(logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, fmt.Errorf("abrindo o log %s: %w", logFile, err)
	}
	defer out.Close()
	cmd := exec.Command(exe, args...)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("iniciando o Voilà: %w", err)
	}
	pid := cmd.Process.Pid
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(pid)+"\n"), 0o644); err != nil {
		return 0, fmt.Errorf("gravando %s: %w", pidFile, errors.Join(err, cmd.Process.Kill()))
	}
	// Falha na partida (porta ocupada, pasta invalida) acontece no primeiro segundo
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		os.Remove(pidFile)
		return 0, fmt.Errorf("o Voilà parou ao iniciar (%v); veja %s", err, logFile)
	case <-time.After(time.Second):
		return pid, nil
	}
}

// Stop envia SIGTERM e espera o processo sair por ate 10 s.
func Stop(pidFile string) (int, error) {
	pid, ok := Running(pidFile)
	if !ok {
		return 0, errors.New("o Voilà não está rodando")
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return pid, fmt.Errorf("parando o pid %d: %w", pid, err)
	}
	for range 100 {
		if syscall.Kill(pid, 0) != nil {
			os.Remove(pidFile)
			return pid, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return pid, fmt.Errorf("o pid %d não saiu em 10 s", pid)
}

// Running le o pid gravado e confere se o processo existe e e o proprio voila: depois de
// reiniciar a maquina, o pid antigo pode ser de outro programa.
func Running(pidFile string) (int, bool) {
	text, err := os.ReadFile(pidFile)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(text)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	if syscall.Kill(pid, 0) != nil {
		return 0, false
	}
	return pid, isVoila(pid)
}

// isVoila compara o executavel do pid com o deste processo; um binario trocado na
// atualizacao aparece com " (deleted)" no link.
func isVoila(pid int) bool {
	other, err1 := os.Readlink(filepath.Join("/proc", strconv.Itoa(pid), "exe"))
	self, err2 := os.Executable()
	if err1 != nil || err2 != nil {
		return false
	}
	return filepath.Base(strings.TrimSuffix(other, " (deleted)")) == filepath.Base(self)
}
