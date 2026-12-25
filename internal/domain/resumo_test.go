package domain

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// metaTrocada é a MetaNoDia de uma meta que valia antes de desde e outra a
// partir de desde (RN-13, RN-14).
func metaTrocada(antes, depois Meta, desde Data) MetaNoDia {
	a := Atividade{ModoMeta: depois.Modo, AlvoDia: depois.AlvoDia, VezesSemana: depois.VezesSemana, DiasSemana: depois.DiasSemana, MetaDesde: desde}
	return MetaDaEpoca(a, []VersaoMeta{{Meta: antes, Desde: DataMinimaCheckin, Ate: desde}})
}

var (
	rsDiaria  = Meta{Modo: MetaDiaria, AlvoDia: ValorFeito}
	rsFixos   = Meta{Modo: MetaDiasFixos, AlvoDia: ValorFeito, DiasSemana: BitDia(time.Monday) | BitDia(time.Wednesday) | BitDia(time.Friday)}
	rsSemanal = Meta{Modo: MetaSemanal, AlvoDia: ValorFeito, VezesSemana: 3}
	rsSemMeta = Meta{Modo: MetaSemMeta}
)

// Os quatro modos (#144), em semana encerrada (seg 07 a dom 13/12/2026) e
// na semana atual (seg 14 a qua 16, hoje), com hoje pendente e hoje feito.
func TestResumirSemana_Modos(t *testing.T) {
	hoje := dez(16) // quarta
	casos := []struct {
		nome                      string
		meta                      Meta
		r                         Registros
		inicio, seg               Data
		feitos, exigidos, extras  int
		cumprida, andamento, inic bool
	}{
		{"diária: 5 de 7", rsDiaria, registros(ValorFeito, dez(7), dez(8), dez(9), dez(11), dez(13)), dez(1), dez(10), 5, 7, 0, false, false, true},
		{"diária atual: hoje pendente não conta", rsDiaria, registros(ValorFeito, dez(14)), dez(1), dez(14), 1, 2, 0, false, true, true},
		{"diária atual: hoje feito conta", rsDiaria, registros(ValorFeito, dez(14), dez(16)), dez(1), dez(14), 2, 3, 0, false, true, true},
		{"fixos: programados e um extra", rsFixos, registros(ValorFeito, dez(7), dez(8), dez(11)), dez(1), dez(7), 2, 3, 1, false, false, true},
		{"fixos atual: hoje (qua) pendente", rsFixos, registros(ValorFeito, dez(14), dez(15)), dez(1), dez(14), 1, 1, 1, false, true, true},
		{"fixos atual: hoje (qua) feito", rsFixos, registros(ValorFeito, dez(14), dez(16)), dez(1), dez(14), 2, 2, 0, false, true, true},
		{"semanal: 3 de 3", rsSemanal, registros(ValorFeito, dez(7), dez(9), dez(12)), dez(1), dez(7), 3, 3, 0, true, false, true},
		{"semanal atual: 1 de 3", rsSemanal, registros(ValorFeito, dez(15)), dez(1), dez(14), 1, 3, 0, false, true, true},
		{"sem meta: dias com registro", rsSemMeta, registros(5_00, dez(8), dez(9), dez(13)), dez(1), dez(7), 3, 0, 0, false, false, true},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			s := ResumirSemana(MetaUnica(c.meta), c.r, c.inicio, c.seg, hoje)
			if s.Feitos != c.feitos || s.Exigidos != c.exigidos || s.Extras != c.extras || s.Cumprida != c.cumprida ||
				s.EmAndamento != c.andamento || s.Iniciada != c.inic || s.Segunda != InicioSemana(c.seg) || s.Meta != c.meta {
				t.Errorf("ResumirSemana = %+v; quero %d de %d, %d extras, cumprida %v, andamento %v, iniciada %v",
					s, c.feitos, c.exigidos, c.extras, c.cumprida, c.andamento, c.inic)
			}
		})
	}
}

