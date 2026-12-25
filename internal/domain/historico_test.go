package domain

import (
	"errors"
	"testing"
	"time"
)

// Estados do dia por modo (RF-11, IDENTIDADE_VISUAL §8). hoje = qua 16/12/2026.
func TestStatusDia_PorModo(t *testing.T) {
	hoje := dez(16)
	segQuaSex := BitDia(time.Monday) | BitDia(time.Wednesday) | BitDia(time.Friday)
	diariaQtd := Meta{Modo: MetaDiaria, AlvoDia: 2000_00}
	diariaSN := Meta{Modo: MetaDiaria, AlvoDia: ValorFeito}
	fixosCont := Meta{Modo: MetaDiasFixos, AlvoDia: 8_00, DiasSemana: segQuaSex}
	semanal := Meta{Modo: MetaSemanal, AlvoDia: 5_00, VezesSemana: 3}
	semMeta := Meta{Modo: MetaSemMeta}

	casos := []struct {
		nome   string
		meta   Meta
		r      Registros
		inicio Data
		d      Data
		quer   EstadoDia
	}{
		// Diária (Quantidade)
		{"diária: alvo batido", diariaQtd, Registros{dez(10): 2000_00}, dez(1), dez(10), DiaFeito},
		{"diária: acima do alvo", diariaQtd, Registros{dez(10): 2500_00}, dez(1), dez(10), DiaFeito},
		{"diária: parcial no passado", diariaQtd, Registros{dez(10): 1250_00}, dez(1), dez(10), DiaParcial},
		{"diária: parcial hoje", diariaQtd, Registros{hoje: 750_00}, dez(1), hoje, DiaParcial},
		{"diária: sem registro no passado", diariaQtd, Registros{}, dez(1), dez(10), DiaNaoCumprido},
		{"diária: sem registro hoje", diariaQtd, Registros{}, dez(1), hoje, DiaPendente},
		{"diária: antes do início", diariaQtd, Registros{}, dez(5), dez(4), DiaNeutro},
		{"diária: sem nenhum registro (início zero)", diariaQtd, Registros{}, Data{}, dez(10), DiaNeutro},
		{"diária: hoje sem nenhum registro ainda é pendente", diariaQtd, Registros{}, Data{}, hoje, DiaPendente},
		{"fixos: hoje não programado sem nenhum registro", Meta{Modo: MetaDiasFixos, AlvoDia: 1_00, DiasSemana: BitDia(time.Monday)}, Registros{}, Data{}, hoje, DiaNeutro},
		{"diária: futuro", diariaQtd, Registros{}, dez(1), dez(17), DiaFuturo},
		// Diária (Sim/não): nunca parcial
		{"sim/não: feito", diariaSN, Registros{dez(10): ValorFeito}, dez(1), dez(10), DiaFeito},
		{"sim/não: não cumprido", diariaSN, Registros{}, dez(1), dez(10), DiaNaoCumprido},
		// Dias fixos (Contagem) seg/qua/sex
		{"fixos: programado feito (seg 14)", fixosCont, Registros{dez(14): 8_00}, dez(1), dez(14), DiaFeito},
		{"fixos: programado parcial (sex 11)", fixosCont, Registros{dez(11): 3_00}, dez(1), dez(11), DiaParcial},
		{"fixos: programado sem registro (sex 11)", fixosCont, Registros{}, dez(1), dez(11), DiaNaoCumprido},
		{"fixos: programado hoje (qua 16) sem registro", fixosCont, Registros{}, dez(1), hoje, DiaPendente},
		{"fixos: não programado com registro (ter 15) é extra", fixosCont, Registros{dez(15): 2_00}, dez(1), dez(15), DiaExtra},
		{"fixos: extra mesmo batendo o alvo (sáb 12)", fixosCont, Registros{dez(12): 9_00}, dez(1), dez(12), DiaExtra},
		{"fixos: não programado sem registro (ter 15)", fixosCont, Registros{}, dez(1), dez(15), DiaNeutro},
		{"fixos: futuro programado (sex 18)", fixosCont, Registros{}, dez(1), dez(18), DiaFuturo},
		// X por semana (Contagem): nenhum dia é exigido sozinho
		{"semanal: dia feito", semanal, Registros{dez(14): 5_00}, dez(1), dez(14), DiaFeito},
		{"semanal: dia parcial", semanal, Registros{dez(14): 2_00}, dez(1), dez(14), DiaParcial},
		{"semanal: sem registro no passado", semanal, Registros{}, dez(1), dez(14), DiaNeutro},
		{"semanal: sem registro hoje", semanal, Registros{}, dez(1), hoje, DiaNeutro},
		{"semanal: futuro", semanal, Registros{}, dez(1), dez(20), DiaFuturo},
		// Sem meta
		{"sem meta: com registro", semMeta, Registros{dez(10): 3_00}, dez(1), dez(10), DiaFeito},
		{"sem meta: sem registro", semMeta, Registros{}, dez(1), dez(10), DiaNeutro},
		{"sem meta: hoje sem registro", semMeta, Registros{}, dez(1), hoje, DiaNeutro},
		{"sem meta: futuro", semMeta, Registros{}, dez(1), dez(31), DiaFuturo},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := StatusDia(MetaUnica(c.meta), c.r, c.inicio, c.d, hoje); got != c.quer {
				t.Errorf("StatusDia(%s) = %s, quer %s", c.d, got, c.quer)
			}
		})
	}
}

