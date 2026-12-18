package domain

import (
	"strings"
	"testing"
	"time"
)

func TestValidarNovaChave(t *testing.T) {
	casos := []struct {
		nome, escopo, validade string
		quer                   NovaChave
		erros                  []string
	}{
		{"Muse", "", "", NovaChave{"Muse", EscopoEscrita, Validade1Ano}, nil},
		{"  Muse no celular ", "LEITURA", "90d", NovaChave{"Muse no celular", EscopoLeitura, Validade90Dias}, nil},
		{strings.Repeat("ç", 40), "ESCRITA", "sem", NovaChave{strings.Repeat("ç", 40), EscopoEscrita, ValidadeSemVencimento}, nil},
		{"", "", "", NovaChave{}, []string{"nome"}},
		{"   ", "ESCRITA", "1a", NovaChave{}, []string{"nome"}},
		{strings.Repeat("a", 41), "ESCRITA", "1a", NovaChave{}, []string{"nome"}},
		{"Muse\x00", "ESCRITA", "1a", NovaChave{}, []string{"nome"}},
		{"Muse\nnova", "ESCRITA", "1a", NovaChave{}, []string{"nome"}},
		{"Muse", "ADMIN", "2a", NovaChave{}, []string{"escopo", "validade"}},
		{"Muse", "leitura", "1a", NovaChave{}, []string{"escopo"}},
	}
	for _, c := range casos {
		got, erros := ValidarNovaChave(c.nome, c.escopo, c.validade)
		if len(erros) != len(c.erros) {
			t.Errorf("ValidarNovaChave(%q, %q, %q) erros = %v, quero %v", c.nome, c.escopo, c.validade, erros, c.erros)
			continue
		}
		for _, campo := range c.erros {
			if erros[campo] == "" {
				t.Errorf("ValidarNovaChave(%q…) sem erro em %q: %v", c.nome, campo, erros)
			}
		}
		if got != c.quer {
			t.Errorf("ValidarNovaChave(%q…) = %+v, quero %+v", c.nome, got, c.quer)
		}
	}
}

func TestValidadeChave(t *testing.T) {
	criada := time.Date(2028, 2, 29, 12, 0, 0, 0, time.UTC)
	casos := []struct {
		v    ValidadeChave
		quer time.Time
	}{
		{Validade90Dias, criada.Add(90 * 24 * time.Hour)},
		{Validade1Ano, time.Date(2029, 3, 1, 12, 0, 0, 0, time.UTC)},
		{ValidadeSemVencimento, time.Time{}},
	}
	for _, c := range casos {
		if got := c.v.ExpiraEm(criada); !got.Equal(c.quer) {
			t.Errorf("%s.ExpiraEm = %v, quero %v", c.v, got, c.quer)
		}
	}
	c := ChaveConexao{ExpiraEm: criada}
	if c.Vencida(criada.Add(-time.Nanosecond)) || !c.Vencida(criada) || c.SemVencimento() {
		t.Error("borda de vencimento errada")
	}
	sem := ChaveConexao{}
	if sem.Vencida(criada.AddDate(100, 0, 0)) || !sem.SemVencimento() {
		t.Error("sem vencimento não vence")
	}
	if n := ContarAtivas([]ChaveConexao{c, sem, {ExpiraEm: criada.Add(time.Hour)}}, criada); n != 2 {
		t.Errorf("ContarAtivas = %d, quero 2", n)
	}
	if !EscopoEscrita.PodeEscrever() || EscopoLeitura.PodeEscrever() || EscopoChave("X").Valido() {
		t.Error("escopos")
	}
}
