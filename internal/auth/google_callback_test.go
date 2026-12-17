package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"checkin/internal/domain"
)

// provedorFalso faz o papel do Google no callback: o endpoint de token
// devolve o id_token que o teste montar, assinado com uma chave RSA cujo
// par público o verificador conhece (sem discovery nem JWKS).
type provedorFalso struct {
	t       *testing.T
	chave   *rsa.PrivateKey
	srv     *httptest.Server
	idToken string // o que o endpoint de token devolve
}

func novoProvedorFalso(t *testing.T) *provedorFalso {
	t.Helper()
	chave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &provedorFalso{t: t, chave: chave}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil || r.PostForm.Get("code") != "codigo-bom" || r.PostForm.Get("code_verifier") == "" {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "acesso", "token_type": "Bearer", "expires_in": 3600, "id_token": p.idToken,
		})
	}))
	t.Cleanup(p.srv.Close)
	return p
}

// assinar monta um JWT RS256 com as claims dadas (iss, aud, exp e iat padrão).
func (p *provedorFalso) assinar(claims map[string]any) string {
	p.t.Helper()
	agora := time.Now()
	base := map[string]any{"iss": emissorGoogle, "aud": "id", "sub": "123", "iat": agora.Unix(), "exp": agora.Add(time.Hour).Unix()}
	for k, v := range claims {
		base[k] = v
	}
	b64 := base64.RawURLEncoding
	cab, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	corpo, _ := json.Marshal(base)
	entrada := b64.EncodeToString(cab) + "." + b64.EncodeToString(corpo)
	h := sha256.Sum256([]byte(entrada))
	ass, err := rsa.SignPKCS1v15(rand.Reader, p.chave, crypto.SHA256, h[:])
	if err != nil {
		p.t.Fatal(err)
	}
	return entrada + "." + b64.EncodeToString(ass)
}

// usuariosFalsos registra as chamadas a RegistrarLogin (que no store grava
// ultimo_login_em).
type usuariosFalsos struct{ salvos []string }

func (u *usuariosFalsos) RegistrarLogin(_ context.Context, email, nome string) (domain.Usuario, error) {
	u.salvos = append(u.salvos, email+"|"+nome)
	return domain.Usuario{ID: 9, Email: email, Nome: nome}, nil
}

// fonteFalsa faz o papel da tabela emails_autorizados.
type fonteFalsa struct {
	emails    []string
	err       error
	consultas int
}

func (f *fonteFalsa) EmailsLiberados(context.Context) ([]string, error) {
	f.consultas++
	return append([]string(nil), f.emails...), f.err
}

// acessoTabela libera só os e-mails dados, como se estivessem na tabela.
func acessoTabela(emails ...string) *Acesso { return NovoAcesso(nil, nil, &fonteFalsa{emails: emails}) }

func googleComProvedor(t *testing.T, p *provedorFalso, acesso *Acesso) (*Google, *usuariosFalsos) {
	t.Helper()
	us := &usuariosFalsos{}
	return &Google{
		oauth: oauth2.Config{
			ClientID: "id", ClientSecret: "segredo-cliente", RedirectURL: "https://app.exemplo" + CaminhoCallback,
			Endpoint: oauth2.Endpoint{AuthURL: "https://accounts.google.com/o/oauth2/auth", TokenURL: p.srv.URL + "/token"},
		},
		verificador: oidc.NewVerifier(emissorGoogle, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&p.chave.PublicKey}}, &oidc.Config{ClientID: "id"}),
		acesso:      acesso,
		sessoes:     NovasSessoes("segredo", false),
		usuarios:    us,
		log:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	}, us
}

// iniciarLogin passa por Entrar e devolve o cookie de estado e o estado gravado.
func iniciarLogin(t *testing.T, g *Google, volta string) (*http.Cookie, estadoOAuth) {
	t.Helper()
	rec := httptest.NewRecorder()
	g.Entrar(rec, httptest.NewRequest(http.MethodGet, urlGoogleBruto(volta), nil))
	c := cookieDe(t, rec)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(c)
	var est estadoOAuth
	if _, err := g.sessoes.ler(req, cookieOAuth, &est); err != nil {
		t.Fatal(err)
	}
	return c, est
}

