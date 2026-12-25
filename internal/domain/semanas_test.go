package domain

import (
	"testing"
	"time"
)

// Hoje = quinta 24/12/2026: a semana atual (21 a 27/12) nunca entra; a
// última completa é 14 a 20/12 e as 8 últimas começam em 26/10.
var usHoje = dez(24)

// periodoDias: todos os dias de ini a fim, inclusive.
func periodoDias(ini, fim Data) []Data {
	var ds []Data
	for d := ini; !d.Depois(fim); d = d.SomarDias(1) {
		ds = append(ds, d)
	}
	return ds
}

func nov(d int) Data { return NovaData(2026, time.November, d) }
func out(d int) Data { return NovaData(2026, time.October, d) }

func ativ(m Meta) Atividade {
	return Atividade{ModoMeta: m.Modo, AlvoDia: m.AlvoDia, VezesSemana: m.VezesSemana, DiasSemana: m.DiasSemana}
}

func diasPorSemana(u UltimasSemanas) []int {
	out := make([]int, len(u.Semanas))
	for i, s := range u.Semanas {
		out[i] = s.Dias
	}
	return out
}

func iguais(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Soma das barras = dias dos blocos (critério de aceite da #147).
func conferirSomas(t *testing.T, u UltimasSemanas) {
	t.Helper()
	n := len(u.Semanas)
	soma := func(de, ate int) (s int) {
		for _, w := range u.Semanas[de:ate] {
			s += w.Dias
		}
		return s
	}
	if n >= SemanasBloco && soma(n-SemanasBloco, n) != u.Recente.Dias {
		t.Errorf("4 últimas barras somam %d, Recente.Dias = %d", soma(n-SemanasBloco, n), u.Recente.Dias)
	}
	if n == MaxSemanas && u.TemAnterior && soma(0, SemanasBloco) != u.Anterior.Dias {
		t.Errorf("4 primeiras barras somam %d, Anterior.Dias = %d", soma(0, SemanasBloco), u.Anterior.Dias)
	}
}

// Situações da tabela da #147: começando, 4 a 7 semanas, 8 ou mais, parada.
func TestUltimasSemanas_Janela(t *testing.T) {
	casos := []struct {
		nome        string
		r           Registros
		barras      []int
		primeira    Data
		anterior    bool
		parada      bool
		disponivel  bool
		recenteDias int
	}{
		{"sem registro", Registros{}, nil, Data{}, false, false, false, 0},
		{"3 semanas: começando", registros(ValorFeito, periodoDias(nov(30), dez(23))...), nil, Data{}, false, false, false, 0},
		// Começou na terça 24/11: a janela começa na segunda 30/11 e os dias
		// de 24 a 29/11 ficam de fora (3 semanas: começando).
		{"início no meio da semana", registros(ValorFeito, periodoDias(nov(24), dez(20))...), nil, Data{}, false, false, false, 0},
		{"4 semanas exatas", registros(ValorFeito, periodoDias(nov(23), dez(20))...), []int{7, 7, 7, 7}, nov(23), false, false, true, 28},
		{"5 semanas", registros(ValorFeito, periodoDias(nov(16), dez(20))...), []int{7, 7, 7, 7, 7}, nov(16), false, false, true, 28},
		{"8 semanas ou mais", registros(ValorFeito, periodoDias(out(1), dez(24))...), []int{7, 7, 7, 7, 7, 7, 7, 7}, out(26), true, false, true, 28},
		// Semanas vazias contam como 0, como no calendário.
		{"semanas vazias", registros(ValorFeito, out(1), out(27), nov(10), nov(11), dez(15)), []int{1, 0, 2, 0, 0, 0, 0, 1}, out(26), true, false, true, 1},
		// Sem registro nas últimas 4 semanas: parada (o que veio depois de
		// domingo 20/12 não conta: a semana atual nunca entra).
		{"parada", registros(ValorFeito, out(1), nov(20), dez(22)), []int{0, 0, 0, 1, 0, 0, 0, 0}, out(26), false, true, true, 0},
		// O bloco anterior vazio não é comparado.
		{"anterior vazio", registros(ValorFeito, out(1), dez(1)), []int{0, 0, 0, 0, 0, 1, 0, 0}, out(26), false, false, true, 1},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			u := MontarUltimasSemanas(ativ(rsDiaria), MetaUnica(rsDiaria), c.r, usHoje)
			if got := diasPorSemana(u); !iguais(got, c.barras) {
				t.Errorf("barras = %v; quero %v", got, c.barras)
			}
			if c.barras != nil && u.Semanas[0].Segunda != c.primeira {
				t.Errorf("primeira segunda = %v; quero %v", u.Semanas[0].Segunda, c.primeira)
			}
			if c.barras != nil && u.Semanas[len(u.Semanas)-1].Domingo() != dez(20) {
				t.Errorf("último domingo = %v; quero 20/12", u.Semanas[len(u.Semanas)-1].Domingo())
			}
			if u.Disponivel() != c.disponivel || u.Parada() != c.parada || u.TemAnterior != c.anterior || u.Recente.Dias != c.recenteDias {
				t.Errorf("disponível %v, parada %v, anterior %v, recente %d; quero %v, %v, %v, %d",
					u.Disponivel(), u.Parada(), u.TemAnterior, u.Recente.Dias, c.disponivel, c.parada, c.anterior, c.recenteDias)
			}
			conferirSomas(t, u)
		})
	}
}

