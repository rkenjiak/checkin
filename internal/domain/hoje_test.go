package domain

import (
	"errors"
	"testing"
	"time"
)

func dez(d int) Data { return NovaData(2026, time.December, d) }

// registros monta os totais: cada dia listado recebe v.
func registros(v Centesimos, dias ...Data) Registros {
	r := Registros{}
	for _, d := range dias {
		r[d] = v
	}
	return r
}

func TestInicioSemana(t *testing.T) {
	casos := map[Data]Data{
		dez(14):                         dez(14), // segunda
		dez(16):                         dez(14), // quarta
		dez(20):                         dez(14), // domingo
		NovaData(2027, time.January, 2): dez(28), // E4: atravessa o ano
		NovaData(2027, time.January, 3): dez(28),
	}
	for d, quero := range casos {
		if got := InicioSemana(d); got != quero {
			t.Errorf("InicioSemana(%s) = %s, quero %s", d, got, quero)
		}
	}
	if got := InicioJanelaHoje(dez(2)); got != NovaData(2026, time.November, 30) {
		t.Errorf("janela de 02/12 = %s (semana começa em novembro)", got)
	}
	if got := InicioJanelaHoje(dez(16)); got != dez(1) {
		t.Errorf("janela de 16/12 = %s (mês começa antes da semana)", got)
	}
}

// RN-16: seção da Hoje por modo (hoje = qua 16/12).
func TestSecaoHoje(t *testing.T) {
	segQuaSex := BitDia(time.Monday) | BitDia(time.Wednesday) | BitDia(time.Friday)
	terQui := BitDia(time.Tuesday) | BitDia(time.Thursday)
	semanal := func(x int) Meta { return Meta{Modo: MetaSemanal, AlvoDia: 100, VezesSemana: x} }
	casos := []struct {
		nome  string
		meta  Meta
		r     Registros
		quero Secao
	}{
		{"diária", Meta{Modo: MetaDiaria, AlvoDia: 100}, nil, SecaoParaHoje},
		{"diária feita", Meta{Modo: MetaDiaria, AlvoDia: 100}, registros(100, dez(16)), SecaoParaHoje},
		{"sem meta", Meta{Modo: MetaSemMeta}, nil, SecaoParaHoje},
		{"dias fixos programada hoje", Meta{Modo: MetaDiasFixos, AlvoDia: 100, DiasSemana: segQuaSex}, nil, SecaoParaHoje},
		{"dias fixos não programada", Meta{Modo: MetaDiasFixos, AlvoDia: 100, DiasSemana: terQui}, nil, SecaoForaDeHoje},
		{"dias fixos não programada mas feita", Meta{Modo: MetaDiasFixos, AlvoDia: 100, DiasSemana: terQui}, registros(100, dez(16)), SecaoForaDeHoje},
		{"3x: 2 antes de hoje (E3)", semanal(3), registros(100, dez(14), dez(15)), SecaoParaHoje},
		{"3x: cumprida hoje continua", semanal(3), registros(100, dez(14), dez(15), dez(16)), SecaoParaHoje},
		{"3x: cumprida antes de hoje", semanal(3), registros(100, dez(13), dez(14), dez(15)), SecaoParaHoje}, // 13 é da semana anterior
		{"2x: cumprida antes de hoje", semanal(2), registros(100, dez(14), dez(15)), SecaoForaDeHoje},
		{"semana anterior não conta", semanal(1), registros(100, dez(13)), SecaoParaHoje},
		{"contagem parcial não cumpre", Meta{Modo: MetaSemanal, AlvoDia: 800, VezesSemana: 1}, registros(500, dez(14)), SecaoParaHoje},
		{"contagem cheia cumpre", Meta{Modo: MetaSemanal, AlvoDia: 800, VezesSemana: 1}, registros(900, dez(14)), SecaoForaDeHoje},
	}
	for _, c := range casos {
		if got := SecaoHoje(MetaUnica(c.meta), dez(16), dez(16), c.r); got != c.quero {
			t.Errorf("%s: seção %d, quero %d", c.nome, got, c.quero)
		}
	}
	// E3: feito também em 18/12 → no próprio 18 continua em "Para hoje"; em 19, sai.
	r := registros(100, dez(14), dez(16), dez(18))
	if SecaoHoje(MetaUnica(semanal(3)), dez(18), dez(18), r) != SecaoParaHoje || SecaoHoje(MetaUnica(semanal(3)), dez(19), dez(19), r) != SecaoForaDeHoje {
		t.Error("E3: cumprida em 18/12 deveria ficar em Para hoje até o fim de 18/12")
	}
}

