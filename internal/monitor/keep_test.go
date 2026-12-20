package monitor

import (
	"errors"
	"math"
	"testing"
)

func TestKeep(t *testing.T) {
	failed := failures{}
	steps := []struct {
		name string
		read func() (float64, error)
		want float64
		ok   bool
	}{
		{"valor lido", func() (float64, error) { return 1, nil }, 1, true},
		{"erro", func() (float64, error) { return 2, errors.New("sem acesso") }, 1, false},
		{"panico", func() (float64, error) { panic("defeito") }, 1, false},
		{"divisao por zero", func() (float64, error) { return asJSON(math.Inf(1), nil) }, 1, false},
		{"volta ao normal", func() (float64, error) { return 3, nil }, 3, true},
	}
	var last float64
	for _, s := range steps {
		var ok bool
		last, ok = keep(failed, "fonte", last, s.read)
		if last != s.want || ok != s.ok || (failed["fonte"] == "") != s.ok {
			t.Errorf("%s: %v %v, falha %q", s.name, last, ok, failed["fonte"])
		}
	}
}