// Total e média dos blocos, na unidade cadastrada (Quantidade e Contagem):
// a média é total ÷ dias com registro, a partir de 2 dias.
func TestUltimasSemanas_Blocos(t *testing.T) {
	agua := Meta{Modo: MetaDiaria, AlvoDia: 1500_00}
	r := Registros{}
	for _, d := range periodoDias(out(26), nov(22)) {
		r[d] = 1600_00
	}
	r[nov(1)] = 0 // dia sem registro fica fora da média
	r[dez(1)], r[dez(2)] = 1000_00, 2000_00
	u := MontarUltimasSemanas(ativ(agua), MetaUnica(agua), r, usHoje)
	if !u.TemAnterior || u.Anterior.Dias != 27 || u.Anterior.Total != 27*1600_00 {
		t.Fatalf("anterior = %+v (tem %v); quero 27 dias, 43.200", u.Anterior, u.TemAnterior)
	}
	if m, ok := u.Anterior.Media(); !ok || m != 1600_00 {
		t.Errorf("média anterior = %v, %v", m, ok)
	}
	if u.Recente.Dias != 2 || u.Recente.Total != 3000_00 {
		t.Errorf("recente = %+v", u.Recente)
	}
	if m, ok := u.Recente.Media(); !ok || m != 1500_00 {
		t.Errorf("média recente = %v, %v", m, ok)
	}
	delete(r, dez(2))
	u = MontarUltimasSemanas(ativ(agua), MetaUnica(agua), r, usHoje)
	if _, ok := u.Recente.Media(); ok {
		t.Error("com 1 dia não há média")
	}
	conferirSomas(t, u)

	// Contagem: os mesmos números, com o valor de cada dia.
	flex := Meta{Modo: MetaSemMeta}
	rc := registros(20_00, periodoDias(nov(23), dez(20))...)
	u = MontarUltimasSemanas(ativ(flex), MetaUnica(flex), rc, usHoje)
	if u.Recente.Dias != 28 || u.Recente.Total != 28*20_00 {
		t.Errorf("contagem = %+v", u.Recente)
	}
}

