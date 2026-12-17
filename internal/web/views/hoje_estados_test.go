package views

import (
	"strings"
	"testing"

	"checkin/internal/domain"
)

func TestSaudacao(t *testing.T) {
	casos := map[string]*domain.Usuario{
		"Olá!":      nil,
		"Olá, Ana!": {Nome: "  Ana Souza "},
		"Olá, Bia!": {Nome: "Bia"},
	}
	for quero, u := range casos {
		if got := saudacao(u); got != quero {
			t.Errorf("saudacao(%+v) = %q, quero %q", u, got, quero)
		}
	}
	if got := saudacao(&domain.Usuario{}); got != "Olá!" {
		t.Errorf("sem nome: %q", got)
	}
}

// A dica fala do círculo quando a primeira atividade visível é Sim/não; das
// outras, do botão de valor e do Desfazer.
func TestTextoDica(t *testing.T) {
	dia := domain.NovaData(2026, 12, 16)
	simNao := domain.Atividade{ID: 1, Nome: "Academia", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria, AlvoDia: 100}
	agua := domain.Atividade{ID: 2, Nome: "Água", Tipo: domain.TipoQuantidade, Unidade: "ml", ModoMeta: domain.MetaDiaria, AlvoDia: 2000_00}
	if got := textoDica(domain.MontarHoje([]domain.Atividade{simNao, agua}, nil, dia)); !strings.Contains(got, "círculo") {
		t.Errorf("Sim/não primeiro: %q", got)
	}
	if got := textoDica(domain.MontarHoje([]domain.Atividade{agua}, nil, dia)); !strings.Contains(got, "Desfazer") {
		t.Errorf("Quantidade: %q", got)
	}
}
