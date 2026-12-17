package auth

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"golang.org/x/oauth2"
)

func googleDeTeste() *Google {
	return &Google{
		oauth: oauth2.Config{
			ClientID: "id", RedirectURL: "https://app.exemplo" + CaminhoCallback,
			Endpoint: oauth2.Endpoint{AuthURL: "https://accounts.google.com/o/oauth2/auth", TokenURL: "https://oauth2.googleapis.com/token"},
		},
		sessoes: NovasSessoes("segredo", false),
		log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// O caminho de volta viaja no cookie assinado do estado OAuth (não na URL
// do Google) e só se for caminho local.
func TestGoogleEntrar_GuardaVoltaNoEstado(t *testing.T) {
	casos := map[string]string{
		"/atividades/3":       "/atividades/3",
		"//exemplo.com":       "",
		"https://exemplo.com": "",
	}
	for volta, quero := range casos {
		g := googleDeTeste()
		rec := httptest.NewRecorder()
		g.Entrar(rec, httptest.NewRequest(http.MethodGet, urlGoogleBruto(volta), nil))
		if rec.Code != http.StatusFound {
			t.Fatalf("status %d", rec.Code)
		}
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(cookieDe(t, rec))
		var est estadoOAuth
		if _, err := g.sessoes.ler(req, cookieOAuth, &est); err != nil {
			t.Fatal(err)
		}
		if est.Volta != quero {
			t.Errorf("volta=%q: estado guardou %q, quero %q", volta, est.Volta, quero)
		}
	}
}

// Cancelar na tela do Google (error=access_denied) volta para /entrar com a
// mensagem de falha, mantendo o caminho de volta.
func TestGoogleCallback_CancelamentoMantemVolta(t *testing.T) {
	g := googleDeTeste()
	rec := httptest.NewRecorder()
	g.Entrar(rec, httptest.NewRequest(http.MethodGet, urlGoogleBruto("/atividades/3"), nil))
	c := cookieDe(t, rec)
	loc, _ := url.Parse(rec.Header().Get("Location"))
	state := loc.Query().Get("state")

	req := httptest.NewRequest(http.MethodGet, CaminhoCallback+"?error=access_denied&state="+url.QueryEscape(state), nil)
	req.AddCookie(c)
	rec = httptest.NewRecorder()
	g.Callback(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status %d", rec.Code)
	}
	if got, quero := rec.Header().Get("Location"), URLEntrar("/atividades/3", ErroLoginFalhou); got != quero {
		t.Errorf("Location = %q, quero %q", got, quero)
	}
}

// urlGoogleBruto monta /auth/google?volta= sem filtrar (para testar o filtro do handler).
func urlGoogleBruto(volta string) string {
	return CaminhoGoogle + "?" + url.Values{ParamVolta: {volta}}.Encode()
}
