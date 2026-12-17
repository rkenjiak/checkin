package domain

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// Bordas de datas (CI-21; RN-01, RN-02, Q10, E2, E4):
//   - virada do dia UTC × America/Sao_Paulo (fuso fixo, Q10);
//   - semana que atravessa o ano (seg–dom, nunca por número de semana);
//   - 29/02/2028 (bissexto) e meses de 28 a 31 dias.

func TestBordasDatas_ViradaUTCSaoPaulo(t *testing.T) {
	outroFuso := time.FixedZone("UTC+9", 9*60*60)

	casos := []struct {
		nome     string
		instante time.Time
		quero    Data
		queroBR  string
	}{
		{
			nome:     "dia comum 23:59:59.999999999 SP (02:59:59 UTC)",
			instante: time.Date(2026, 12, 17, 2, 59, 59, 999_999_999, time.UTC),
			quero:    NovaData(2026, time.December, 16),
			queroBR:  "16/12/2026",
		},
		{
			nome:     "dia comum 00:00:00 SP (03:00:00 UTC)",
			instante: time.Date(2026, 12, 17, 3, 0, 0, 0, time.UTC),
			quero:    NovaData(2026, time.December, 17),
			queroBR:  "17/12/2026",
		},
		{
			nome:     "virada de mês de 30 dias: 23:59:59 SP de 30/11",
			instante: time.Date(2026, 12, 1, 2, 59, 59, 0, time.UTC),
			quero:    NovaData(2026, time.November, 30),
			queroBR:  "30/11/2026",
		},
		{
			nome:     "virada de mês de 30 dias: 00:00:00 SP de 01/12",
			instante: time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC),
			quero:    NovaData(2026, time.December, 1),
			queroBR:  "01/12/2026",
		},
		{
			nome:     "virada do ano: 23:59:59 SP de 31/12/2026",
			instante: time.Date(2027, 1, 1, 2, 59, 59, 999_999_999, time.UTC),
			quero:    NovaData(2026, time.December, 31),
			queroBR:  "31/12/2026",
		},
		{
			nome:     "virada do ano: 00:00:00 SP de 01/01/2027",
			instante: time.Date(2027, 1, 1, 3, 0, 0, 0, time.UTC),
			quero:    NovaData(2027, time.January, 1),
			queroBR:  "01/01/2027",
		},
		{
			nome:     "virada de fev não bissexto: 23:59:59 SP de 28/02/2027",
			instante: time.Date(2027, 3, 1, 2, 59, 59, 0, time.UTC),
			quero:    NovaData(2027, time.February, 28),
			queroBR:  "28/02/2027",
		},
		{
			nome:     "virada de fev não bissexto: 00:00:00 SP de 01/03/2027",
			instante: time.Date(2027, 3, 1, 3, 0, 0, 0, time.UTC),
			quero:    NovaData(2027, time.March, 1),
			queroBR:  "01/03/2027",
		},
		{
			nome:     "bissexto 2028: 23:59:59 SP de 28/02/2028",
			instante: time.Date(2028, 2, 29, 2, 59, 59, 0, time.UTC),
			quero:    NovaData(2028, time.February, 28),
			queroBR:  "28/02/2028",
		},
		{
			nome:     "bissexto 2028: 00:00:00 SP de 29/02/2028",
			instante: time.Date(2028, 2, 29, 3, 0, 0, 0, time.UTC),
			quero:    NovaData(2028, time.February, 29),
			queroBR:  "29/02/2028",
		},
		{
			nome:     "bissexto 2028: 23:59:59 SP de 29/02/2028",
			instante: time.Date(2028, 3, 1, 2, 59, 59, 999_999_999, time.UTC),
			quero:    NovaData(2028, time.February, 29),
			queroBR:  "29/02/2028",
		},
		{
			nome:     "bissexto 2028: 00:00:00 SP de 01/03/2028",
			instante: time.Date(2028, 3, 1, 3, 0, 0, 0, time.UTC),
			quero:    NovaData(2028, time.March, 1),
			queroBR:  "01/03/2028",
		},
		{
			nome:     "instante em outro fuso ainda usa America/Sao_Paulo (Q10)",
			instante: time.Date(2026, 12, 17, 2, 59, 0, 0, time.UTC).In(outroFuso),
			quero:    NovaData(2026, time.December, 16),
			queroBR:  "16/12/2026",
		},
	}

	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := DataDe(c.instante); got != c.quero {
				t.Errorf("DataDe(%s) = %s, quero %s", c.instante, got, c.quero)
			}
			if got := DataCalendario(c.instante); got != c.quero.String() {
				t.Errorf("DataCalendario(%s) = %q, quero %q", c.instante, got, c.quero.String())
			}
			if got := FormatarDataBR(c.instante); got != c.queroBR {
				t.Errorf("FormatarDataBR(%s) = %q, quero %q", c.instante, got, c.queroBR)
			}
		})
	}
}

