package handlers_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// RF-11: /atividades/{id}?mes=AAAA-MM. Hoje = terça 15/12/2026.
func TestPaginaAtividade_Calendario(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	a.marcar(u, at, dia14, dia15.SomarDias(-3))
	url := "/atividades/" + itoa(at.ID)

	corpo := a.medir("página da atividade", 3, func() string {
		return esperarStatus(t, a.req("GET", url, nil, opcoes{}), http.StatusOK)
	})
	contem(t, corpo, "dezembro 2026", `id="calendario"`, `aria-current="date"`,
		`aria-label="14 de dezembro, segunda-feira: feito"`,
		`aria-label="13 de dezembro, domingo: não cumprido"`,
		`aria-label="11 de dezembro, sexta-feira: sem registro"`, // antes do 1º registro
		`href="`+url+`?mes=2026-11"`, `name="voltar" value="`+url+`"`, "recorde", "Meta: todo dia")
	naoContem(t, corpo, "mes=2027-01", `href="`+url+`/dias/2026-12-16"`)

	// Meses: o atual, passados (antes da criação) e 2000-01; futuro e
	// inválido → 404.
	for _, mes := range []string{"2026-12", "2026-01", "2000-01"} {
		esperarStatus(t, a.req("GET", url+"?mes="+mes, nil, opcoes{}), http.StatusOK)
	}
	for _, mes := range []string{"2027-01", "1999-12", "2026-13", "dez", ""} {
		esperarStatus(t, a.req("GET", url+"?mes="+mes, nil, opcoes{}), http.StatusNotFound)
	}

	// ‹ mês › com htmx: o corpo do calendário e, por OOB, o texto do título
	// e as setas (sem layout nem números).
	res := a.req("GET", url+"?mes=2026-11", nil, opcoes{htmx: true,
		cabec: map[string]string{"HX-Target": "calendario-corpo", "HX-Trigger": "mes-anterior"}})
	nav := esperarStatus(t, res, http.StatusOK)
	contem(t, nav, `id="calendario-corpo"`, `<span id="calendario-mes" hx-swap-oob="innerHTML">novembro 2026</span>`,
		`id="nav-mes-proximo" hx-swap-oob="innerHTML"`, `href="`+url+`?mes=2026-12"`)
	naoContem(t, nav, "<html", "numeros-atividade", "<h1", `<section id="calendario"`)
	if v := res.Header.Values("Vary"); !contemValor(v, "HX-Target") || !contemValor(v, "HX-Trigger") {
		t.Errorf("Vary = %v, quero HX-Target e HX-Trigger", v)
	}

	// Recarga depois de um check-in na página: corpo + números por OOB, sem
	// mexer no título (não reanuncia o mês).
	recarga := esperarStatus(t, a.req("GET", url+"?mes=2026-12", nil, opcoes{htmx: true,
		cabec: map[string]string{"HX-Target": "calendario-corpo", "HX-Trigger": "calendario-corpo"}}), http.StatusOK)
	contem(t, recarga, `id="calendario-corpo"`, `id="numeros-atividade"`, `hx-swap-oob="true"`)
	naoContem(t, recarga, "<html", `id="calendario-mes"`)
}

