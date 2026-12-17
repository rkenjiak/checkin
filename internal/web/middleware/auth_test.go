package middleware_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"checkin/internal/auth"
	"checkin/internal/domain"
	mw "checkin/internal/web/middleware"
)

var inicio = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// fonte faz o papel da tabela emails_autorizados.
type fonte struct {
	emails []string
	err    error
}

func (f *fonte) EmailsLiberados(context.Context) ([]string, error) {
	return append([]string(nil), f.emails...), f.err
}

var logDescartado = slog.New(slog.DiscardHandler)

func protegido(s *auth.Sessoes) http.Handler {
	return protegidoCom(s, auth.NovoAcesso(nil, nil, &fonte{emails: []string{"ana@exemplo.com"}}))
}

// protegidoCom responde com o e-mail do usuário do contexto e, se admin, " (admin)".
func protegidoCom(s *auth.Sessoes, acesso *auth.Acesso) http.Handler {
	return mw.RequerUsuario(s, acesso, nil, logDescartado)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UsuarioDe(r.Context())
		_, _ = w.Write([]byte(u.Email))
		if u.Admin {
			_, _ = w.Write([]byte(" (admin)"))
		}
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
			nome: "Referer com host que só começa igual é de outra origem", metodo: http.MethodPost, alvo: "/atividades/3/arquivar",
			cookie: vencido, cabec: map[string]string{"Referer": "https://example.com.evil.com/atividades/3"},
			status: http.StatusSeeOther, destino: "/entrar?erro=expirou",
		},
		{
			nome: "Referer com usuário embutido é recusado", metodo: http.MethodPost, alvo: "/atividades/3/arquivar",
			cookie: vencido, cabec: map[string]string{"Referer": "https://evil.com@example.com/atividades/3"},
			status: http.StatusSeeOther, destino: "/entrar?erro=expirou",
		},
		{
			nome: "HX-Current-URL sem esquema http(s) é recusado", metodo: http.MethodPost, alvo: "/atividades/3/arquivar", htmx: true,
			cookie: vencido, cabec: map[string]string{"HX-Current-URL": "ftp://example.com/atividades/3"},
			status: http.StatusUnauthorized, destino: "/entrar?erro=expirou",
		},
		{
			nome: "host em maiúsculas é a mesma origem", metodo: http.MethodPost, alvo: "/atividades/3/arquivar", htmx: true,
			cookie: vencido, cabec: map[string]string{"HX-Current-URL": "https://EXAMPLE.com/atividades/3"},
			status: http.StatusUnauthorized, destino: "/entrar?erro=expirou&volta=%2Fatividades%2F3",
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
			if got := rec.Header().Values("Vary"); !slices.Contains(got, "HX-Request") {
				t.Errorf("Vary = %q, quero HX-Request", got)
			}
		})
	}
}

// Sessão vencida ou adulterada: a resposta apaga o cookie (e nunca renova),
// para a próxima visita ser uma primeira visita, sem "Sua sessão expirou".
func TestRequerUsuario_ApagaCookieRuim(t *testing.T) {
	agora := inicio
	s := auth.NovasSessoes("segredo", false).ComRelogio(func() time.Time { return agora })
	bom := cookieSessao(t, s)
	vencido := *bom
	adulterado := *bom
	adulterado.Value += "x"
	agora = inicio.Add(20 * 24 * time.Hour) // estaria no prazo de renovar

	for _, c := range []struct {
		nome   string
		cookie *http.Cookie
		agora  time.Time
		htmx   bool
	}{
		{"vencido", &vencido, inicio.Add(31 * 24 * time.Hour), false},
		{"vencido (htmx)", &vencido, inicio.Add(31 * 24 * time.Hour), true},
		{"adulterado", &adulterado, inicio.Add(20 * 24 * time.Hour), false},
		{"adulterado (htmx)", &adulterado, inicio.Add(20 * 24 * time.Hour), true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			agora = c.agora
			req := httptest.NewRequest(http.MethodGet, "/atividades", nil)
			req.AddCookie(c.cookie)
			if c.htmx {
				req.Header.Set("HX-Request", "true")
			}
			rec := httptest.NewRecorder()
			protegido(s).ServeHTTP(rec, req)
			if rec.Code != http.StatusSeeOther && rec.Code != http.StatusUnauthorized {
				t.Fatalf("status %d", rec.Code)
			}
			cs := rec.Result().Cookies()
			if len(cs) != 1 || cs[0].Name != "checkin_sessao" || cs[0].MaxAge >= 0 || cs[0].Value != "" {
				t.Fatalf("esperava só o cookie de sessão apagado, veio %+v", cs)
			}

			// A visita seguinte, sem o cookie, não fala em sessão expirada.
			rec = httptest.NewRecorder()
			protegido(s).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/atividades", nil))
			if got := rec.Header().Get("Location"); got != "/entrar?volta=%2Fatividades" {
				t.Errorf("visita seguinte: Location = %q", got)
			}
		})
	}
}

// Sem sessão nenhuma, nada de cookie na resposta.
func TestRequerUsuario_SemCookieNaoGravaCookie(t *testing.T) {
	s := auth.NovasSessoes("segredo", false)
	rec := httptest.NewRecorder()
	protegido(s).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if cs := rec.Result().Cookies(); len(cs) != 0 {
		t.Errorf("não deveria gravar cookie, veio %+v", cs)
	}
}

