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
		{"sem registro nenhum", diaria, nil, dez(16), 0, 0, 1, false, true},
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
	c, _ := MontarHoje([]Atividade{a}, map[int64]Registros{1: r}, nil, dez(16), dez(16)).Card(1)
	if c.DiasNoMes != 4 || c.Sequencia.TemSequencia || c.Sequencia.Atual != 0 || c.Feito {
		t.Errorf("E10: %+v", c)
	}
}

// E11 (formatação dos totais do domínio) continua em centesimos_test; aqui,
// que o card da Hoje carrega a sequência em hoje mesmo exibindo outro dia.
func TestMontarHoje_SequenciaEmHoje(t *testing.T) {
	a := Atividade{ID: 1, Nome: "Meditar", Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100}
	r := registros(100, dez(13), dez(14), dez(15), dez(16))
	c, _ := MontarHoje([]Atividade{a}, map[int64]Registros{1: r}, nil, dez(15), dez(16)).Card(1)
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
	semanal2 := Atividade{Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 2}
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
		// X por semana (X ≥ 2): feito hoje ou antes nesta semana, a semana
		// ainda não fechou, mas já há progresso: nada de "Comece hoje".
		{"semanal feito hoje", semanal2, registros(100, quarta), false},
		{"semanal feito na segunda", semanal2, registros(100, dez(14)), false},
		{"semanal sem nada na semana", semanal2, registros(100, dez(1)), true},
	}
	for _, c := range casos {
		if got := AvaliarSequencia(c.a, MetaUnica(c.a.Meta()), c.r, quarta).ComeceHoje(); got != c.quero {
			t.Errorf("%s: ComeceHoje = %v, quero %v", c.nome, got, c.quero)
		}
	}
}

// RN-15 / §8.4: na semana, cada dia conta com o alvo vigente nele, só até
// min(domingo, hoje).
func TestAvaliarPeriodos_SemanalDiaADia(t *testing.T) {
	km := func(v Centesimos) Centesimos { return v * 100 }
	// Quantidade, 3x por semana: 5 km até terça, 8 km a partir de quarta.
	alvo := func(d Data) Meta {
		if d.Antes(dez(16)) {
			return Meta{Modo: MetaSemanal, AlvoDia: km(5), VezesSemana: 3}
		}
		return Meta{Modo: MetaSemanal, AlvoDia: km(8), VezesSemana: 3}
	}
	r := Registros{dez(14): km(5), dez(15): km(5), dez(16): km(8)}
	ps := AvaliarPeriodos(MetaSemanal, alvo, r, dez(14), dez(16))
	if len(ps) != 1 || ps[0].Feitos != 3 || ps[0].Estado != PeriodoCumprido {
		t.Errorf("alvo 5→8 km na quarta: semana com 3x cumprida: %+v", ps)
	}
	// Registro depois de hoje (sexta) não conta na semana atual.
	semanal2 := MetaUnica(Meta{Modo: MetaSemanal, AlvoDia: 100, VezesSemana: 2})
	ps = AvaliarPeriodos(MetaSemanal, semanal2, registros(100, dez(14), dez(18)), dez(14), dez(16))
	if len(ps) != 1 || ps[0].Feitos != 1 || ps[0].Estado != PeriodoPendente {
		t.Errorf("registro em 18/12 com hoje 16/12 não conta: %+v", ps)
	}
	// Semana já encerrada: conta até o domingo, não além.
	ps = AvaliarPeriodos(MetaSemanal, semanal2, registros(100, dez(13), dez(14)), dez(7), dez(16))
	if ps[0].Feitos != 1 || ps[0].Estado != PeriodoNaoCumprido {
		t.Errorf("segunda 14/12 não conta na semana 07–13: %+v", ps[0])
	}
	// Troca de modo (RN-18) na quarta 09/12: diária (alvo 10) até terça,
	// 2x por semana (alvo 5) desde quarta. A semana da troca conta inteira,
	// com a meta da semana: 07/12 (5, abaixo do alvo diário antigo) conta.
	trocou := func(d Data) Meta {
		if d.Antes(dez(9)) {
			return Meta{Modo: MetaDiaria, AlvoDia: 10_00}
		}
		return Meta{Modo: MetaSemanal, AlvoDia: 5_00, VezesSemana: 2}
	}
	ps = AvaliarPeriodos(MetaSemanal, trocou, Registros{dez(7): 5_00, dez(10): 5_00}, dez(9), dez(16))
	if len(ps) != 2 || ps[0].Inicio != dez(7) || ps[0].Feitos != 2 || ps[0].Estado != PeriodoCumprido {
		t.Errorf("semana da troca de modo avaliada como semanal: %+v", ps)
	}
}