func chamarCallback(g *Google, cookie *http.Cookie, query url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, CaminhoCallback+"?"+query.Encode(), nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	g.Callback(rec, req)
	return rec
}

// conferirCookies exige o cookie de estado apagado e, se sessao, um cookie
// de sessão novo (senão, nenhum).
func conferirCookies(t *testing.T, rec *httptest.ResponseRecorder, sessao bool) {
	t.Helper()
	var apagouOAuth, gravouSessao bool
	for _, c := range rec.Result().Cookies() {
		switch c.Name {
		case cookieOAuth:
			apagouOAuth = c.MaxAge < 0 && c.Value == ""
		case cookieSessao:
			gravouSessao = c.MaxAge > 0 && c.Value != ""
		}
	}
	if !apagouOAuth {
		t.Errorf("o cookie %s deveria ser apagado: %+v", cookieOAuth, rec.Result().Cookies())
	}
	if gravouSessao != sessao {
		t.Errorf("cookie de sessão gravado = %v, quero %v", gravouSessao, sessao)
	}
}

func TestGoogleCallback_CaminhoFeliz(t *testing.T) {
	for _, c := range []struct{ volta, destino string }{
		{"/atividades/3", "/atividades/3"},
		{"", "/"},
		{"/?data=2026-12-15", "/?data=2026-12-15"},
	} {
		t.Run(c.destino, func(t *testing.T) {
			p := novoProvedorFalso(t)
			g, us := googleComProvedor(t, p, acessoTabela("ana@exemplo.com"))
			ck, est := iniciarLogin(t, g, c.volta)
			p.idToken = p.assinar(map[string]any{"nonce": est.Nonce, "email": "Ana@Exemplo.com", "email_verified": true, "name": "Ana"})

			rec := chamarCallback(g, ck, url.Values{"state": {est.State}, "code": {"codigo-bom"}})
			if rec.Code != http.StatusSeeOther {
				t.Fatalf("status %d", rec.Code)
			}
			if got := rec.Header().Get("Location"); got != c.destino {
				t.Errorf("Location = %q, quero %q", got, c.destino)
			}
			conferirCookies(t, rec, true)
			if len(us.salvos) != 1 || us.salvos[0] != "ana@exemplo.com|Ana" {
				t.Errorf("usuários salvos = %q", us.salvos)
			}
		})
	}
}

