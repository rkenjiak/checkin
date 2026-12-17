package domain

import (
	"testing"
	"time"
)

// Meta da época (§8.2, Q7): cada dia avaliado com a meta vigente nele, cada
// semana com a vigente em min(domingo, hoje), os dias programados da versão
// vigente (RN-14, RN-15), e a troca de modo recomeçando sequência e recorde
// (RN-18). E6, E8 e E9 de docs/REQUISITOS.md §9 (hoje = qua 16/12/2026).
// Cada caso traz também o resultado com a meta atual em todo o passado
// (MetaUnica): o que a CI-20 corrige.
func TestAvaliarSequencia_MetaDaEpoca(t *testing.T) {
	nov := func(d int) Data { return NovaData(2026, time.November, d) }
	contagem := func(alvo Centesimos) Meta { return Meta{Modo: MetaDiaria, AlvoDia: alvo} }
	semanal := func(alvo Centesimos, x int) Meta { return Meta{Modo: MetaSemanal, AlvoDia: alvo, VezesSemana: x} }
	fixos := func(dias ...time.Weekday) Meta {
		var ds DiasSemana
		for _, d := range dias {
			ds |= BitDia(d)
		}
		return Meta{Modo: MetaDiasFixos, AlvoDia: 100, DiasSemana: ds}
	}
	// atividade com a meta atual m desde metaDesde (e sequencia_desde, se
	// houve troca de modo).
	atividade := func(m Meta, metaDesde, sequenciaDesde Data) Atividade {
		return Atividade{
			ID: 1, Tipo: TipoContagem, ModoMeta: m.Modo, AlvoDia: m.AlvoDia, VezesSemana: m.VezesSemana,
			DiasSemana: m.DiasSemana, MetaDesde: metaDesde, SequenciaDesde: sequenciaDesde,
		}
	}
	versao := func(m Meta, desde, ate Data) VersaoMeta { return VersaoMeta{Meta: m, Desde: desde, Ate: ate} }
	seguidos := func(v Centesimos, de, ate Data) Registros {
		r := Registros{}
		for d := de; !d.Depois(ate); d = d.SomarDias(1) {
			r[d] = v
		}
		return r
	}
	mais := func(r Registros, extra Registros) Registros {
		out := Registros{}
		for _, x := range []Registros{r, extra} {
			for d, v := range x {
				out[d] = v
			}
		}
		return out
	}

	// E6: diária, contagem; alvo 6 desde 01/12, 8 desde 14/12.
	e6 := atividade(contagem(8_00), dez(14), Data{})
	e6Versoes := []VersaoMeta{versao(contagem(6_00), dez(1), dez(14))}
	e6Regs := Registros{dez(13): 7_00, dez(14): 7_00, dez(15): 8_00, dez(16): 2_00}
	// E6, mudar de novo em 14/12 (8 → 7): a mesma versão, alvo atual 7.
	e6Sete := atividade(contagem(7_00), dez(14), Data{})

	// Q7: 10 dias seguidos com 6 (06–15/12); hoje (16/12) o alvo sobe para 8.
	q7 := atividade(contagem(8_00), dez(16), Data{})
	q7Versoes := []VersaoMeta{versao(contagem(6_00), dez(1), dez(16))}

	// E8: X = 4 até 15/12, 3 desde qua 16/12 (sim/não). 07–13/12 com 3 dias,
	// a semana atual com 3 (14, 15 e 16).
	e8 := atividade(semanal(100, 3), dez(16), Data{})
	e8Versoes := []VersaoMeta{versao(semanal(100, 4), dez(1), dez(16))}
	e8Regs := registros(100, dez(7), dez(8), dez(9), dez(14), dez(15), dez(16))

	// RN-15 dia a dia na semana: alvo 5 até 15/12, 8 desde 16/12 (X = 3).
	// Seg e ter com 6 (✓ com 5), qua com 8: semana cumprida.
	alvoSemana := atividade(semanal(8_00, 3), dez(16), Data{})
	alvoSemanaVersoes := []VersaoMeta{versao(semanal(5_00, 3), dez(1), dez(16))}
	alvoSemanaRegs := Registros{dez(14): 6_00, dez(15): 6_00, dez(16): 8_00}

	// E9: "Academia" diária, 10 dias até 15/12 (06–15); em 16/12 vira 3x/semana.
	e9 := atividade(semanal(100, 3), dez(16), dez(16))
	e9Versoes := []VersaoMeta{versao(Meta{Modo: MetaDiaria, AlvoDia: 100}, dez(6), dez(16))}
	e9Regs := seguidos(100, dez(6), dez(15))

	// Dias fixos: seg/qua até 15/12, seg a sex desde 16/12. Os dias passados
	// que não eram programados (ter, qui, sex) não contam nem quebram.
	dias := atividade(fixos(time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday), dez(16), Data{})
	diasVersoes := []VersaoMeta{versao(fixos(time.Monday, time.Wednesday), nov(1), dez(16))}
	diasRegs := registros(100, nov(30), dez(2), dez(7), dez(9), dez(14))

	// Três versões sucessivas: alvo 4 até 09/12, 6 de 10 a 13/12, 8 desde
	// 14/12. 07–09 com 4, 10–13 com 6, 14–15 com 8: cada dia ✓ com o alvo
	// da época.
	tres := atividade(contagem(8_00), dez(14), Data{})
	tresVersoes := []VersaoMeta{versao(contagem(4_00), dez(1), dez(10)), versao(contagem(6_00), dez(10), dez(14))}
	tresRegs := mais(mais(seguidos(4_00, dez(7), dez(9)), seguidos(6_00, dez(10), dez(13))), seguidos(8_00, dez(14), dez(15)))

	casos := []struct {
		nome       string
		a          Atividade
		anteriores []VersaoMeta
		r          Registros
		hoje       Data
		seq, rec   int
		emRisco    bool
		// com a meta atual em todo o passado (sem as versões)
		seqAtual, recAtual int
	}{
		{"E6 13/12 com 7 ✓ (alvo 6), 14/12 com 7 ✗ (alvo 8), 15/12 ✓, hoje pendente",
			e6, e6Versoes, e6Regs, dez(16), 1, 1, true, 1, 1},
		{"E6 corrigir 12/12 para 6 depois da mudança: ✓ com 6",
			e6, e6Versoes, mais(e6Regs, Registros{dez(12): 6_00}), dez(16), 1, 2, true, 1, 1},
		{"E6 mudar de novo em 14/12 (8 → 7): 14/12 com 7 passa a ✓",
			e6Sete, e6Versoes, e6Regs, dez(16), 3, 3, true, 3, 3},
		{"Q7 aumentar a meta não apaga a sequência",
			q7, q7Versoes, seguidos(6_00, dez(6), dez(15)), dez(16), 10, 10, true, 0, 0},
		{"Q7 hoje cumprido com o alvo novo",
			q7, q7Versoes, mais(seguidos(6_00, dez(6), dez(15)), Registros{dez(16): 8_00}), dez(16), 11, 11, false, 1, 1},
		{"E8 semana atual avaliada com X = 3 (✓); 07–13/12 com X = 4 (✗)",
			e8, e8Versoes, e8Regs, dez(16), 1, 1, false, 2, 2},
		{"E8 visto no domingo: a semana segue com X = 3",
			e8, e8Versoes, e8Regs, dez(20), 1, 1, false, 2, 2},
		{"E8 na semana seguinte (seg 21/12): 14–20/12 fechada com X = 3 (✓), 07–13/12 com 4 (✗)",
			e8, e8Versoes, e8Regs, dez(21), 1, 1, true, 2, 2},
		{"três versões (4 → 6 → 8): cada dia com o alvo da sua época",
			tres, tresVersoes, tresRegs, dez(16), 9, 9, true, 2, 2},
		{"três versões: 12/12 com 5 (alvo 6) quebra; o bloco 07–11 fica no recorde",
			tres, tresVersoes, mais(tresRegs, Registros{dez(12): 5_00}), dez(16), 3, 5, true, 2, 2},
		{"RN-15 cada dia da semana com o alvo vigente nele",
			alvoSemana, alvoSemanaVersoes, alvoSemanaRegs, dez(16), 1, 1, false, 0, 0},
		{"E9 troca de modo: a semana 14–20/12 conta 14, 15 e 16; os 10 dias ficam fora",
			e9, e9Versoes, mais(e9Regs, registros(100, dez(16))), dez(16), 1, 1, false, 1, 1},
		{"E9 sem 16/12: semana pendente, sequência e recorde recomeçados",
			e9, e9Versoes, e9Regs, dez(16), 0, 0, false, 0, 0},
		{"dias fixos: programados da versão vigente em cada dia",
			dias, diasVersoes, diasRegs, dez(16), 5, 5, true, 0, 1},
	}
	for _, c := range casos {
		e := AvaliarSequencia(c.a, MetaDaEpoca(c.a, c.anteriores), c.r, c.hoje)
		if e.Atual != c.seq || e.Recorde != c.rec || e.EmRisco != c.emRisco {
			t.Errorf("%s: sequência %d, recorde %d, em risco %v; quero %d, %d, %v",
				c.nome, e.Atual, e.Recorde, e.EmRisco, c.seq, c.rec, c.emRisco)
		}
		if e.Recorde < e.Atual {
			t.Errorf("%s: recorde %d < sequência %d (RN-20)", c.nome, e.Recorde, e.Atual)
		}
		u := AvaliarSequencia(c.a, MetaUnica(c.a.Meta()), c.r, c.hoje)
		if u.Atual != c.seqAtual || u.Recorde != c.recAtual {
			t.Errorf("%s, só com a meta atual: sequência %d, recorde %d; quero %d, %d",
				c.nome, u.Atual, u.Recorde, c.seqAtual, c.recAtual)
		}
	}
}

