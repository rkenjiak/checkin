package domain

import (
	"strings"
	"time"
)

// TipoRegistro define como o usuário registra a atividade no dia (RF-03).
type TipoRegistro string

const (
	TipoSimNao     TipoRegistro = "SIM_NAO"    // feito ou não (valor 0 ou 100)
	TipoContagem   TipoRegistro = "CONTAGEM"   // inteiros: +1, +5...
	TipoQuantidade TipoRegistro = "QUANTIDADE" // decimal com unidade: 5,2 km
)

// TiposRegistro lista os tipos na ordem em que aparecem na tela.
var TiposRegistro = []TipoRegistro{TipoSimNao, TipoContagem, TipoQuantidade}

// Valido informa se t é um dos tipos conhecidos.
func (t TipoRegistro) Valido() bool {
	return t == TipoSimNao || t == TipoContagem || t == TipoQuantidade
}

// Rotulo devolve o nome do tipo para exibir.
func (t TipoRegistro) Rotulo() string {
	switch t {
	case TipoSimNao:
		return "Sim/não"
	case TipoContagem:
		return "Contagem"
	case TipoQuantidade:
		return "Quantidade"
	default:
		return string(t)
	}
}

// ModoMeta define o período em que a meta é cobrada (RF-04).
type ModoMeta string

const (
	MetaDiaria    ModoMeta = "DIARIA"     // todo dia
	MetaSemanal   ModoMeta = "SEMANAL"    // X dias por semana
	MetaDiasFixos ModoMeta = "DIAS_FIXOS" // dias escolhidos da semana
	MetaSemMeta   ModoMeta = "SEM_META"   // só registra, sem sequência
)

// ModosMeta lista os modos na ordem em que aparecem na tela.
var ModosMeta = []ModoMeta{MetaDiaria, MetaSemanal, MetaDiasFixos, MetaSemMeta}

// Valido informa se m é um dos modos conhecidos.
func (m ModoMeta) Valido() bool {
	return m == MetaDiaria || m == MetaSemanal || m == MetaDiasFixos || m == MetaSemMeta
}

// Rotulo devolve o nome do modo para exibir.
func (m ModoMeta) Rotulo() string {
	switch m {
	case MetaDiaria:
		return "Diária"
	case MetaSemanal:
		return "X por semana"
	case MetaDiasFixos:
		return "Dias fixos"
	case MetaSemMeta:
		return "Sem meta"
	default:
		return string(m)
	}
}

// DiasSemana é um conjunto de dias da semana em bits: bit0 = segunda …
// bit6 = domingo (o mesmo valor gravado em atividades.dias_semana).
type DiasSemana uint8

// TodosOsDias tem os 7 bits ligados.
const TodosOsDias DiasSemana = 1<<7 - 1

// BitDia devolve o bit de um dia da semana do Go (domingo = 0).
func BitDia(d time.Weekday) DiasSemana {
	return 1 << ((int(d) + 6) % 7)
}

// Tem informa se o dia está no conjunto.
func (s DiasSemana) Tem(d time.Weekday) bool { return s&BitDia(d) != 0 }

// DiasDaSemana lista os dias de segunda a domingo (ordem da tela).
var DiasDaSemana = []time.Weekday{
	time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday,
}

var nomesDia = map[time.Weekday][2]string{
	time.Monday:    {"seg", "segunda-feira"},
	time.Tuesday:   {"ter", "terça-feira"},
	time.Wednesday: {"qua", "quarta-feira"},
	time.Thursday:  {"qui", "quinta-feira"},
	time.Friday:    {"sex", "sexta-feira"},
	time.Saturday:  {"sáb", "sábado"},
	time.Sunday:    {"dom", "domingo"},
}

// NomeCurtoDia: "seg", "ter"...
func NomeCurtoDia(d time.Weekday) string { return nomesDia[d][0] }

// NomeDia: "segunda-feira", "terça-feira"...
func NomeDia(d time.Weekday) string { return nomesDia[d][1] }

// Conjuntos com nome próprio no resumo.
const (
	DiasUteis   DiasSemana = 0b0011111 // seg a sex
	FimDeSemana DiasSemana = 0b1100000 // sáb e dom
)

// LetraDia é a letra do chip do formulário: S T Q Q S S D.
func LetraDia(d time.Weekday) string { return letrasDia[d] }

var letrasDia = map[time.Weekday]string{
	time.Monday: "S", time.Tuesday: "T", time.Wednesday: "Q", time.Thursday: "Q",
	time.Friday: "S", time.Saturday: "S", time.Sunday: "D",
}

// Resumo descreve o conjunto em texto: "todos os dias", "dias úteis",
// "fim de semana" ou a lista ("seg, qua, sex"). Vazio para nenhum dia.
func (s DiasSemana) Resumo() string {
	switch s & TodosOsDias {
	case TodosOsDias:
		return "todos os dias"
	case DiasUteis:
		return "dias úteis"
	case FimDeSemana:
		return "fim de semana"
	default:
		return s.Lista()
	}
}

// ResumoComPreposicao é o Resumo para depois de um alvo ("5 km …"):
// "todos os dias", "nos dias úteis", "no fim de semana", "em seg, qua, sex".
func (s DiasSemana) ResumoComPreposicao() string {
	switch s & TodosOsDias {
	case 0:
		return ""
	case TodosOsDias:
		return "todos os dias"
	case DiasUteis:
		return "nos dias úteis"
	case FimDeSemana:
		return "no fim de semana"
	default:
		return "em " + s.Lista()
	}
}

// Lista devolve os dias marcados por extenso curto: "seg, qua, sex".
func (s DiasSemana) Lista() string {
	var nomes []string
	for _, d := range DiasDaSemana {
		if s.Tem(d) {
			nomes = append(nomes, NomeCurtoDia(d))
		}
	}
	return strings.Join(nomes, ", ")
}
