package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"checkin/internal/domain"
)

func TestValidarAtividade_Valida(t *testing.T) {
	d, erros := domain.ValidarAtividade(domain.EntradaAtividade{
		Nome:       "  Beber   água ",
		Descricao:  "  copo de 300 ml  ",
		Frequencia: " diaria ",
		Meta:       " 8 ",
	})
	if erros != nil {
		t.Fatalf("esperava sem erros, veio %v", erros)
	}
	want := domain.DadosAtividade{
		Nome:       "Beber água",
		Descricao:  "copo de 300 ml",
		Frequencia: domain.FrequenciaDiaria,
		Meta:       8,
	}
	if d != want {
		t.Errorf("dados = %+v, quero %+v", d, want)
	}
}

func TestValidarAtividade_Erros(t *testing.T) {
	valida := domain.EntradaAtividade{Nome: "Academia", Frequencia: "SEMANAL", Meta: "4"}

	casos := []struct {
		nome   string
		mudar  func(*domain.EntradaAtividade)
		campo  string
		contem string
	}{
		{"nome vazio", func(e *domain.EntradaAtividade) { e.Nome = "   " }, "nome", "Informe"},
		{"nome longo", func(e *domain.EntradaAtividade) { e.Nome = strings.Repeat("á", domain.TamanhoMaxNome+1) }, "nome", "60"},
		{"descrição longa", func(e *domain.EntradaAtividade) { e.Descricao = strings.Repeat("x", domain.TamanhoMaxDescricao+1) }, "descricao", "280"},
		{"frequência inválida", func(e *domain.EntradaAtividade) { e.Frequencia = "MENSAL" }, "frequencia", "frequência"},
		{"frequência vazia", func(e *domain.EntradaAtividade) { e.Frequencia = "" }, "frequencia", "frequência"},
		{"meta não numérica", func(e *domain.EntradaAtividade) { e.Meta = "três" }, "meta", "número"},
		{"meta zero", func(e *domain.EntradaAtividade) { e.Meta = "0" }, "meta", "entre 1 e 99"},
		{"meta grande", func(e *domain.EntradaAtividade) { e.Meta = "100" }, "meta", "entre 1 e 99"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			e := valida
			c.mudar(&e)
			_, erros := domain.ValidarAtividade(e)
			if len(erros) != 1 {
				t.Fatalf("esperava 1 erro, veio %v", erros)
			}
			if msg := erros[c.campo]; !strings.Contains(msg, c.contem) {
				t.Errorf("erros[%q] = %q, deveria conter %q", c.campo, msg, c.contem)
			}
		})
	}
}

func TestValidarAtividade_NomeNoLimiteContaRunas(t *testing.T) {
	// 60 caracteres acentuados ocupam mais de 60 bytes, mas são válidos.
	_, erros := domain.ValidarAtividade(domain.EntradaAtividade{
		Nome: strings.Repeat("ç", domain.TamanhoMaxNome), Frequencia: "DIARIA", Meta: "1",
	})
	if erros != nil {
		t.Fatalf("esperava válido, veio %v", erros)
	}
}

func TestResumoMeta(t *testing.T) {
	casos := []struct {
		a    domain.Atividade
		want string
	}{
		{domain.Atividade{Meta: 1, Frequencia: domain.FrequenciaDiaria}, "1 vez por dia"},
		{domain.Atividade{Meta: 8, Frequencia: domain.FrequenciaDiaria}, "8 vezes por dia"},
		{domain.Atividade{Meta: 3, Frequencia: domain.FrequenciaSemanal}, "3 vezes por semana"},
	}
	for _, c := range casos {
		if got := c.a.ResumoMeta(); got != c.want {
			t.Errorf("ResumoMeta(%+v) = %q, quero %q", c.a, got, c.want)
		}
	}
}

func TestRotuloFrequencia(t *testing.T) {
	if got := domain.FrequenciaSemanal.Rotulo(); got != "Semanal" {
		t.Errorf("Rotulo = %q", got)
	}
}

func TestPodeCriarAtividade(t *testing.T) {
	if err := domain.PodeCriarAtividade(domain.MaxAtividadesPorUsuario - 1); err != nil {
		t.Errorf("abaixo do limite deveria permitir, veio %v", err)
	}
	err := domain.PodeCriarAtividade(domain.MaxAtividadesPorUsuario)
	if !errors.Is(err, domain.ErrLimiteAtividades) {
		t.Fatalf("no limite deveria recusar, veio %v", err)
	}
	ev, ok := domain.ComoErrosValidacao(err)
	if !ok || ev[domain.CampoGeral] == "" {
		t.Errorf("ErroRegra deveria virar erro geral de formulário, veio %v", ev)
	}
}

func TestDataCalendario_UsaFusoDeSaoPaulo(t *testing.T) {
	// 01:30 UTC do dia 16 ainda é dia 15 em São Paulo (UTC-3).
	instante := time.Date(2026, 12, 16, 1, 30, 0, 0, time.UTC)
	if got := domain.DataCalendario(instante); got != "2026-12-15" {
		t.Errorf("DataCalendario = %q, quero 2026-12-15", got)
	}
	if got := domain.FormatarDataBR(instante); got != "15/12/2026" {
		t.Errorf("FormatarDataBR = %q, quero 15/12/2026", got)
	}
}

func TestPrimeiroNome(t *testing.T) {
	if got := (domain.Usuario{Nome: "Maria da Silva"}).PrimeiroNome(); got != "Maria" {
		t.Errorf("PrimeiroNome = %q", got)
	}
}
