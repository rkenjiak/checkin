package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// emissorFalso serve discovery, token e JWKS como o Google. Cada etapa pode
// ser trocada por outro handler (ex.: um que trava).
type emissorFalso struct {
	*provedorFalso
	srv         *httptest.Server
	descobertas atomic.Int32
	mu          sync.Mutex
	troca       map[string]http.HandlerFunc
}

const (
	rotaDiscovery = "/.well-known/openid-configuration"
	rotaToken     = "/token"
	rotaJWKS      = "/jwks"
)

func novoEmissorFalso(t *testing.T) *emissorFalso {
	t.Helper()
	e := &emissorFalso{provedorFalso: novoProvedorFalso(t), troca: map[string]http.HandlerFunc{}}
	padrao := map[string]http.HandlerFunc{
		rotaDiscovery: func(w http.ResponseWriter, _ *http.Request) {
			responderJSON(w, map[string]any{
				"issuer": e.srv.URL, "authorization_endpoint": e.srv.URL + "/auth",
				"token_endpoint": e.srv.URL + rotaToken, "jwks_uri": e.srv.URL + rotaJWKS,
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		},
		rotaToken: func(w http.ResponseWriter, _ *http.Request) {
			responderJSON(w, map[string]any{"access_token": "a", "token_type": "Bearer", "id_token": e.idToken})
		},
		rotaJWKS: func(w http.ResponseWriter, _ *http.Request) {
			b64 := base64.RawURLEncoding
			responderJSON(w, map[string]any{"keys": []any{map[string]any{
				"kty": "RSA", "alg": "RS256", "use": "sig",
				"n": b64.EncodeToString(e.chave.N.Bytes()),
				"e": b64.EncodeToString(big.NewInt(int64(e.chave.E)).Bytes()),
			}}})
		},
	}
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == rotaDiscovery {
			e.descobertas.Add(1)
		}
		e.mu.Lock()
		h := e.troca[r.URL.Path]
		e.mu.Unlock()
		if h == nil {
			h = padrao[r.URL.Path]
		}
		h(w, r)
	}))
	t.Cleanup(e.srv.Close)
	return e
}

func responderJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// trocar substitui o handler da rota; nil volta ao padrão.
func (e *emissorFalso) trocar(rota string, h http.HandlerFunc) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.troca[rota] = h
}

// travar só responde quando o cliente desiste.
func travar(_ http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	<-r.Context().Done()
}

func (e *emissorFalso) google() *Google {
	g := NovoGoogle(ConfigGoogle{ClientID: "id", ClientSecret: "s", BaseURL: "https://app.exemplo"},
		acessoTabela("ana@exemplo.com"), NovasSessoes("segredo", false), &usuariosFalsos{}, slog.New(slog.DiscardHandler))
	g.emissor = e.srv.URL
	return g
}

func entrar(g *Google) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	g.Entrar(rec, httptest.NewRequest(http.MethodGet, urlGoogleBruto("/atividades/3"), nil))
	return rec
}

// O Google fora do ar não impede montar o login; quem tenta entrar volta para
// /entrar, e a falha não fica guardada: a tentativa seguinte refaz o discovery.
func TestGoogle_DiscoverySobDemanda(t *testing.T) {
	e := novoEmissorFalso(t)
	e.trocar(rotaDiscovery, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "fora do ar", http.StatusBadGateway)
	})
	g := e.google()
	if n := e.descobertas.Load(); n != 0 {
		t.Fatalf("NovoGoogle fez %d discoveries; não deveria acessar a rede", n)
	}

	for range 2 {
		rec := entrar(g)
		if got, quero := rec.Header().Get("Location"), URLEntrar("/atividades/3", ErroLoginFalhou); rec.Code != http.StatusSeeOther || got != quero {
			t.Fatalf("com o Google fora: %d para %q, quero 303 para %q", rec.Code, got, quero)
		}
		if c := rec.Result().Cookies(); len(c) != 0 {
			t.Errorf("a falha não deveria gravar o estado OAuth: %+v", c)
		}
	}
	if n := e.descobertas.Load(); n != 2 {
		t.Fatalf("discoveries com erro = %d, quero 2 (um por tentativa)", n)
	}

	e.trocar(rotaDiscovery, nil)
	for range 3 {
		if rec := entrar(g); rec.Code != http.StatusFound || !strings.HasPrefix(rec.Header().Get("Location"), e.srv.URL+"/auth?") {
			t.Fatalf("depois de voltar: %d para %q", rec.Code, rec.Header().Get("Location"))
		}
	}
	if n := e.descobertas.Load(); n != 3 {
		t.Errorf("discoveries = %d, quero 3 (o sucesso fica guardado)", n)
	}
}

