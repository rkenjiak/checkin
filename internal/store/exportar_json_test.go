package store

import (
	"errors"
	"testing"
	"time"
)

func TestLerCheckinsExportados(t *testing.T) {
	got, err := lerCheckinsExportados(`[[9832,5,-1],[9831,0,86461]]`)
	if err != nil || len(got) != 2 || got[0].Data.String() != "2026-12-01" || got[1].Valor != 5 ||
		got[0].AtualizadoEm.Format(time.DateTime) != "2026-12-02 00:01:01" || got[1].AtualizadoEm.Format(time.DateTime) != "2026-12-01 23:59:59" {
		t.Errorf("got %+v, %v", got, err)
	}
	if got, err := lerCheckinsExportados(`[]`); err != nil || len(got) != 0 {
		t.Errorf("vazio: %v, %v", got, err)
	}
	for _, s := range []string{
		``, `{}`, `[`, `[1]`, `[[]]`, `[[1,1]]`, `[[1,1,2,3]]`, `[[1,1.5,2]]`,
		`[[1,"1",2]]`, `[[1,null,2]]`, `[[null,1,2]]`, `[["2026-12-01",1,2]]`, `[[1,1,2]`, `[[1,1,2]] x`, `[] []`,
	} {
		if got, err := lerCheckinsExportados(s); err == nil {
			t.Errorf("%q deveria falhar: %+v", s, got)
		}
	}
}

// A mensagem diz a etapa, nunca o texto da causa; sem causa, não quebra.
func TestErroExportacao(t *testing.T) {
	if got := erroExportar("ler", nil).Error(); got != "exportar dados: ler" {
		t.Errorf("sem causa: %q", got)
	}
	if got := erroExportar("ler", errors.New("SIGILO")).Error(); got != "exportar dados: ler (*errors.errorString)" {
		t.Errorf("com causa: %q", got)
	}
}
