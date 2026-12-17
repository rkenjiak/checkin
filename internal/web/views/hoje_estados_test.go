package views

import (
	"strings"
	"testing"

	"checkin/internal/domain"
)

func TestSaudacao(t *testing.T) {
	casos := []struct {
		u        *domain.Usuario
		podeSair bool
		quero    string
	}{
		{nil, true, "Olá!"},
		{&domain.Usuario{Nome: "  Ana Souza "}, true, "Olá, Ana!"},
		{&domain.Usuario{Nome: "Bia"}, true, "Olá, Bia!"},
		{&domain.Usuario{Nome: "\u00A0Caio\tLima"}, true, "Olá, Caio!"},
		{&domain.Usuario{}, true, "Olá!"},
		{&domain.Usuario{Nome: "\u00A0"}, true, "Olá!"},
		{&domain.Usuario{Nome: "   "}, true, "Olá!"},
		{&domain.Usuario{Nome: "\t\n"}, true, "Olá!"},
		// Modo sem autenticação: o usuário local se chama "Você".
		{&domain.Usuario{Nome: "Você"}, false, "Olá!"},
	}
	for _, c := range casos {
		if got := saudacao(Pagina{Usuario: c.u, PodeSair: c.podeSair}); got != c.quero {
			t.Errorf("saudacao(%+v, podeSair=%v) = %q, quero %q", c.u, c.podeSair, got, c.quero)
		}
	}
}

// A dica fala do círculo quando a primeira atividade visível é Sim/não; das
// outras, do botão de valor e do Desfazer.
func TestTextoDica(t *testing.T) {
	dia := domain.NovaData(2026, 12, 16)
	simNao := domain.Atividade{ID: 1, Nome: "Academia", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria, AlvoDia: 100}
	agua := domain.Atividade{ID: 2, Nome: "Água", Tipo: domain.TipoQuantidade, Unidade: "ml", ModoMeta: domain.MetaDiaria, AlvoDia: 2000_00, ValoresRapidos: domain.ValoresRapidos{250_00}}
	if got := textoDica(domain.MontarHoje([]domain.Atividade{simNao, agua}, nil, dia)); !strings.Contains(got, "círculo") {
		t.Errorf("Sim/não primeiro: %q", got)
	}
	if got := textoDica(domain.MontarHoje([]domain.Atividade{agua}, nil, dia)); !strings.Contains(got, "Toque no valor") || !strings.Contains(got, "Desfazer") {
		t.Errorf("Quantidade com valores rápidos: %q", got)
	}
	agua.ValoresRapidos = nil
	if got := textoDica(domain.MontarHoje([]domain.Atividade{agua}, nil, dia)); !strings.Contains(got, "Adicionar") || strings.Contains(got, "Toque no valor") {
		t.Errorf("Quantidade sem valores rápidos: %q", got)
	}
	// Dia livre (16/12 é quarta; só às sextas): a dica vem de Fora de hoje.
	corrida := domain.Atividade{ID: 3, Nome: "Corrida", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiasFixos, DiasSemana: domain.DiasSemana(1 << 4)}
	livre := domain.MontarHoje([]domain.Atividade{corrida}, nil, dia)
	if len(livre.ParaHoje) != 0 || len(livre.ForaDeHoje) != 1 {
		t.Fatalf("dia livre: ParaHoje=%d ForaDeHoje=%d", len(livre.ParaHoje), len(livre.ForaDeHoje))
	}
	if got := textoDica(livre); !strings.Contains(got, "círculo") {
		t.Errorf("dia livre: %q", got)
	}
}