// E2 na fronteira exata 02:59:59 UTC (23:59:59 SP) vs 03:00:00 UTC (00:00:00 SP)
// para validação de check-in, sequência diária, virada de semana (dom → seg) e
// contagem mensal de Sem meta na virada do ano.
func TestBordasDatas_E2FronteiraSequenciaEHoje(t *testing.T) {
	antesVirada := DataDe(time.Date(2026, 12, 17, 2, 59, 59, 0, time.UTC)) // 16/12 SP
	naVirada := DataDe(time.Date(2026, 12, 17, 3, 0, 0, 0, time.UTC))      // 17/12 SP

	// Validação da data do check-in: 17/12 ainda é futuro às 02:59:59 UTC.
	if _, err := ValidarDataCheckin("2026-12-16", antesVirada); err != nil {
		t.Errorf("16/12 às 23:59:59 SP deveria ser válido: %v", err)
	}
	if _, err := ValidarDataCheckin("2026-12-17", antesVirada); !errors.Is(err, ErrCheckinFuturo) {
		t.Errorf("17/12 às 23:59:59 SP: erro %v, quero ErrCheckinFuturo", err)
	}
	if _, err := ValidarDataCheckin("2026-12-17", naVirada); err != nil {
		t.Errorf("17/12 às 00:00:00 SP deveria ser válido: %v", err)
	}

	// Diária (E2): 12–15 cumpridos, 16 parcial (750 ml).
	agua := Atividade{ID: 1, Nome: "Água", Tipo: TipoQuantidade, Unidade: "ml", ModoMeta: MetaDiaria, AlvoDia: 2000_00}
	rAgua := Registros{
		dez(12): 2100_00, dez(13): 2000_00, dez(14): 2500_00, dez(15): 2000_00, dez(16): 750_00,
	}
	eAntes := AvaliarSequencia(agua, MetaUnica(agua.Meta()), rAgua, antesVirada)
	if eAntes.Atual != 4 || eAntes.Recorde != 4 || !eAntes.EmRisco {
		t.Errorf("23:59:59 SP: %+v; quero sequência 4, recorde 4, em risco", eAntes)
	}
	eDepois := AvaliarSequencia(agua, MetaUnica(agua.Meta()), rAgua, naVirada)
	if eDepois.Atual != 0 || eDepois.Recorde != 4 || eDepois.EmRisco {
		t.Errorf("00:00:00 SP: %+v; quero sequência 0, recorde 4, sem risco", eDepois)
	}

	// Virada de semana (dom 20/12 23:59:59 SP vs seg 21/12 00:00:00 SP).
	domFim := DataDe(time.Date(2026, 12, 21, 2, 59, 59, 0, time.UTC))
	segInicio := DataDe(time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC))
	semanal := Atividade{ID: 2, Nome: "Academia", Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 3}
	rSem := registros(100, dez(7), dez(9), dez(11), dez(14), dez(16)) // 07–13 ✓; 14–20 tem 2 de 3
	if e := AvaliarSequencia(semanal, MetaUnica(semanal.Meta()), rSem, domFim); e.Atual != 1 || e.Recorde != 1 || !e.EmRisco || e.Faltam != 1 {
		t.Errorf("domingo 23:59:59 SP: %+v; quero sequência 1 em risco, falta 1", e)
	}
	if e := AvaliarSequencia(semanal, MetaUnica(semanal.Meta()), rSem, segInicio); e.Atual != 0 || e.Recorde != 1 || e.EmRisco || e.Faltam != 3 {
		t.Errorf("segunda 00:00:00 SP: %+v; quero sequência 0, recorde 1, faltam 3", e)
	}

	// Virada de mês/ano em Sem meta: 31/12 23:59:59 SP vs 01/01 00:00:00 SP.
	fimDez := DataDe(time.Date(2027, 1, 1, 2, 59, 59, 0, time.UTC))
	inicioJan := DataDe(time.Date(2027, 1, 1, 3, 0, 0, 0, time.UTC))
	semMeta := Atividade{ID: 3, Nome: "Diário", Tipo: TipoSimNao, ModoMeta: MetaSemMeta}
	rSemMeta := registros(100, dez(1), dez(15), dez(31))
	cDez, _ := MontarHoje([]Atividade{semMeta}, map[int64]Registros{3: rSemMeta}, nil, fimDez, fimDez).Card(3)
	cJan, _ := MontarHoje([]Atividade{semMeta}, map[int64]Registros{3: rSemMeta}, nil, inicioJan, inicioJan).Card(3)
	if cDez.DiasNoMes != 3 || cJan.DiasNoMes != 0 {
		t.Errorf("Sem meta na virada do ano: dez=%d, jan=%d; quero 3 e 0", cDez.DiasNoMes, cJan.DiasNoMes)
	}
}

