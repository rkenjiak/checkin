package store

import (
	"strings"
	"testing"

	"checkin/internal/domain"
)

// lerMetasJSON ordena as versões em Go (desde, id): a ordem de
// json_group_array não é garantida. Erro diz a atividade.
func TestLerMetasJSON(t *testing.T) {
	dia := func(d int) domain.Data { return domain.NovaData(2026, 12, d) }
	s := `[[9,"2026-12-10","2026-12-15","DIARIA",600,null,null],` +
		`[3,"2026-12-01","2026-12-10","SEMANAL",525,3,null],` +
		`[7,"2026-12-01","2026-12-01","DIAS_FIXOS",100,null,5]]`
	v, err := lerMetasJSON(42, s)
	if err != nil {
		t.Fatal(err)
	}
	quero := []domain.VersaoMeta{
		{Meta: domain.Meta{Modo: domain.MetaSemanal, AlvoDia: 525, VezesSemana: 3}, Desde: dia(1), Ate: dia(10)},
		{Meta: domain.Meta{Modo: domain.MetaDiasFixos, AlvoDia: 100, DiasSemana: 5}, Desde: dia(1), Ate: dia(1)},
		{Meta: domain.Meta{Modo: domain.MetaDiaria, AlvoDia: 600}, Desde: dia(10), Ate: dia(15)},
	}
	if len(v) != len(quero) {
		t.Fatalf("versões = %+v", v)
	}
	for i := range quero {
		if v[i] != quero[i] {
			t.Errorf("versão %d = %+v, quero %+v", i, v[i], quero[i])
		}
	}
	if v, err := lerMetasJSON(42, "[]"); err != nil || len(v) != 0 {
		t.Errorf("sem versões: %+v (%v)", v, err)
	}
	for _, ruim := range []string{`[[1,"x","2026-12-10","DIARIA",600,null,null]]`, `{`} {
		if _, err := lerMetasJSON(42, ruim); err == nil || !strings.Contains(err.Error(), "atividade 42") {
			t.Errorf("%s: erro %v, quero com a atividade 42", ruim, err)
		}
	}
}
