package monitor

import (
	"encoding/json"
	"fmt"
	"log/slog"
)

// failures guarda a ultima falha de cada fonte; a chave e o nome mostrado na tela.
type failures map[string]string

// keep le uma fonte sem deixar a falha dela chegar as outras: com erro ou panico, devolve last
// e false. A falha vai para o log quando aparece ou muda, nao a cada segundo.
func keep[T any](failed failures, name string, last T, read func() (T, error)) (value T, ok bool) {
	value, err := guard(read)
	if err == nil {
		if failed[name] != "" {
			slog.Info("leitura voltou ao normal", "fonte", name)
			delete(failed, name)
		}
		return value, true
	}
	if failed[name] != err.Error() {
		slog.Warn("falha de leitura; mantido o último valor", "fonte", name, "erro", err)
		failed[name] = err.Error()
	}
	return last, false
}

// guard roda read e transforma um pânico em erro.
func guard[T any](read func() (T, error)) (value T, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("falha inesperada: %v", r)
		}
	}()
	return read()
}

// asJSON recusa o valor que o JSON nao representa, como NaN e infinito: um so deles impediria
// o envio do estado inteiro.
func asJSON[T any](value T, err error) (T, error) {
	if err == nil {
		_, err = json.Marshal(value)
	}
	return value, err
}