// O passado é avaliado com a meta da época (RN-14, Q7): aumentar o alvo não
// pinta de parcial um dia que cumpriu o alvo de então; trocar de Diária para
// Dias fixos não torna "não cumprido" um dia que hoje não é programado.
func TestStatusDia_MetaDaEpoca(t *testing.T) {
	hoje := dez(16)
	a := Atividade{
		Tipo: TipoQuantidade, Unidade: "ml", ModoMeta: MetaDiasFixos, AlvoDia: 2500_00,
		DiasSemana: BitDia(time.Monday), MetaDesde: dez(14),
	}
	anteriores := []VersaoMeta{{Meta: Meta{Modo: MetaDiaria, AlvoDia: 2000_00}, Desde: dez(1), Ate: dez(14)}}
	metaEm := MetaDaEpoca(a, anteriores)
	r := Registros{dez(10): 2000_00, dez(14): 2000_00}
	casos := []struct {
		d    Data
		quer EstadoDia
	}{
		{dez(10), DiaFeito},       // 2.000 de 2.000 (meta da época)
		{dez(11), DiaNaoCumprido}, // sexta: Diária exigia
		{dez(14), DiaParcial},     // segunda: 2.000 de 2.500 (meta nova)
		{dez(15), DiaNeutro},      // terça: não programada na meta nova
	}
	for _, c := range casos {
		if got := StatusDia(metaEm, r, dez(10), c.d, hoje); got != c.quer {
			t.Errorf("StatusDia(%s) = %s, quer %s", c.d, got, c.quer)
		}
	}
}

func TestSemanaCumprida(t *testing.T) {
	semanal := MetaUnica(Meta{Modo: MetaSemanal, AlvoDia: ValorFeito, VezesSemana: 3})
	r := registros(ValorFeito, dez(7), dez(9), dez(11), dez(14), dez(16))
	casos := []struct {
		nome      string
		metaEm    MetaNoDia
		seg, hoje Data
		quer      bool
	}{
		{"3 de 3 na semana passada", semanal, dez(7), dez(16), true},
		{"2 de 3 na semana atual", semanal, dez(14), dez(16), false},
		{"semana atual ainda com 2 de 3 em 18/12", semanal, dez(14), dez(18), false},
		{"semana futura", semanal, dez(21), dez(16), false},
		{"outro modo", MetaUnica(Meta{Modo: MetaDiaria, AlvoDia: ValorFeito}), dez(7), dez(16), false},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := SemanaCumprida(c.metaEm, r, c.seg, c.hoje); got != c.quer {
				t.Errorf("SemanaCumprida = %v, quer %v", got, c.quer)
			}
		})
	}
	// Com o registro de 18/12 a semana atual fecha (3 de 3), mesmo antes de domingo.
	if !SemanaCumprida(semanal, mais1(r, dez(18), ValorFeito), dez(14), dez(18)) {
		t.Error("semana com 3 de 3 até hoje deveria estar cumprida")
	}
}