// E4 (RN-02): semana de segunda a domingo atravessando o ano em diferentes
// viradas, sem agrupar por número de semana.
func TestBordasDatas_SemanaAtravessaOAno(t *testing.T) {
	// Todas as 7 datas de cada semana que atravessa o ano devem apontar para a mesma segunda.
	viradas := []struct {
		nome    string
		segunda Data
	}{
		{"2025→2026 (qui 01/01)", NovaData(2025, time.December, 29)},
		{"2026→2027 (sex 01/01, E4)", NovaData(2026, time.December, 28)},
		{"2027→2028 (sáb 01/01)", NovaData(2027, time.December, 27)},
		{"2028→2029 (dom 31/12 fecha a semana)", NovaData(2028, time.December, 25)},
		{"2029→2030 (seg 31/12 abre a semana)", NovaData(2029, time.December, 31)},
	}
	for _, v := range viradas {
		t.Run(v.nome, func(t *testing.T) {
			if v.segunda.DiaSemana() != time.Monday {
				t.Fatalf("%s não é segunda-feira (%v)", v.segunda, v.segunda.DiaSemana())
			}
			for i := range 7 {
				d := v.segunda.SomarDias(i)
				if got := InicioSemana(d); got != v.segunda {
					t.Errorf("InicioSemana(%s) = %s, quero %s", d, got, v.segunda)
				}
			}
			proxSeg := v.segunda.SomarDias(7)
			if got := InicioSemana(proxSeg); got != proxSeg {
				t.Errorf("InicioSemana(%s) = %s, quero %s", proxSeg, got, proxSeg)
			}
		})
	}

	// InicioJanelaHoje em 02/01/2027 precisa voltar para 28/12/2026 (ano anterior).
	if got := InicioJanelaHoje(NovaData(2027, time.January, 2)); got != NovaData(2026, time.December, 28) {
		t.Errorf("InicioJanelaHoje(02/01/2027) = %s, quero 2026-12-28", got)
	}

	// E4 completo em AvaliarPeriodos, AvaliarSequencia, MontarHoje e Fechou.
	semanal2 := Atividade{ID: 1, Nome: "Corrida", Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 2}
	d29 := NovaData(2026, time.December, 29)
	d02 := NovaData(2027, time.January, 2)
	d03 := NovaData(2027, time.January, 3)

	rAntes := registros(100, d29)
	rDepois := registros(100, d29, d02)

	ps := AvaliarPeriodos(MetaSemanal, MetaUnica(semanal2.Meta()), rDepois, d29, d02)
	if len(ps) != 1 || ps[0].Inicio != NovaData(2026, time.December, 28) || ps[0].Fim != d03 ||
		ps[0].Feitos != 2 || ps[0].Estado != PeriodoCumprido {
		t.Fatalf("E4 AvaliarPeriodos = %+v; quero 1 período 28/12–03/01 cumprido com 2", ps)
	}

	cAntes, _ := MontarHoje([]Atividade{semanal2}, map[int64]Registros{1: rAntes}, nil, d02, d02).Card(1)
	cDepois, _ := MontarHoje([]Atividade{semanal2}, map[int64]Registros{1: rDepois}, nil, d02, d02).Card(1)
	if cAntes.NaSemana != 1 || cDepois.NaSemana != 2 || cDepois.Secao != SecaoParaHoje || Fechou(cAntes, cDepois) != FechouSemana {
		t.Errorf("E4 em 02/01: antes=%+v depois=%+v fechou=%d", cAntes, cDepois, Fechou(cAntes, cDepois))
	}
	if cDepois.Sequencia.Atual != 1 || cDepois.Sequencia.Recorde != 1 || cDepois.Sequencia.FeitosAtual != 2 {
		t.Errorf("E4 sequência em 02/01: %+v", cDepois.Sequencia)
	}
	cDom, _ := MontarHoje([]Atividade{semanal2}, map[int64]Registros{1: rDepois}, nil, d03, d03).Card(1)
	if cDom.Secao != SecaoForaDeHoje || !cDom.BatidaAntes || cDom.NaSemana != 2 {
		t.Errorf("E4 em 03/01 (cumprida antes): %+v; quero ForaDeHoje, BatidaAntes=true, NaSemana=2", cDom)
	}

	// 4 semanas contínuas atravessando 2026 → 2027 sem duplicação nem quebra.
	r4 := registros(100,
		NovaData(2026, time.December, 14), NovaData(2026, time.December, 17), // 14–20/12
		NovaData(2026, time.December, 21), NovaData(2026, time.December, 26), // 21–27/12
		NovaData(2026, time.December, 29), NovaData(2027, time.January, 2), // 28/12–03/01
		NovaData(2027, time.January, 5), NovaData(2027, time.January, 8), // 04–10/01
	)
	if e := AvaliarSequencia(semanal2, MetaUnica(semanal2.Meta()), r4, NovaData(2027, time.January, 9)); e.Atual != 4 || e.Recorde != 4 {
		t.Errorf("4 semanas atravessando o ano: %+v; quero 4 e 4", e)
	}

	// Mudança de X em 01/01/2027 (de 3 para 2): semana 28/12–03/01 usa X = 2
	// (vigente em min(03/01, hoje)), enquanto 21–27/12 continua com X = 3.
	aMuda := Atividade{
		ID: 1, Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 2,
		MetaDesde: NovaData(2027, time.January, 1),
	}
	versoes := []VersaoMeta{{
		Meta:  Meta{Modo: MetaSemanal, AlvoDia: 100, VezesSemana: 3},
		Desde: NovaData(2026, time.December, 1),
		Ate:   NovaData(2027, time.January, 1),
	}}
	rMuda := registros(100,
		NovaData(2026, time.December, 22), NovaData(2026, time.December, 24), // 21–27/12: 2 de 3 → ✗
		NovaData(2026, time.December, 30), NovaData(2027, time.January, 2), // 28/12–03/01: 2 de 2 → ✓
	)
	if e := AvaliarSequencia(aMuda, MetaDaEpoca(aMuda, versoes), rMuda, NovaData(2027, time.January, 4)); e.Atual != 1 || e.Recorde != 1 || !e.EmRisco {
		t.Errorf("troca de X na virada do ano: %+v; quero sequência 1 em risco", e)
	}

	// Diária e Dias fixos atravessando 31/12/2026 → 01/01/2027.
	diaria := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100}
	rDia := registros(100, NovaData(2026, time.December, 30), NovaData(2026, time.December, 31), NovaData(2027, time.January, 1))
	if e := AvaliarSequencia(diaria, MetaUnica(diaria.Meta()), rDia, NovaData(2027, time.January, 1)); e.Atual != 3 || e.Recorde != 3 {
		t.Errorf("diária na virada do ano: %+v; quero 3 e 3", e)
	}
	quiSex := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiasFixos, AlvoDia: 100, DiasSemana: BitDia(time.Thursday) | BitDia(time.Friday)}
	rFixos := registros(100, NovaData(2026, time.December, 31), NovaData(2027, time.January, 1)) // qui 31/12 e sex 01/01
	if e := AvaliarSequencia(quiSex, MetaUnica(quiSex.Meta()), rFixos, NovaData(2027, time.January, 2)); e.Atual != 2 || e.Recorde != 2 {
		t.Errorf("dias fixos na virada do ano: %+v; quero 2 e 2", e)
	}
}

