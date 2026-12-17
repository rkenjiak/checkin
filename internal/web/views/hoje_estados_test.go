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
	if got := textoDica(domain.MontarHoje([]domain.Atividade{simNao, agua}, nil, dia, dia)); !strings.Contains(got, "círculo") {
		t.Errorf("Sim/não primeiro: %q", got)
	}
	if got := textoDica(domain.MontarHoje([]domain.Atividade{agua}, nil, dia, dia)); !strings.Contains(got, "Toque no valor") || !strings.Contains(got, "Desfazer") {
		t.Errorf("Quantidade com valores rápidos: %q", got)
	}
	agua.ValoresRapidos = nil
	if got := textoDica(domain.MontarHoje([]domain.Atividade{agua}, nil, dia, dia)); !strings.Contains(got, "Adicionar") || strings.Contains(got, "Toque no valor") {
		t.Errorf("Quantidade sem valores rápidos: %q", got)
	}
	// Dia livre (16/12 é quarta; só às sextas): a dica vem de Fora de hoje.
	corrida := domain.Atividade{ID: 3, Nome: "Corrida", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiasFixos, DiasSemana: domain.DiasSemana(1 << 4)}
	livre := domain.MontarHoje([]domain.Atividade{corrida}, nil, dia, dia)
	if len(livre.ParaHoje) != 0 || len(livre.ForaDeHoje) != 1 {
		t.Fatalf("dia livre: ParaHoje=%d ForaDeHoje=%d", len(livre.ParaHoje), len(livre.ForaDeHoje))
	}
	if got := textoDica(livre); !strings.Contains(got, "círculo") {
		t.Errorf("dia livre: %q", got)
	}
}

// RF-10: o selo de sequência do card por modo e estado.
func TestSeloSequencia(t *testing.T) {
	seq := func(modo domain.ModoMeta, atual, recorde int, risco bool, faltam int) cardHoje {
		return cardHoje{CardHoje: domain.CardHoje{
			Atividade: domain.Atividade{Nome: "X", Tipo: domain.TipoSimNao, ModoMeta: modo},
			Sequencia: domain.EstadoSequencia{
				TemSequencia: modo != domain.MetaSemMeta, Modo: modo, Atual: atual, Recorde: recorde,
				EmRisco: risco, Faltam: faltam, AtualPendente: risco, HojeConta: true,
			},
		}}
	}
	casos := []struct {
		nome   string
		c      cardHoje
		quero  []string
		evitar []string
	}{
		{"diária ativa", seq(domain.MetaDiaria, 12, 20, false, 0), []string{"selo-marca", "12 dias"}, []string{"recorde", "manter"}},
		{"diária 1", seq(domain.MetaDiaria, 1, 1, false, 0), []string{" 1 dia <"}, []string{"recorde"}},
		{"diária em risco", seq(domain.MetaDiaria, 12, 12, true, 1), []string{"selo-pendente", "faça hoje para manter", ", recorde"}, []string{"selo-marca"}},
		{"semanal em risco", seq(domain.MetaSemanal, 3, 5, true, 2), []string{"3 semanas", "faltam 2 até domingo"}, nil},
		{"semanal falta 1", seq(domain.MetaSemanal, 1, 1, true, 1), []string{" 1 semana <", "falta 1 até domingo"}, nil},
		{"dias fixos", seq(domain.MetaDiasFixos, 5, 5, false, 0), []string{"5 seguidos", ", recorde"}, nil},
		{"zero", seq(domain.MetaDiaria, 0, 4, false, 0), []string{"Comece hoje"}, []string{"selo"}},
		{"sem meta", seq(domain.MetaSemMeta, 0, 0, false, 0), nil, []string{"selo", "Comece hoje"}},
	}
	for _, c := range casos {
		html := renderizar(t, seloSequencia(c.c))
		for _, q := range c.quero {
			if !strings.Contains(html, q) {
				t.Errorf("%s: falta %q em %s", c.nome, q, html)
			}
		}
		for _, e := range c.evitar {
			if strings.Contains(html, e) {
				t.Errorf("%s: não deveria ter %q em %s", c.nome, e, html)
			}
		}
	}
}
