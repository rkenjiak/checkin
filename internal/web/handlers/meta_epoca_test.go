package handlers_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"checkin/internal/domain"
)

// quarta16 é 01h00 UTC de 17/12 = 22h00 de quarta, 16/12, em São Paulo.
var quarta16 = time.Date(2026, 12, 17, 1, 0, 0, 0, time.UTC)

// mudarMeta grava a atividade com a entrada e (meta nova) como se fosse o
// dia desde: o trigger guarda a meta anterior em metas_anteriores (RN-13).
func (a *app) mudarMeta(u domain.Usuario, at domain.Atividade, e domain.EntradaAtividade, desde domain.Data) {
	a.t.Helper()
	d, erros := domain.ValidarAtividade(e)
	if erros != nil {
		a.t.Fatalf("entrada inválida %+v: %v", e, erros)
	}
	if _, err := a.store.AtualizarAtividade(context.Background(), u.ID, at.ID, d, desde); err != nil {
		a.t.Fatal(err)
	}
}

// medir faz o pedido e falha se passar de max consultas (RNF-04).
func (a *app) medir(nome string, max int64, faz func() string) string {
	a.t.Helper()
	a.consultas.Store(0)
	corpo := faz()
	if n := a.consultas.Load(); n > max {
		a.t.Errorf("%s: %d consultas (quero ≤ %d)", nome, n, max)
	}
	return corpo
}

// depoisDe: trecho aparece depois de marco no corpo (ex.: o card na seção
// "Fora de hoje").
func depoisDe(t *testing.T, corpo, marco, trecho string) {
	t.Helper()
	i, j := strings.Index(corpo, marco), strings.Index(corpo, trecho)
	if i < 0 || j < i {
		t.Errorf("%q deveria vir depois de %q", trecho, marco)
	}
}

// RN-15 no card (regressão): X por semana com o alvo do dia subindo no meio
// da semana. Corrida 3x/semana, alvo 5 km até ter 15/12 e 8 km desde qua
// 16/12; seg e ter com 5 km. O card conta seg e ter com o alvo 5 (2 de 3),
// como o selo ("falta 1 até domingo"; a semana anterior foi cumprida); 8 km
// hoje fecha a semana. Bike
// 2x/semana no mesmo caso já bateu a semana antes de hoje: "Fora de hoje" e
// fora do resumo, na Hoje e no resumo do check-in com htmx.
func TestHoje_AlvoMudaNoMeioDaSemana(t *testing.T) {
	a, u := novoAppEm(t, true, quarta16)
	dia16 := dia15.SomarDias(1)
	semanal := func(nome, x, alvo string) domain.EntradaAtividade {
		return domain.EntradaAtividade{Nome: nome, Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "SEMANAL", AlvoDia: alvo, VezesSemana: x}
	}
	corrida := a.criarCom(u, semanal("Corrida", "3", "5"))
	bike := a.criarCom(u, semanal("Bike", "2", "5"))
	ler := a.diaria(u, "Ler")
	for _, at := range []domain.Atividade{corrida, bike} {
		for d := dia14.SomarDias(-7); d.Antes(dia14.SomarDias(-4)); d = d.SomarDias(1) {
			a.somar(u, at, d, 5_00) // semana anterior cumprida: sequência 1
		}
		a.somar(u, at, dia14, 5_00)
		a.somar(u, at, dia15, 5_00)
	}
	a.mudarMeta(u, corrida, semanal("Corrida", "3", "8"), dia16)
	a.mudarMeta(u, bike, semanal("Bike", "2", "8"), dia16)

	pagina := a.medir("Hoje", 3, func() string { return esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK) })
	contem(t, pagina, "2 de 3 nesta semana", "falta 1 até domingo", "0 de 8 km", "Meta da semana batida", "Fora de hoje (1)", "0 de 2 feitas")
	naoContem(t, pagina, "0 de 3 nesta semana")
	depoisDe(t, pagina, "Fora de hoje", `id="atividade-`+itoa(bike.ID)+`"`)

	// 8 km hoje: 3 de 3, "Semana cumprida", e o resumo (Corrida e Ler) sem a Bike.
	card := a.medir("check-in", 4, func() string {
		return esperarStatus(t, a.req("POST", urlCheckin(corrida), formValor("somar", "8", dia16), opcoes{htmx: true}), http.StatusOK)
	})
	contem(t, card, "3 de 3 nesta semana", "Semana cumprida", "1 de 2 feitas", "2 semanas")
	a.marcar(u, ler, dia16)
	// 7 km na Bike (abaixo do alvo 8 de hoje) não muda nada: a semana já
	// estava batida e o card segue fora do resumo.
	card = esperarStatus(t, a.req("POST", urlCheckin(bike), formValor("somar", "7", dia16), opcoes{htmx: true}), http.StatusOK)
	contem(t, card, "Meta da semana batida")
	naoContem(t, card, "Semana cumprida", "resumo-hoje")
}