// E3 e E5 com Contagem e Quantidade: o alvo é comparado em centésimos.
func TestSequencia_ContagemEQuantidade(t *testing.T) {
	segQuaSex := BitDia(time.Monday) | BitDia(time.Wednesday) | BitDia(time.Friday)
	casos := []struct {
		nome          string
		a             Atividade
		r             Registros
		hoje          Data
		seq, faltam   int
		emRisco, pend bool
	}{
		// E3: 2x por semana. Semana 07–13 com 5,00 e 4,99: não cumprida.
		{"E3 quantidade 4,99 não conta", Atividade{Tipo: TipoQuantidade, ModoMeta: MetaSemanal, AlvoDia: 5_00, VezesSemana: 2},
			Registros{dez(7): 5_00, dez(9): 4_99, dez(14): 5_00}, dez(16), 0, 1, false, true},
		{"E3 quantidade 5,00 conta", Atividade{Tipo: TipoQuantidade, ModoMeta: MetaSemanal, AlvoDia: 5_00, VezesSemana: 2},
			Registros{dez(7): 5_00, dez(9): 5_00, dez(14): 5_00}, dez(16), 1, 1, true, true},
		{"E3 contagem 7 de 8 não conta", Atividade{Tipo: TipoContagem, ModoMeta: MetaSemanal, AlvoDia: 8_00, VezesSemana: 2},
			Registros{dez(7): 8_00, dez(9): 7_00, dez(14): 8_00, dez(16): 8_00}, dez(16), 1, 0, false, false},
		// E5: seg/qua/sex. 14/12 com 4,99 quebra; 11/12 com 5,00 vale.
		{"E5 quantidade 4,99 quebra", Atividade{Tipo: TipoQuantidade, ModoMeta: MetaDiasFixos, AlvoDia: 5_00, DiasSemana: segQuaSex},
			Registros{dez(11): 5_00, dez(14): 4_99}, dez(16), 0, 1, false, true},
		{"E5 quantidade 5,00 mantém", Atividade{Tipo: TipoQuantidade, ModoMeta: MetaDiasFixos, AlvoDia: 5_00, DiasSemana: segQuaSex},
			Registros{dez(11): 5_00, dez(14): 5_00}, dez(16), 2, 1, true, true},
		{"E5 contagem 7 de 8 hoje fica pendente", Atividade{Tipo: TipoContagem, ModoMeta: MetaDiasFixos, AlvoDia: 8_00, DiasSemana: segQuaSex},
			Registros{dez(14): 8_00, dez(16): 7_00}, dez(16), 1, 1, true, true},
	}
	for _, c := range casos {
		e := AvaliarSequencia(c.a, MetaUnica(c.a.Meta()), c.r, c.hoje)
		if e.Atual != c.seq || e.EmRisco != c.emRisco || e.AtualPendente != c.pend || (e.AtualPendente && e.Faltam != c.faltam) {
			t.Errorf("%s: %+v; quero sequência %d, risco %v, pendente %v, faltam %d", c.nome, e, c.seq, c.emRisco, c.pend, c.faltam)
		}
	}
}

// RN-18: com sequencia_desde, só os períodos a partir do que o contém.
func TestAvaliarSequencia_SequenciaDesde(t *testing.T) {
	diaria := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100, SequenciaDesde: dez(14)}
	r := registros(100, dez(1), dez(2), dez(3), dez(4), dez(5), dez(10), dez(11), dez(12), dez(13), dez(14), dez(15))
	if e := AvaliarSequencia(diaria, MetaUnica(diaria.Meta()), r, dez(16)); e.Atual != 2 || e.Recorde != 2 || !e.EmRisco {
		t.Errorf("diária desde 14/12: %+v; quero 2, recorde 2 (o bloco de 01–05 ficou antes)", e)
	}
	// Semanal com a troca numa quarta (09/12): a semana 07–13 conta inteira,
	// inclusive os registros de segunda e terça.
	semanal := Atividade{Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 2, SequenciaDesde: dez(9)}
	r = registros(100, dez(1), dez(2), dez(7), dez(8), dez(14))
	if e := AvaliarSequencia(semanal, MetaUnica(semanal.Meta()), r, dez(16)); e.Atual != 1 || e.Recorde != 1 || e.Faltam != 1 {
		t.Errorf("semanal desde quarta 09/12: %+v; quero 1 (07–13), recorde 1", e)
	}
	// sequencia_desde depois de hoje (relógio adiantado): nada do passado
	// conta; o período de hoje é avaliado como o primeiro.
	futuro := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100, SequenciaDesde: dez(17)}
	r = registros(100, dez(13), dez(14), dez(15))
	if e := AvaliarSequencia(futuro, MetaUnica(futuro.Meta()), r, dez(16)); e.Atual != 0 || e.Recorde != 0 || !e.AtualPendente || e.EmRisco || !e.ComeceHoje() {
		t.Errorf("sequencia_desde > hoje: %+v", e)
	}
	r[dez(16)] = 100
	if e := AvaliarSequencia(futuro, MetaUnica(futuro.Meta()), r, dez(16)); e.Atual != 1 || e.Recorde != 1 {
		t.Errorf("sequencia_desde > hoje, feito hoje: %+v", e)
	}
}