// Total e dias com registro da semana: na unidade cadastrada, sem os dias
// fora da semana.
func TestResumirSemana_Total(t *testing.T) {
	r := Registros{dez(6): 9_00, dez(7): 2000_00, dez(9): 1250_50, dez(13): 0, dez(14): 3_00}
	s := ResumirSemana(MetaUnica(Meta{Modo: MetaDiaria, AlvoDia: 2000_00}), r, dez(6), dez(7), dez(16))
	if s.Total != 3250_50 || s.DiasComRegistro != 2 || s.Feitos != 1 || s.Exigidos != 7 {
		t.Errorf("total %d em %d dias, %d de %d; quero 325050 em 2 dias, 1 de 7", s.Total, s.DiasComRegistro, s.Feitos, s.Exigidos)
	}
}

// RN-19: antes do início da avaliação nada é perdido. Semana inteira antes
// do primeiro registro, semana em que ele cai, primeiro dia de uso e nenhum
// registro ainda.
func TestResumirSemana_InicioDaAvaliacao(t *testing.T) {
	hoje := dez(16)
	casos := []struct {
		nome             string
		meta             Meta
		r                Registros
		inicio, seg      Data
		feitos, exigidos int
		iniciada         bool
	}{
		{"semana antes do início", rsDiaria, registros(ValorFeito, dez(10)), dez(10), dez(1), 0, 0, false},
		{"início na quinta: 3 de 4", rsDiaria, registros(ValorFeito, dez(10), dez(11), dez(13)), dez(10), dez(7), 3, 4, true},
		{"fixos com início na quarta", rsFixos, registros(ValorFeito, dez(9)), dez(9), dez(7), 1, 2, true},
		{"primeiro dia de uso: hoje feito", rsDiaria, registros(ValorFeito, hoje), hoje, dez(14), 1, 1, true},
		{"primeiro dia de uso: hoje pendente, sem registro", rsDiaria, Registros{}, Data{}, dez(14), 0, 0, false},
		{"semanal antes do início", rsSemanal, Registros{}, dez(14), dez(7), 0, 3, false},
		{"sem nenhum registro", rsFixos, Registros{}, Data{}, dez(7), 0, 0, false},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			s := ResumirSemana(MetaUnica(c.meta), c.r, c.inicio, c.seg, hoje)
			if s.Feitos != c.feitos || s.Exigidos != c.exigidos || s.Iniciada != c.iniciada {
				t.Errorf("%d de %d, iniciada %v; quero %d de %d, iniciada %v", s.Feitos, s.Exigidos, s.Iniciada, c.feitos, c.exigidos, c.iniciada)
			}
		})
	}
}

// Semana que atravessa o ano (RN-02): seg 28/12/2026 a dom 03/01/2027.
func TestResumirSemana_ViradaDoAno(t *testing.T) {
	hoje := NovaData(2027, time.January, 6)
	jan := func(d int) Data { return NovaData(2027, time.January, d) }
	r := registros(ValorFeito, dez(28), dez(30), dez(31), jan(1), jan(3), jan(4))
	for _, seg := range []Data{dez(28), dez(31), jan(3)} {
		s := ResumirSemana(MetaUnica(rsDiaria), r, dez(1), seg, hoje)
		if s.Segunda != dez(28) || s.Feitos != 5 || s.Exigidos != 7 || s.EmAndamento {
			t.Errorf("semana de %s = %+v; quero seg 28/12, 5 de 7, encerrada", seg, s)
		}
	}
	// Na própria semana da virada, com hoje = sex 01/01: 4 de 5 até agora.
	s := ResumirSemana(MetaUnica(rsDiaria), r, dez(1), dez(28), jan(1))
	if s.Feitos != 4 || s.Exigidos != 5 || !s.EmAndamento {
		t.Errorf("semana atual na virada = %+v; quero 4 de 5 (29 perdido), em andamento", s)
	}
}

