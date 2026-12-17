package domain

import "time"

// Registros são os totais por dia de uma atividade (RN-03). Dia ausente ou
// com 0 = sem registro.
type Registros map[Data]Centesimos

// CumpridoNoDia informa se o total v cumpre o alvo do dia (§8.4): v ≥ A, com
// A = 100 no Sim/não. Em Sem meta (alvo 0), qualquer registro conta.
func (m Meta) CumpridoNoDia(v Centesimos) bool {
	return v > 0 && v >= m.AlvoDia
}

// diasCumpridos conta os dias em [de, ate) que cumprem a meta.
func diasCumpridos(m Meta, r Registros, de, ate Data) int {
	n := 0
	for d := de; d.Antes(ate); d = d.SomarDias(1) {
		if m.CumpridoNoDia(r[d]) {
			n++
		}
	}
	return n
}

// Secao é onde o card aparece na Hoje (RN-16).
type Secao int

const (
	SecaoParaHoje Secao = iota
	SecaoForaDeHoje
)

// SecaoHoje decide a seção do card no dia (RN-16): "Para hoje" = Diária, Sem
// meta, X por semana ainda não cumprida ANTES do dia (cumprida no próprio dia
// continua) e Dias fixos programada no dia. O resto vai para "Fora de hoje".
// É calculada ao carregar a página: um check-in no dia nunca muda a seção.
func SecaoHoje(m Meta, dia Data, r Registros) Secao {
	switch m.Modo {
	case MetaDiasFixos:
		if !m.DiasSemana.Tem(dia.DiaSemana()) {
			return SecaoForaDeHoje
		}
	case MetaSemanal:
		if diasCumpridos(m, r, InicioSemana(dia), dia) >= m.VezesSemana {
			return SecaoForaDeHoje
		}
	}
	return SecaoParaHoje
}

// InicioJanelaHoje é a data mais antiga cujos registros a Hoje do dia lê
// sem a sequência: o início da semana (X por semana) ou do mês ("N dias
// neste mês"), o que vier antes. Com a sequência, todo o histórico (RN-19).
func InicioJanelaHoje(dia Data) Data {
	semana, mes := InicioSemana(dia), InicioMes(dia)
	if semana.Antes(mes) {
		return semana
	}
	return mes
}

// CardHoje é o estado de uma atividade na Hoje, no dia exibido.
type CardHoje struct {
	Atividade Atividade
	Secao     Secao
	Valor     Centesimos // total do dia
	Feito     bool       // cumpre a meta no dia (Sem meta: tem registro)
	// NaSemana são os dias cumpridos na semana até o dia, inclusive (X por semana).
	NaSemana int
	// BatidaAntes: X por semana já cumprida antes do dia ("Meta da semana batida").
	BatidaAntes bool
	// Programado: Dias fixos com o dia programado.
	Programado bool
	// Proxima é o próximo dia programado depois do dia (Dias fixos).
	Proxima time.Weekday
	// DiasNoMes são os dias do mês, até o dia, com registro (Sem meta, RN-21).
	DiasNoMes int
	// Sequencia é a sequência atual, o recorde e o risco em hoje (RF-10),
	// mesmo quando o dia exibido é outro: corrigir ontem mostra a sequência
	// de agora.
	Sequencia EstadoSequencia
}

// ResumoHoje é o "X de Y feitas" do cabeçalho (RN-22).
type ResumoHoje struct {
	Feitas, Total int
}

// TudoFeito: Y = X > 0 ("Tudo feito hoje ✓").
func (r ResumoHoje) TudoFeito() bool { return r.Total > 0 && r.Feitas == r.Total }

// Hoje é a tela Hoje de um dia: os cards nas duas seções, na ordem em que as
// atividades vieram (alfabética, Q5), e o resumo.
type Hoje struct {
	Dia        Data
	ParaHoje   []CardHoje
	ForaDeHoje []CardHoje
	Resumo     ResumoHoje
}

// Vazia: nenhuma atividade ativa.
func (h Hoje) Vazia() bool { return len(h.ParaHoje) == 0 && len(h.ForaDeHoje) == 0 }

// Card devolve o card da atividade id.
func (h Hoje) Card(id int64) (CardHoje, bool) {
	for _, secao := range [][]CardHoje{h.ParaHoje, h.ForaDeHoje} {
		for _, c := range secao {
			if c.Atividade.ID == id {
				return c, true
			}
		}
	}
	return CardHoje{}, false
}

