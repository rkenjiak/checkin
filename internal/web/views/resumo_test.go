package views

import (
	"testing"
	"time"

	"checkin/internal/domain"
)

// Sem dia exigido mas com registro (X por semana até sábado, Diária desde
// domingo = hoje, pendente): os dias com registro, como em Sem meta, nunca
// "Nenhum dia exigido".
func TestTextoSemana_SemExigidoComRegistro(t *testing.T) {
	d := func(n int) domain.Data { return domain.NovaData(2026, 12, n) }
	semanal := domain.Meta{Modo: domain.MetaSemanal, AlvoDia: domain.ValorFeito, VezesSemana: 3}
	diaria := domain.Meta{Modo: domain.MetaDiaria, AlvoDia: 2000_00}
	metaEm := func(x domain.Data) domain.Meta {
		if x.Antes(d(13)) {
			return semanal
		}
		return diaria
	}
	agua := domain.Atividade{Tipo: domain.TipoQuantidade, Unidade: "ml"}
	r := domain.Registros{d(7): 2000_00, d(8): 500_00}
	atual := domain.ResumirSemana(metaEm, r, d(7), d(7), d(13))
	if got, quero := textoSemana(agua, atual), "2 dias com registro até agora · 2.500 ml"; got != quero {
		t.Errorf("semana atual = %q; quero %q", got, quero)
	}
	passada := domain.ResumirSemana(metaEm, domain.Registros{d(7): 2000_00}, d(7), d(7), d(20))
	passada.Exigidos, passada.Feitos = 0, 0 // domingo fora (só o caso limite)
	if got, quero := textoSemana(agua, passada), "1 dia com registro · 2.000 ml"; got != quero {
		t.Errorf("semana passada = %q; quero %q", got, quero)
	}
	semNada := domain.ResumoSemana{Meta: diaria, Iniciada: true}
	if got := textoSemana(agua, semNada); got != "Nenhum dia exigido na semana" {
		t.Errorf("sem registro = %q", got)
	}
}

// Só um dia extra e nenhum programado até hoje (Dias fixos sáb/dom, sexta): o
// extra já está nos dias com registro e não é contado de novo.
func TestTextoSemana_ExtraSemDiaExigidoNaoContaDuasVezes(t *testing.T) {
	d := func(n int) domain.Data { return domain.NovaData(2026, 12, n) }
	fds := domain.Meta{Modo: domain.MetaDiasFixos, AlvoDia: domain.ValorFeito, DiasSemana: domain.BitDia(time.Saturday) | domain.BitDia(time.Sunday)}
	a := domain.Atividade{Tipo: domain.TipoSimNao}
	r := domain.Registros{d(23): domain.ValorFeito}
	s := domain.ResumirSemana(domain.MetaUnica(fds), r, d(1), d(21), d(25))
	if s.Exigidos != 0 || s.Extras != 1 {
		t.Fatalf("resumo = %+v; quero 0 exigidos e 1 extra", s)
	}
	if got, quero := textoSemana(a, s), "1 dia com registro até agora"; got != quero {
		t.Errorf("texto = %q; quero %q", got, quero)
	}
}