func TestMontarHoje_ResumoECards(t *testing.T) {
	ativ := func(id int64, nome string, m Meta) Atividade {
		return Atividade{ID: id, Nome: nome, Tipo: TipoSimNao, ModoMeta: m.Modo, AlvoDia: m.AlvoDia, VezesSemana: m.VezesSemana, DiasSemana: m.DiasSemana}
	}
	atividades := []Atividade{
		ativ(1, "Academia", Meta{Modo: MetaSemanal, AlvoDia: 100, VezesSemana: 3}),
		ativ(2, "Corrida", Meta{Modo: MetaDiasFixos, AlvoDia: 100, DiasSemana: BitDia(time.Friday)}),
		ativ(3, "Diário", Meta{Modo: MetaSemMeta}),
		ativ(4, "Meditar", Meta{Modo: MetaDiaria, AlvoDia: 100}),
		ativ(5, "Yoga", Meta{Modo: MetaSemanal, AlvoDia: 100, VezesSemana: 1}),
	}
	regs := map[int64]Registros{
		1: registros(100, dez(14), dez(16)),
		3: registros(100, dez(1), dez(13), dez(16), NovaData(2026, time.November, 30)),
		4: registros(100, dez(16)),
		5: registros(100, dez(15)),
	}
	h := MontarHoje(atividades, regs, nil, dez(16), dez(16))

	nomes := func(cs []CardHoje) (out []string) {
		for _, c := range cs {
			out = append(out, c.Atividade.Nome)
		}
		return out
	}
	if got := nomes(h.ParaHoje); len(got) != 3 || got[0] != "Academia" || got[1] != "Diário" || got[2] != "Meditar" {
		t.Errorf("Para hoje = %v", got)
	}
	if got := nomes(h.ForaDeHoje); len(got) != 2 || got[0] != "Corrida" || got[1] != "Yoga" {
		t.Errorf("Fora de hoje = %v", got)
	}
	// RN-22: Sem meta fica fora; Academia e Meditar feitas hoje.
	if h.Resumo != (ResumoHoje{Feitas: 2, Total: 2}) || !h.Resumo.TudoFeito() {
		t.Errorf("resumo = %+v", h.Resumo)
	}

	academia, _ := h.Card(1)
	if !academia.Feito || academia.NaSemana != 2 || academia.BatidaAntes {
		t.Errorf("Academia = %+v", academia)
	}
	corrida, _ := h.Card(2)
	if corrida.Programado || corrida.Proxima != time.Friday || corrida.Feito {
		t.Errorf("Corrida = %+v", corrida)
	}
	diario, _ := h.Card(3)
	if diario.DiasNoMes != 3 || !diario.Feito {
		t.Errorf("Diário = %+v (30/11 não é deste mês)", diario)
	}
	yoga, _ := h.Card(5)
	if !yoga.BatidaAntes || yoga.NaSemana != 1 {
		t.Errorf("Yoga = %+v", yoga)
	}
	if _, ok := h.Card(99); ok {
		t.Error("Card de id inexistente")
	}

	// Desfeito hoje: 1 de 2, sem "tudo feito".
	regs[4] = Registros{dez(16): 0}
	if h := MontarHoje(atividades, regs, nil, dez(16), dez(16)); h.Resumo != (ResumoHoje{Feitas: 1, Total: 2}) || h.Resumo.TudoFeito() {
		t.Errorf("resumo depois de desfazer = %+v", h.Resumo)
	}
	if (ResumoHoje{}).TudoFeito() {
		t.Error("0 de 0 não é tudo feito")
	}
	if !MontarHoje(nil, nil, nil, dez(16), dez(16)).Vazia() {
		t.Error("sem atividades deveria ser vazia")
	}
}

