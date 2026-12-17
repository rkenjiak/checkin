package handlers_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"checkin/internal/domain"
)

// arquivar arquiva direto no store (atalho para preparar o cenário).
func (a *app) arquivar(u domain.Usuario, at domain.Atividade) {
	a.t.Helper()
	if _, err := a.store.ArquivarAtividade(context.Background(), u.ID, at.ID); err != nil {
		a.t.Fatal(err)
	}
}

func (a *app) obter(u domain.Usuario, id int64) domain.Atividade {
	a.t.Helper()
	at, err := a.store.ObterAtividade(context.Background(), u.ID, id)
	if err != nil {
		a.t.Fatal(err)
	}
	return at
}

// esperarRedirect confere o fim de um POST: 303 + Location sem htmx; 200 +
// HX-Redirect (corpo vazio) com htmx.
func esperarRedirect(t *testing.T, res *http.Response, htmx bool, destino string) {
	t.Helper()
	if htmx {
		corpo := esperarStatus(t, res, http.StatusOK)
		if h := res.Header.Get("HX-Redirect"); h != destino {
			t.Errorf("HX-Redirect = %q, quero %q", h, destino)
		}
		if strings.TrimSpace(corpo) != "" {
			t.Errorf("corpo deveria vir vazio, veio %q", corpo)
		}
		return
	}
	esperarStatus(t, res, http.StatusSeeOther)
	if loc := res.Header.Get("Location"); loc != destino {
		t.Errorf("Location = %q, quero %q", loc, destino)
	}
}

func TestArquivar_SaiDaListaEVaiParaArquivadas(t *testing.T) {
	for _, htmx := range []bool{false, true} {
		t.Run(map[bool]string{false: "sem htmx", true: "htmx"}[htmx], func(t *testing.T) {
			a, u := novoApp(t, true)
			corrida := a.criar(u, "Corrida")
			a.criar(u, "Leitura")
			base := "/atividades/" + itoa(corrida.ID)

			esperarRedirect(t, a.req("POST", base+"/arquivar", url.Values{}, opcoes{htmx: htmx}), htmx, base)
			if !a.obter(u, corrida.ID).Arquivada() {
				t.Fatal("deveria estar arquivada")
			}

			// Some de /atividades; aparece o link "Arquivadas (1)".
			corpo := esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK)
			naoContem(t, corpo, "Corrida", "/arquivar", "/desarquivar")
			contem(t, corpo, "Leitura", `href="/atividades/arquivadas"`, "Arquivadas (1)")

			// Em Arquivadas, com a data de arquivamento e [Desarquivar].
			corpo = esperarStatus(t, a.req("GET", "/atividades/arquivadas", nil, opcoes{}), http.StatusOK)
			// 16/12 01:00 UTC (relógio do teste) ainda é 15/12 em São Paulo.
			contem(t, corpo, "<!doctype html>", "Arquivadas", "Corrida", "arquivada em 15/12/2026",
				`action="`+base+`/desarquivar"`, `name="voltar" value="arquivadas"`)
			naoContem(t, corpo, "Leitura", "Nada arquivado.")

			// A página da atividade fica somente leitura, com a faixa.
			corpo = esperarStatus(t, a.req("GET", base, nil, opcoes{}), http.StatusOK)
			contem(t, corpo, "Atividade arquivada", `action="`+base+`/desarquivar"`, "Desarquivar")
			naoContem(t, corpo, base+"/editar")
		})
	}
}

func TestArquivadas_Vazia(t *testing.T) {
	a, u := novoApp(t, true)
	a.criar(u, "Corrida")
	corpo := esperarStatus(t, a.req("GET", "/atividades/arquivadas", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Nada arquivado.")
	naoContem(t, corpo, "Corrida")

	// Sem arquivadas, /atividades não mostra o link.
	corpo = esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK)
	naoContem(t, corpo, "/atividades/arquivadas", "Arquivadas (")
}

func TestListar_SoArquivadas(t *testing.T) {
	a, u := novoApp(t, true)
	a.arquivar(u, a.criar(u, "Corrida"))
	corpo := esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Nenhuma atividade ativa.", "Arquivadas (1)", `href="/atividades/nova"`)
	naoContem(t, corpo, "Você ainda não acompanha nada.")
}

func TestDesarquivar(t *testing.T) {
	casos := []struct {
		nome   string
		voltar string
		htmx   bool
	}{
		{"da página da atividade, sem htmx", "", false},
		{"da página da atividade, htmx", "", true},
		{"de Arquivadas, sem htmx", "arquivadas", false},
		{"de Arquivadas, htmx", "arquivadas", true},
		{"voltar desconhecido vai para a atividade", "https://exemplo.com", false},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			a, u := novoApp(t, true)
			corrida := a.criar(u, "Corrida")
			a.arquivar(u, corrida)
			base := "/atividades/" + itoa(corrida.ID)

			destino := base
			if c.voltar == "arquivadas" {
				destino = "/atividades/arquivadas"
			}
			form := url.Values{}
			if c.voltar != "" {
				form.Set("voltar", c.voltar)
			}
			esperarRedirect(t, a.req("POST", base+"/desarquivar", form, opcoes{htmx: c.htmx}), c.htmx, destino)
			if a.obter(u, corrida.ID).Arquivada() {
				t.Fatal("deveria ter sido desarquivada")
			}
			corpo := esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK)
			contem(t, corpo, "Corrida")
			naoContem(t, corpo, "Arquivadas (")
		})
	}
}