// Regularidade por modo, com a meta da época, nas últimas 8 semanas.
func TestUltimasSemanas_Regularidade(t *testing.T) {
	tudo := periodoDias(out(1), dez(24))
	casos := []struct {
		nome             string
		meta             Meta
		r                Registros
		feitos, exigidos int
	}{
		{"diária: 56 dias", rsDiaria, registros(ValorFeito, tudo...), 56, 56},
		{"diária: só segundas", rsDiaria, registros(ValorFeito, segundas(out(26), dez(14))...), 8, 56},
		{"dias fixos: 24 programados", rsFixos, registros(ValorFeito, tudo...), 24, 24},
		// Dias fora do programado não entram: só seg, qua e sex de 8 semanas.
		{"dias fixos: extras não contam", rsFixos, registros(ValorFeito, append(segundas(out(26), dez(14)), out(1), dez(20))...), 8, 24},
		{"x por semana: 8 semanas", rsSemanal, registros(ValorFeito, tudo...), 8, 8},
		{"x por semana: 2 por semana não cumpre", rsSemanal, registros(ValorFeito, append(segundas(out(1), dez(14)), terças(out(1), dez(15))...)...), 0, 8},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			u := MontarUltimasSemanas(ativ(c.meta), MetaUnica(c.meta), c.r, usHoje)
			g := u.Regularidade
			if g == nil || g.Feitos != c.feitos || g.Exigidos != c.exigidos || g.Semanas != 8 || g.Modo != c.meta.Modo {
				t.Errorf("regularidade = %+v; quero %d de %d em 8 semanas", g, c.feitos, c.exigidos)
			}
		})
	}
	u := MontarUltimasSemanas(ativ(rsSemMeta), MetaUnica(rsSemMeta), registros(ValorFeito, tudo...), usHoje)
	if u.Regularidade != nil || !u.ComDados() {
		t.Errorf("sem meta: regularidade %+v, com dados %v", u.Regularidade, u.ComDados())
	}
}

// Meta alterada: cada dia com o alvo da época (RN-14). Até 29/11, 1.500 ml;
// desde 30/11, 2.000 ml. Todo dia com 1.800 ml: cumpridos só antes da troca.
// As barras e os blocos não mudam.
func TestUltimasSemanas_MetaAlterada(t *testing.T) {
	antes := Meta{Modo: MetaDiaria, AlvoDia: 1500_00}
	depois := Meta{Modo: MetaDiaria, AlvoDia: 2000_00}
	r := registros(1800_00, periodoDias(out(1), dez(24))...)
	a := ativ(depois)
	a.MetaDesde = nov(30)
	u := MontarUltimasSemanas(a, metaTrocada(antes, depois, nov(30)), r, usHoje)
	if g := u.Regularidade; g == nil || g.Feitos != 35 || g.Exigidos != 56 {
		t.Errorf("regularidade = %+v; quero 35 de 56", g)
	}
	if !u.TemAnterior || u.Recente.Dias != 28 || u.Anterior.Dias != 28 {
		t.Errorf("blocos = %+v %+v", u.Recente, u.Anterior)
	}
}

// Troca de modo (RN-18): a regularidade recomeça na primeira segunda desde
// a troca e precisa de 4 semanas; as barras e os blocos seguem desde o
// primeiro registro.
func TestUltimasSemanas_ModoTrocado(t *testing.T) {
	r := registros(ValorFeito, periodoDias(out(1), dez(24))...)
	casos := []struct {
		nome    string
		desde   Data
		semanas int // 0 = sem regularidade
	}{
		{"trocou há 2 semanas", dez(7), 0},
		{"trocou numa quarta há 4 semanas: 3 completas", nov(25), 0},
		{"trocou há 4 semanas", nov(23), 4},
		{"trocou há 6 semanas", nov(9), 6},
		{"trocou há 20 semanas: até 8", NovaData(2026, time.August, 3), 8},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			a := ativ(rsDiaria)
			a.SequenciaDesde, a.MetaDesde = c.desde, c.desde
			u := MontarUltimasSemanas(a, metaTrocada(rsSemanal, rsDiaria, c.desde), r, usHoje)
			if len(u.Semanas) != 8 || !u.TemAnterior {
				t.Errorf("barras = %v, anterior %v: a troca não as reinicia", diasPorSemana(u), u.TemAnterior)
			}
			g := u.Regularidade
			switch {
			case c.semanas == 0 && g != nil:
				t.Errorf("regularidade = %+v; quero nenhuma", g)
			case c.semanas > 0 && (g == nil || g.Semanas != c.semanas || g.Exigidos != 7*c.semanas || g.Feitos != g.Exigidos):
				t.Errorf("regularidade = %+v; quero %d semanas, todos cumpridos", g, c.semanas)
			}
		})
	}
}