// RN-25: e-mail removido da tabela perde o acesso na requisição seguinte ao
// fim do cache de 60 s, com o tratamento de sessão expirada e a mensagem
// "nao-permitido"; o cookie é apagado e nunca renovado.
func TestRequerUsuario_PerdeAcessoDepoisDoCache(t *testing.T) {
	for _, htmx := range []bool{false, true} {
		t.Run(map[bool]string{false: "sem htmx", true: "htmx"}[htmx], func(t *testing.T) {
			agora := inicio
			relogio := func() time.Time { return agora }
			s := auth.NovasSessoes("segredo", false).ComRelogio(relogio)
			tabela := &fonte{emails: []string{"Ana@Exemplo.com"}}
			acesso := auth.NovoAcesso([]string{"dono@exemplo.com"}, nil, tabela).ComRelogio(relogio)
			h := protegidoCom(s, acesso)
			ck := cookieSessao(t, s)

			pedir := func() *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodGet, "/atividades/3", nil)
				req.AddCookie(ck)
				if htmx {
					req.Header.Set("HX-Request", "true")
					req.Header.Set("HX-Current-URL", "http://example.com/atividades/3")
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				return rec
			}

			if rec := pedir(); rec.Code != http.StatusOK || rec.Body.String() != "ana@exemplo.com" {
				t.Fatalf("na lista: status %d, corpo %q", rec.Code, rec.Body)
			}

			// Ana sai da lista; a sessão está no prazo de renovar.
			tabela.emails = nil
			agora = inicio.Add(20*24*time.Hour - 59*time.Second)
			acesso.ComRelogio(func() time.Time { return inicio.Add(59 * time.Second) })
			if rec := pedir(); rec.Code != http.StatusOK {
				t.Fatalf("dentro dos 60 s o cache ainda libera: status %d", rec.Code)
			}
			acesso.ComRelogio(func() time.Time { return inicio.Add(60 * time.Second) })
			rec := pedir()

			destino := "/entrar?erro=nao-permitido&volta=%2Fatividades%2F3"
			if htmx {
				if rec.Code != http.StatusUnauthorized || rec.Header().Get("HX-Redirect") != destino {
					t.Errorf("htmx: status %d, HX-Redirect %q; quero 401 e %q", rec.Code, rec.Header().Get("HX-Redirect"), destino)
				}
			} else if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != destino {
				t.Errorf("status %d, Location %q; quero 303 e %q", rec.Code, rec.Header().Get("Location"), destino)
			}
			cs := rec.Result().Cookies()
			if len(cs) != 1 || cs[0].Name != "checkin_sessao" || cs[0].MaxAge >= 0 {
				t.Errorf("esperava só o cookie de sessão apagado (sem renovação), veio %+v", cs)
			}
			if !slices.Contains(rec.Header().Values("Vary"), "HX-Request") {
				t.Errorf("Vary = %q", rec.Header().Values("Vary"))
			}
		})
	}
}

// Admin entra sem estar na tabela e ganha Admin no contexto; os demais, não.
func TestRequerUsuario_Admin(t *testing.T) {
	s := auth.NovasSessoes("segredo", false)
	for _, c := range []struct {
		admins []string
		tabela []string
		corpo  string
	}{
		{admins: []string{" ANA@exemplo.com"}, corpo: "ana@exemplo.com (admin)"},
		{tabela: []string{"ana@exemplo.com"}, corpo: "ana@exemplo.com"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(cookieSessao(t, s))
		rec := httptest.NewRecorder()
		protegidoCom(s, auth.NovoAcesso(c.admins, nil, &fonte{emails: c.tabela})).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.String() != c.corpo {
			t.Errorf("admins %q, tabela %q: status %d, corpo %q; quero %q", c.admins, c.tabela, rec.Code, rec.Body, c.corpo)
		}
	}
}

// Modo sem auth (dev): o usuário local é admin.
func TestRequerUsuario_UsuarioLocalEhAdmin(t *testing.T) {
	local := &domain.Usuario{ID: 1, Email: "local@checkin.local", Nome: "Você"}
	h := mw.RequerUsuario(auth.NovasSessoes("segredo", false), nil, local, logDescartado)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UsuarioDe(r.Context())
		if !u.Admin || u.Email != local.Email {
			t.Errorf("usuário local = %+v, quero admin", u)
		}
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if local.Admin {
		t.Error("não deveria alterar o usuário local compartilhado")
	}
}

// Sem conseguir ler a lista, não libera: 503, sem apagar a sessão.
func TestRequerUsuario_FalhaAoConferirAcesso(t *testing.T) {
	s := auth.NovasSessoes("segredo", false)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(cookieSessao(t, s))
	rec := httptest.NewRecorder()
	protegidoCom(s, auth.NovoAcesso(nil, nil, &fonte{err: errors.New("banco fora")})).ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable || len(rec.Result().Cookies()) != 0 {
		t.Errorf("status %d, cookies %+v; quero 503 sem mexer no cookie", rec.Code, rec.Result().Cookies())
	}
}

// Sem usuário local, o controle de acesso é obrigatório (falha fechada).
func TestRequerUsuario_ExigeAcesso(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("esperava pânico sem Acesso nem usuário local")
		}
	}()
	mw.RequerUsuario(auth.NovasSessoes("segredo", false), nil, nil, logDescartado)
}
