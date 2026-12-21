package domain

import (
	"errors"
	"testing"
)

// RF-03: o valor do check-in segue as regras do tipo; Sim/não não soma.
func TestLerValorCheckin(t *testing.T) {
	casos := []struct {
		tipo  TipoRegistro
		texto string
		quero Centesimos
		msg   string
	}{
		{TipoContagem, "1", 1_00, ""},
		{TipoContagem, "999", 999_00, ""},
		{TipoContagem, "2,5", 0, "Use um número inteiro."},
		{TipoContagem, "0", 0, "Use um número de 1 a 999."},
		{TipoContagem, "1000", 0, "Use um número de 1 a 999."},
		{TipoContagem, "", 0, "Informe um valor."},
		{TipoQuantidade, "250", 250_00, ""},
		{TipoQuantidade, "5,2", 5_20, ""},
		{TipoQuantidade, "5.2", 5_20, ""},
		{TipoQuantidade, "1.250,5", 1250_50, ""},
		{TipoQuantidade, "5,255", 0, "Use no máximo 2 casas decimais."},
		{TipoQuantidade, "0", 0, "Use um valor de 0,01 a 99.999,99."},
		{TipoQuantidade, "100000", 0, "Use um valor de 0,01 a 99.999,99."},
		{TipoQuantidade, "-5", 0, "Informe um número, como 5 ou 5,2."},
		{TipoQuantidade, "abc", 0, "Informe um número, como 5 ou 5,2."},
	}
	for _, c := range casos {
		got, err := LerValorCheckin(c.tipo, c.texto)
		if c.msg == "" {
			if err != nil || got != c.quero {
				t.Errorf("%s %q = %d (%v), quero %d", c.tipo, c.texto, got, err, c.quero)
			}
			continue
		}
		ev, ok := ComoErrosValidacao(err)
		if !ok || ev[CampoValorCheckin] != c.msg {
			t.Errorf("%s %q: erro %v, quero %q no campo valor", c.tipo, c.texto, err, c.msg)
		}
	}
	if _, err := LerValorCheckin(TipoSimNao, "1"); !errors.Is(err, ErrCheckinAcao) {
		t.Errorf("Sim/não: %v, quero ErrCheckinAcao", err)
	}
}

// RF-03: a mesma regra de LerValorCheckin, para o número já lido.
func TestValorCheckinValido(t *testing.T) {
	casos := []struct {
		tipo  TipoRegistro
		valor Centesimos
		quero bool
	}{
		{TipoContagem, ContagemMin, true},
		{TipoContagem, 5_00, true},
		{TipoContagem, ContagemMax, true},
		{TipoContagem, 0, false},
		{TipoContagem, 1, false},
		{TipoContagem, 99, false},
		{TipoContagem, 1_01, false},
		{TipoContagem, 2_50, false},
		{TipoContagem, 998_99, false},
		{TipoContagem, ContagemMax + 1, false},
		{TipoContagem, 1000_00, false},
		{TipoContagem, -1_00, false},
		{TipoContagem, -1_50, false},
		{TipoQuantidade, QuantidadeMin, true},
		{TipoQuantidade, 5_20, true},
		{TipoQuantidade, 99_999_99, true},
		{TipoQuantidade, 0, false},
		{TipoQuantidade, 100_000_00, false},
		{TipoQuantidade, -1, false},
		{TipoSimNao, ValorNaoFeito, false},
		{TipoSimNao, ValorFeito, false},
		{TipoRegistro("OUTRO"), 1_00, false},
		{"", 1_00, false},
	}
	for _, c := range casos {
		if got := ValorCheckinValido(c.tipo, c.valor); got != c.quero {
			t.Errorf("ValorCheckinValido(%q, %d) = %v, quero %v", c.tipo, c.valor, got, c.quero)
		}
	}
}

// RF-03: o botão do card é o 1º valor rápido, ou +1 na Contagem.
func TestAtividade_Passo(t *testing.T) {
	casos := []struct {
		a     Atividade
		quero Centesimos
	}{
		{Atividade{Tipo: TipoContagem}, 1_00},
		{Atividade{Tipo: TipoContagem, ValoresRapidos: ValoresRapidos{5_00, 10_00}}, 5_00},
		{Atividade{Tipo: TipoQuantidade, ValoresRapidos: ValoresRapidos{500_00, 250_00}}, 500_00},
		{Atividade{Tipo: TipoQuantidade}, 0},
	}
	for _, c := range casos {
		if got := c.a.Passo(); got != c.quero {
			t.Errorf("Passo(%+v) = %d, quero %d", c.a, got, c.quero)
		}
	}
}

// RF-08: "faltam X" só quando falta menos que o maior valor rápido.
func TestAtividade_ChipFaltam(t *testing.T) {
	agua := Atividade{
		Tipo: TipoQuantidade, ModoMeta: MetaDiaria, AlvoDia: 2000_00,
		ValoresRapidos: ValoresRapidos{250_00, 1000_00, 500_00},
	}
	casos := []struct {
		a      Atividade
		total  Centesimos
		faltam Centesimos
		chip   bool
	}{
		{agua, 1250_00, 750_00, true},
		{agua, 1000_00, 1000_00, false}, // igual ao maior: o próprio valor rápido resolve
		{agua, 0, 2000_00, false},
		{agua, 1999_99, 1, true},
		{agua, 2000_00, 0, false},
		{agua, 2300_00, 0, false},
		{Atividade{Tipo: TipoQuantidade, ModoMeta: MetaDiaria, AlvoDia: 2000_00}, 1900_00, 100_00, false}, // sem valores rápidos
		{Atividade{Tipo: TipoQuantidade, ModoMeta: MetaSemMeta, ValoresRapidos: ValoresRapidos{5_00}}, 0, 0, false},
		{Atividade{Tipo: TipoContagem, ModoMeta: MetaDiasFixos, AlvoDia: 40_00, ValoresRapidos: ValoresRapidos{5_00, 10_00}}, 37_00, 3_00, true},
		{Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100}, 0, 0, false},
	}
	for _, c := range casos {
		f, chip := c.a.ChipFaltam(c.a.Meta(), c.total)
		if f != c.faltam || chip != c.chip {
			t.Errorf("ChipFaltam(%d) em %+v = %d, %v; quero %d, %v", c.total, c.a, f, chip, c.faltam, c.chip)
		}
	}
	if m := agua.ValoresRapidos.Maior(); m != 1000_00 {
		t.Errorf("Maior = %d", m)
	}
}