// Teclado no calendário (docs/UX.md §7, CI-27): o servidor não põe
// tabindex nos dias (sem JS, Tab passa por todos); o roving tabindex do
// app.js depende do contrato abaixo: a tabela .calendario-tabela, os links
// a.dia com id "dia-AAAA-MM-DD" e as setas #mes-anterior/#mes-proximo com
// href terminando em "mes=AAAA-MM" e data-nav-mes.
func TestPaginaAtividade_CalendarioContratoTeclado(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	a.marcar(u, at, dia14)
	url := "/atividades/" + itoa(at.ID)

	corpo := esperarStatus(t, a.req("GET", url+"?mes=2026-11", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `class="calendario-tabela"`,
		`<a href="`+url+`/dias/2026-11-01" class="dia"`, `id="dia-2026-11-01"`, `id="dia-2026-11-30"`,
		`id="mes-anterior"`, `id="mes-proximo"`, `href="`+url+`?mes=2026-10"`, `href="`+url+`?mes=2026-12"`, "data-nav-mes")
	if strings.Count(corpo, "tabindex") != 1 {
		// O único tabindex é o do ano do seletor de mês (tabindex="-1", foco
		// por script quando o ‹ ano › usado some).
		t.Errorf("tabindex no HTML do servidor (sem JS os dias precisam estar no Tab): %d ocorrências", strings.Count(corpo, "tabindex"))
	}
	contem(t, corpo, `id="seletor-ano" class="font-semibold tabular-nums" tabindex="-1"`, `id="abrir-seletor-mes"`)

	// Hoje (15/12) é o dia que recebe o Tab primeiro: aria-current="date".
	dez := esperarStatus(t, a.req("GET", url, nil, opcoes{}), http.StatusOK)
	contem(t, dez, `aria-current="date"`, `id="dia-2026-12-15"`)
	naoContem(t, dez, `id="dia-2026-12-16"`) // futuro: sem link, fora do Tab
}

// Seletor de mês e "Ir para" (#142). Hoje = 15/12/2026.
func TestPaginaAtividade_SeletorDeMes(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	url := "/atividades/" + itoa(at.ID)

	// Mês atual: sem "Ir para"; mês passado: com ele.
	naoContem(t, esperarStatus(t, a.req("GET", url, nil, opcoes{}), http.StatusOK), "Ir para")
	contem(t, esperarStatus(t, a.req("GET", url+"?mes=2026-02", nil, opcoes{}), http.StatusOK), ">Ir para dezembro</a>")

	// Sem JS, o ‹ ano › é a página com o seletor aberto no ano; o mês exibido
	// continua o do ?mes=. Mesmo mês do ano passado: título, ‹ ano ›, mês.
	corpo := esperarStatus(t, a.req("GET", url+"?mes=2026-12&seletor=2025", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `class="seletor-mes" open`, `aria-label="Meses de 2025"`, `href="`+url+`?mes=2025-12"`,
		`>dezembro 2026</h2>`)
	for _, ano := range []string{"2000", "2026"} {
		esperarStatus(t, a.req("GET", url+"?mes=2026-12&seletor="+ano, nil, opcoes{}), http.StatusOK)
	}
	for _, q := range []string{"seletor=2027", "seletor=1999", "seletor=", "seletor=25", "mes=2027-01&seletor=2026"} {
		esperarStatus(t, a.req("GET", url+"?"+q, nil, opcoes{}), http.StatusNotFound)
	}

	// ‹ ano › com htmx: só o painel.
	// Só a leitura da atividade: o painel não usa o histórico.
	var resPainel *http.Response
	painel := a.medir("painel do seletor", 1, func() string {
		resPainel = a.req("GET", url+"?mes=2026-12&seletor=2025", nil, opcoes{htmx: true,
			cabec: map[string]string{"HX-Target": "seletor-mes-painel", "HX-Trigger": "ano-anterior"}})
		return esperarStatus(t, resPainel, http.StatusOK)
	})
	if v := resPainel.Header.Values("Vary"); !contemValor(v, "HX-Target") || !contemValor(v, "HX-Trigger") {
		t.Errorf("Vary do painel = %v, quero HX-Target e HX-Trigger", v)
	}
	for _, q := range []string{"mes=2026-12&seletor=2027", "mes=2027-01&seletor=2026"} {
		esperarStatus(t, a.req("GET", url+"?"+q, nil, opcoes{htmx: true,
			cabec: map[string]string{"HX-Target": "seletor-mes-painel"}}), http.StatusNotFound)
	}
	contem(t, painel, `aria-label="Meses de 2025"`, `id="ano-anterior"`, `id="ano-proximo"`)
	naoContem(t, painel, "<html", `id="calendario-corpo"`, "<details")

	// Escolher um mês com htmx: o corpo e, por OOB, título, setas, painel e
	// "Ir para".
	nav := esperarStatus(t, a.req("GET", url+"?mes=2025-12", nil, opcoes{htmx: true,
		cabec: map[string]string{"HX-Target": "calendario-corpo"}}), http.StatusOK)
	contem(t, nav, `<span id="calendario-mes" hx-swap-oob="innerHTML">dezembro 2025</span>`,
		`<div id="seletor-mes-painel" hx-swap-oob="innerHTML">`, `<div id="ir-mes-atual" hx-swap-oob="innerHTML">`,
		">Ir para dezembro de 2026</a>", `aria-label="dezembro 2025, mês exibido"`)
	volta := esperarStatus(t, a.req("GET", url+"?mes=2026-12", nil, opcoes{htmx: true,
		cabec: map[string]string{"HX-Target": "calendario-corpo"}}), http.StatusOK)
	contem(t, volta, `<div id="ir-mes-atual" hx-swap-oob="innerHTML"></div>`)

	// Arquivada (somente leitura): o seletor e o "Ir para" funcionam.
	a.arquivar(u, at)
	contem(t, esperarStatus(t, a.req("GET", url+"?mes=2025-06&seletor=2024", nil, opcoes{}), http.StatusOK),
		"Atividade arquivada", `href="`+url+`?mes=2024-06"`, ">Ir para dezembro de 2026</a>")
}

func contemValor(vs []string, quer string) bool {
	for _, v := range vs {
		if v == quer {
			return true
		}
	}
	return false
}

// A recarga do calendário por htmx também é 404 para outro usuário.
func TestPaginaAtividade_OutroUsuarioComHTMX(t *testing.T) {
	a, ana := novoApp(t, false)
	bia, err := a.store.SalvarUsuario(context.Background(), "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	at := a.criar(ana, "Diário da Ana")
	url := "/atividades/" + itoa(at.ID)
	for _, trig := range []string{"mes-anterior", "calendario-corpo"} {
		res := a.req("GET", url+"?mes=2026-11", nil, opcoes{usuario: &bia, htmx: true,
			cabec: map[string]string{"HX-Target": "calendario-corpo", "HX-Trigger": trig}})
		corpo := esperarStatus(t, res, http.StatusNotFound)
		naoContem(t, corpo, "Diário da Ana", "calendario-corpo")
	}
}

// O resumo "X de Y feitas" só vai por OOB quando o check-in vem da Hoje: na
// página da atividade não há #resumo-hoje (htmx:oobErrorNoTarget).
func TestCheckin_ResumoSoNaHoje(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	casos := []struct {
		nome, atual string
		resumo      bool
	}{
		{"sem HX-Current-URL", "", true},
		{"da Hoje", "http://exemplo.com/", true},
		{"da Hoje com data", "http://exemplo.com/?data=2026-12-14", true},
		{"da página da atividade", "http://exemplo.com/atividades/" + itoa(at.ID) + "?mes=2026-11", false},
	}
	feito := "1"
	for _, c := range casos {
		cabec := map[string]string{}
		if c.atual != "" {
			cabec["HX-Current-URL"] = c.atual
		}
		corpo := esperarStatus(t, a.req("POST", urlCheckin(at), formCheckin(feito, dia15), opcoes{htmx: true, cabec: cabec}), http.StatusOK)
		if got := strings.Contains(corpo, `id="resumo-hoje"`); got != c.resumo {
			t.Errorf("%s: resumo OOB = %v, quero %v", c.nome, got, c.resumo)
		}
		if feito == "1" {
			feito = "0"
		} else {
			feito = "1"
		}
	}
}

// Sem JS, o [⋯] da página da atividade leva o voltar: a folha como página
// fecha (✕) e registra de volta para a atividade, inclusive com erro no
// campo; voltar para outro site vira a Hoje.
func TestRegistrar_SemJSVoltaParaAtividade(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	pagina := "/atividades/" + itoa(agua.ID)
	corpo := esperarStatus(t, a.req("GET", pagina, nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `href="`+pagina+`/registrar?data=2026-12-15&amp;voltar=%2Fatividades%2F`+itoa(agua.ID)+`"`)

	folha := esperarStatus(t, a.req("GET", urlRegistrar(agua, dia15)+"&voltar="+pagina, nil, opcoes{}), http.StatusOK)
	contem(t, folha, `href="`+pagina+`" class="botao botao-fantasma -mr-2 -mt-1 px-0" aria-label="Fechar"`,
		`name="voltar" value="`+pagina+`"`)

	f := formValor("somar", "250", dia15)
	f.Set("voltar", pagina)
	res := a.req("POST", urlCheckin(agua), f, opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
	if loc := res.Header.Get("Location"); loc != pagina {
		t.Errorf("Location = %q, quero %q", loc, pagina)
	}

	// Valor inválido sem JS: a página da folha volta com o erro e o voltar.
	f = formValor("somar", "5,255", dia15)
	f.Set("origem", "folha")
	f.Set("voltar", pagina)
	corpo = esperarStatus(t, a.req("POST", urlCheckin(agua), f, opcoes{}), http.StatusUnprocessableEntity)
	contem(t, corpo, "erro-campo", `name="voltar" value="`+pagina+`"`, `href="`+pagina+`" class="botao botao-fantasma -mr-2 -mt-1 px-0"`)

	// Outro site: nada de voltar (a Hoje).
	folha = esperarStatus(t, a.req("GET", urlRegistrar(agua, dia15)+"&voltar=https://mal.exemplo", nil, opcoes{}), http.StatusOK)
	naoContem(t, folha, "mal.exemplo")
	contem(t, folha, `href="/" class="botao botao-fantasma -mr-2 -mt-1 px-0" aria-label="Fechar"`)
}

// Arquivada abre somente leitura: sem [Editar], sem controle e dias sem link.
func TestPaginaAtividade_ArquivadaSomenteLeitura(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	a.marcar(u, at, dia14)
	a.arquivar(u, at)
	url := "/atividades/" + itoa(at.ID)
	corpo := esperarStatus(t, a.req("GET", url, nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Atividade arquivada", "Desarquivar", "14 de dezembro, segunda-feira: feito")
	naoContem(t, corpo, "/checkin", url+"/editar", `class="dia" aria-label`, url+"/dias/")
}

// Check-in sem JS feito na página da atividade volta para ela.
func TestPaginaAtividade_CheckinSemJSVolta(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	url := "/atividades/" + itoa(at.ID)
	f := formCheckin("1", dia15)
	f.Set("voltar", url)
	res := a.req("POST", urlCheckin(at), f, opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
	if loc := res.Header.Get("Location"); loc != url {
		t.Errorf("Location = %q, quero %q", loc, url)
	}
}
