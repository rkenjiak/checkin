package handlers_test

import (
	"net/http"
	"net/url"
	"testing"

	"checkin/internal/domain"
)

// RF-10 de ponta a ponta: a Hoje lê todo o histórico (a sequência começa
// no primeiro registro, mesmo antes do mês), mostra o selo com o período,
// fica neutra em risco, marca o recorde e diz "Comece hoje" em 0. O
// check-in com htmx devolve o card com a sequência nova. Sem meta não tem
// selo. Tudo em ≤ 3 consultas.
func TestHoje_SequenciaNoCard(t *testing.T) {
	a, u := novoApp(t, true)
	meditar := a.diaria(u, "Meditar")
	// 25/11 a 14/12: 20 dias seguidos, atravessando o mês; hoje (15) pendente.
	for d := domain.NovaData(2026, 11, 25); !d.Depois(dia14); d = d.SomarDias(1) {
		a.marcar(u, meditar, d)
	}
	a.diaria(u, "Ler") // nunca registrado
	diario := a.criarCom(u, domain.EntradaAtividade{Nome: "Diário", Tipo: "SIM_NAO", ModoMeta: "SEM_META"})
	a.marcar(u, diario, dia14)

	a.consultas.Store(0)
	corpo := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	if n := a.consultas.Load(); n > 3 {
		t.Errorf("Hoje com sequência: %d consultas (quero ≤ 3)", n)
	}
	contem(t, corpo,
		`<span class="selo selo-pendente">`, // em risco: neutro
		"20 dias", "faça hoje para manter",
		"Comece hoje",     // Ler
		"1 dia neste mês", // Diário (Sem meta)
	)
	naoContem(t, corpo, "selo-marca")

	// Marcar hoje: 21 dias, fora de risco, e é o recorde (coroa).
	res := a.req("POST", urlCheckin(meditar), formCheckin("1", dia15), opcoes{htmx: true})
	card := esperarStatus(t, res, http.StatusOK)
	contem(t, card, `<span class="selo selo-marca">`, "21 dias", ", recorde")
	naoContem(t, card, "faça hoje para manter")
}

// Contagem e Quantidade: o check-in com htmx troca o corpo do card
// (#corpo-N) com o selo novo: somar até o alvo tira do risco; subtrair
// abaixo do alvo volta ao risco.
func TestCheckin_SeloContagemPorHTMX(t *testing.T) {
	a, u := novoApp(t, true)
	copos := a.criarCom(u, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "DIARIA", AlvoDia: "8"})
	a.somar(u, copos, dia14.SomarDias(-1), 8_00)
	a.somar(u, copos, dia14, 8_00)
	corpo := `id="corpo-` + itoa(copos.ID) + `"`

	card := esperarStatus(t, a.req("POST", urlCheckin(copos), formValor("somar", "8", dia15), opcoes{htmx: true}), http.StatusOK)
	contem(t, card, corpo, `<span class="selo selo-marca">`, "3 dias", ", recorde")
	naoContem(t, card, "faça hoje para manter")

	card = esperarStatus(t, a.req("POST", urlCheckin(copos), formValor("subtrair", "1", dia15), opcoes{htmx: true}), http.StatusOK)
	contem(t, card, corpo, `<span class="selo selo-pendente">`, "2 dias", "faça hoje para manter")
}

// Quantidade, correção de um dia anterior (E7): somar em ontem pela folha
// (data=) emenda dois blocos, e o card devolvido mostra a sequência de hoje.
func TestCheckin_SeloCorrecaoDiaAnterior(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	for d := dia14.SomarDias(-4); d.Antes(dia14); d = d.SomarDias(1) {
		a.somar(u, agua, d, 2000_00) // 10–13/12
	}
	a.somar(u, agua, dia14, 1500_00) // parcial: quebra
	a.somar(u, agua, dia15, 2000_00) // hoje feito

	contem(t, esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK), "1 dia")

	card := esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("somar", "500", dia14), opcoes{htmx: true}), http.StatusOK)
	contem(t, card, `id="corpo-`+itoa(agua.ID)+`"`, `<span class="selo selo-marca">`, "6 dias", ", recorde")

	// E o oposto: tirar de ontem abaixo do alvo quebra de novo.
	card = esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("subtrair", "1", dia14), opcoes{htmx: true}), http.StatusOK)
	contem(t, card, "1 dia")
	naoContem(t, card, "6 dias", ", recorde")
}

// Q7 de ponta a ponta (CI-20): aumentar a meta não apaga a sequência. Copos
// com alvo 6 desde 01/12 e 6 copos em 10–14/12; hoje (15/12) o alvo sobe
// para 8 pelo formulário. A Hoje continua com "5 dias" (os dias passados são
// avaliados com o alvo 6 da época, que chega na coluna JSON de
// ListarAtividadesComMetas), e o check-in com htmx que chega a 8 hoje leva a 6 dias, dentro
// do orçamento de consultas (≤ 3 na Hoje, ≤ 4 no check-in).
func TestHoje_AumentarMetaMantemSequencia(t *testing.T) {
	a, u := novoApp(t, true)
	copos := a.criarCom(u, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "DIARIA", AlvoDia: "6"})
	for d := dia14.SomarDias(-4); !d.Depois(dia14); d = d.SomarDias(1) {
		a.somar(u, copos, d, 6_00)
	}
	contem(t, esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK), "5 dias")

	form := url.Values{
		"nome": {"Copos"}, "descricao": {""}, "tipo": {"CONTAGEM"}, "unidade": {"copos"},
		"valor_rapido": {"", "", ""}, "modo_meta": {"DIARIA"}, "alvo_dia": {"8"}, "vezes_semana": {""},
	}
	esperarStatus(t, a.req("POST", "/atividades/"+itoa(copos.ID)+"/editar", form, opcoes{}), http.StatusSeeOther)
	if at := a.obter(u, copos.ID); at.AlvoDia != 8_00 || at.MetaDesde != dia15 {
		t.Fatalf("a edição não aumentou a meta: %+v", at)
	}

	a.consultas.Store(0)
	corpo := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	if n := a.consultas.Load(); n > 3 {
		t.Errorf("Hoje com metas anteriores: %d consultas (quero ≤ 3)", n)
	}
	contem(t, corpo, `<span class="selo selo-pendente">`, "5 dias", "faça hoje para manter")
	naoContem(t, corpo, "Comece hoje")

	// 6 copos hoje não bastam (o alvo de hoje é 8); 8 sim.
	a.consultas.Store(0)
	card := esperarStatus(t, a.req("POST", urlCheckin(copos), formValor("somar", "6", dia15), opcoes{htmx: true}), http.StatusOK)
	if n := a.consultas.Load(); n > 4 {
		t.Errorf("check-in com metas anteriores: %d consultas (quero ≤ 4)", n)
	}
	contem(t, card, "5 dias", "faça hoje para manter")
	card = esperarStatus(t, a.req("POST", urlCheckin(copos), formValor("somar", "2", dia15), opcoes{htmx: true}), http.StatusOK)
	contem(t, card, `<span class="selo selo-marca">`, "6 dias", ", recorde")
}