func TestMontarCalendario(t *testing.T) {
	hoje := dez(16)
	semanal := MetaUnica(Meta{Modo: MetaSemanal, AlvoDia: ValorFeito, VezesSemana: 3})
	r := registros(ValorFeito, dez(1), dez(3), dez(5), dez(14))
	c := MontarCalendario(semanal, r, dez(10), hoje)

	if c.Mes != dez(1) {
		t.Fatalf("Mes = %s, quer 2026-12-01", c.Mes)
	}
	// Dezembro de 2026 começa numa terça: 5 linhas, de 30/11 a 03/01.
	if len(c.Semanas) != 5 {
		t.Fatalf("semanas = %d, quer 5", len(c.Semanas))
	}
	if !c.Semanas[0].Dias[0].Vazio() || c.Semanas[0].Dias[1].Data != dez(1) {
		t.Errorf("1ª linha: segunda deveria ser vazia e terça o dia 1: %+v", c.Semanas[0].Dias[:2])
	}
	if d := c.Semanas[4].Dias[3]; d.Data != dez(31) || !c.Semanas[4].Dias[4].Vazio() {
		t.Errorf("última linha: quinta deveria ser 31/12 e sexta vazia: %+v", c.Semanas[4].Dias[3:5])
	}
	if !c.ColunaSemana || !c.Semanas[0].Cumprida || c.Semanas[2].Cumprida {
		t.Errorf("coluna da semana / cumprida: %v %v %v", c.ColunaSemana, c.Semanas[0].Cumprida, c.Semanas[2].Cumprida)
	}
	if d := c.Semanas[2].Dias[2]; !d.Hoje || d.Data != hoje {
		t.Errorf("hoje deveria ser a quarta da 3ª linha: %+v", d)
	}
	if d := c.Semanas[3].Dias[0]; d.Estado != DiaFuturo {
		t.Errorf("21/12 = %s, quer futuro", d.Estado)
	}
	if c.Proximo != (Data{}) || c.Anterior != NovaData(2026, time.November, 1) {
		t.Errorf("vizinhos: anterior %s, próximo %s", c.Anterior, c.Proximo)
	}

	// Mês passado tem "próximo"; o de DataMinimaCheckin não tem "anterior".
	if nov := MontarCalendario(semanal, r, NovaData(2026, time.November, 1), hoje); nov.Proximo != dez(1) {
		t.Errorf("novembro: próximo = %s, quer 2026-12-01", nov.Proximo)
	}
	if c := MontarCalendario(semanal, r, DataMinimaCheckin, hoje); !c.Anterior.Zero() {
		t.Errorf("%s: anterior = %s, quer nenhum", DataMinimaCheckin, c.Anterior)
	}
	// Diária não tem a 8ª coluna.
	if c := MontarCalendario(MetaUnica(Meta{Modo: MetaDiaria, AlvoDia: ValorFeito}), r, hoje, hoje); c.ColunaSemana {
		t.Error("Diária não deveria ter a coluna da semana")
	}
	// Fevereiro de 2027 começa numa segunda: 4 linhas cheias.
	if c := MontarCalendario(semanal, r, NovaData(2027, time.February, 1), NovaData(2027, time.March, 1)); len(c.Semanas) != 4 || c.Semanas[0].Dias[0].Vazio() {
		t.Errorf("fevereiro/2027: %d semanas", len(c.Semanas))
	}
}

func TestParseMes(t *testing.T) {
	hoje := dez(16)
	validos := map[string]Data{
		"2026-12": dez(1),
		"2026-01": NovaData(2026, time.January, 1),
		"2000-01": DataMinimaCheckin, // antes da criação: permitido
	}
	for s, quer := range validos {
		got, err := ParseMes(s, hoje)
		if err != nil || got != quer {
			t.Errorf("ParseMes(%q) = %s, %v; quer %s", s, got, err, quer)
		}
	}
	for _, s := range []string{"2027-01", "2026-13", "2026-1", "1999-12", "dez", "", "2026-12-01", "abcd-ef"} {
		if _, err := ParseMes(s, hoje); !errors.Is(err, ErrMesInvalido) {
			t.Errorf("ParseMes(%q): erro = %v, quer ErrMesInvalido", s, err)
		}
	}
}

