package handlers_test

import (
	"net/http"
	"testing"

	"checkin/internal/domain"
)

// dicasDeHoje são os textos do card que falam do que fazer hoje: nunca num
// dia passado (#119).
var dicasDeHoje = []string{"Comece hoje", "faça hoje para manter", "até domingo"}

// Em dia passado, as seções falam "deste dia" e os cards ficam só com o selo
// da sequência atual, em diária, X por semana e dias fixos. Hoje não muda,
// nem a página da atividade (que usa o mesmo card).
func TestHoje_TextosDiaPassado(t *testing.T) {
	a, u := novoApp(t, true)
	simNao := func(nome, modo, vezes string, dias ...string) domain.Atividade {
		return a.criarCom(u, domain.EntradaAtividade{Nome: nome, Tipo: "SIM_NAO", ModoMeta: modo, VezesSemana: vezes, DiasSemana: dias})
	}
	meditar := a.diaria(u, "Meditar")
	a.marcar(u, meditar, dia14.SomarDias(-1), dia14)
	a.diaria(u, "Ler") // sem sequência
	correr := simNao("Correr", "SEMANAL", "2")
	a.marcar(u, correr, dia08, dia12)
	nadar := simNao("Nadar", "SEMANAL", "2")
	a.marcar(u, nadar, dia08, dia12, dia14)
	tercas := simNao("Terças", "DIAS_FIXOS", "", "1")
	a.marcar(u, tercas, dia08)

	selos := []string{"2 dias", "1 semana", "1 seguido"}

	hoje := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, hoje, selos...)
	contem(t, hoje, ">Para hoje</h2>", "Comece hoje", "faça hoje para manter", "faltam 2 até domingo", "falta 1 até domingo", "0 de 5 feitas")
	naoContem(t, hoje, "este dia")

	// 14/12, segunda: Terças fica fora; 08/12, terça: tudo é do dia.
	ontem := esperarStatus(t, a.req("GET", "/?data=2026-12-14", nil, opcoes{}), http.StatusOK)
	contem(t, ontem, selos...)
	contem(t, ontem, ">Para este dia</h2>", "Fora deste dia (1)", "2 de 4 feitas")
	naoContem(t, ontem, dicasDeHoje...)
	naoContem(t, ontem, "Para hoje", "Fora de hoje")
	depoisDe(t, ontem, "Fora deste dia", `id="atividade-`+itoa(tercas.ID)+`"`)

	terca := esperarStatus(t, a.req("GET", "/?data=2026-12-08", nil, opcoes{}), http.StatusOK)
	contem(t, terca, selos...)
	contem(t, terca, ">Para este dia</h2>")
	naoContem(t, terca, dicasDeHoje...)
	naoContem(t, terca, "Para hoje", "Fora de hoje", "Fora deste dia")

	// A página da atividade mostra sempre hoje: a dica fica.
	contem(t, esperarStatus(t, a.req("GET", "/atividades/"+itoa(meditar.ID), nil, opcoes{}), http.StatusOK), "faça hoje para manter")
}

// Dia livre: só "Fora deste dia", aberto.
func TestHoje_TextosDiaPassadoLivre(t *testing.T) {
	a, u := novoApp(t, true)
	a.criarCom(u, domain.EntradaAtividade{Nome: "Corrida", Tipo: "SIM_NAO", ModoMeta: "DIAS_FIXOS", DiasSemana: []string{"1"}})
	corpo := esperarStatus(t, a.req("GET", "/?data=2026-12-14", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Nada programado para este dia", "Fora deste dia (1)")
	naoContem(t, corpo, dicasDeHoje...)
	naoContem(t, corpo, "Fora de hoje")
}

// As respostas htmx de um dia passado (check-in, Desfazer e folha [⋯])
// seguem a mesma regra: o texto não volta depois de registrar. A cada passo,
// o mesmo card em / ainda mostra a dica: a sequência não mudou de regra.
func TestCheckin_TextosDiaPassadoHTMX(t *testing.T) {
	casos := []struct {
		nome    string
		entrada domain.EntradaAtividade
		dia     domain.Data
		selo    string // depois de marcar
		dica    string // em /, depois de marcar
	}{
		{"diária", domain.EntradaAtividade{ModoMeta: "DIARIA"}, dia14, "1 dia", "faça hoje para manter"},
		{"X por semana", domain.EntradaAtividade{ModoMeta: "SEMANAL", VezesSemana: "1"}, dia12, "1 semana", "falta 1 até domingo"},
		{"dias fixos", domain.EntradaAtividade{ModoMeta: "DIAS_FIXOS", DiasSemana: []string{"1"}}, dia08, "1 seguido", "faça hoje para manter"},
	}
	for _, c := range casos {
		for _, tipo := range []string{"SIM_NAO", "CONTAGEM", "QUANTIDADE"} {
			t.Run(c.nome+" "+tipo, func(t *testing.T) {
				a, u := novoApp(t, true)
				e := c.entrada
				e.Nome, e.Tipo = "Hábito", tipo
				marcar, desfazer := formCheckin("1", c.dia), formCheckin("0", c.dia)
				if tipo != "SIM_NAO" {
					e.Unidade, e.AlvoDia, e.ValoresRapidos = "min", "10", []string{"5", "10"}
					marcar, desfazer = formValor("somar", "10", c.dia), formValor("subtrair", "10", c.dia)
					marcar.Set("origem", "folha")
				}
				at := a.criarCom(u, e)

				if tipo != "SIM_NAO" {
					folha := esperarStatus(t, a.req("GET", urlRegistrar(at, c.dia), nil, opcoes{htmx: true}), http.StatusOK)
					naoContem(t, folha, dicasDeHoje...)
					naoContem(t, folha, "hoje")
				}

				card := esperarStatus(t, a.req("POST", urlCheckin(at), marcar, opcoes{htmx: true}), http.StatusOK)
				contem(t, card, "Hábito", c.selo)
				naoContem(t, card, dicasDeHoje...)
				contem(t, esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK), c.selo, c.dica)

				card = esperarStatus(t, a.req("POST", urlCheckin(at), desfazer, opcoes{htmx: true}), http.StatusOK)
				contem(t, card, "Hábito")
				naoContem(t, card, dicasDeHoje...)
				naoContem(t, card, "Sequência:")
				contem(t, esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK), "Comece hoje")
			})
		}
	}
}
