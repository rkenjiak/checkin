package auth

import (
	"errors"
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

// Sessão deslizante (RF-01): com 20 dias de uso (faltam 10) renova por mais
// 30 dias; com 5 dias de uso (faltam 25) não renova.
func TestSessao_Deslizante(t *testing.T) {
	inicio := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	dia := 24 * time.Hour
	casos := []struct {
		nome    string
		uso     time.Duration
		renovar bool
	}{
		{"5 dias de uso", 5 * dia, false},
		{"14 dias e 23 h de uso", 15*dia - time.Hour, false},
		{"15 dias e 1 h de uso", 15*dia + time.Hour, true},
		{"20 dias de uso", 20 * dia, true},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			s := NovasSessoes("segredo", false).ComRelogio(func() time.Time { return inicio })
			u := domain.Usuario{ID: 3, Email: "eu@exemplo.com", Nome: "Eu"}
			rec := httptest.NewRecorder()
			_ = s.Iniciar(rec, u)
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.AddCookie(cookieDe(t, rec))

			agora := inicio.Add(c.uso)
			s.ComRelogio(func() time.Time { return agora })
			rec = httptest.NewRecorder()
			got, err := s.UsuarioRenovando(rec, req)
			if err != nil || got != u {
				t.Fatalf("UsuarioRenovando = %+v, %v", got, err)
			}
			cs := rec.Result().Cookies()
			if !c.renovar {
				if len(cs) != 0 {
					t.Fatalf("não deveria renovar, veio %d cookie(s)", len(cs))
				}
				return
			}
			if len(cs) != 1 || cs[0].MaxAge != int(duracaoSessao.Seconds()) {
				t.Fatalf("esperava 1 cookie de 30 dias, veio %+v", cs)
			}
			// O cookie novo vale 30 dias a partir de agora.
			req2 := httptest.NewRequest(http.MethodGet, "/", nil)
			req2.AddCookie(cs[0])
			s.ComRelogio(func() time.Time { return agora.Add(duracaoSessao - time.Minute) })
			if _, err := s.Usuario(req2); err != nil {
				t.Errorf("cookie renovado deveria valer 30 dias: %v", err)
			}
			s.ComRelogio(func() time.Time { return agora.Add(duracaoSessao) })
			if _, err := s.Usuario(req2); !errors.Is(err, ErrSessaoExpirada) {
				t.Errorf("cookie renovado deveria vencer em 30 dias: %v", err)
			}
		})
	}
}

func TestSessao_ErrosDistinguemSemSessaoDeExpirada(t *testing.T) {
	s := NovasSessoes("segredo", false)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if _, err := s.Usuario(req); !errors.Is(err, ErrSemSessao) || errors.Is(err, ErrSessaoExpirada) {
		t.Errorf("sem cookie: %v", err)
	}
	req.AddCookie(&http.Cookie{Name: cookieSessao, Value: "lixo"})
	if _, err := s.Usuario(req); !errors.Is(err, ErrSessaoExpirada) {
		t.Errorf("cookie inválido: %v", err)
	}
}

// Cookie adulterado ou vencido nunca gera cookie de renovação.
func TestSessao_RenovandoNaoRenovaCookieRuim(t *testing.T) {
	inicio := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := NovasSessoes("segredo", false).ComRelogio(func() time.Time { return inicio })
	rec := httptest.NewRecorder()
	_ = s.Iniciar(rec, domain.Usuario{ID: 3, Email: "eu@exemplo.com", Nome: "Eu"})
	bom := cookieDe(t, rec)

	conteudo, mac, _ := strings.Cut(bom.Value, ".")
	casos := map[string]struct {
		valor string
		agora time.Time
	}{
		"vencido":            {bom.Value, inicio.Add(duracaoSessao + time.Second)},
		"MAC adulterado":     {conteudo + "." + strings.Repeat("A", len(mac)), inicio.Add(20 * 24 * time.Hour)},
		"conteúdo trocado":   {"e30." + mac, inicio.Add(20 * 24 * time.Hour)},
		"sem ponto":          {"lixo", inicio.Add(20 * 24 * time.Hour)},
		"assinado por outro": {NovasSessoes("outro", false).assinar(cookieSessao, []byte(`{"exp":9999999999,"d":{}}`)), inicio},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			s.ComRelogio(func() time.Time { return c.agora })
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.AddCookie(&http.Cookie{Name: cookieSessao, Value: c.valor})
			rec := httptest.NewRecorder()
			if _, err := s.UsuarioRenovando(rec, req); !errors.Is(err, ErrSessaoExpirada) {
				t.Fatalf("erro = %v, quero ErrSessaoExpirada", err)
			}
			if cs := rec.Result().Cookies(); len(cs) != 0 {
				t.Errorf("não deveria gravar cookie, veio %+v", cs)
			}
		})
	}
}
