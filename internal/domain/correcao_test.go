package domain

import (
	"errors"
	"maps"
	"testing"
	"time"
)

func TestLerTotalDia(t *testing.T) {
	casos := []struct {
		tipo TipoRegistro
		s    string
		quer Centesimos
		erro string
	}{
		{TipoContagem, "0", 0, ""},
		{TipoContagem, " 12 ", 12_00, ""},
		{TipoContagem, "999999", 999_999_00, ""},
		{TipoContagem, "1000000", 0, "Use um número de 0 a 999.999."},
		{TipoContagem, "99999999999999", 0, "Use um número de 0 a 999.999."},
		{TipoContagem, "1,5", 0, "Use um número inteiro."},
		{TipoContagem, "abc", 0, "Use um número inteiro."},
		{TipoContagem, "", 0, "Informe o total do dia."},
		{TipoQuantidade, "0", 0, ""},
		{TipoQuantidade, "1500", 1500_00, ""},
		{TipoQuantidade, "1.250,5", 1250_50, ""},
		{TipoQuantidade, "0,25", 25, ""},
		{TipoQuantidade, "5.2", 5_20, ""},
		{TipoQuantidade, "999999,99", 99_999_999, ""},
		{TipoQuantidade, "1000000", 0, "Use um valor de 0 a 999.999,99."},
		{TipoQuantidade, "1,555", 0, "Use no máximo 2 casas decimais."},
		{TipoQuantidade, "-1", 0, "Informe um número, como 5 ou 5,2."},
		{TipoQuantidade, "  ", 0, "Informe o total do dia."},
	}
	for _, c := range casos {
		got, err := LerTotalDia(c.tipo, c.s)
		if c.erro == "" {
			if err != nil || got != c.quer {
				t.Errorf("LerTotalDia(%v, %q) = %v, %v; quero %v", c.tipo, c.s, got, err, c.quer)
			}
			continue
		}
		ev, ok := ComoErrosValidacao(err)
		if !ok || ev[CampoTotalDia] != c.erro {
			t.Errorf("LerTotalDia(%v, %q) erro = %v; quero %q no campo total", c.tipo, c.s, err, c.erro)
		}
	}
	if _, err := LerTotalDia(TipoSimNao, "1"); !errors.Is(err, ErrCheckinAcao) {
		t.Errorf("Sim/não: erro = %v, quero ErrCheckinAcao", err)
	}
}

// E7 e E12 (docs/REQUISITOS.md §9, hoje = qua 16/12/2026): só religar a
// sequência é "recuperada"; estender pela ponta não.
func TestSequenciaRecuperada(t *testing.T) {
	hoje := dez(16)
	agua := Atividade{Tipo: TipoQuantidade, Unidade: "ml", ModoMeta: MetaDiaria, AlvoDia: 2000_00}
	e1 := Registros{
		dez(10): 2000_00, dez(11): 1800_00, dez(12): 2100_00, dez(13): 2000_00,
		dez(14): 2500_00, dez(15): 2000_00, dez(16): 750_00,
	}
	diaria := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100}
	semanal := Atividade{Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 1}
	semAnteriores := Registros{NovaData(2026, time.November, 30): 100, dez(14): 100} // semana de 07/12 vazia
	semMeta := Atividade{Tipo: TipoSimNao, ModoMeta: MetaSemMeta}
	// Dias fixos seg e qui: qui 10/12 esquecida quebra 03–14; qua 09/12 é extra.
	fixos := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiasFixos, AlvoDia: 100,
		DiasSemana: BitDia(time.Monday) | BitDia(time.Thursday)}
	fixosR := Registros{dez(3): 100, dez(7): 100, dez(14): 100}
	// 2× por semana: a semana de 07/12 ficou com 1.
	duasVezes := Atividade{Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 2}
	duasR := Registros{dez(1): 100, dez(2): 100, dez(8): 100, dez(14): 100, dez(15): 100}

	casos := []struct {
		nome string
		a    Atividade
		r    Registros
		dia  Data
		v    Centesimos
		quer bool
		seq  int
	}{
		{"E7: 11/12 = 2.000 religa 10–15", agua, e1, dez(11), 2000_00, true, 6},
		{"E7 ao contrário: tirar quebra", agua, e1, dez(12), 0, false, 3},
		{"E12: 15/12 retroativo começa", diaria, Registros{}, dez(15), 100, false, 1},
		{"E12: 14/12 estende pela ponta", diaria, Registros{dez(15): 100}, dez(14), 100, false, 2},
		{"ontem esquecido religa", diaria, Registros{dez(13): 100, dez(14): 100}, dez(15), 100, true, 3},
		{"semana esquecida religa", semanal, semAnteriores, dez(9), 100, true, 3},
		{"dias fixos: programado esquecido religa", fixos, fixosR, dez(10), 100, true, 4},
		{"dias fixos: extra não religa", fixos, fixosR, dez(9), 100, false, 1},
		{"2× por semana: 2º da semana religa", duasVezes, duasR, dez(9), 100, true, 3},
		{"sem meta não tem sequência", semMeta, Registros{dez(13): 100, dez(15): 100}, dez(14), 100, false, 0},
		{"mesmo valor: nada muda", agua, e1, dez(13), 2000_00, false, 4},
	}
	for _, c := range casos {
		depois := maps.Clone(c.r)
		depois[c.dia] = c.v
		metaEm := MetaUnica(c.a.Meta())
		ea := AvaliarSequencia(c.a, metaEm, c.r, hoje)
		ed := AvaliarSequencia(c.a, metaEm, depois, hoje)
		if got := SequenciaRecuperada(ea, ed); got != c.quer || ed.Atual != c.seq {
			t.Errorf("%s: recuperada = %v (seq %d → %d), quero %v (seq %d)", c.nome, got, ea.Atual, ed.Atual, c.quer, c.seq)
		}
	}
}
