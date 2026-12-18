package handlers_test

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"checkin/internal/domain"
)

var (
	reFormAtividade = regexp.MustCompile(`(?s)<form[^>]*class="[^"]*form-atividade[^"]*"[^>]*>(.*?)</form>`)
	reInput         = regexp.MustCompile(`<input\b([^>]*)>`)
	reAtributo      = regexp.MustCompile(`\s([a-z_-]+)(?:="([^"]*)")?`)
)

// camposDoForm lê os valores que o navegador enviaria do formulário de
// atividade: campos de texto/ocultos/número e os radios/checkboxes marcados.
func camposDoForm(t *testing.T, corpo string) url.Values {
	t.Helper()
	m := reFormAtividade.FindStringSubmatch(corpo)
	if m == nil {
		t.Fatal("formulário de atividade não encontrado")
	}
	campos := url.Values{}
	for _, in := range reInput.FindAllStringSubmatch(m[1], -1) {
		attrs := map[string]string{}
		marcado := false
		for _, a := range reAtributo.FindAllStringSubmatch(in[1], -1) {
			attrs[a[1]] = html.UnescapeString(a[2])
			if a[1] == "checked" {
				marcado = true
			}
		}
		nome := attrs["name"]
		if nome == "" {
			continue
		}
		if tipo := attrs["type"]; (tipo == "radio" || tipo == "checkbox") && !marcado {
			continue
		}
		campos.Add(nome, attrs["value"])
	}
	return campos
}

// RF-07 / UX §3.2: sem atividades, a Hoje é o onboarding — saudação, os 6
// modelos e "Criar do zero". Do modelo à primeira atividade: 2 toques
// (modelo → [Criar atividade]), e a criação volta para a Hoje com a dica.
func TestHoje_PrimeiroUso(t *testing.T) {
	// Com login, a saudação usa o primeiro nome.
	com, ana := novoApp(t, false)
	contem(t, esperarStatus(t, com.req("GET", "/", nil, opcoes{usuario: &ana}), http.StatusOK), "Olá, Ana!")

	// Sem autenticação (usuário local "Você"): só "Olá!".
	a, _ := novoApp(t, true)
	corpo := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	naoContem(t, corpo, "Olá, ")
	contem(t, corpo, "Olá!", "O que você quer acompanhar?", "Criar do zero", `href="/atividades/nova"`,
		`data-hoje="2026-12-15"`, "2.000 ml por dia", "3x por semana")
	for _, slug := range []string{"agua", "academia", "corrida", "estudar", "ler", "meditar"} {
		contem(t, corpo, `href="/atividades/nova?modelo=`+slug+`"`)
	}
	naoContem(t, corpo, "Nenhuma atividade ativa", "Para hoje", "Fora de hoje", `id="dica-hoje"`)

	// Toque 1: o modelo abre o formulário pré-preenchido.
	form := esperarStatus(t, a.req("GET", "/atividades/nova?modelo=agua", nil, opcoes{}), http.StatusOK)
	campos := camposDoForm(t, form)
	if campos.Get("nome") != "Beber água" {
		t.Fatalf("formulário do modelo: %v", campos)
	}
	// Toque 2: [Criar atividade] → de volta à Hoje, com o card e a dica.
	esperarRedirect(t, a.req("POST", "/atividades/nova", campos, opcoes{}), false, "/")
	corpo = esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Beber água", "Para hoje", `id="dica-hoje"`, "Toque no valor do card para registrar.")
	naoContem(t, corpo, "O que você quer acompanhar?")
}

// "Só arquivadas": nada de onboarding; o link leva às Arquivadas.
func TestHoje_SoArquivadas(t *testing.T) {
	a, u := novoApp(t, true)
	a.arquivar(u, a.diaria(u, "Academia"))
	corpo := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Nenhuma atividade ativa.", "Sua única atividade está arquivada.", `href="/atividades/arquivadas"`,
		"Ver arquivadas", `data-hoje="2026-12-15"`)
	naoContem(t, corpo, "O que você quer acompanhar?", "modelo=agua", `id="dica-hoje"`)
}

// "Nada programado hoje": "Dia livre por aqui." e "Fora de hoje" já aberto
// (com Para hoje, ele continua recolhido).
func TestHoje_DiaLivre(t *testing.T) {
	a, u := novoApp(t, true)
	// Terça, 15/12: Corrida só às sextas.
	a.criarCom(u, domain.EntradaAtividade{Nome: "Corrida", Tipo: "SIM_NAO", ModoMeta: "DIAS_FIXOS", DiasSemana: []string{"4"}})
	corpo := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Dia livre por aqui.", "Fora de hoje (1)", "Corrida", `id="dica-hoje"`, "Toque no círculo para marcar.")
	if !regexp.MustCompile(`<details[^>]*\sopen`).MatchString(corpo) {
		t.Error(`dia livre: "Fora de hoje" deveria vir aberto`)
	}
	if strings.Index(corpo, `id="dica-hoje"`) < strings.Index(corpo, "<details") {
		t.Error("dia livre: a dica fica junto dos cards, em Fora de hoje")
	}

	a.diaria(u, "Meditar")
	corpo = esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	naoContem(t, corpo, "Dia livre por aqui.")
	if regexp.MustCompile(`<details[^>]*\sopen`).MatchString(corpo) {
		t.Error(`com algo para hoje, "Fora de hoje" fica recolhido`)
	}
}