func TestValidarDataCheckin(t *testing.T) {
	casos := []struct {
		entrada string
		quero   error
	}{
		{"2026-12-16", nil},
		{"2026-12-15", nil},
		{"2000-01-01", nil},
		{"2026-12-17", ErrCheckinFuturo},
		{"1999-12-31", ErrCheckinDataAntiga},
		{"", ErrCheckinData},
		{"16/12/2026", ErrCheckinData},
		{"2026-02-30", ErrCheckinData},
	}
	for _, c := range casos {
		d, err := ValidarDataCheckin(c.entrada, dez(16))
		if !errors.Is(err, c.quero) {
			t.Errorf("%q: erro %v, quero %v", c.entrada, err, c.quero)
		}
		if err == nil && d.String() != c.entrada {
			t.Errorf("%q: data %s", c.entrada, d)
		}
	}
}

// RF-12: a Hoje navega de hoje−7 a hoje; o resto não é um dia da Hoje.
func TestDiaDaHoje(t *testing.T) {
	hoje := dez(16)
	casos := []struct {
		entrada string
		quero   Data
		ok      bool
	}{
		{"", hoje, true},
		{"2026-12-16", hoje, true},
		{"2026-12-15", dez(15), true},
		{"2026-12-09", dez(9), true},  // hoje−7
		{"2026-12-08", Data{}, false}, // hoje−8
		{"2026-12-17", Data{}, false}, // futuro
		{"2025-12-16", Data{}, false},
		{"16/12/2026", Data{}, false},
		{"2026-02-30", Data{}, false},
		{"ontem", Data{}, false},
	}
	for _, c := range casos {
		d, ok := DiaDaHoje(c.entrada, hoje)
		if ok != c.ok || d != c.quero {
			t.Errorf("DiaDaHoje(%q) = %s, %v; quero %s, %v", c.entrada, d, ok, c.quero, c.ok)
		}
	}
	// Atravessa o mês e o ano: em 03/01, hoje−7 é 27/12.
	jan3 := NovaData(2027, time.January, 3)
	if d, ok := DiaDaHoje("2026-12-27", jan3); !ok || d != dez(27) {
		t.Errorf("hoje−7 na virada do ano: %s, %v", d, ok)
	}
	if _, ok := DiaDaHoje("2026-12-26", jan3); ok {
		t.Error("hoje−8 na virada do ano deveria ficar fora")
	}
}

func TestLerFeito(t *testing.T) {
	if v, err := LerFeito("1"); err != nil || v != 100 {
		t.Errorf("1 → %d, %v", v, err)
	}
	if v, err := LerFeito("0"); err != nil || v != 0 {
		t.Errorf("0 → %d, %v", v, err)
	}
	for _, s := range []string{"", "2", "true", "-1"} {
		if _, err := LerFeito(s); !errors.Is(err, ErrCheckinAcao) {
			t.Errorf("%q deveria ser inválido", s)
		}
	}
}

// E2: um registro às 23h59 de 16/12 em São Paulo (02h59 de 17/12 em UTC)
// entra em 16/12.
func TestDataDe_ViradaDoDiaEmSaoPaulo(t *testing.T) {
	if got := DataDe(time.Date(2026, 12, 17, 2, 59, 0, 0, time.UTC)); got != dez(16) {
		t.Errorf("23h59 em SP = %s, quero 16/12", got)
	}
	if got := DataDe(time.Date(2026, 12, 17, 3, 30, 0, 0, time.UTC)); got != dez(17) {
		t.Errorf("00h30 em SP = %s, quero 17/12", got)
	}
}