// O ?seletor= vai de 2000 ao ano de hoje (#142).
func TestParseAnoSeletor(t *testing.T) {
	hoje := dez(16)
	for s, quer := range map[string]int{"2026": 2026, "2025": 2025, "2000": 2000} {
		if got, err := ParseAnoSeletor(s, hoje); err != nil || got != quer {
			t.Errorf("ParseAnoSeletor(%q) = %d, %v; quer %d", s, got, err, quer)
		}
	}
	for _, s := range []string{"2027", "1999", "26", "", "2026-12", "abcd", "+2026"} {
		if _, err := ParseAnoSeletor(s, hoje); !errors.Is(err, ErrMesInvalido) {
			t.Errorf("ParseAnoSeletor(%q): erro = %v, quer ErrMesInvalido", s, err)
		}
	}
}

func TestMontarHistorico_Numeros(t *testing.T) {
	hoje := dez(16)
	agua := Atividade{ID: 1, Tipo: TipoQuantidade, Unidade: "ml", ModoMeta: MetaDiaria, AlvoDia: 2000_00}
	r := Registros{
		NovaData(2026, time.November, 30): 2000_00,
		dez(1):                            2000_00, dez(2): 500_00, dez(14): 2000_00, dez(15): 2100_00, dez(16): 750_00,
	}
	h := MontarHistorico(agua, nil, r, NovaData(2026, time.November, 1), hoje)
	if h.DiasNoMes != 5 || h.CumpridosNoMes != 3 {
		t.Errorf("dias no mês %d, cumpridos %d; quer 5 e 3", h.DiasNoMes, h.CumpridosNoMes)
	}
	if h.Hoje.Sequencia.Atual != 2 || h.Hoje.Sequencia.Recorde != 2 {
		t.Errorf("sequência %d, recorde %d; quer 2 e 2", h.Hoje.Sequencia.Atual, h.Hoje.Sequencia.Recorde)
	}
	if h.Hoje.Valor != 750_00 || h.Calendario.Mes != NovaData(2026, time.November, 1) {
		t.Errorf("card de hoje %v, mês %s", h.Hoje.Valor, h.Calendario.Mes)
	}
	// Sem registro nenhum: tudo neutro, nada é "não cumprido" (P2).
	vazio := MontarHistorico(agua, nil, nil, hoje, hoje)
	for _, s := range vazio.Calendario.Semanas {
		for _, d := range s.Dias {
			if d.Estado == DiaNaoCumprido {
				t.Fatalf("%s não cumprido sem registro nenhum", d.Data)
			}
		}
	}
}

func TestDescricaoDe(t *testing.T) {
	a := Atividade{Tipo: TipoQuantidade, Unidade: "ml", ModoMeta: MetaDiaria, AlvoDia: 2000_00}
	if got := a.DescricaoDe(Meta{Modo: MetaSemanal, AlvoDia: 1500_00, VezesSemana: 3}); got != "1.500 ml por dia, 3x por semana" {
		t.Errorf("DescricaoDe = %q", got)
	}
	if a.DescricaoDe(a.Meta()) != a.DescricaoMeta() {
		t.Error("DescricaoDe(meta atual) deveria ser DescricaoMeta")
	}
}

// Bordas: virada de ano, mês de 6 semanas e fevereiro bissexto.
func TestMontarCalendario_Bordas(t *testing.T) {
	semanal := MetaUnica(Meta{Modo: MetaSemanal, AlvoDia: ValorFeito, VezesSemana: 3})
	// Semana de 28/12/2026 a 03/01/2027 atravessa o ano: 3 de 3.
	r := registros(ValorFeito, dez(29), dez(31), NovaData(2027, time.January, 2))
	hoje := NovaData(2027, time.January, 15)
	if !SemanaCumprida(semanal, r, dez(28), hoje) {
		t.Error("semana da virada do ano deveria estar cumprida")
	}
	jan := MontarCalendario(semanal, r, hoje, hoje)
	if !jan.Semanas[0].Cumprida || !jan.Semanas[0].Dias[3].Vazio() || jan.Semanas[0].Dias[4].Data != NovaData(2027, time.January, 1) {
		t.Errorf("janeiro/2027, 1ª linha: %+v", jan.Semanas[0])
	}
	if dezembro := MontarCalendario(semanal, r, dez(1), hoje); !dezembro.Semanas[4].Cumprida || dezembro.Proximo != NovaData(2027, time.January, 1) {
		t.Errorf("dezembro/2026: última semana cumprida %v, próximo %s", dezembro.Semanas[4].Cumprida, dezembro.Proximo)
	}

	// Novembro de 2026 começa num domingo: 6 linhas, 30/11 sozinho na última.
	nov := MontarCalendario(semanal, nil, NovaData(2026, time.November, 1), dez(16))
	if len(nov.Semanas) != 6 || nov.Semanas[0].Dias[6].Data != NovaData(2026, time.November, 1) ||
		nov.Semanas[5].Dias[0].Data != NovaData(2026, time.November, 30) || !nov.Semanas[5].Dias[1].Vazio() {
		t.Errorf("novembro/2026: %d linhas", len(nov.Semanas))
	}

	// Fevereiro de 2028 é bissexto e começa numa terça: 5 linhas, 29/02 na terça.
	fev := MontarCalendario(semanal, nil, NovaData(2028, time.February, 1), NovaData(2028, time.March, 10))
	if len(fev.Semanas) != 5 || fev.Semanas[4].Dias[1].Data != NovaData(2028, time.February, 29) || !fev.Semanas[4].Dias[2].Vazio() {
		t.Errorf("fevereiro/2028: %d linhas, última %+v", len(fev.Semanas), fev.Semanas[len(fev.Semanas)-1].Dias)
	}
}

