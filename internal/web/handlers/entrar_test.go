package handlers_test

import (
	"net/http"
	"net/url"
	"testing"
)

// /entrar mostra a mensagem da chave em ?erro= e sempre a nota de privacidade
// (docs/UX.md §3.10).
func TestEntrar_Mensagens(t *testing.T) {
	a, _ := novoApp(t, false)
	casos := map[string][]string{
		"/entrar":                    {"Entrar com Google"},
		"/entrar?erro=nao-permitido": {"Esta conta não tem acesso ao CheckIn.", "Usar outra conta", `class="erro-formulario"`},
		"/entrar?erro=falhou":        {"Não deu para entrar. Tente de novo.", `class="erro-formulario"`},
		"/entrar?erro=expirou":       {"Sua sessão expirou. Entre de novo.", `role="status"`},
	}
	for alvo, trechos := range casos {
		corpo := esperarStatus(t, a.req(http.MethodGet, alvo, nil, opcoes{}), http.StatusOK)
		contem(t, corpo, append(trechos, "Usamos só seu nome e e-mail.")...)
	}
	// Texto vindo da URL nunca aparece.
	corpo := esperarStatus(t, a.req(http.MethodGet, "/entrar?erro=Ol%C3%A1+mundo", nil, opcoes{}), http.StatusOK)
	naoContem(t, corpo, "Olá mundo", `class="erro-formulario"`)
}

// O botão do Google leva ?volta= adiante, só se for caminho local.
func TestEntrar_LevaVoltaParaOGoogle(t *testing.T) {
	a, _ := novoApp(t, false)
	casos := map[string]string{
		"/atividades/3":        `href="/auth/google?volta=%2Fatividades%2F3"`,
		"//exemplo.com":        `href="/auth/google"`,
		"https://exemplo.com/": `href="/auth/google"`,
	}
	for volta, href := range casos {
		corpo := esperarStatus(t, a.req(http.MethodGet, "/entrar?volta="+url.QueryEscape(volta), nil, opcoes{}), http.StatusOK)
		contem(t, corpo, href)
		naoContem(t, corpo, "exemplo.com")
	}
}

// Já logado, /entrar vai direto para volta (ou para a Hoje se volta não é local).
func TestEntrar_JaLogadoSegueVolta(t *testing.T) {
	a, u := novoApp(t, false)
	casos := map[string]string{
		"/atividades/3":       "/atividades/3",
		"":                    "/",
		"//exemplo.com":       "/",
		"https://exemplo.com": "/",
	}
	for volta, destino := range casos {
		res := a.req(http.MethodGet, "/entrar?volta="+url.QueryEscape(volta), nil, opcoes{usuario: &u})
		esperarStatus(t, res, http.StatusSeeOther)
		if got := res.Header.Get("Location"); got != destino {
			t.Errorf("volta=%q: Location = %q, quero %q", volta, got, destino)
		}
	}
}

// Sessão expirada num pedido htmx do app inteiro: 401 sem corpo + HX-Redirect
// para /entrar com volta (RF-01), nunca a página de login dentro do fragmento.
func TestSessaoExpirada_HTMX(t *testing.T) {
	a, _ := novoApp(t, false)
	res := a.req(http.MethodPost, "/atividades/1/arquivar", url.Values{}, opcoes{
		htmx:  true,
		cabec: map[string]string{"HX-Current-URL": "http://example.com/atividades/1"},
	})
	corpo := esperarStatus(t, res, http.StatusUnauthorized)
	if corpo != "" {
		t.Errorf("corpo deveria ser vazio, veio %q", corpo)
	}
	if got, quero := res.Header.Get("HX-Redirect"), "/entrar?erro=expirou&volta=%2Fatividades%2F1"; got != quero {
		t.Errorf("HX-Redirect = %q, quero %q", got, quero)
	}

	// Sem htmx: 303 com volta.
	res = a.req(http.MethodGet, "/atividades/arquivadas", nil, opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
	if got, quero := res.Header.Get("Location"), "/entrar?volta=%2Fatividades%2Farquivadas"; got != quero {
		t.Errorf("Location = %q, quero %q", got, quero)
	}
}