// E2: hoje vem do instante em America/Sao_Paulo (DataDe), não do UTC.
func TestAvaliarSequencia_E2ViradaDoDia(t *testing.T) {
	agua := Atividade{Tipo: TipoQuantidade, Unidade: "ml", ModoMeta: MetaDiaria, AlvoDia: 2000_00}
	r := Registros{
		dez(10): 2000_00, dez(11): 1800_00, dez(12): 2100_00, dez(13): 2000_00,
		dez(14): 2500_00, dez(15): 2000_00, dez(16): 750_00,
	}
	// 03:30 UTC = 00:30 de 17/12 em SP: 16/12 fechou com 750.
	if e := AvaliarSequencia(agua, MetaUnica(agua.Meta()), r, DataDe(time.Date(2026, 12, 17, 3, 30, 0, 0, time.UTC))); e.Atual != 0 || e.Recorde != 4 || e.EmRisco {
		t.Errorf("03:30 UTC (17/12 em SP): %+v; quero 0, recorde 4", e)
	}
	// 02:59 UTC = 23:59 de 16/12 em SP: ainda dá tempo.
	if e := AvaliarSequencia(agua, MetaUnica(agua.Meta()), r, DataDe(time.Date(2026, 12, 17, 2, 59, 0, 0, time.UTC))); e.Atual != 4 || !e.EmRisco || e.Faltam != 1 {
		t.Errorf("02:59 UTC (16/12 em SP): %+v; quero 4 em risco", e)
	}
}

// Sem registro nenhum é como uma sequência quebrada: o período atual
// pendente, com o que falta (CI-22).
func TestAvaliarSequencia_SemRegistro(t *testing.T) {
	semanal := Atividade{Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 3}
	sexta := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiasFixos, AlvoDia: 100, DiasSemana: BitDia(time.Friday)}
	diaria := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100}
	quebrada := AvaliarSequencia(diaria, MetaUnica(diaria.Meta()), registros(100, dez(10)), dez(16))
	if e := AvaliarSequencia(diaria, MetaUnica(diaria.Meta()), nil, dez(16)); e.AtualPendente != quebrada.AtualPendente || e.Faltam != quebrada.Faltam || e.Atual != 0 || e.Recorde != 0 {
		t.Errorf("diária sem registro: %+v; quebrada: %+v", e, quebrada)
	}
	if e := AvaliarSequencia(semanal, MetaUnica(semanal.Meta()), nil, dez(16)); !e.AtualPendente || e.Faltam != 3 || e.EmRisco {
		t.Errorf("semanal sem registro: %+v; quero pendente, faltam 3", e)
	}
	if e := AvaliarSequencia(sexta, MetaUnica(sexta.Meta()), nil, dez(16)); e.AtualPendente || e.Atual != 0 {
		t.Errorf("dias fixos fora do dia, sem registro: %+v", e)
	}
	// Só um registro depois de hoje: igual a sem registro.
	if e := AvaliarSequencia(diaria, MetaUnica(diaria.Meta()), registros(100, dez(18)), dez(16)); e.Atual != 0 || e.Recorde != 0 || !e.AtualPendente || e.Faltam != 1 {
		t.Errorf("só registro futuro: %+v", e)
	}
}

// RNF (página Hoje < 200 ms): a Hoje completa com 100 atividades e ~10
// anos de registros diários cada uma.
func BenchmarkMontarHoje_100Atividades10Anos(b *testing.B) {
	hoje := dez(16)
	modos := []Atividade{
		{Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100},
		{Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 3},
		{Tipo: TipoSimNao, ModoMeta: MetaDiasFixos, AlvoDia: 100, DiasSemana: BitDia(time.Monday) | BitDia(time.Thursday)},
		{Tipo: TipoQuantidade, ModoMeta: MetaDiaria, AlvoDia: 5_00},
	}
	var atividades []Atividade
	regs := map[int64]Registros{}
	for i := range 100 {
		a := modos[i%len(modos)]
		a.ID = int64(i + 1)
		atividades = append(atividades, a)
		r := Registros{}
		for d := hoje.SomarDias(-3650); !d.Depois(hoje); d = d.SomarDias(1) {
			if (d.DiaSemana()+time.Weekday(i))%7 != 0 { // uma falta por semana
				r[d] = 5_00
			}
		}
		regs[a.ID] = r
	}
	b.ResetTimer()
	for b.Loop() {
		MontarHoje(atividades, regs, nil, hoje, hoje)
	}
}