// RN-14 no dia passado (Q7): o dia é exibido com a meta vigente nele. Copos
// com alvo 6 e 5 em 14/12; hoje (15/12) o alvo sobe para 8. A folha de
// 14/12 mostra "5 de 6" e "faltam 1"; +1 em 14/12 com htmx dá "6 de 6" e
// fecha a meta do dia. Hoje segue com o alvo 8.
func TestCheckin_DiaPassadoComMetaDaEpoca(t *testing.T) {
	a, u := novoApp(t, true)
	contagem := func(alvo string) domain.EntradaAtividade {
		return domain.EntradaAtividade{
			Nome: "Copos", Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "DIARIA", AlvoDia: alvo,
			ValoresRapidos: []string{"1", "3"},
		}
	}
	copos := a.criarCom(u, contagem("6"))
	a.somar(u, copos, dia14, 5_00)
	a.mudarMeta(u, copos, contagem("8"), dia15)

	folha := esperarStatus(t, a.req("GET", urlRegistrar(copos, dia14), nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, folha, "5 de 6 copos", ">faltam 1 copo")
	naoContem(t, folha, "de 8 copos")

	card := a.medir("check-in em 14/12", 4, func() string {
		return esperarStatus(t, a.req("POST", urlCheckin(copos), formValor("somar", "1", dia14), opcoes{htmx: true}), http.StatusOK)
	})
	contem(t, card, "6 de 6 copos", "Meta do dia fechada")
	naoContem(t, card, "6 de 8 copos")

	contem(t, esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK), "0 de 8 copos", "1 dia")
}

// E9 de ponta a ponta: "Academia" diária com 10 dias até ter 15/12; em qua
// 16/12 vira 3x/semana pelo formulário. A semana 14–20/12 conta inteira
// (RN-18): o card mostra 2 de 3 (14 e 15, da época diária) e, com 16/12,
// fecha a semana: sequência 1 semana. Os 10 dias diários ficam fora.
func TestHoje_TrocaDeModoE9(t *testing.T) {
	a, u := novoAppEm(t, true, quarta16)
	dia16 := dia15.SomarDias(1)
	academia := a.diaria(u, "Academia")
	for d := dia15.SomarDias(-9); !d.Depois(dia15); d = d.SomarDias(1) {
		a.marcar(u, academia, d)
	}
	contem(t, esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK), "10 dias")

	esperarStatus(t, a.req("POST", "/atividades/"+itoa(academia.ID)+"/editar", formAtividade("Academia", "SEMANAL", "3"), opcoes{}), http.StatusSeeOther)
	if at := a.obter(u, academia.ID); at.ModoMeta != domain.MetaSemanal || at.SequenciaDesde != dia16 {
		t.Fatalf("a edição não trocou o modo: %+v", at)
	}

	pagina := a.medir("Hoje", 3, func() string { return esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK) })
	contem(t, pagina, "2 de 3 nesta semana")
	naoContem(t, pagina, "10 dias", "Meta da semana batida")

	card := a.medir("check-in", 4, func() string {
		return esperarStatus(t, a.req("POST", urlCheckin(academia), formCheckin("1", dia16), opcoes{htmx: true}), http.StatusOK)
	})
	contem(t, card, "3 de 3 nesta semana", "Semana cumprida", "1 semana")
	naoContem(t, card, "10 dias")
}

// RNF-04 com versões: N atividades que já mudaram de meta (com registros e
// versões em metas_anteriores) montam a Hoje em ≤ 3 consultas e o check-in
// com htmx em ≤ 4, sem N+1. E o caso sem registro nas ativas, com registro
// numa arquivada e meta alterada numa ativa, também em ≤ 3.
func TestHoje_ConsultasComVersoes(t *testing.T) {
	a, u := novoApp(t, true)
	contagem := func(nome, alvo string) domain.EntradaAtividade {
		return domain.EntradaAtividade{Nome: nome, Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "DIARIA", AlvoDia: alvo}
	}

	// Ativa sem registro com a meta alterada; arquivada com registro.
	ativa := a.criarCom(u, contagem("Ativa", "4"))
	a.mudarMeta(u, ativa, contagem("Ativa", "6"), dia14)
	velha := a.criarCom(u, contagem("Velha", "2"))
	a.somar(u, velha, dia14, 2_00)
	a.arquivar(u, velha)
	pagina := a.medir("sem registro nas ativas", 3, func() string {
		return esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	})
	contem(t, pagina, "0 de 6 copos")

	var ultima domain.Atividade
	for i := range 8 {
		nome := "Atividade " + itoa(int64(i))
		ultima = a.criarCom(u, contagem(nome, "4"))
		a.somar(u, ultima, dia14.SomarDias(-1), 4_00)
		a.mudarMeta(u, ultima, contagem(nome, "5"), dia14)
		a.somar(u, ultima, dia14, 5_00)
		a.mudarMeta(u, ultima, contagem(nome, "6"), dia15)
	}
	pagina = a.medir("Hoje com 9 atividades com versões", 3, func() string {
		return esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	})
	contem(t, pagina, "2 dias", "0 de 6 copos")
	card := a.medir("check-in com versões", 4, func() string {
		return esperarStatus(t, a.req("POST", urlCheckin(ultima), formValor("somar", "6", dia15), opcoes{htmx: true}), http.StatusOK)
	})
	contem(t, card, "6 de 6 copos", "3 dias", "1 de 9 feitas")
}