// Troca de modo no meio do mês (E8/E9): Diária até 09/12, X por semana (2x)
// desde 10/12. Antes da semana da troca, cada dia é cobrado; a semana da
// troca conta inteira como semana do modo novo (RN-18): nada de "não
// cumprido" nela, e ela ganha a 8ª coluna.
func TestMontarCalendario_TrocaDeModo(t *testing.T) {
	hoje := dez(16)
	a := Atividade{Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: ValorFeito, VezesSemana: 2,
		MetaDesde: dez(10), SequenciaDesde: dez(10)}
	anteriores := []VersaoMeta{{Meta: Meta{Modo: MetaDiaria, AlvoDia: ValorFeito}, Desde: dez(1), Ate: dez(10)}}
	r := registros(ValorFeito, dez(1), dez(2), dez(11), dez(12))
	c := MontarCalendario(MetaDaEpoca(a, anteriores), r, hoje, hoje)
	casos := map[Data]EstadoDia{
		dez(1): DiaFeito, dez(3): DiaNaoCumprido, // semana de 30/11: Diária
		dez(8): DiaNeutro, dez(11): DiaFeito, dez(14): DiaNeutro, // semana da troca e seguinte: semanal
	}
	for _, s := range c.Semanas {
		for _, d := range s.Dias {
			if quer, ok := casos[d.Data]; ok && d.Estado != quer {
				t.Errorf("%s = %s, quer %s", d.Data, d.Estado, quer)
			}
		}
	}
	if c.Semanas[0].Semanal || !c.Semanas[1].Semanal || !c.Semanas[1].Cumprida || !c.ColunaSemana {
		t.Errorf("semanas: %v/%v cumprida %v", c.Semanas[0].Semanal, c.Semanas[1].Semanal, c.Semanas[1].Cumprida)
	}
}

// Extra não é "cumprido no mês"; em Sem meta, cumpridos = dias com registro.
func TestMontarHistorico_ExtraESemMeta(t *testing.T) {
	hoje := dez(16)
	fixos := Atividade{Tipo: TipoSimNao, ModoMeta: MetaDiasFixos, AlvoDia: ValorFeito, DiasSemana: BitDia(time.Monday)}
	h := MontarHistorico(fixos, nil, registros(ValorFeito, dez(14), dez(15), dez(12)), hoje, hoje)
	if h.CumpridosNoMes != 1 || h.DiasNoMes != 3 {
		t.Errorf("dias fixos: cumpridos %d, dias %d; quer 1 e 3", h.CumpridosNoMes, h.DiasNoMes)
	}
	semMeta := Atividade{Tipo: TipoContagem, ModoMeta: MetaSemMeta}
	h = MontarHistorico(semMeta, nil, Registros{dez(2): 3_00, dez(9): 1_00, NovaData(2026, time.November, 30): 2_00}, hoje, hoje)
	if h.DiasNoMes != 2 || h.CumpridosNoMes != 2 || h.Hoje.Sequencia.TemSequencia {
		t.Errorf("sem meta: dias %d, cumpridos %d, sequência %v", h.DiasNoMes, h.CumpridosNoMes, h.Hoje.Sequencia.TemSequencia)
	}
}