// A zona de perigo de Editar tem [Arquivar]; a lista principal, nunca.
func TestEditar_ZonaDePerigoComArquivar(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criar(u, "Corrida")
	base := "/atividades/" + itoa(at.ID)
	corpo := esperarStatus(t, a.req("GET", base+"/editar", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Zona de perigo", `action="`+base+`/arquivar"`, `hx-post="`+base+`/arquivar"`)

	corpo = esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK)
	naoContem(t, corpo, "/arquivar", "Zona de perigo")
}

// Arquivada é somente leitura: o formulário de edição não abre e o POST é
// recusado sem alterar nada.
func TestEditar_ArquivadaSomenteLeitura(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criar(u, "Corrida")
	a.arquivar(u, at)
	base := "/atividades/" + itoa(at.ID)

	res := a.req("GET", base+"/editar", nil, opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
	if loc := res.Header.Get("Location"); loc != base {
		t.Errorf("Location = %q, quero %q", loc, base)
	}
	// Sem JS: página de erro 409.
	corpo := esperarStatus(t, a.req("POST", base+"/editar", formAtividade("Outro nome", "DIARIA", ""), opcoes{}), http.StatusConflict)
	contem(t, corpo, "<!doctype html>", "Esta atividade está arquivada.")
	// Com htmx: 409 + HX-Redirect para a página com a faixa (o htmx não
	// troca o conteúdo em 4xx, mas segue o HX-Redirect).
	res = a.req("POST", base+"/editar", formAtividade("Outro nome", "DIARIA", ""), opcoes{htmx: true})
	esperarStatus(t, res, http.StatusConflict)
	if h := res.Header.Get("HX-Redirect"); h != base {
		t.Errorf("HX-Redirect = %q, quero %q", h, base)
	}
	if salva := a.obter(u, at.ID); salva.Nome != "Corrida" || !salva.Arquivada() {
		t.Errorf("arquivada mudou: %+v", salva)
	}
}

// Nome de uma arquivada continua ocupado: 422 dizendo que ela está arquivada,
// com link para Arquivadas (criar e renomear; com e sem htmx).
func TestNomeDeArquivada422ComLink(t *testing.T) {
	a, u := novoApp(t, true)
	a.arquivar(u, a.criar(u, "Corrida"))
	leitura := a.criar(u, "Leitura")

	for _, htmx := range []bool{false, true} {
		for _, caminho := range []string{"/atividades/nova", "/atividades/" + itoa(leitura.ID) + "/editar"} {
			corpo := esperarStatus(t, a.req("POST", caminho, formAtividade("córrida", "DIARIA", ""), opcoes{htmx: htmx}), http.StatusUnprocessableEntity)
			contem(t, corpo, "ela está arquivada", `href="/atividades/arquivadas"`, "Ver arquivadas", `value="córrida"`)
		}
	}
	if salva := a.obter(u, leitura.ID); salva.Nome != "Leitura" {
		t.Errorf("Leitura mudou: %+v", salva)
	}
	if lista, _ := a.store.ListarAtividades(context.Background(), u.ID); len(lista) != 1 {
		t.Errorf("nada deveria ter sido criado: %+v", lista)
	}
}

func TestArquivar_AtividadeDeOutroUsuario404(t *testing.T) {
	a, ana := novoApp(t, false)
	bia, err := a.store.SalvarUsuario(context.Background(), "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	ativa := a.criar(ana, "Corrida")
	arquivada := a.criar(ana, "Leitura")
	a.arquivar(ana, arquivada)

	for _, htmx := range []bool{false, true} {
		o := opcoes{usuario: &bia, htmx: htmx}
		esperarStatus(t, a.req("POST", "/atividades/"+itoa(ativa.ID)+"/arquivar", url.Values{}, o), http.StatusNotFound)
		esperarStatus(t, a.req("POST", "/atividades/"+itoa(arquivada.ID)+"/desarquivar", url.Values{}, o), http.StatusNotFound)
		esperarStatus(t, a.req("POST", "/atividades/999999/arquivar", url.Values{}, o), http.StatusNotFound)
		esperarStatus(t, a.req("POST", "/atividades/abc/desarquivar", url.Values{}, o), http.StatusNotFound)
	}
	if a.obter(ana, ativa.ID).Arquivada() || !a.obter(ana, arquivada.ID).Arquivada() {
		t.Error("atividades da Ana mudaram")
	}
	corpo := esperarStatus(t, a.req("GET", "/atividades/arquivadas", nil, opcoes{usuario: &bia}), http.StatusOK)
	contem(t, corpo, "Nada arquivado.")
	naoContem(t, corpo, "Leitura")
}
