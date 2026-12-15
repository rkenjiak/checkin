package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"checkin/internal/domain"
)

func cookieDe(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	cs := rec.Result().Cookies()
	if len(cs) != 1 {
		t.Fatalf("esperava 1 cookie, veio %d", len(cs))
	}
	return cs[0]
}

func TestSessao_IdaEVolta(t *testing.T) {
	s := NovasSessoes("segredo", true)
	rec := httptest.NewRecorder()
	u := domain.Usuario{ID: 7, Email: "eu@exemplo.com", Nome: "Eu Mesmo"}
	if err := s.Iniciar(rec, u); err != nil {
		t.Fatal(err)
	}
	c := cookieDe(t, rec)
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("flags do cookie: %+v", c)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(c)
	got, err := s.Usuario(req)
	if err != nil {
		t.Fatal(err)
	}
	if got != u {
		t.Errorf("usuário = %+v, quero %+v", got, u)
	}
}

func TestSessao_RecusaAdulterada(t *testing.T) {
	s := NovasSessoes("segredo", false)
	rec := httptest.NewRecorder()
	_ = s.Iniciar(rec, domain.Usuario{ID: 1})
	c := cookieDe(t, rec)

	conteudo, mac, _ := strings.Cut(c.Value, ".")
	adulterados := map[string]string{
		"conteúdo trocado": conteudo + "A." + mac,
		"sem assinatura":   conteudo,
		"outra chave":      assinadoCom(t, "outro-segredo"),
	}
	for nome, valor := range adulterados {
		t.Run(nome, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.AddCookie(&http.Cookie{Name: c.Name, Value: valor})
			if _, err := s.Usuario(req); err == nil {
				t.Error("deveria recusar cookie adulterado")
			}
		})
	}
}

func assinadoCom(t *testing.T, segredo string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	_ = NovasSessoes(segredo, false).Iniciar(rec, domain.Usuario{ID: 1})
	return cookieDe(t, rec).Value
}

func TestSessao_Expira(t *testing.T) {
	s := NovasSessoes("segredo", false)
	inicio := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.agora = func() time.Time { return inicio }
	rec := httptest.NewRecorder()
	_ = s.Iniciar(rec, domain.Usuario{ID: 1})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(cookieDe(t, rec))

	s.agora = func() time.Time { return inicio.Add(duracaoSessao + time.Second) }
	if _, err := s.Usuario(req); err == nil {
		t.Error("sessão expirada deveria ser recusada")
	}
}

func TestSessao_AssinaturaAmarradaAoNomeDoCookie(t *testing.T) {
	s := NovasSessoes("segredo", false)
	rec := httptest.NewRecorder()
	_ = s.gravar(rec, cookieOAuth, estadoOAuth{State: "x"}, time.Minute)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: cookieSessao, Value: cookieDe(t, rec).Value})
	if _, err := s.Usuario(req); err == nil {
		t.Error("valor assinado para outro cookie não deveria valer como sessão")
	}
}