// MetaDaEpoca sem versões é a meta atual em qualquer data; com versões,
// MetaVigente (RN-14), inclusive antes da mais antiga (registro retroativo).
func TestMetaDaEpoca(t *testing.T) {
	a := Atividade{ModoMeta: MetaDiaria, AlvoDia: 8_00, MetaDesde: dez(14)}
	if got := MetaDaEpoca(a, nil)(dez(1)); got != a.Meta() {
		t.Errorf("sem versões: %+v", got)
	}
	seis := Meta{Modo: MetaDiaria, AlvoDia: 6_00}
	metaEm := MetaDaEpoca(a, []VersaoMeta{{Meta: seis, Desde: dez(5), Ate: dez(14)}})
	for d, quero := range map[Data]Meta{dez(1): seis, dez(5): seis, dez(13): seis, dez(14): a.Meta(), dez(16): a.Meta()} {
		if got := metaEm(d); got != quero {
			t.Errorf("meta em %s = %+v, quero %+v", d, got, quero)
		}
	}
}

// A Hoje passa as versões de cada atividade à sequência do card dela, e
// AvaliarSequenciaDe (o card do check-in com htmx) também.
func TestMontarHoje_MetaDaEpoca(t *testing.T) {
	a := Atividade{ID: 1, Nome: "Copos", Tipo: TipoContagem, ModoMeta: MetaDiaria, AlvoDia: 8_00, MetaDesde: dez(16)}
	b := Atividade{ID: 2, Nome: "Outra", Tipo: TipoContagem, ModoMeta: MetaDiaria, AlvoDia: 8_00, MetaDesde: dez(1)}
	r := Registros{dez(13): 6_00, dez(14): 6_00, dez(15): 6_00}
	regs := map[int64]Registros{1: r, 2: r}
	anteriores := map[int64][]VersaoMeta{1: {{Meta: Meta{Modo: MetaDiaria, AlvoDia: 6_00}, Desde: dez(1), Ate: dez(16)}}}

	h := MontarHoje([]Atividade{a, b}, regs, anteriores, dez(16), dez(16))
	c1, _ := h.Card(1)
	c2, _ := h.Card(2)
	if c1.Sequencia.Atual != 3 || c2.Sequencia.Atual != 0 {
		t.Errorf("Hoje: sequência %d (com a versão) e %d (sem); quero 3 e 0", c1.Sequencia.Atual, c2.Sequencia.Atual)
	}

	h = MontarHojeSemSequencia([]Atividade{a, b}, regs, anteriores, dez(16), dez(16))
	h.AvaliarSequenciaDe(1, r, anteriores[1], dez(16))
	if c, _ := h.Card(1); c.Sequencia.Atual != 3 {
		t.Errorf("AvaliarSequenciaDe: sequência %d, quero 3", c.Sequencia.Atual)
	}
}