// Toda falha volta para /entrar com "falhou", apaga o cookie de estado e não
// inicia sessão.
func TestGoogleCallback_Falhas(t *testing.T) {
	const volta = "/atividades/3"
	casos := []struct {
		nome     string
		preparar func(t *testing.T, g *Google, p *provedorFalso, ck *http.Cookie, est estadoOAuth) (*http.Cookie, url.Values)
		destino  string
	}{
		{
			nome: "state divergente",
			preparar: func(t *testing.T, _ *Google, p *provedorFalso, ck *http.Cookie, est estadoOAuth) (*http.Cookie, url.Values) {
				p.idToken = p.assinar(map[string]any{"nonce": est.Nonce, "email": "ana@exemplo.com", "email_verified": true})
				return ck, url.Values{"state": {est.State + "x"}, "code": {"codigo-bom"}}
			},
			destino: URLEntrar(volta, ErroLoginFalhou),
		},
		{
			nome: "state ausente",
			preparar: func(t *testing.T, _ *Google, _ *provedorFalso, ck *http.Cookie, _ estadoOAuth) (*http.Cookie, url.Values) {
				return ck, url.Values{"code": {"codigo-bom"}}
			},
			destino: URLEntrar(volta, ErroLoginFalhou),
		},
		{
			nome: "estado gravado com state e nonce vazios",
			preparar: func(t *testing.T, g *Google, p *provedorFalso, _ *http.Cookie, est estadoOAuth) (*http.Cookie, url.Values) {
				rec := httptest.NewRecorder()
				if err := g.sessoes.gravar(rec, cookieOAuth, estadoOAuth{Verifier: est.Verifier, Volta: volta}, validadeOAuth); err != nil {
					t.Fatal(err)
				}
				p.idToken = p.assinar(map[string]any{"email": "ana@exemplo.com", "email_verified": true})
				return cookieDe(t, rec), url.Values{"state": {""}, "code": {"codigo-bom"}}
			},
			destino: URLEntrar(volta, ErroLoginFalhou),
		},
		{
			nome: "nonce divergente",
			preparar: func(t *testing.T, _ *Google, p *provedorFalso, ck *http.Cookie, est estadoOAuth) (*http.Cookie, url.Values) {
				p.idToken = p.assinar(map[string]any{"nonce": "outro", "email": "ana@exemplo.com", "email_verified": true})
				return ck, url.Values{"state": {est.State}, "code": {"codigo-bom"}}
			},
			destino: URLEntrar(volta, ErroLoginFalhou),
		},
		{
			nome: "id_token assinado por outra chave",
			preparar: func(t *testing.T, _ *Google, p *provedorFalso, ck *http.Cookie, est estadoOAuth) (*http.Cookie, url.Values) {
				outro := novoProvedorFalso(t)
				p.idToken = outro.assinar(map[string]any{"nonce": est.Nonce, "email": "ana@exemplo.com", "email_verified": true})
				return ck, url.Values{"state": {est.State}, "code": {"codigo-bom"}}
			},
			destino: URLEntrar(volta, ErroLoginFalhou),
		},
		{
			nome: "código recusado pelo Google",
			preparar: func(t *testing.T, _ *Google, _ *provedorFalso, ck *http.Cookie, est estadoOAuth) (*http.Cookie, url.Values) {
				return ck, url.Values{"state": {est.State}, "code": {"codigo-ruim"}}
			},
			destino: URLEntrar(volta, ErroLoginFalhou),
		},
		{
			nome: "cookie de estado ausente",
			preparar: func(t *testing.T, _ *Google, _ *provedorFalso, _ *http.Cookie, est estadoOAuth) (*http.Cookie, url.Values) {
				return nil, url.Values{"state": {est.State}, "code": {"codigo-bom"}}
			},
			destino: URLEntrar("", ErroLoginFalhou),
		},
		{
			nome: "cookie de estado adulterado",
			preparar: func(t *testing.T, _ *Google, _ *provedorFalso, ck *http.Cookie, est estadoOAuth) (*http.Cookie, url.Values) {
				conteudo, mac, _ := strings.Cut(ck.Value, ".")
				ruim := *ck
				ruim.Value = conteudo + "." + strings.Repeat("A", len(mac))
				return &ruim, url.Values{"state": {est.State}, "code": {"codigo-bom"}}
			},
			destino: URLEntrar("", ErroLoginFalhou),
		},
		{
			nome: "cookie de estado expirado",
			preparar: func(t *testing.T, g *Google, _ *provedorFalso, ck *http.Cookie, est estadoOAuth) (*http.Cookie, url.Values) {
				depois := time.Now().Add(validadeOAuth + time.Minute)
				g.sessoes.ComRelogio(func() time.Time { return depois })
				return ck, url.Values{"state": {est.State}, "code": {"codigo-bom"}}
			},
			destino: URLEntrar("", ErroLoginFalhou),
		},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			p := novoProvedorFalso(t)
			g, us := googleComProvedor(t, p, acessoTabela())
			ck, est := iniciarLogin(t, g, volta)
			ck, q := c.preparar(t, g, p, ck, est)

			rec := chamarCallback(g, ck, q)
			if rec.Code != http.StatusSeeOther {
				t.Fatalf("status %d", rec.Code)
			}
			if got := rec.Header().Get("Location"); got != c.destino {
				t.Errorf("Location = %q, quero %q", got, c.destino)
			}
			conferirCookies(t, rec, false)
			if len(us.salvos) != 0 {
				t.Errorf("não deveria salvar usuário: %q", us.salvos)
			}
		})
	}
}

