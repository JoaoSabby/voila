package protocol

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// planID é o PLAN_ID da rota usado com os exemplos de referência.
const planID = "3f6c1b2e-8d4a-4c7f-9e21-5a0b7d3c9f18"

func TestValidPlanID(t *testing.T) {
	cases := map[string]bool{
		planID:                                  true,
		strings.ToUpper(planID):                 true,
		"3f6c1b2e-8d4a-1c7f-9e21-5a0b7d3c9f18":  false, // versao 1
		"3f6c1b2e-8d4a-4c7f-7e21-5a0b7d3c9f18":  false, // variante errada
		"3f6c1b2e8d4a4c7f9e215a0b7d3c9f18":      false,
		"3f6c1b2e-8d4a-4c7f-9e21-5a0b7d3c9f1g":  false,
		"../../etc/passwd-0000-4000-8000-00000": false,
		"":                                      false,
	}
	for id, want := range cases {
		if got := ValidPlanID(id); got != want {
			t.Errorf("%q: %v, esperado %v", id, got, want)
		}
	}
}

// Os exemplos de referência valem para todos os lados: plan_valid e records_valid passam,
// os *_invalid_* são recusados
func TestReferenceExamples(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", Version, "*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("sem exemplos: %v", err)
	}
	for _, path := range files {
		name := filepath.Base(path)
		t.Run(name, func(t *testing.T) {
			file, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if strings.HasPrefix(name, "plan_") {
				_, err = DecodePlan(file, planID)
			} else {
				_, err = DecodeRecords(file)
			}
			if valid := strings.Contains(name, "_valid"); (err == nil) != valid {
				t.Fatalf("válido %v, erro %v", valid, err)
			}
		})
	}
}

func TestDecodeRecordsReportsLine(t *testing.T) {
	text := `{"SEQ":1,"KIND":"alive","TIME":"2026-12-20T08:00:00Z"}` + "\n\n" + `{"SEQ":2,"KIND":"step","TIME":"2026-12-20T08:00:00Z"}`
	_, err := DecodeRecords(strings.NewReader(text))
	var line *LineError
	if !errors.As(err, &line) || line.Line != 3 {
		t.Fatalf("erro %v", err)
	}
}

func TestDecodePlanDefaults(t *testing.T) {
	p, err := DecodePlan(strings.NewReader(`{"PLAN_VERSION":1,"RUN":"r","PIPELINE":"p","STEPS":[{"STEP":"a"}],"NOVO":1}`), planID)
	if err != nil || p.PlanID != planID || p.Workers != 1 {
		t.Fatalf("%+v %v", p, err)
	}
}