// Semana antiga depois de uma troca de modo, entre os quatro modos: o texto
// usa o modo da época (RN-14, RN-15), nunca o atual. Regressão: avaliar a
// semana Diária com o modo atual (X por semana, 1x) dava "5 de 1".
func TestResumirSemana_ModoDaEpocaEmSemanaAntiga(t *testing.T) {
	hoje := dez(23)
	r := registros(ValorFeito, dez(7), dez(8), dez(9), dez(11), dez(13))
	um := Meta{Modo: MetaSemanal, AlvoDia: ValorFeito, VezesSemana: 1}
	quero := map[ModoMeta][2]int{ // feitos, exigidos na semana 07–13
		MetaDiaria:    {5, 7},
		MetaDiasFixos: {3, 3}, // seg 7, qua 9, sex 11 (8 e 13 são extras)
		MetaSemanal:   {5, 3},
		MetaSemMeta:   {5, 0},
	}
	modos := []Meta{rsDiaria, rsFixos, rsSemanal, rsSemMeta, um}
	for _, antes := range modos[:4] {
		for _, depois := range modos {
			if antes.Modo == depois.Modo {
				continue
			}
			t.Run(fmt.Sprintf("%s→%s", antes.Modo, depois.Modo), func(t *testing.T) {
				s := ResumirSemana(metaTrocada(antes, depois, dez(17)), r, dez(7), dez(7), hoje)
				q := quero[antes.Modo]
				if s.Meta != antes || s.Feitos != q[0] || s.Exigidos != q[1] {
					t.Errorf("= %+v; quero modo %s, %d de %d", s, antes.Modo, q[0], q[1])
				}
			})
		}
	}
}

// Meta alterada no meio da semana (troca em qua 09/12).
func TestResumirSemana_MetaMudaNoMeioDaSemana(t *testing.T) {
	hoje := dez(16)
	t.Run("alvo sobe: cada dia com o alvo dele", func(t *testing.T) {
		metaEm := metaTrocada(Meta{Modo: MetaDiaria, AlvoDia: 2000_00}, Meta{Modo: MetaDiaria, AlvoDia: 2500_00}, dez(9))
		r := Registros{dez(7): 2000_00, dez(8): 2000_00, dez(9): 2000_00, dez(10): 2500_00}
		s := ResumirSemana(metaEm, r, dez(7), dez(7), hoje)
		if s.Feitos != 3 || s.Exigidos != 7 || s.Total != 8500_00 {
			t.Errorf("= %+v; quero 3 de 7, total 8.500", s)
		}
	})
	t.Run("sem meta → diária: só os dias exigidos contam", func(t *testing.T) {
		metaEm := metaTrocada(rsSemMeta, rsDiaria, dez(9))
		r := registros(ValorFeito, dez(7), dez(8), dez(9), dez(10))
		s := ResumirSemana(metaEm, r, dez(7), dez(7), hoje)
		if s.Meta.Modo != MetaDiaria || s.Feitos != 2 || s.Exigidos != 5 || s.DiasComRegistro != 4 {
			t.Errorf("= %+v; quero Diária 2 de 5, 4 dias com registro", s)
		}
		// O calendário, ao contrário, pinta 07 e 08 como feitos (diferença
		// documentada na issue).
		if StatusDia(metaEm, r, dez(7), dez(7), hoje) != DiaFeito {
			t.Error("o calendário deixou de pintar o dia de Sem meta como feito: rever a nota da #144")
		}
	})
	t.Run("diária → X por semana: a semana inteira com a meta da semana", func(t *testing.T) {
		metaEm := metaTrocada(rsDiaria, Meta{Modo: MetaSemanal, AlvoDia: ValorFeito, VezesSemana: 2}, dez(9))
		s := ResumirSemana(metaEm, registros(ValorFeito, dez(7), dez(12)), dez(7), dez(7), hoje)
		if s.Meta.Modo != MetaSemanal || s.Feitos != 2 || s.Exigidos != 2 || !s.Cumprida {
			t.Errorf("= %+v; quero 2 de 2 na semana, cumprida", s)
		}
	})
	t.Run("diária → dias fixos: dias antes exigidos, depois só os programados", func(t *testing.T) {
		metaEm := metaTrocada(rsDiaria, rsFixos, dez(9))
		// seg 7 e ter 8 diária (8 sem registro, perdido); qua 9 e sex 11
		// programados; sáb 12 extra.
		s := ResumirSemana(metaEm, registros(ValorFeito, dez(7), dez(9), dez(12)), dez(7), dez(7), hoje)
		if s.Meta.Modo != MetaDiasFixos || s.Feitos != 2 || s.Exigidos != 4 || s.Extras != 1 {
			t.Errorf("= %+v; quero 2 de 4, 1 extra", s)
		}
	})
}