// E-mail fora da lista (ou não verificado) volta com "nao-permitido",
// mantendo o caminho de volta para tentar com outra conta.
func TestGoogleCallback_EmailNaoAutorizado(t *testing.T) {
	for nome, claims := range map[string]map[string]any{
		"fora da lista":                {"email": "bia@exemplo.com", "email_verified": true},
		"não verificado, mesmo admin":  {"email": "ana@exemplo.com", "email_verified": false},
		"não verificado, mesmo legado": {"email": "leo@exemplo.com", "email_verified": false},
		"não verificado, sem a claim":  {"email": "caio@exemplo.com"},
		"sem e-mail":                   {"email_verified": true},
	} {
		t.Run(nome, func(t *testing.T) {
			p := novoProvedorFalso(t)
			acesso := NovoAcesso([]string{"ana@exemplo.com"}, []string{"leo@exemplo.com"}, &fonteFalsa{emails: []string{"caio@exemplo.com"}})
			g, us := googleComProvedor(t, p, acesso)
			ck, est := iniciarLogin(t, g, "/atividades/3")
			claims["nonce"] = est.Nonce
			p.idToken = p.assinar(claims)

			rec := chamarCallback(g, ck, url.Values{"state": {est.State}, "code": {"codigo-bom"}})
			if got, quero := rec.Header().Get("Location"), URLEntrar("/atividades/3", ErroLoginNaoPermitido); got != quero {
				t.Errorf("Location = %q, quero %q", got, quero)
			}
			conferirCookies(t, rec, false)
			if len(us.salvos) != 0 {
				t.Errorf("não deveria salvar usuário: %q", us.salvos)
			}
		})
	}
}

// RN-23: admin, tabela ou ALLOWED_EMAILS entram, sem diferenciar maiúsculas,
// e o login passa por RegistrarLogin (que grava ultimo_login_em).
func TestGoogleCallback_RN23(t *testing.T) {
	for _, c := range []struct{ nome, email string }{
		{"admin", "Dono@Exemplo.com"},
		{"na tabela, gravada com maiúsculas", "bia@exemplo.com"},
		{"legado ALLOWED_EMAILS", "LEO@exemplo.com"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := novoProvedorFalso(t)
			acesso := NovoAcesso([]string{"dono@exemplo.com"}, []string{"leo@exemplo.com"}, &fonteFalsa{emails: []string{"Bia@Exemplo.com"}})
			g, us := googleComProvedor(t, p, acesso)
			ck, est := iniciarLogin(t, g, "")
			p.idToken = p.assinar(map[string]any{"nonce": est.Nonce, "email": c.email, "email_verified": true, "name": "X"})

			rec := chamarCallback(g, ck, url.Values{"state": {est.State}, "code": {"codigo-bom"}})
			if got := rec.Header().Get("Location"); got != "/" {
				t.Fatalf("Location = %q", got)
			}
			conferirCookies(t, rec, true)
			if quero := strings.ToLower(c.email) + "|X"; len(us.salvos) != 1 || us.salvos[0] != quero {
				t.Errorf("RegistrarLogin = %q, quero %q", us.salvos, quero)
			}
		})
	}
}

// Sem conseguir ler a allow list, ninguém de fora do ambiente entra: volta
// com "falhou" (tente de novo), não "nao-permitido".
func TestGoogleCallback_FalhaAoLerLista(t *testing.T) {
	p := novoProvedorFalso(t)
	g, us := googleComProvedor(t, p, NovoAcesso(nil, nil, &fonteFalsa{err: errors.New("banco fora")}))
	ck, est := iniciarLogin(t, g, "")
	p.idToken = p.assinar(map[string]any{"nonce": est.Nonce, "email": "bia@exemplo.com", "email_verified": true})

	rec := chamarCallback(g, ck, url.Values{"state": {est.State}, "code": {"codigo-bom"}})
	if got, quero := rec.Header().Get("Location"), URLEntrar("", ErroLoginFalhou); got != quero {
		t.Errorf("Location = %q, quero %q", got, quero)
	}
	conferirCookies(t, rec, false)
	if len(us.salvos) != 0 {
		t.Errorf("não deveria salvar usuário: %q", us.salvos)
	}
}