// 29/02/2028 (terça-feira, ano bissexto) em calendário, validação, todos os
// modos de sequência, Hoje e versionamento de meta.
func TestBordasDatas_Bissexto29Fev2028(t *testing.T) {
	fev28 := NovaData(2028, time.February, 28)
	fev29 := NovaData(2028, time.February, 29)
	mar01 := NovaData(2028, time.March, 1)

	// Parse, formatação e dia da semana.
	lida, err := ParseData("2028-02-29")
	if err != nil || lida != fev29 {
		t.Fatalf("ParseData(2028-02-29) = %s, %v; quero %s", lida, err, fev29)
	}
	if fev29.FormatarBR() != "29/02/2028" || fev29.DiaSemana() != time.Tuesday {
		t.Errorf("29/02/2028: BR=%q, DiaSemana=%v; quero 29/02/2028 e Tuesday", fev29.FormatarBR(), fev29.DiaSemana())
	}
	if _, err := ParseData("2000-02-29"); err != nil {
		t.Errorf("2000-02-29 (secular divisível por 400) deveria ser válido: %v", err)
	}
	for _, invalida := range []string{"2026-02-29", "2027-02-29", "2100-02-29", "2028-02-30"} {
		if _, err := ParseData(invalida); err == nil {
			t.Errorf("ParseData(%q) deveria falhar", invalida)
		}
		if _, err := ValidarDataCheckin(invalida, mar01); !errors.Is(err, ErrCheckinData) {
			t.Errorf("ValidarDataCheckin(%q) = %v, quero ErrCheckinData", invalida, err)
		}
	}
	if d, err := ValidarDataCheckin("2028-02-29", fev29); err != nil || d != fev29 {
		t.Errorf("ValidarDataCheckin(2028-02-29) = %s, %v", d, err)
	}

	// Aritmética e semanas ao redor de 29/02/2028.
	if fev28.SomarDias(1) != fev29 || fev29.SomarDias(1) != mar01 || mar01.SomarDias(-1) != fev29 || fev29.SomarDias(-1) != fev28 {
		t.Error("SomarDias ao redor de 29/02/2028 incoerente")
	}
	if InicioSemana(fev29) != fev28 || InicioSemana(mar01) != fev28 {
		t.Errorf("InicioSemana: fev29=%s, mar01=%s; quero %s", InicioSemana(fev29), InicioSemana(mar01), fev28)
	}
	if got := InicioJanelaHoje(mar01); got != fev28 {
		t.Errorf("InicioJanelaHoje(01/03/2028) = %s, quero 2028-02-28", got)
	}

	// Diária atravessando 28/02 → 29/02 → 01/03; faltar em 29/02 quebra.
	diaria := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100}
	if e := AvaliarSequencia(diaria, MetaUnica(diaria.Meta()), registros(100, fev28, fev29, mar01), mar01); e.Atual != 3 || e.Recorde != 3 {
		t.Errorf("diária com 29/02: %+v; quero 3 e 3", e)
	}
	if e := AvaliarSequencia(diaria, MetaUnica(diaria.Meta()), registros(100, fev28, mar01), mar01); e.Atual != 1 || e.Recorde != 1 {
		t.Errorf("diária faltando 29/02: %+v; quero 1 e 1", e)
	}

	// Dias fixos (terça-feira): 29/02/2028 é terça → exigido.
	tercas := Atividade{ID: 1, Nome: "Treino", Tipo: TipoSimNao, ModoMeta: MetaDiasFixos, AlvoDia: 100, DiasSemana: BitDia(time.Tuesday)}
	fev22 := NovaData(2028, time.February, 22)
	mar07 := NovaData(2028, time.March, 7)
	if e := AvaliarSequencia(tercas, MetaUnica(tercas.Meta()), registros(100, fev22, fev29, mar07), mar07); e.Atual != 3 || e.Recorde != 3 {
		t.Errorf("dias fixos (terças com 29/02): %+v; quero 3 e 3", e)
	}
	if e := AvaliarSequencia(tercas, MetaUnica(tercas.Meta()), registros(100, fev22, mar07), mar07); e.Atual != 1 || e.Recorde != 1 {
		t.Errorf("dias fixos faltando 29/02: %+v; quero 1 e 1", e)
	}
	cFev29, _ := MontarHoje([]Atividade{tercas}, map[int64]Registros{1: registros(100, fev22)}, nil, fev29, fev29).Card(1)
	if !cFev29.Programado || cFev29.Secao != SecaoParaHoje || cFev29.Proxima != time.Tuesday {
		t.Errorf("card de terça em 29/02/2028: %+v", cFev29)
	}

	// X por semana: 29/02 e 01/03 pertencem à mesma semana (28/02–05/03/2028).
	semanal := Atividade{ID: 2, Nome: "Natação", Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 2}
	if e := AvaliarSequencia(semanal, MetaUnica(semanal.Meta()), registros(100, fev29, mar01), mar01); e.Atual != 1 || e.Recorde != 1 || e.FeitosAtual != 2 {
		t.Errorf("semanal em 29/02 + 01/03: %+v; quero sequência 1, feitos 2", e)
	}

	// Meta alterada em 29/02/2028: 28/02 usa meta antiga, 29/02 e 01/03 usam a nova.
	aVersao := Atividade{Tipo: TipoContagem, ModoMeta: MetaDiaria, AlvoDia: 8_00, MetaDesde: fev29}
	versoes := []VersaoMeta{{Meta: Meta{Modo: MetaDiaria, AlvoDia: 5_00}, Desde: NovaData(2028, time.February, 1), Ate: fev29}}
	rVersao := Registros{fev28: 5_00, fev29: 8_00, mar01: 8_00}
	if e := AvaliarSequencia(aVersao, MetaDaEpoca(aVersao, versoes), rVersao, mar01); e.Atual != 3 || e.Recorde != 3 {
		t.Errorf("meta alterada em 29/02/2028: %+v; quero 3 e 3", e)
	}
}