// docs/UX.md §5.3: só o registro que fecha o dia ou a semana celebra.
func TestFechou(t *testing.T) {
	quarta := dez(16)
	card := func(a Atividade, r Registros) CardHoje { return novoCard(a, MetaUnica(a.Meta()), r, quarta, quarta) }
	diaria := Atividade{ID: 1, Tipo: TipoContagem, ModoMeta: MetaDiaria, AlvoDia: 800}
	semanal := Atividade{ID: 2, Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 2}
	fixos := Atividade{ID: 3, Tipo: TipoSimNao, ModoMeta: MetaDiasFixos, AlvoDia: 100, DiasSemana: BitDia(time.Wednesday)}
	foraDoDia := Atividade{ID: 4, Tipo: TipoSimNao, ModoMeta: MetaDiasFixos, AlvoDia: 100, DiasSemana: BitDia(time.Friday)}
	semMeta := Atividade{ID: 5, Tipo: TipoSimNao, ModoMeta: MetaSemMeta}
	semanal1 := Atividade{ID: 6, Tipo: TipoSimNao, ModoMeta: MetaSemanal, AlvoDia: 100, VezesSemana: 1}

	casos := []struct {
		nome          string
		a             Atividade
		antes, depois Registros
		quero         Fechamento
	}{
		{"diária abaixo do alvo", diaria, registros(500, quarta), registros(700, quarta), FechouNada},
		{"diária chega no alvo", diaria, registros(700, quarta), registros(800, quarta), FechouDia},
		{"diária já cumprida", diaria, registros(800, quarta), registros(900, quarta), FechouNada},
		{"diária desfeita", diaria, registros(800, quarta), registros(700, quarta), FechouNada},
		{"semanal 1 de 2", semanal, Registros{}, registros(100, quarta), FechouNada},
		{"semanal 2 de 2", semanal, registros(100, dez(14)), registros(100, dez(14), quarta), FechouSemana},
		{"semanal repetida", semanal, registros(100, dez(14), quarta), registros(100, dez(14), quarta), FechouNada},
		{"semanal batida antes", semanal1, registros(100, dez(14)), registros(100, dez(14), quarta), FechouNada},
		{"dias fixos no dia", fixos, Registros{}, registros(100, quarta), FechouDia},
		{"dias fixos fora do dia", foraDoDia, Registros{}, registros(100, quarta), FechouNada},
		{"sem meta", semMeta, Registros{}, registros(100, quarta), FechouNada},
	}
	for _, c := range casos {
		if got := Fechou(card(c.a, c.antes), card(c.a, c.depois)); got != c.quero {
			t.Errorf("%s: Fechou = %d, quero %d", c.nome, got, c.quero)
		}
	}
}

// RN-05 / RN-06: o teto do dia é do tipo (Contagem inteiro) e o que somar e
// subtrair de fato mudaram só difere de valor no teto e no piso.
func TestDeltaAplicado(t *testing.T) {
	if got := TetoDia(TipoContagem); got != 999_999_00 {
		t.Errorf("TetoDia(Contagem) = %d", got)
	}
	if got := TetoDia(TipoQuantidade); got != ValorMaximoDia {
		t.Errorf("TetoDia(Quantidade) = %d", got)
	}
	q, c := TipoQuantidade, TipoContagem
	casos := []struct {
		nome                       string
		somar                      bool
		tipo                       TipoRegistro
		valor, antes, total, quero Centesimos
	}{
		{"somar abaixo do teto", true, q, 250_00, 1000_00, 1250_00, 250_00},
		{"somar com outro registro no meio", true, q, 250_00, 0, 1250_00, 250_00},
		{"somar truncado no teto", true, q, 250_00, ValorMaximoDia - 1, ValorMaximoDia, 1},
		{"somar já no teto", true, q, 250_00, ValorMaximoDia, ValorMaximoDia, 0},
		{"somar no teto, lido antigo", true, q, 250_00, ValorMaximoDia - 1000_00, ValorMaximoDia, 250_00},
		{"somar no teto, lido acima (corrida)", true, q, 250_00, ValorMaximoDia + 5, ValorMaximoDia, 0},
		{"contagem truncada no teto", true, c, 5_00, 999_997_00, 999_999_00, 2_00},
		{"contagem nunca fracionária", true, c, 5_00, 999_997_50, 999_999_00, 1_00},
		{"subtrair acima do piso", false, q, 250_00, 1000_00, 750_00, 250_00},
		{"subtrair até o piso", false, q, 1000_00, 250_00, 0, 250_00},
		{"subtrair já zerado", false, q, 250_00, 0, 0, 0},
		{"subtrair contagem com fração", false, c, 5_00, 2_50, 0, 2_00},
	}
	for _, k := range casos {
		var got Centesimos
		if k.somar {
			got = DeltaSomado(k.tipo, k.valor, k.antes, k.total)
		} else {
			got = DeltaSubtraido(k.tipo, k.valor, k.antes, k.total)
		}
		if got != k.quero {
			t.Errorf("%s: %d, quero %d", k.nome, got, k.quero)
		}
	}
}
