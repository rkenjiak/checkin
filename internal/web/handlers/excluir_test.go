package handlers_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"checkin/internal/domain"
)

// registrar marca a atividade como feita nos dias dados (de dezembro/2026).
func (a *app) registrar(u domain.Usuario, at domain.Atividade, dias ...int) {
	a.t.Helper()
	for _, d := range dias {
		if _, err := a.store.DefinirCheckin(context.Background(), u.ID, at.ID, domain.NovaData(2026, 12, d), domain.ValorFeito); err != nil {
			a.t.Fatal(err)
		}
	}
}

func TestExcluir_Confirmacao(t *testing.T) {
	a, u := novoApp(t, true)
	academia := a.criar(u, "Academia")
	a.registrar(u, academia, 2, 3, 4)
	// Desmarcado: a linha fica com 0 e não conta como dia com registro.
	if _, err := a.store.DefinirCheckin(context.Background(), u.ID, academia.ID, domain.NovaData(2026, 12, 3), domain.ValorNaoFeito); err != nil {
		t.Fatal(err)
	}
	base := "/atividades/" + itoa(academia.ID)

	// Sem JS: a página inteira, sem a barra inferior, com Cancelar → edição.
	corpo := esperarStatus(t, a.req("GET", base+"/excluir", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "<!doctype html>", "Excluir atividade", "Excluir “Academia”?",
		"Isso apaga 2 dias de registro. Não dá para desfazer.", "Se quiser só tirar da Hoje, arquive.",
		`action="`+base+`/excluir"`, `method="post"`, "Excluir de vez", "botao-perigo", `href="`+base+`/editar"`)
	naoContem(t, corpo, "hx-confirm", "confirm(", "barra-inferior", "data-fechar-folha")

	// Com htmx: só o conteúdo da folha, com ✕ e Cancelar que fecham.
	corpo = esperarStatus(t, a.req("GET", base+"/excluir", nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, corpo, `id="folha-titulo"`, "Excluir “Academia”?", "Isso apaga 2 dias de registro.",
		"data-fechar-folha", `hx-post="`+base+`/excluir"`, "Excluir de vez",
		`id="folha-descricao"`, `aria-describedby="folha-descricao"`, "autofocus",
		`hx-sync="this:drop"`, `hx-disabled-elt="find button"`)
	naoContem(t, corpo, "<!doctype html>", "<dialog", "hx-confirm", "confirm(")
}

func TestExcluir_ConfirmacaoSemRegistros(t *testing.T) {
	a, u := novoApp(t, true)
	ler := a.criar(u, "Ler")
	base := "/atividades/" + itoa(ler.ID)

	corpo := esperarStatus(t, a.req("GET", base+"/excluir", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Excluir “Ler”?", "Não dá para desfazer.", "Excluir de vez")
	naoContem(t, corpo, "Isso apaga")

	// Um dia: singular.
	a.registrar(u, ler, 10)
	corpo = esperarStatus(t, a.req("GET", base+"/excluir", nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, corpo, "Isso apaga 1 dia de registro. Não dá para desfazer.")
}

func TestExcluir_ConfirmacaoDeArquivada(t *testing.T) {
	a, u := novoApp(t, true)
	corrida := a.criar(u, "Corrida")
	a.registrar(u, corrida, 1)
	a.arquivar(u, corrida)
	base := "/atividades/" + itoa(corrida.ID)

	// De Arquivadas: Cancelar volta para lá; arquivar de novo não é sugerido.
	corpo := esperarStatus(t, a.req("GET", base+"/excluir?voltar=arquivadas", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Excluir “Corrida”?", "Isso apaga 1 dia de registro.", `href="/atividades/arquivadas"`)
	naoContem(t, corpo, "arquive", base+"/editar")

	// Sem voltar: a página da atividade (arquivada não tem edição).
	corpo = esperarStatus(t, a.req("GET", base+"/excluir", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `href="`+base+`"`)
	naoContem(t, corpo, base+"/editar")
}

func TestExcluir_ApagaEVoltaParaAtividades(t *testing.T) {
	for _, htmx := range []bool{false, true} {
		t.Run(map[bool]string{false: "sem htmx", true: "htmx"}[htmx], func(t *testing.T) {
			a, u := novoApp(t, true)
			academia := a.criar(u, "Academia")
			a.criar(u, "Leitura")
			a.registrar(u, academia, 2, 3)
			base := "/atividades/" + itoa(academia.ID)

			esperarRedirect(t, a.req("POST", base+"/excluir", url.Values{}, opcoes{htmx: htmx}), htmx, "/atividades?aviso=excluida")
			if _, err := a.store.ObterAtividade(context.Background(), u.ID, academia.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
				t.Fatalf("a atividade deveria ter sumido: %v", err)
			}
			if n, err := a.store.ContarDiasComRegistro(context.Background(), u.ID, academia.ID); err != nil || n != 0 {
				t.Errorf("registros depois de excluir: %d (%v)", n, err)
			}

			corpo := esperarStatus(t, a.req("GET", "/atividades?aviso=excluida", nil, opcoes{}), http.StatusOK)
			contem(t, corpo, "Atividade excluída.", "Leitura")
			naoContem(t, corpo, "Academia")

			// Excluir de novo (ou abrir a confirmação): 404.
			esperarStatus(t, a.req("POST", base+"/excluir", url.Values{}, opcoes{htmx: htmx}), http.StatusNotFound)
			esperarStatus(t, a.req("GET", base+"/excluir", nil, opcoes{htmx: htmx}), http.StatusNotFound)
		})
	}
}

func TestExcluir_Arquivada(t *testing.T) {
	a, u := novoApp(t, true)
	corrida := a.criar(u, "Corrida")
	a.arquivar(u, corrida)
	esperarRedirect(t, a.req("POST", "/atividades/"+itoa(corrida.ID)+"/excluir", url.Values{}, opcoes{}), false, "/atividades?aviso=excluida")
	corpo := esperarStatus(t, a.req("GET", "/atividades/arquivadas", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Nada arquivado.")
}

func TestExcluir_OutroUsuario404(t *testing.T) {
	a, ana := novoApp(t, false)
	bia, err := a.store.SalvarUsuario(context.Background(), "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	at := a.criar(ana, "Diário da Ana")
	a.registrar(ana, at, 5)
	base := "/atividades/" + itoa(at.ID)

	for _, htmx := range []bool{false, true} {
		esperarStatus(t, a.req("GET", base+"/excluir", nil, opcoes{usuario: &bia, htmx: htmx}), http.StatusNotFound)
		esperarStatus(t, a.req("POST", base+"/excluir", url.Values{}, opcoes{usuario: &bia, htmx: htmx}), http.StatusNotFound)
	}
	if _, err := a.store.ObterAtividade(context.Background(), ana.ID, at.ID); err != nil {
		t.Errorf("a atividade da Ana deveria continuar: %v", err)
	}
	if n, _ := a.store.ContarDiasComRegistro(context.Background(), ana.ID, at.ID); n != 1 {
		t.Errorf("registros da Ana: %d, quero 1", n)
	}
	// Id inválido também é 404.
	esperarStatus(t, a.req("GET", "/atividades/abc/excluir", nil, opcoes{usuario: &ana}), http.StatusNotFound)
	esperarStatus(t, a.req("POST", "/atividades/0/excluir", url.Values{}, opcoes{usuario: &ana}), http.StatusNotFound)
}

// "Excluir…" só na zona de perigo da edição e em Arquivadas, nunca na lista
// nem na página da atividade (RF-06).
func TestExcluir_OndeAparece(t *testing.T) {
	a, u := novoApp(t, true)
	academia := a.criar(u, "Academia")
	corrida := a.criar(u, "Corrida")
	a.arquivar(u, corrida)
	base := "/atividades/" + itoa(academia.ID)

	corpo := esperarStatus(t, a.req("GET", base+"/editar", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Zona de perigo", `href="`+base+`/excluir"`, `hx-get="`+base+`/excluir"`, `hx-sync="#folha-conteudo:replace"`,
		`hx-target="#folha-conteudo"`, "Excluir…", `<dialog id="folha"`, `id="folha-conteudo"`)

	corpo = esperarStatus(t, a.req("GET", "/atividades/arquivadas", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `href="/atividades/`+itoa(corrida.ID)+`/excluir?voltar=arquivadas"`, `aria-label="Excluir Corrida…"`)

	for _, caminho := range []string{"/atividades", base, "/"} {
		corpo = esperarStatus(t, a.req("GET", caminho, nil, opcoes{}), http.StatusOK)
		naoContem(t, corpo, "/excluir", "Excluir…")
	}
}

// ?voltar= só aceita "arquivadas": uma URL externa é ignorada (sem open
// redirect no Cancelar).
func TestExcluir_VoltarExternoIgnorado(t *testing.T) {
	a, u := novoApp(t, true)
	ler := a.criar(u, "Ler")
	base := "/atividades/" + itoa(ler.ID)

	corpo := esperarStatus(t, a.req("GET", base+"/excluir?voltar="+url.QueryEscape("https://exemplo.com"), nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `href="`+base+`/editar"`)
	naoContem(t, corpo, "exemplo.com", `href="/atividades/arquivadas"`)
}

// POST de outra origem (CSRF) é barrado e nada é apagado.
func TestExcluir_CrossSite403(t *testing.T) {
	a, u := novoApp(t, true)
	ler := a.criar(u, "Ler")
	a.registrar(u, ler, 1)
	res := a.req("POST", "/atividades/"+itoa(ler.ID)+"/excluir", url.Values{}, opcoes{
		cabec: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://malicioso.exemplo"},
	})
	esperarStatus(t, res, http.StatusForbidden)
	if _, err := a.store.ObterAtividade(context.Background(), u.ID, ler.ID); err != nil {
		t.Errorf("a atividade deveria continuar: %v", err)
	}
}

// Sem sessão: a confirmação vai para o login (303) e o POST htmx responde
// 401 com HX-Redirect; nada é apagado.
func TestExcluir_SemSessao(t *testing.T) {
	a, u := novoApp(t, false)
	ler := a.criar(u, "Ler")
	base := "/atividades/" + itoa(ler.ID)

	res := a.req("GET", base+"/excluir", nil, opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
	if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/entrar") {
		t.Errorf("Location = %q, quero o login", loc)
	}
	esperarStatus(t, a.req("POST", base+"/excluir", url.Values{}, opcoes{}), http.StatusSeeOther)
	res = a.req("POST", base+"/excluir", url.Values{}, opcoes{htmx: true})
	esperarStatus(t, res, http.StatusUnauthorized)
	if h := res.Header.Get("HX-Redirect"); !strings.HasPrefix(h, "/entrar") {
		t.Errorf("HX-Redirect = %q, quero o login", h)
	}
	if _, err := a.store.ObterAtividade(context.Background(), u.ID, ler.ID); err != nil {
		t.Errorf("a atividade deveria continuar: %v", err)
	}
}