// MetaDaEpoca com três versões sucessivas: cada data cai na sua.
func TestMetaDaEpoca_TresVersoes(t *testing.T) {
	m := func(alvo Centesimos) Meta { return Meta{Modo: MetaDiaria, AlvoDia: alvo} }
	a := Atividade{ModoMeta: MetaDiaria, AlvoDia: 8_00, MetaDesde: dez(14)}
	metaEm := MetaDaEpoca(a, []VersaoMeta{{Meta: m(4_00), Desde: dez(1), Ate: dez(10)}, {Meta: m(6_00), Desde: dez(10), Ate: dez(14)}})
	for d, quero := range map[Data]Centesimos{dez(1): 4_00, dez(9): 4_00, dez(10): 6_00, dez(13): 6_00, dez(14): 8_00, dez(20): 8_00} {
		if got := metaEm(d).AlvoDia; got != quero {
			t.Errorf("alvo em %s = %d, quero %d", d, got, quero)
		}
	}
}

// RN-15 no card (regressão da CI-20): X por semana com o alvo do dia subindo
// no meio da semana. Alvo 5 até ter 15/12, 8 desde qua 16/12; seg e ter com
// 5. O card conta seg e ter com o alvo 5, como a sequência; 8 hoje fecha a
// semana. Com 2x/semana, a semana já estava batida antes de hoje: "Fora de
// hoje" (RN-16) e fora do resumo (RN-22).
func TestMontarHoje_AlvoMudaNoMeioDaSemana(t *testing.T) {
	cinco := Meta{Modo: MetaSemanal, AlvoDia: 5_00, VezesSemana: 3}
	tres := Atividade{ID: 1, Nome: "Corrida", Tipo: TipoQuantidade, ModoMeta: MetaSemanal, AlvoDia: 8_00, VezesSemana: 3, MetaDesde: dez(16)}
	duas := tres
	duas.ID, duas.Nome, duas.VezesSemana = 2, "Bike", 2
	cincoDuas := cinco
	cincoDuas.VezesSemana = 2
	anteriores := map[int64][]VersaoMeta{
		1: {{Meta: cinco, Desde: dez(1), Ate: dez(16)}},
		2: {{Meta: cincoDuas, Desde: dez(1), Ate: dez(16)}},
	}
	r := Registros{dez(7): 5_00, dez(8): 5_00, dez(9): 5_00, dez(14): 5_00, dez(15): 5_00}
	regs := map[int64]Registros{1: r, 2: r}
	atividades := []Atividade{duas, tres}

	h := MontarHoje(atividades, regs, anteriores, dez(16), dez(16))
	c, _ := h.Card(1)
	if c.Secao != SecaoParaHoje || c.NaSemana != 2 || c.BatidaAntes || c.Meta.AlvoDia != 8_00 || c.Meta.VezesSemana != 3 {
		t.Errorf("3x: seção %d, %d na semana, batida antes %v, meta %+v; quero Para hoje, 2, não, alvo 8 e X 3",
			c.Secao, c.NaSemana, c.BatidaAntes, c.Meta)
	}
	if c.Sequencia.Faltam != 3-c.NaSemana {
		t.Errorf("selo diz faltam %d, card diz %d de 3", c.Sequencia.Faltam, c.NaSemana)
	}
	b, _ := h.Card(2)
	if b.Secao != SecaoForaDeHoje || !b.BatidaAntes || h.Resumo != (ResumoHoje{Feitas: 0, Total: 1}) {
		t.Errorf("2x: seção %d, batida antes %v, resumo %+v; quero Fora de hoje, sim e 0 de 1", b.Secao, b.BatidaAntes, h.Resumo)
	}

	depois := map[int64]Registros{1: mais1(r, dez(16), 8_00), 2: r}
	cd, _ := MontarHojeSemSequencia(atividades, depois, anteriores, dez(16), dez(16)).Card(1)
	if cd.NaSemana != 3 || Fechou(c, cd) != FechouSemana {
		t.Errorf("8 hoje: %d na semana, Fechou %d; quero 3 e FechouSemana", cd.NaSemana, Fechou(c, cd))
	}
	// 6 hoje não chega ao alvo 8: continua 2 de 3.
	if c6, _ := MontarHojeSemSequencia(atividades, map[int64]Registros{1: mais1(r, dez(16), 6_00)}, anteriores, dez(16), dez(16)).Card(1); c6.NaSemana != 2 || c6.Feito {
		t.Errorf("6 hoje: %d na semana, feito %v", c6.NaSemana, c6.Feito)
	}
}