// Os números batem com o calendário no mesmo período (sem troca de Sem meta
// para outro modo): feitos = dias "feito", perdidos = "não cumprido" +
// "parcial" (hoje parcial é pendente), extras = "extra".
func TestResumirSemana_BateComCalendario(t *testing.T) {
	hoje := dez(16)
	r := Registros{dez(1): 1_00, dez(2): 8_00, dez(4): 9_00, dez(5): 8_00, dez(8): 3_00, dez(9): 8_00, dez(12): 8_00, dez(14): 8_00, dez(16): 2_00}
	metas := map[string]MetaNoDia{
		"diária":       MetaUnica(Meta{Modo: MetaDiaria, AlvoDia: 8_00}),
		"fixos":        MetaUnica(Meta{Modo: MetaDiasFixos, AlvoDia: 8_00, DiasSemana: rsFixos.DiasSemana}),
		"diária→fixos": metaTrocada(Meta{Modo: MetaDiaria, AlvoDia: 8_00}, Meta{Modo: MetaDiasFixos, AlvoDia: 5_00, DiasSemana: rsFixos.DiasSemana}, dez(10)),
	}
	inicio := InicioAvaliacao(Data{}, r)
	for nome, metaEm := range metas {
		for seg := dez(1).SomarDias(-1); !seg.Depois(hoje); seg = seg.SomarDias(7) {
			s := ResumirSemana(metaEm, r, inicio, seg, hoje)
			var feitos, perdidos, extras int
			for d := InicioSemana(seg); !d.Depois(InicioSemana(seg).SomarDias(6)); d = d.SomarDias(1) {
				switch StatusDia(metaEm, r, inicio, d, hoje) {
				case DiaFeito:
					feitos++
				case DiaNaoCumprido:
					perdidos++
				case DiaParcial:
					if d != hoje {
						perdidos++
					}
				case DiaExtra:
					extras++
				}
			}
			if s.Feitos != feitos || s.Exigidos-s.Feitos != perdidos || s.Extras != extras {
				t.Errorf("%s, semana de %s: %d de %d, %d extras; calendário: %d feitos, %d perdidos, %d extras",
					nome, InicioSemana(seg), s.Feitos, s.Exigidos, s.Extras, feitos, perdidos, extras)
			}
		}
	}
}

func TestResumirMes(t *testing.T) {
	r := Registros{dez(1): 5_00, dez(3): 4_50, dez(16): 2_00, dez(20): 9_00, NovaData(2026, time.November, 30): 7_00}
	if got := ResumirMes(r, dez(10), dez(16)); got != (ResumoMes{Total: 11_50, Dias: 3}) {
		t.Errorf("dezembro até 16 = %+v; quero 11,5 em 3 dias", got)
	}
	if got := ResumirMes(r, NovaData(2026, time.November, 1), dez(16)); got != (ResumoMes{Total: 7_00, Dias: 1}) {
		t.Errorf("novembro = %+v", got)
	}
	if got := ResumirMes(r, NovaData(2026, time.October, 1), dez(16)); got != (ResumoMes{}) {
		t.Errorf("outubro sem registros = %+v", got)
	}
}

func TestResumoMes_Media(t *testing.T) {
	casos := []struct {
		m    ResumoMes
		quer Centesimos
		ok   bool
	}{
		{ResumoMes{Total: 38_50, Dias: 9}, 4_30, true}, // 4,277… → 4,3
		{ResumoMes{Total: 12450_00, Dias: 5}, 2490_00, true},
		{ResumoMes{Total: 5500_00, Dias: 3}, 1833_00, true}, // ≥ 100: inteiro
		{ResumoMes{Total: 1000_00, Dias: 3}, 333_00, true},
		{ResumoMes{Total: 199_90, Dias: 2}, 100_00, true}, // 99,95 < 100: uma casa → 100,0
		{ResumoMes{Total: 200_00, Dias: 2}, 100_00, true}, // 100: inteiro
		{ResumoMes{Total: 201_00, Dias: 2}, 101_00, true}, // 100,5 → 101
		{ResumoMes{Total: 199_80, Dias: 2}, 99_90, true},
		{ResumoMes{Total: 8, Dias: 2}, 4, true},   // 0,04: uma casa daria 0 → duas
		{ResumoMes{Total: 10, Dias: 2}, 10, true}, // 0,05 → 0,1
		{ResumoMes{Total: 1, Dias: 3}, 0, true},   // 0,0033 → 0,00 mesmo com duas
		{ResumoMes{Total: 7_00, Dias: 2}, 3_50, true},
		{ResumoMes{Total: 1_25, Dias: 2}, 60, true}, // 0,625 → 0,6
		{ResumoMes{Total: 1_50, Dias: 2}, 80, true}, // 0,75 → 0,8 (meio para cima)
		{ResumoMes{Total: 5_00, Dias: 1}, 0, false},
		{ResumoMes{}, 0, false},
	}
	for _, c := range casos {
		if got, ok := c.m.Media(); got != c.quer || ok != c.ok {
			t.Errorf("Media(%+v) = %d, %v; quero %d, %v", c.m, got, ok, c.quer, c.ok)
		}
	}
}