// Meses de 28, 29, 30 e 31 dias: fronteira do último dia, rejeição do dia
// inexistente, InicioMes, InicioSemana, sequência diária e DiasNoMes (Sem meta).
func TestBordasDatas_Meses28A31Dias(t *testing.T) {
	meses := []struct {
		ano  int
		mes  time.Month
		dias int
	}{
		{2027, time.January, 31},
		{2027, time.February, 28},
		{2028, time.February, 29},
		{2027, time.March, 31},
		{2027, time.April, 30},
		{2027, time.May, 31},
		{2027, time.June, 30},
		{2027, time.July, 31},
		{2027, time.August, 31},
		{2027, time.September, 30},
		{2027, time.October, 31},
		{2027, time.November, 30},
		{2027, time.December, 31},
	}

	diaria := Atividade{ID: 1, Nome: "Ler", Tipo: TipoSimNao, ModoMeta: MetaDiaria, AlvoDia: 100}
	semMeta := Atividade{ID: 2, Nome: "Notas", Tipo: TipoSimNao, ModoMeta: MetaSemMeta}

	for _, m := range meses {
		nome := fmt.Sprintf("%04d-%02d_%ddias", m.ano, int(m.mes), m.dias)
		t.Run(nome, func(t *testing.T) {
			primeiro := NovaData(m.ano, m.mes, 1)
			ultimo := NovaData(m.ano, m.mes, m.dias)
			proxPrimeiro := ultimo.SomarDias(1)
			antUltimo := primeiro.SomarDias(-1)

			// Último dia do mês existe; dia seguinte é 1 do próximo mês.
			if _, err := ParseData(ultimo.String()); err != nil {
				t.Fatalf("ParseData(%s) falhou: %v", ultimo, err)
			}
			if proxPrimeiro.Dia() != 1 || InicioMes(ultimo) != primeiro {
				t.Errorf("fronteira do mês: ultimo=%s, prox=%s, InicioMes=%s", ultimo, proxPrimeiro, InicioMes(ultimo))
			}

			// Dia m.dias+1 do mesmo mês não existe.
			inexistente := fmt.Sprintf("%04d-%02d-%02d", m.ano, int(m.mes), m.dias+1)
			if _, err := ParseData(inexistente); err == nil {
				t.Errorf("ParseData(%q) deveria falhar", inexistente)
			}
			if _, err := ValidarDataCheckin(inexistente, proxPrimeiro); !errors.Is(err, ErrCheckinData) {
				t.Errorf("ValidarDataCheckin(%q) = %v, quero ErrCheckinData", inexistente, err)
			}

			// Preenche o mês inteiro + bordas (mês anterior e próximo).
			rMes := Registros{}
			for d := primeiro; !d.Depois(ultimo); d = d.SomarDias(1) {
				seg := InicioSemana(d)
				if seg.DiaSemana() != time.Monday || seg.Depois(d) || d.Depois(seg.SomarDias(6)) {
					t.Fatalf("InicioSemana(%s) = %s inválido", d, seg)
				}
				rMes[d] = 100
			}
			rComBordas := Registros{antUltimo: 100, proxPrimeiro: 100}
			for d, v := range rMes {
				rComBordas[d] = v
			}

			// Diária cobrindo todos os dias do mês + dia 1 do próximo: m.dias + 1.
			rMesEProx := Registros{proxPrimeiro: 100}
			for d, v := range rMes {
				rMesEProx[d] = v
			}
			if e := AvaliarSequencia(diaria, MetaUnica(diaria.Meta()), rMesEProx, proxPrimeiro); e.Atual != m.dias+1 || e.Recorde != m.dias+1 {
				t.Errorf("diária mês inteiro + 1: %+v; quero %d", e, m.dias+1)
			}

			// Sem meta: no último dia do mês conta exatamente m.dias (ignora mês anterior e futuro);
			// no dia 1 do próximo mês conta exatamente 1.
			cUltimo, _ := MontarHoje([]Atividade{semMeta}, map[int64]Registros{2: rComBordas}, nil, ultimo, ultimo).Card(2)
			if cUltimo.DiasNoMes != m.dias {
				t.Errorf("DiasNoMes em %s = %d, quero %d", ultimo, cUltimo.DiasNoMes, m.dias)
			}
			cProx, _ := MontarHoje([]Atividade{semMeta}, map[int64]Registros{2: rComBordas}, nil, proxPrimeiro, proxPrimeiro).Card(2)
			if cProx.DiasNoMes != 1 {
				t.Errorf("DiasNoMes em %s = %d, quero 1", proxPrimeiro, cProx.DiasNoMes)
			}
		})
	}
}
