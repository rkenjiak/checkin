package domain_test

import (
	"reflect"
	"strings"
	"testing"

	"checkin/internal/domain"
)

// E13 — Valores rápidos.
func TestValidarValoresRapidos(t *testing.T) {
	casos := []struct {
		nome     string
		tipo     domain.TipoRegistro
		entradas []string
		grava    string // serializado; ignorado se erro != ""
		erro     string
	}{
		{"quantidade ml", domain.TipoQuantidade, []string{"250", "500", "1000"}, "25000,50000,100000", ""},
		{"quantidade 1.000 é decimal com 3 casas", domain.TipoQuantidade, []string{"1.000"}, "", "Use no máximo 2 casas decimais."},
		{"quantidade h", domain.TipoQuantidade, []string{"0,5", "1"}, "50,100", ""},
		{"contagem questões", domain.TipoContagem, []string{"5", "10"}, "500,1000", ""},
		{"contagem vazia", domain.TipoContagem, []string{"", " ", ""}, "", ""},
		{"quantidade vazia", domain.TipoQuantidade, nil, "", ""},
		{"campos vazios no meio", domain.TipoContagem, []string{"5", "", "10"}, "500,1000", ""},
		{"ordem preservada", domain.TipoContagem, []string{"10", "5", "1"}, "1000,500,100", ""},
		{"contagem 2,5", domain.TipoContagem, []string{"2,5"}, "", "Use um número inteiro."},
		{"repetidos", domain.TipoContagem, []string{"5", "5"}, "", "Valores repetidos."},
		{"repetidos com grafias diferentes", domain.TipoQuantidade, []string{"5", "5,0"}, "", "Valores repetidos."},
		{"4 valores", domain.TipoQuantidade, []string{"1", "2", "3", "4"}, "", "no máximo 3"},
		{"zero", domain.TipoContagem, []string{"0"}, "", "1 a 999"},
		{"quantidade com 3 casas", domain.TipoQuantidade, []string{"0,125"}, "", "2 casas decimais"},
		{"sim/não ignora", domain.TipoSimNao, []string{"5"}, "", ""},
		{"sim/não ignora até inválidos", domain.TipoSimNao, []string{"x", "x", "x", "x"}, "", ""},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			v, msg := domain.ValidarValoresRapidos(c.tipo, c.entradas)
			if c.erro != "" {
				if !strings.Contains(msg, c.erro) {
					t.Fatalf("erro = %q, deveria conter %q", msg, c.erro)
				}
				return
			}
			if msg != "" {
				t.Fatalf("erro inesperado %q", msg)
			}
			if got := v.Serializar(); got != c.grava {
				t.Errorf("grava %q, quero %q", got, c.grava)
			}
		})
	}
}

func TestLerValoresRapidos(t *testing.T) {
	v, err := domain.LerValoresRapidos("25000,50000,100000")
	if err != nil || !reflect.DeepEqual(v, domain.ValoresRapidos{25000, 50000, 100000}) {
		t.Fatalf("= %v, %v", v, err)
	}
	if v, err := domain.LerValoresRapidos(""); err != nil || len(v) != 0 {
		t.Fatalf("vazio = %v, %v", v, err)
	}
	for _, ruim := range []string{"1,2,3,4", "a", "1,,2", " 1", "0", "-5"} {
		if _, err := domain.LerValoresRapidos(ruim); err == nil {
			t.Errorf("LerValoresRapidos(%q) deveria falhar", ruim)
		}
	}
}