// Virada de ano: hoje = quinta 14/01/2027; as 8 semanas vão de 16/11/2026 a
// 10/01/2027, com a semana de 28/12 a 03/01 inteira.
func TestUltimasSemanas_ViradaDeAno(t *testing.T) {
	hoje := NovaData(2027, time.January, 14)
	r := registros(ValorFeito, NovaData(2026, time.December, 31), NovaData(2027, time.January, 1), NovaData(2027, time.January, 3), out(1))
	u := MontarUltimasSemanas(ativ(rsDiaria), MetaUnica(rsDiaria), r, hoje)
	if got := diasPorSemana(u); !iguais(got, []int{0, 0, 0, 0, 0, 0, 3, 0}) {
		t.Errorf("barras = %v", got)
	}
	if u.Semanas[0].Segunda != nov(16) || u.Semanas[7].Domingo() != NovaData(2027, time.January, 10) {
		t.Errorf("janela = %v a %v", u.Semanas[0].Segunda, u.Semanas[7].Domingo())
	}
	if g := u.Regularidade; g == nil || g.Feitos != 3 || g.Exigidos != 56 {
		t.Errorf("regularidade = %+v", g)
	}
	conferirSomas(t, u)
}

// Domingo de hoje: a semana atual (que termina hoje) ainda não entra.
func TestUltimasSemanas_HojeDomingo(t *testing.T) {
	r := registros(ValorFeito, periodoDias(nov(23), dez(27))...)
	u := MontarUltimasSemanas(ativ(rsDiaria), MetaUnica(rsDiaria), r, dez(27))
	if len(u.Semanas) != 4 || u.Semanas[3].Domingo() != dez(20) {
		t.Errorf("barras = %v", u.Semanas)
	}
	u = MontarUltimasSemanas(ativ(rsDiaria), MetaUnica(rsDiaria), r, dez(28))
	if len(u.Semanas) != 5 || u.Semanas[4].Domingo() != dez(27) {
		t.Errorf("segunda seguinte: barras = %v", u.Semanas)
	}
}

func segundas(ini, fim Data) []Data { return diaDaSemana(ini, fim, time.Monday) }
func terças(ini, fim Data) []Data   { return diaDaSemana(ini, fim, time.Tuesday) }

func diaDaSemana(ini, fim Data, w time.Weekday) []Data {
	var ds []Data
	for _, d := range periodoDias(ini, fim) {
		if d.DiaSemana() == w {
			ds = append(ds, d)
		}
	}
	return ds
}

// Modo trocado antes do primeiro registro: os dias sem registro nenhum ainda
// não contam (o calendário os mostra neutros), e a regularidade cobre as
// mesmas semanas das barras.
func TestUltimasSemanas_ModoTrocadoAntesDoPrimeiroRegistro(t *testing.T) {
	a := ativ(rsDiaria)
	a.SequenciaDesde, a.MetaDesde = out(2), out(2)
	r := registros(ValorFeito, periodoDias(nov(16), dez(20))...)
	u := MontarUltimasSemanas(a, metaTrocada(rsSemanal, rsDiaria, out(2)), r, usHoje)
	if len(u.Semanas) != 5 {
		t.Fatalf("barras = %v; quero 5", diasPorSemana(u))
	}
	if g := u.Regularidade; g == nil || g.Semanas != 5 || g.Feitos != 35 || g.Exigidos != 35 {
		t.Errorf("regularidade = %+v; quero 35 de 35 em 5 semanas", g)
	}
}
