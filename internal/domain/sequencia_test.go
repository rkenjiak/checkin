package domain

import (
	"testing"
	"time"
)

// Exemplos de docs/REQUISITOS.md §9 (hoje = qua 16/12/2026, salvo indicação)
// como casos de tabela do motor de períodos, com a meta atual (MetaUnica).
func TestSequenciaERecorde_Exemplos(t *testing.T) {
	jan := func(d int) Data { return NovaData(2027, time.January, d) }
	nov := func(d int) Data { return NovaData(2026, time.November, d) }
	// E1: Diária, quantidade, alvo 2.000 ml (centésimos).
	e1 := Registros{
		dez(10): 2000_00, dez(11): 1800_00, dez(12): 2100_00, dez(13): 2000_00,
		dez(14): 2500_00, dez(15): 2000_00, dez(16): 750_00,
	}
	com := func(r Registros, d Data, v Centesimos) Registros {
		out := Registros{}
		for k, x := range r {
			out[k] = x
		}
		out[d] = v
		return out
	}
	agua := Atividade{Tipo: TipoQuantidade, Unidade: "ml", ModoMeta: MetaDiaria, AlvoDia: 2000_00}
	// E3: X por semana (3x, sim/não).
	semanal3 := Atividade{Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 3}
	e3 := registros(100,
		nov(23), nov(25), // 23–29/11: 2 → ✗
		nov(30), dez(2), dez(4), // 30/11–06/12: 3 → ✓
		dez(7), dez(8), dez(9), dez(10), // 07–13/12: 4 → ✓
		dez(14), dez(16), // 14–20/12: 2 → pendente
	)
	// E5: Dias fixos seg/qua/sex (sim/não); sábado e terça são extras.
	segQuaSex := BitDia(time.Monday) | BitDia(time.Wednesday) | BitDia(time.Friday)
	fixos := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiasFixos, AlvoDia: 100, DiasSemana: segQuaSex}
	e5 := registros(100, dez(7), dez(9), dez(12), dez(14), dez(15))
	// E12: diária sim/não criada em 16/12, registros retroativos 13–15.
	diaria := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100}

	casos := []struct {
		nome                  string
		a                     Atividade
		r                     Registros
		hoje                  Data
		seq, rec, faltam      int
		emRisco, temSequencia bool
	}{
		{"E1 hoje pendente", agua, e1, dez(16), 4, 4, 1, true, true},
		{"E1 hoje chega a 2.000", agua, com(e1, dez(16), 2000_00), dez(16), 5, 5, 0, false, true},
		{"E2 virada do dia: 16/12 fechou com 750", agua, e1, dez(17), 0, 4, 1, false, true},
		{"E3 semana atual pendente", semanal3, e3, dez(16), 2, 2, 1, true, true},
		{"E3 feito também em 18/12", semanal3, com(e3, dez(18), 100), dez(18), 3, 3, 0, false, true},
		{"E3 semana anterior não fecha antes de domingo", semanal3, e3, dez(20), 2, 2, 1, true, true},
		{"E3 semana atual encerrada sem cumprir", semanal3, e3, dez(21), 0, 2, 3, false, true},
		{"E4 semana na virada do ano (X = 2)", Atividade{Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 2},
			registros(100, NovaData(2026, time.December, 29), jan(2)), jan(4), 1, 1, 2, true, true},
		{"E5 hoje pendente", fixos, e5, dez(16), 1, 2, 1, true, true},
		{"E5 marcar hoje", fixos, com(e5, dez(16), 100), dez(16), 2, 2, 0, false, true},
		{"E5 dia não programado não quebra", fixos, e5, dez(15), 1, 2, 0, false, true},
		{"E7 correção retroativa de 11/12", agua, com(e1, dez(11), 2000_00), dez(16), 6, 6, 1, true, true},
		{"E10 sem meta", Atividade{Tipo: TipoSimNao, ModoMeta: MetaSemMeta},
			registros(100, dez(1), dez(13), dez(14), dez(15)), dez(16), 0, 0, 0, false, false},
		{"E12 início por registro retroativo", diaria, registros(100, dez(13), dez(14), dez(15)), dez(16), 3, 3, 1, true, true},
		{"sem registro nenhum", diaria, nil, dez(16), 0, 0, 0, false, true},
		{"só hoje feito", diaria, registros(100, dez(16)), dez(16), 1, 1, 0, false, true},
		{"parcial no primeiro dia quebra", agua, Registros{dez(14): 10_00, dez(15): 2000_00}, dez(16), 1, 1, 1, true, true},
	}
	for _, c := range casos {
		e := AvaliarSequencia(c.a, MetaUnica(c.a.Meta()), c.r, c.hoje)
		if e.Atual != c.seq || e.Recorde != c.rec || e.EmRisco != c.emRisco || e.TemSequencia != c.temSequencia {
			t.Errorf("%s: sequência %d, recorde %d, em risco %v, tem %v; quero %d, %d, %v, %v",
				c.nome, e.Atual, e.Recorde, e.EmRisco, e.TemSequencia, c.seq, c.rec, c.emRisco, c.temSequencia)
		}
		if e.AtualPendente && e.Faltam != c.faltam {
			t.Errorf("%s: faltam %d, quero %d", c.nome, e.Faltam, c.faltam)
		}
		if e.Recorde < e.Atual || e.Atual < 0 {
			t.Errorf("%s: recorde %d < sequência %d (RN-20)", c.nome, e.Recorde, e.Atual)
		}
	}
}