func TestParseSemana(t *testing.T) {
	hoje := dez(16)
	for s, quero := range map[string]Data{"2026-12-16": dez(14), "2026-12-14": dez(14), "2026-12-13": dez(7), "2027-01-01": {}, "2000-01-01": NovaData(1999, time.December, 27)} {
		got, err := ParseSemana(s, hoje)
		if quero.Zero() {
			if !errors.Is(err, ErrSemanaInvalida) {
				t.Errorf("ParseSemana(%q) err = %v; quero ErrSemanaInvalida", s, err)
			}
			continue
		}
		if err != nil || got != quero {
			t.Errorf("ParseSemana(%q) = %s, %v; quero %s", s, got, err, quero)
		}
	}
	for _, s := range []string{"2026-12-17", "1999-12-31", "2026-13-01", "ontem", ""} {
		if _, err := ParseSemana(s, hoje); !errors.Is(err, ErrSemanaInvalida) {
			t.Errorf("ParseSemana(%q) err = %v; quero ErrSemanaInvalida", s, err)
		}
	}
}

// Trocas no meio da semana (qua 09/12) que o calendário mostra diferente:
// dias de X por semana ou de Sem meta não são exigidos sozinhos em Diária e
// Dias fixos; na troca para Sem meta ou X por semana, a semana inteira conta
// no modo novo.
func TestResumirSemana_TrocasNoMeioDaSemana(t *testing.T) {
	hoje := dez(16)
	casos := []struct {
		nome                    string
		antes, depois           Meta
		r                       Registros
		modo                    ModoMeta
		feitos, exigidos, extra int
	}{
		// seg e ter feitos em 3x/semana; qua feita, sex perdida: o calendário
		// mostra 3 feitos, o resumo 1 de 2.
		{"semanal → fixos", rsSemanal, rsFixos, registros(ValorFeito, dez(7), dez(8), dez(9)), MetaDiasFixos, 1, 2, 0},
		{"semanal → diária", rsSemanal, rsDiaria, registros(ValorFeito, dez(7), dez(8), dez(9), dez(10)), MetaDiaria, 2, 5, 0},
		{"diária → sem meta", rsDiaria, rsSemMeta, registros(ValorFeito, dez(7), dez(10)), MetaSemMeta, 2, 0, 0},
		{"fixos → sem meta", rsFixos, rsSemMeta, registros(ValorFeito, dez(8), dez(12)), MetaSemMeta, 2, 0, 0},
		{"semanal → sem meta", rsSemanal, rsSemMeta, registros(ValorFeito, dez(7), dez(8), dez(13)), MetaSemMeta, 3, 0, 0},
		{"fixos → semanal", rsFixos, rsSemanal, registros(ValorFeito, dez(8), dez(9), dez(13)), MetaSemanal, 3, 3, 0},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			s := ResumirSemana(metaTrocada(c.antes, c.depois, dez(9)), c.r, dez(7), dez(7), hoje)
			if s.Meta.Modo != c.modo || s.Feitos != c.feitos || s.Exigidos != c.exigidos || s.Extras != c.extra {
				t.Errorf("= %+v; quero %s, %d de %d, %d extras", s, c.modo, c.feitos, c.exigidos, c.extra)
			}
		})
	}
	// Caso limite: X por semana até sábado, Diária no domingo sem registro
	// nele. Nenhum dia exigido cumprido, mas há registro.
	s := ResumirSemana(metaTrocada(rsSemanal, rsDiaria, dez(13)), registros(ValorFeito, dez(7), dez(8)), dez(7), dez(7), hoje)
	if s.Meta.Modo != MetaDiaria || s.Feitos != 0 || s.Exigidos != 1 || s.DiasComRegistro != 2 {
		t.Errorf("semanal → diária no domingo = %+v", s)
	}
}
