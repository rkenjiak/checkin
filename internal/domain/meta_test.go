package domain

import (
	"testing"
	"time"
)

func TestMetaVigente(t *testing.T) {
	dia := func(d int) Data { return NovaData(2026, time.December, d) }
	seis := Meta{Modo: MetaDiaria, AlvoDia: 600}
	sete := Meta{Modo: MetaSemanal, AlvoDia: 700, VezesSemana: 3}
	oito := Meta{Modo: MetaDiaria, AlvoDia: 800}
	// 6 de 01/12 a 09/12, 3x/semana de 10/12 a 13/12, 8 desde 14/12 (E6 estendido).
	anteriores := []VersaoMeta{
		{Meta: seis, Desde: dia(1), Ate: dia(10)},
		{Meta: sete, Desde: dia(10), Ate: dia(14)},
	}

	casos := []struct {
		nome       string
		anteriores []VersaoMeta
		d          Data
		quero      Meta
	}{
		{"antes da primeira versão: a mais antiga", anteriores, NovaData(2026, time.November, 20), seis},
		{"no início da primeira versão", anteriores, dia(1), seis},
		{"último dia da primeira versão", anteriores, dia(9), seis},
		{"na fronteira ate: já é a seguinte", anteriores, dia(10), sete},
		{"último dia antes da atual", anteriores, dia(13), sete},
		{"no meta_desde: a atual", anteriores, dia(14), oito},
		{"depois do meta_desde: a atual", anteriores, dia(31), oito},
		{"sem versões anteriores, antes do meta_desde", nil, dia(1), oito},
		{"sem versões anteriores, depois", nil, dia(20), oito},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := MetaVigente(oito, dia(14), c.anteriores, c.d); got != c.quero {
				t.Errorf("MetaVigente(%s) = %+v, quero %+v", c.d, got, c.quero)
			}
		})
	}
}

func TestMetaDeAtividadeEDados(t *testing.T) {
	a := Atividade{ModoMeta: MetaDiasFixos, AlvoDia: 100, DiasSemana: 0b101, Nome: "x"}
	d := DadosAtividade{ModoMeta: MetaDiasFixos, AlvoDia: 100, DiasSemana: 0b101, Nome: "y"}
	if a.Meta() != d.Meta() {
		t.Errorf("metas iguais deveriam ser ==: %+v × %+v", a.Meta(), d.Meta())
	}
	d.DiasSemana = 0b111
	if a.Meta() == d.Meta() {
		t.Error("mudar os dias muda a meta")
	}
}