// RN-14 no dia passado: o card do dia exibido usa a meta vigente nele
// (alvo, X do dia de referência da semana, celebração e "faltam").
func TestMontarHoje_DiaPassadoComMetaDaEpoca(t *testing.T) {
	// Contagem diária, alvo 6 até 14/12 e 8 desde 15/12; 14/12 com 5.
	a := Atividade{ID: 1, Nome: "Copos", Tipo: TipoContagem, ModoMeta: MetaDiaria, AlvoDia: 8_00, MetaDesde: dez(15), ValoresRapidos: ValoresRapidos{1_00, 3_00}}
	anteriores := map[int64][]VersaoMeta{1: {{Meta: Meta{Modo: MetaDiaria, AlvoDia: 6_00}, Desde: dez(1), Ate: dez(15)}}}
	card := func(v Centesimos, dia Data) CardHoje {
		c, _ := MontarHojeSemSequencia([]Atividade{a}, map[int64]Registros{1: {dez(14): v}}, anteriores, dia, dez(15)).Card(1)
		return c
	}
	antes, depois := card(5_00, dez(14)), card(6_00, dez(14))
	if antes.Meta.AlvoDia != 6_00 || antes.Feito || !depois.Feito || Fechou(antes, depois) != FechouDia {
		t.Errorf("14/12: meta %+v, feito %v → %v, Fechou %d; quero alvo 6 e FechouDia", antes.Meta, antes.Feito, depois.Feito, Fechou(antes, depois))
	}
	if f, ok := a.ChipFaltam(antes.Meta, antes.Valor); f != 1_00 || !ok {
		t.Errorf("faltam em 14/12 = %d, %v; quero 1 (alvo 6)", f, ok)
	}
	if c := card(6_00, dez(15)); c.Meta.AlvoDia != 8_00 || c.Feito {
		t.Errorf("hoje: meta %+v, feito %v; quero alvo 8", c.Meta, c.Feito)
	}

	// X por semana visto num dia passado da semana: o alvo é o do dia, o X é
	// o vigente em min(domingo, hoje).
	s := Atividade{ID: 1, Tipo: TipoQuantidade, ModoMeta: MetaSemanal, AlvoDia: 8_00, VezesSemana: 2, MetaDesde: dez(16)}
	sv := []VersaoMeta{{Meta: Meta{Modo: MetaSemanal, AlvoDia: 5_00, VezesSemana: 3}, Desde: dez(1), Ate: dez(16)}}
	if m := MetaDoCard(MetaDaEpoca(s, sv), dez(15), dez(16)); m != (Meta{Modo: MetaSemanal, AlvoDia: 5_00, VezesSemana: 2}) {
		t.Errorf("semanal em 15/12 vista em 16/12: %+v; quero alvo 5 e X 2", m)
	}
	// Semana já encerrada: X vigente no domingo dela.
	if m := MetaDoCard(MetaDaEpoca(s, sv), dez(9), dez(16)); m.VezesSemana != 3 || m.AlvoDia != 5_00 {
		t.Errorf("semanal em 09/12: %+v; quero alvo 5 e X 3", m)
	}

	// E9: diária até 15/12, 3x/semana desde 16/12. Ter 15/12 (na semana da
	// troca) é exibida como dia dessa semana (RN-18); 13/12, como diária.
	e9 := Atividade{ID: 1, Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 3, MetaDesde: dez(16), SequenciaDesde: dez(16)}
	e9v := []VersaoMeta{{Meta: Meta{Modo: MetaDiaria, AlvoDia: 100}, Desde: dez(1), Ate: dez(16)}}
	if m := MetaDoCard(MetaDaEpoca(e9, e9v), dez(15), dez(16)); m.Modo != MetaSemanal || m.VezesSemana != 3 {
		t.Errorf("E9 em 15/12: %+v; quero 3x/semana", m)
	}
	if m := MetaDoCard(MetaDaEpoca(e9, e9v), dez(13), dez(16)); m.Modo != MetaDiaria {
		t.Errorf("E9 em 13/12: %+v; quero diária", m)
	}
	r := Registros{dez(14): 100, dez(15): 100}
	if c, _ := MontarHojeSemSequencia([]Atividade{e9}, map[int64]Registros{1: r}, map[int64][]VersaoMeta{1: e9v}, dez(16), dez(16)).Card(1); c.NaSemana != 2 || c.Secao != SecaoParaHoje {
		t.Errorf("E9 hoje: %d na semana, seção %d; quero 2 de 3, Para hoje", c.NaSemana, c.Secao)
	}
}

func mais1(r Registros, d Data, v Centesimos) Registros {
	out := Registros{d: v}
	for k, x := range r {
		if k != d {
			out[k] = x
		}
	}
	return out
}