// E10 (RN-21): Sem meta mostra os dias do mês com registro, sem sequência.
func TestSemMeta_DiasNoMes(t *testing.T) {
	a := Atividade{ID: 1, Nome: "Ler", Tipo: TipoSimNao, ModoMeta: MetaSemMeta}
	r := registros(100, NovaData(2026, time.November, 30), dez(1), dez(13), dez(14), dez(15))
	c, _ := MontarHoje([]Atividade{a}, map[int64]Registros{1: r}, dez(16), dez(16)).Card(1)
	if c.DiasNoMes != 4 || c.Sequencia.TemSequencia || c.Sequencia.Atual != 0 || c.Feito {
		t.Errorf("E10: %+v", c)
	}
}

// E11 (formatação dos totais do domínio) continua em centesimos_test; aqui,
// que o card da Hoje carrega a sequência em hoje mesmo exibindo outro dia.
func TestMontarHoje_SequenciaEmHoje(t *testing.T) {
	a := Atividade{ID: 1, Nome: "Meditar", Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100}
	r := registros(100, dez(13), dez(14), dez(15), dez(16))
	c, _ := MontarHoje([]Atividade{a}, map[int64]Registros{1: r}, dez(15), dez(16)).Card(1)
	if c.Sequencia.Atual != 4 || !c.Sequencia.NoRecorde() || c.Sequencia.ComeceHoje() {
		t.Errorf("exibindo 15/12, a sequência é a de hoje (4, recorde): %+v", c.Sequencia)
	}
}

func TestAvaliarPeriodos(t *testing.T) {
	semanal := Meta{Modo: MetaSemanal, AlvoDia: 100, VezesSemana: 2}
	ps := AvaliarPeriodos(MetaSemanal, MetaUnica(semanal), registros(100, dez(9), dez(16)), dez(9), dez(16))
	if len(ps) != 2 || ps[0].Inicio != dez(7) || ps[0].Fim != dez(13) || ps[0].Estado != PeriodoNaoCumprido ||
		ps[1].Inicio != dez(14) || ps[1].Feitos != 1 || ps[1].Exigidos != 2 || ps[1].Estado != PeriodoPendente {
		t.Errorf("semanal: a semana inteira que contém o início, a atual pendente: %+v", ps)
	}
	// Dias fixos: só os dias programados viram períodos.
	fixos := Meta{Modo: MetaDiasFixos, AlvoDia: 100, DiasSemana: BitDia(time.Monday) | BitDia(time.Wednesday)}
	ps = AvaliarPeriodos(MetaDiasFixos, MetaUnica(fixos), registros(100, dez(14), dez(15)), dez(14), dez(17))
	if len(ps) != 2 || ps[0].Inicio != dez(14) || ps[1].Inicio != dez(16) || ps[1].Estado != PeriodoNaoCumprido {
		t.Errorf("dias fixos: %+v", ps)
	}
	if ps := AvaliarPeriodos(MetaDiaria, MetaUnica(Meta{Modo: MetaDiaria, AlvoDia: 100}), nil, Data{}, dez(16)); ps != nil {
		t.Errorf("sem início: %+v", ps)
	}
	if ps := AvaliarPeriodos(MetaSemMeta, MetaUnica(Meta{Modo: MetaSemMeta}), registros(100, dez(16)), dez(16), dez(16)); ps != nil {
		t.Errorf("sem meta: %+v", ps)
	}
	// A meta entra por dia: a CI-20 injeta a meta da época sem mudar o motor.
	porDia := func(d Data) Meta {
		if d.Antes(dez(15)) {
			return Meta{Modo: MetaDiaria, AlvoDia: 600}
		}
		return Meta{Modo: MetaDiaria, AlvoDia: 800}
	}
	ps = AvaliarPeriodos(MetaDiaria, porDia, Registros{dez(14): 700, dez(15): 700}, dez(14), dez(16))
	if ps[0].Estado != PeriodoCumprido || ps[1].Estado != PeriodoNaoCumprido || ps[2].Estado != PeriodoPendente {
		t.Errorf("meta por dia: %+v", ps)
	}
}

