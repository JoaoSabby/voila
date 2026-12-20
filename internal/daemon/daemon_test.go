package daemon

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// childEnv faz o proprio binario de teste, iniciado por Start, agir como o servico:
// "fica" espera ate ser parado e "sai" encerra na partida.
const childEnv = "VOILA_DAEMON_TEST_CHILD"

func TestMain(m *testing.M) {
	switch os.Getenv(childEnv) {
	case "fica":
		time.Sleep(time.Minute)
		os.Exit(0)
	case "sai":
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func writePID(t *testing.T, path string, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// O pid gravado so vale se o processo existe e e o proprio Voilà: depois de reiniciar a
// maquina, o numero pode ser de outro programa
func TestRunning(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "voila.pid")
	if _, ok := Running(pidFile); ok {
		t.Fatal("sem arquivo de pid nao ha servico")
	}
	for _, text := range []string{"", "abc", "-5", "0", strconv.Itoa(1 << 30)} {
		writePID(t, pidFile, text)
		if _, ok := Running(pidFile); ok {
			t.Errorf("pid %q nao pode valer", text)
		}
	}
	other := exec.Command("sleep", "30")
	if err := other.Start(); err != nil {
		t.Skip("sem o comando sleep:", err)
	}
	defer func() { other.Process.Kill(); other.Wait() }()
	writePID(t, pidFile, strconv.Itoa(other.Process.Pid))
	if _, ok := Running(pidFile); ok {
		t.Error("pid de outro programa nao e o Voilà")
	}
	writePID(t, pidFile, strconv.Itoa(os.Getpid())+"\n")
	if pid, ok := Running(pidFile); !ok || pid != os.Getpid() {
		t.Errorf("o proprio binario deve valer: %d %v", pid, ok)
	}
}

// Start grava o pid e recusa uma segunda partida; Stop encerra e apaga o arquivo
func TestStartStop(t *testing.T) {
	dir := t.TempDir()
	pidFile, logFile := filepath.Join(dir, "voila.pid"), filepath.Join(dir, "log", "voila.log")
	t.Setenv(childEnv, "fica")
	pid, err := Start(pidFile, logFile, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := Running(pidFile); !ok || got != pid {
		t.Fatalf("depois do start: %d %v", got, ok)
	}
	if _, err := Start(pidFile, logFile, nil); err == nil {
		t.Error("segunda partida deve ser recusada")
	}
	if got, err := Stop(pidFile); err != nil || got != pid {
		t.Fatalf("stop: %d %v", got, err)
	}
	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Error("stop deve apagar o arquivo de pid")
	}
	if _, err := Stop(pidFile); err == nil {
		t.Error("stop sem servico deve dar erro")
	}
}

// Falha na partida (porta ocupada, pasta invalida) vira erro e nao deixa pid gravado
func TestStartFailsEarly(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "voila.pid")
	t.Setenv(childEnv, "sai")
	if _, err := Start(pidFile, filepath.Join(dir, "voila.log"), nil); err == nil {
		t.Fatal("processo que sai na partida deve dar erro")
	}
	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Error("partida com falha nao pode deixar pid")
	}
}