// Logins simultâneos dividem um discovery só. O primeiro a chegar desistir não
// derruba os outros, e ninguém espera além do próprio prazo.
func TestGoogle_DiscoveryConcorrente(t *testing.T) {
	e := novoEmissorFalso(t)
	chegou, liberar := make(chan struct{}), make(chan struct{})
	e.trocar(rotaDiscovery, func(w http.ResponseWriter, r *http.Request) {
		close(chegou) // um 2º discovery entraria em pânico aqui
		<-liberar
		responderJSON(w, map[string]any{"issuer": e.srv.URL, "authorization_endpoint": e.srv.URL + "/auth"})
	})
	g := e.google()

	ctx, desistir := context.WithCancel(context.Background())
	primeiro := make(chan error, 1)
	go func() {
		_, err := g.obterCliente(ctx)
		primeiro <- err
	}()
	<-chegou
	desistir()
	if err := <-primeiro; !errors.Is(err, context.Canceled) {
		t.Fatalf("quem desistiu recebeu %v, quero context.Canceled", err)
	}
	curto, cancelar := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancelar()
	if _, err := g.obterCliente(curto); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("prazo próprio: %v, quero context.DeadlineExceeded", err)
	}

	const espera = 8
	erros := make(chan error, espera)
	for range espera {
		go func() {
			_, err := g.obterCliente(context.Background())
			erros <- err
		}()
	}
	close(liberar)
	for range espera {
		if err := <-erros; err != nil {
			t.Errorf("concorrente falhou: %v", err)
		}
	}
	if n := e.descobertas.Load(); n != 1 {
		t.Errorf("discoveries = %d, quero 1", n)
	}
}

// Discovery, token e chaves públicas pela rede. O estado vem de Entrar numa
// instância e o callback pode cair em outra, ainda sem discovery. As chaves são
// buscadas de novo mesmo com a requisição que fez o discovery já encerrada.
func TestGoogleCallback_ComDiscoveryEJWKS(t *testing.T) {
	e := novoEmissorFalso(t)
	g := e.google()
	ctx, encerrar := context.WithCancel(context.Background())
	rec := httptest.NewRecorder()
	g.Entrar(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, urlGoogleBruto("/atividades/3"), nil))
	encerrar()
	ck, est := lerEstado(t, g, rec)
	e.idToken = e.assinar(map[string]any{"iss": e.srv.URL, "nonce": est.Nonce, "email": "ana@exemplo.com", "email_verified": true})

	for nome, instancia := range map[string]*Google{"mesma instância": g, "outra instância": e.google()} {
		rec := chamarCallback(instancia, ck, url.Values{"state": {est.State}, "code": {"codigo-bom"}})
		if got := rec.Header().Get("Location"); got != "/atividades/3" {
			t.Errorf("%s: Location = %q", nome, got)
		}
		conferirCookies(t, rec, true)
	}
}

// Qualquer etapa pendurada volta para /entrar dentro do prazo, sem sessão.
func TestGoogleCallback_Timeout(t *testing.T) {
	for _, rota := range []string{rotaDiscovery, rotaToken, rotaJWKS} {
		t.Run(rota, func(t *testing.T) {
			e := novoEmissorFalso(t)
			ck, est := lerEstado(t, e.google(), entrar(e.google()))
			e.idToken = e.assinar(map[string]any{"iss": e.srv.URL, "nonce": est.Nonce, "email": "ana@exemplo.com", "email_verified": true})
			e.trocar(rota, travar)
			g := e.google()
			g.prazo = 300 * time.Millisecond
			g.http.Timeout = time.Second // o do JWKS, que não segue o ctx do callback

			inicio := time.Now()
			rec := chamarCallback(g, ck, url.Values{"state": {est.State}, "code": {"codigo-bom"}})
			if d := time.Since(inicio); d > 5*time.Second {
				t.Errorf("demorou %v", d)
			}
			if got, quero := rec.Header().Get("Location"), URLEntrar("/atividades/3", ErroLoginFalhou); rec.Code != http.StatusSeeOther || got != quero {
				t.Errorf("%d para %q, quero 303 para %q", rec.Code, got, quero)
			}
			conferirCookies(t, rec, false)
		})
	}
}

// O cliente HTTP tem o próprio timeout: é o único limite da busca de chaves,
// que o go-oidc faz fora do ctx da requisição.
func TestNovoGoogle_ClienteHTTPComTimeout(t *testing.T) {
	g := novoEmissorFalso(t).google()
	if g.http.Timeout != 10*time.Second || g.prazo != 10*time.Second {
		t.Errorf("timeout HTTP %v e prazo %v, quero 10s", g.http.Timeout, g.prazo)
	}
}

type transporteFunc func(*http.Request) (*http.Response, error)

func (f transporteFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Um panic na goroutine do discovery vira falha de login, não derruba o
// processo, e a tentativa seguinte funciona.
func TestGoogle_PanicNoDiscovery(t *testing.T) {
	e := novoEmissorFalso(t)
	g := e.google()
	original := g.http.Transport
	g.http.Transport = transporteFunc(func(*http.Request) (*http.Response, error) { panic("quebrou") })

	rec := entrar(g)
	if got, quero := rec.Header().Get("Location"), URLEntrar("/atividades/3", ErroLoginFalhou); rec.Code != http.StatusSeeOther || got != quero {
		t.Fatalf("com panic: %d para %q, quero 303 para %q", rec.Code, got, quero)
	}

	g.http.Transport = original
	if rec := entrar(g); rec.Code != http.StatusFound {
		t.Fatalf("depois do panic: %d, quero 302", rec.Code)
	}
}