func TestInicioAvaliacao(t *testing.T) {
	r := registros(100, dez(13), dez(10), dez(15))
	r[dez(5)] = 0 // valor 0 = sem registro
	if got := InicioAvaliacao(Data{}, r); got != dez(10) {
		t.Errorf("primeiro registro = %s, quero 10/12", got)
	}
	if got := InicioAvaliacao(dez(14), r); got != dez(14) {
		t.Errorf("com sequencia_desde = %s, quero 14/12", got)
	}
	if got := InicioAvaliacao(Data{}, nil); !got.Zero() {
		t.Errorf("sem registro = %s, quero zero", got)
	}
}

func TestSequenciaRecorde_Listas(t *testing.T) {
	c, n, p := PeriodoCumprido, PeriodoNaoCumprido, PeriodoPendente
	lista := func(es ...EstadoPeriodo) []Periodo {
		ps := make([]Periodo, len(es))
		for i, e := range es {
			ps[i].Estado = e
		}
		return ps
	}
	casos := []struct {
		ps       []Periodo
		seq, rec int
	}{
		{nil, 0, 0},
		{lista(p), 0, 0},
		{lista(c, c, n, c), 1, 2},
		{lista(c, c, c, p), 3, 3},
		{lista(c, n, c, c, p), 2, 2},
		{lista(c, c, c, n, p), 0, 3},
		{lista(c, c, c, n), 0, 3},
	}
	for i, k := range casos {
		if s, r := Sequencia(k.ps), Recorde(k.ps); s != k.seq || r != k.rec {
			t.Errorf("caso %d: sequência %d, recorde %d; quero %d, %d", i, s, r, k.seq, k.rec)
		}
	}
}

func TestComeceHoje(t *testing.T) {
	quarta := dez(16)
	diaria := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100}
	sexta := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiasFixos, AlvoDia: 100, DiasSemana: BitDia(time.Friday)}
	quartas := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiasFixos, AlvoDia: 100, DiasSemana: BitDia(time.Wednesday)}
	semMeta := Atividade{Tipo: TipoSimNao, ModoMeta: MetaSemMeta}
	casos := []struct {
		nome  string
		a     Atividade
		r     Registros
		quero bool
	}{
		{"diária sem registro", diaria, nil, true},
		{"diária com sequência", diaria, registros(100, dez(15)), false},
		{"diária quebrada", diaria, registros(100, dez(10)), true},
		{"dias fixos fora do dia", sexta, nil, false},
		{"dias fixos no dia", quartas, nil, true},
		{"sem meta", semMeta, nil, false},
	}
	for _, c := range casos {
		if got := AvaliarSequencia(c.a, MetaUnica(c.a.Meta()), c.r, quarta).ComeceHoje(); got != c.quero {
			t.Errorf("%s: ComeceHoje = %v, quero %v", c.nome, got, c.quero)
		}
	}
}