// MontarHoje calcula a Hoje do dia exibido em Go puro, sem consultas:
// atividades (já em ordem alfabética), todo o histórico de registros de
// cada uma (a sequência olha desde o primeiro registro, RN-19) e as versões
// anteriores da meta de cada uma (anteriores, por ID; nil = nenhuma), com a
// sequência de todos os cards avaliada com a meta da época (RN-14, RN-15).
// hoje é a data real, para a sequência; dia é o dia exibido (hoje ou um dos
// últimos dias).
func MontarHoje(atividades []Atividade, registros map[int64]Registros, anteriores map[int64][]VersaoMeta, dia, hoje Data) Hoje {
	h := MontarHojeSemSequencia(atividades, registros, dia)
	for _, secao := range [][]CardHoje{h.ParaHoje, h.ForaDeHoje} {
		for i := range secao {
			id := secao[i].Atividade.ID
			secao[i].avaliarSequencia(registros[id], anteriores[id], hoje)
		}
	}
	return h
}

// MontarHojeSemSequencia é a Hoje do dia sem avaliar a sequência (que olha
// todo o histórico): para quem não mostra o selo (resumo, folha [⋯], campo
// com erro) ou só o mostra em um card (AvaliarSequenciaDe).
func MontarHojeSemSequencia(atividades []Atividade, registros map[int64]Registros, dia Data) Hoje {
	h := Hoje{Dia: dia}
	for _, a := range atividades {
		c := novoCard(a, registros[a.ID], dia)
		if c.Secao == SecaoForaDeHoje {
			h.ForaDeHoje = append(h.ForaDeHoje, c)
			continue
		}
		h.ParaHoje = append(h.ParaHoje, c)
		if a.ModoMeta != MetaSemMeta {
			h.Resumo.Total++
			if c.Feito {
				h.Resumo.Feitas++
			}
		}
	}
	return h
}

// AvaliarSequenciaDe preenche a sequência em hoje só do card da atividade
// id (a resposta htmx do check-in devolve só esse card), com a meta da
// época (anteriores: as versões anteriores da meta dela). Os cards são os
// mesmos de h (as seções compartilham o array), então h já sai com ela.
func (h Hoje) AvaliarSequenciaDe(id int64, r Registros, anteriores []VersaoMeta, hoje Data) {
	for _, secao := range [][]CardHoje{h.ParaHoje, h.ForaDeHoje} {
		for i := range secao {
			if secao[i].Atividade.ID == id {
				secao[i].avaliarSequencia(r, anteriores, hoje)
				return
			}
		}
	}
}

func (c *CardHoje) avaliarSequencia(r Registros, anteriores []VersaoMeta, hoje Data) {
	c.Sequencia = AvaliarSequencia(c.Atividade, MetaDaEpoca(c.Atividade, anteriores), r, hoje)
}

func novoCard(a Atividade, r Registros, dia Data) CardHoje {
	m := a.Meta()
	c := CardHoje{
		Atividade: a,
		Secao:     SecaoHoje(m, dia, r),
		Valor:     r[dia],
		Feito:     m.CumpridoNoDia(r[dia]),
	}
	switch m.Modo {
	case MetaSemanal:
		antes := diasCumpridos(m, r, InicioSemana(dia), dia)
		c.BatidaAntes = antes >= m.VezesSemana
		c.NaSemana = antes
		if c.Feito {
			c.NaSemana++
		}
	case MetaDiasFixos:
		c.Programado = m.DiasSemana.Tem(dia.DiaSemana())
		for i := 1; i <= 7; i++ {
			if d := dia.SomarDias(i).DiaSemana(); m.DiasSemana.Tem(d) {
				c.Proxima = d
				break
			}
		}
	case MetaSemMeta:
		for d := InicioMes(dia); !d.Depois(dia); d = d.SomarDias(1) {
			if r[d] > 0 {
				c.DiasNoMes++
			}
		}
	}
	return c
}

// Fechamento é o período que um registro acabou de cumprir: a celebração
// serena só aparece no fragmento do registro que fechou o dia ou a semana
// (docs/UX.md §5.3).
type Fechamento int

const (
	FechouNada Fechamento = iota
	FechouDia
	FechouSemana
)

// Fechou compara o card da mesma atividade no mesmo dia antes e depois de um
// registro. Sem meta não tem período a fechar; Dias fixos fora do dia
// programado também não; X por semana fecha quando a semana passa a ter as X
// vezes (e não estava batida antes do dia); Diária e Dias fixos fecham quando
// o dia passa a cumprir o alvo. Repetir o registro (ex.: duplo toque no
// sim/não, que envia o estado desejado) não fecha de novo.
func Fechou(antes, depois CardHoje) Fechamento {
	a := depois.Atividade
	switch a.ModoMeta {
	case MetaSemMeta:
		return FechouNada
	case MetaSemanal:
		if !depois.BatidaAntes && antes.NaSemana < a.VezesSemana && depois.NaSemana >= a.VezesSemana {
			return FechouSemana
		}
		return FechouNada
	case MetaDiasFixos:
		if !depois.Programado {
			return FechouNada
		}
	}
	if !antes.Feito && depois.Feito {
		return FechouDia
	}
	return FechouNada
}
