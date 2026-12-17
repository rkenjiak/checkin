package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"checkin/internal/auth"
	"checkin/internal/domain"
	mw "checkin/internal/web/middleware"
)

var inicio = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func protegido(s *auth.Sessoes) http.Handler {
	return mw.RequerUsuario(s, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UsuarioDe(r.Context())
		_, _ = w.Write([]byte(u.Email))
	}))
}

func cookieSessao(t *testing.T, s *auth.Sessoes) *http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	if err := s.Iniciar(rec, domain.Usuario{ID: 1, Email: "ana@exemplo.com", Nome: "Ana"}); err != nil {
		t.Fatal(err)
	}
	return rec.Result().Cookies()[0]
}

// RF-01: sessão com 20 dias de uso renova (Set-Cookie de 30 dias); com 5, não.
func TestRequerUsuario_RenovaSessao(t *testing.T) {
	for _, c := range []struct {
		dias    int
		renovar bool
	}{{5, false}, {20, true}} {
		agora := inicio
		s := auth.NovasSessoes("segredo", false).ComRelogio(func() time.Time { return agora })
		ck := cookieSessao(t, s)
		agora = inicio.Add(time.Duration(c.dias) * 24 * time.Hour)

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(ck)
		rec := httptest.NewRecorder()
		protegido(s).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.String() != "ana@exemplo.com" {
			t.Fatalf("%d dias: status %d, corpo %q", c.dias, rec.Code, rec.Body)
		}
		cs := rec.Result().Cookies()
		if c.renovar != (len(cs) == 1) {
			t.Fatalf("%d dias: renovar=%v, cookies=%+v", c.dias, c.renovar, cs)
		}
		if c.renovar && cs[0].MaxAge != 30*24*60*60 {
			t.Errorf("%d dias: MaxAge = %d, quero 30 dias", c.dias, cs[0].MaxAge)
		}
	}
}

// Contrato de sessão ausente/expirada (docs/ARQUITETURA.md › Segurança).
func TestRequerUsuario_SemSessao(t *testing.T) {
	agora := inicio
	s := auth.NovasSessoes("segredo", false).ComRelogio(func() time.Time { return agora })
	vencido := cookieSessao(t, s)
	agora = inicio.Add(31 * 24 * time.Hour)

	casos := []struct {
		nome    string
		metodo  string
		alvo    string
		htmx    bool
		cookie  *http.Cookie
		cabec   map[string]string
		status  int
		destino string
	}{
		{
			nome: "GET sem cookie (primeira visita): sem mensagem", metodo: http.MethodGet, alvo: "/atividades/3",
			status: http.StatusSeeOther, destino: "/entrar?volta=%2Fatividades%2F3",
		},
		{
			nome: "GET da Hoje sem cookie: sem volta", metodo: http.MethodGet, alvo: "/",
			status: http.StatusSeeOther, destino: "/entrar",
		},
		{
			nome: "GET com cookie vencido", metodo: http.MethodGet, alvo: "/?data=2026-12-15", cookie: vencido,
			status: http.StatusSeeOther, destino: "/entrar?erro=expirou&volta=%2F%3Fdata%3D2026-12-15",
		},
		{
			nome: "hx-post de check-in na Hoje", metodo: http.MethodPost, alvo: "/atividades/3/checkin", htmx: true,
			cabec:  map[string]string{"HX-Current-URL": "http://example.com/"},
			status: http.StatusUnauthorized, destino: "/entrar?erro=expirou",
		},
		{
			nome: "hx-post numa página interna volta para ela", metodo: http.MethodPost, alvo: "/atividades/3/arquivar", htmx: true,
			cookie: vencido, cabec: map[string]string{"HX-Current-URL": "http://example.com/atividades/3"},
			status: http.StatusUnauthorized, destino: "/entrar?erro=expirou&volta=%2Fatividades%2F3",
		},
		{
			nome: "hx-get com HX-Current-URL de outra origem cai na Hoje", metodo: http.MethodGet, alvo: "/atividades/3/folha", htmx: true,
			cabec:  map[string]string{"HX-Current-URL": "https://exemplo.com/atividades/3"},
			status: http.StatusUnauthorized, destino: "/entrar?erro=expirou",
		},
		{
			nome: "POST sem htmx usa o Referer da mesma origem", metodo: http.MethodPost, alvo: "/atividades/3/arquivar",
			cookie: vencido, cabec: map[string]string{"Referer": "http://example.com/atividades/3"},
			status: http.StatusSeeOther, destino: "/entrar?erro=expirou&volta=%2Fatividades%2F3",
		},
		{
			nome: "POST sem htmx nem Referer", metodo: http.MethodPost, alvo: "/atividades/nova", cookie: vencido,
			status: http.StatusSeeOther, destino: "/entrar?erro=expirou",
		},
		{
			nome: "GET de caminho //exemplo.com não vira volta", metodo: http.MethodGet, alvo: "//exemplo.com",
			status: http.StatusSeeOther, destino: "/entrar",
		},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			req := httptest.NewRequest(c.metodo, "http://example.com/", nil)
			req.URL.Path, req.URL.RawQuery, _ = strings.Cut(c.alvo, "?")
			req.RequestURI = c.alvo
			if c.htmx {
				req.Header.Set("HX-Request", "true")
			}
			for k, v := range c.cabec {
				req.Header.Set(k, v)
			}
			if c.cookie != nil {
				req.AddCookie(c.cookie)
			}
			rec := httptest.NewRecorder()
			protegido(s).ServeHTTP(rec, req)
			if rec.Code != c.status {
				t.Fatalf("status = %d, quero %d", rec.Code, c.status)
			}
			cab := "Location"
			if c.htmx {
				cab = "HX-Redirect"
				if rec.Body.Len() != 0 {
					t.Errorf("401 do htmx deveria vir sem corpo, veio %q", rec.Body)
				}
			}
			if got := rec.Header().Get(cab); got != c.destino {
				t.Errorf("%s = %q, quero %q", cab, got, c.destino)
			}
		})
	}
}
