package handlers_test

import (
	"net/http"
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

	// ‹ mês › com htmx: só o calendário (sem layout nem números).
	nav := esperarStatus(t, a.req("GET", url+"?mes=2026-11", nil, opcoes{htmx: true,
		cabec: map[string]string{"HX-Target": "calendario", "HX-Trigger": "mes-anterior"}}), http.StatusOK)
	contem(t, nav, "novembro 2026", `id="calendario"`, `href="`+url+`?mes=2026-12"`)
	naoContem(t, nav, "<html", "numeros-atividade", "<h1")

	// Recarga depois de um check-in na página: calendário + números por OOB.
	recarga := esperarStatus(t, a.req("GET", url+"?mes=2026-12", nil, opcoes{htmx: true,
		cabec: map[string]string{"HX-Target": "calendario", "HX-Trigger": "calendario"}}), http.StatusOK)
	contem(t, recarga, `id="calendario"`, `id="numeros-atividade"`, `hx-swap-oob="true"`)
	naoContem(t, recarga, "<html")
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