// A dica inline fica enquanto o usuário tem 0 check-ins — um registro
// desfeito (valor 0) não conta — e some depois do 1º, mesmo que ele esteja
// fora da janela que a Hoje lê ou numa atividade arquivada. Sem cookie.
func TestHoje_DicaAteOPrimeiroCheckin(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	dica := func() bool {
		corpo := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
		return strings.Contains(corpo, `id="dica-hoje"`)
	}
	if !dica() {
		t.Fatal("sem check-ins, a dica deveria aparecer")
	}
	a.marcar(u, at, dia15)
	if dica() {
		t.Error("com check-in hoje, a dica não aparece")
	}
	esperarStatus(t, a.req("POST", urlCheckin(at), formCheckin("0", dia15), opcoes{}), http.StatusSeeOther)
	if !dica() {
		t.Error("check-in desfeito (valor 0) não conta: a dica volta")
	}
	a.marcar(u, at, domain.NovaData(2026, 10, 1)) // bem antes da janela da Hoje
	if dica() {
		t.Error("check-in antigo, fora da janela, também conta")
	}

	b, ub := novoApp(t, true)
	velha := b.diaria(ub, "Velha")
	b.marcar(ub, velha, dia14)
	b.arquivar(ub, velha)
	b.diaria(ub, "Nova")
	corpo := esperarStatus(t, b.req("GET", "/", nil, opcoes{}), http.StatusOK)
	naoContem(t, corpo, `id="dica-hoje"`)
}

// Com htmx, a resposta do 1º check-in manda HX-Trigger: limpar-dica (o
// app.js tira a dica, se estiver na página); as seguintes não. Todas mandam
// checkin-gravado. Nenhum OOB
// para a dica: sem alvo (histórico antigo), o htmx acusaria erro.
func TestCheckin_PrimeiroTiraADica(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	limpa := func(res *http.Response) bool {
		t.Helper()
		corpo := esperarStatus(t, res, http.StatusOK)
		naoContem(t, corpo, "dica-hoje")
		trig := res.Header.Get("HX-Trigger")
		if !strings.Contains(trig, "checkin-gravado") {
			t.Errorf("HX-Trigger = %q, quero checkin-gravado (página da atividade)", trig)
		}
		return strings.Contains(trig, "limpar-dica")
	}
	if !limpa(a.req("POST", urlCheckin(at), formCheckin("1", dia15), opcoes{htmx: true})) {
		t.Error("1º check-in: quero HX-Trigger: limpar-dica")
	}
	if limpa(a.req("POST", urlCheckin(at), formCheckin("0", dia15), opcoes{htmx: true})) {
		t.Error("desmarcar: sem limpar-dica")
	}
	if !limpa(a.req("POST", urlCheckin(at), formCheckin("1", dia15), opcoes{htmx: true})) {
		t.Error("marcar de novo (janela vazia): limpar-dica de novo, inofensivo")
	}
	agua := a.agua(u)
	if limpa(a.req("POST", urlCheckin(agua), formValor("somar", "250", dia15), opcoes{htmx: true})) {
		t.Error("com registro na janela: sem limpar-dica")
	}
	// Sem JS nada muda: o 303 recarrega a Hoje, que já não tem a dica.
	res := a.req("POST", urlCheckin(agua), formValor("somar", "250", dia15), opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
	if trig := res.Header.Get("HX-Trigger"); trig != "" {
		t.Errorf("sem htmx: HX-Trigger = %q", trig)
	}
}

// RNF-04: em todos os estados a Hoje fica em ≤ 3 consultas.
func TestHoje_EstadosNoMaximoTresConsultas(t *testing.T) {
	a, u := novoApp(t, true)
	medir := func(estado string) {
		t.Helper()
		a.consultas.Store(0)
		esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
		if n := a.consultas.Load(); n > 3 {
			t.Errorf("%s: %d consultas (quero ≤ 3)", estado, n)
		}
	}
	medir("primeiro uso")
	// Terça, 15/12: Corrida só às sextas.
	corrida := a.criarCom(u, domain.EntradaAtividade{Nome: "Corrida", Tipo: "SIM_NAO", ModoMeta: "DIAS_FIXOS", DiasSemana: []string{"4"}})
	medir("dia livre (dica)")
	a.arquivar(u, corrida)
	at := a.diaria(u, "Academia")
	medir("sem check-in (dica)")
	a.marcar(u, at, domain.NovaData(2026, 10, 1)) // fora da janela da Hoje
	medir("check-in antigo fora da janela")
	a.marcar(u, at, dia15)
	medir("com check-in")
	a.arquivar(u, at)
	medir("só arquivadas")
}

// Virada do dia (UX §5.5): só a Hoje leva <body data-hoje>; o app.js recarrega
// a Hoje quando a data de São Paulo muda.
func TestDataHoje_SoNaHoje(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	contem(t, esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK), `data-hoje="2026-12-15"`)
	for _, caminho := range []string{"/atividades", "/atividades/" + itoa(at.ID), "/conta"} {
		naoContem(t, esperarStatus(t, a.req("GET", caminho, nil, opcoes{}), http.StatusOK), "data-hoje")
	}
}
