package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"checkin/internal/domain"
)

const (
	emissorGoogle   = "https://accounts.google.com"
	cookieOAuth     = "checkin_oauth"
	validadeOAuth   = 10 * time.Minute
	CaminhoLogin    = "/entrar"
	CaminhoGoogle   = "/auth/google"
	CaminhoCallback = "/auth/google/callback"
)

// Códigos de erro passados para a página de login (?erro=...).
const (
	ErroLoginFalhou       = "falhou"
	ErroLoginNaoPermitido = "nao-permitido"
	// ErroSessaoExpirada: o middleware mandou para o login porque a sessão
	// venceu (não é erro do login; a tela mostra "Sua sessão expirou.").
	ErroSessaoExpirada = "expirou"
)

// RepositorioUsuarios é o que o login precisa do store.
type RepositorioUsuarios interface {
	// RegistrarLogin cria ou atualiza o usuário e grava ultimo_login_em.
	RegistrarLogin(ctx context.Context, email, nome string) (domain.Usuario, error)
}

// ConfigGoogle são as credenciais do cliente OAuth criado no Google Cloud Console.
type ConfigGoogle struct {
	ClientID     string
	ClientSecret string
	BaseURL      string // o callback é BaseURL + /auth/google/callback
}

// Google implementa o fluxo Authorization Code + PKCE do OpenID Connect.
type Google struct {
	oauth       oauth2.Config
	verificador *oidc.IDTokenVerifier
	acesso      *Acesso
	sessoes     *Sessoes
	usuarios    RepositorioUsuarios
	log         *slog.Logger
}

// NovoGoogle busca a configuração do provedor (discovery) e monta o cliente.
// Quem pode entrar é decidido por acesso (RN-23).
func NovoGoogle(ctx context.Context, cfg ConfigGoogle, acesso *Acesso, sessoes *Sessoes, usuarios RepositorioUsuarios, log *slog.Logger) (*Google, error) {
	if acesso == nil {
		panic("auth.NovoGoogle: o controle de acesso é obrigatório")
	}
	provedor, err := oidc.NewProvider(ctx, emissorGoogle)
	if err != nil {
		return nil, fmt.Errorf("descobrir provedor OIDC do Google: %w", err)
	}
	return &Google{
		oauth: oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			Endpoint:     provedor.Endpoint(),
			RedirectURL:  cfg.BaseURL + CaminhoCallback,
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verificador: provedor.Verifier(&oidc.Config{ClientID: cfg.ClientID}),
		acesso:      acesso,
		sessoes:     sessoes,
		usuarios:    usuarios,
		log:         log,
	}, nil
}

// estadoOAuth fica num cookie assinado de vida curta entre o redirect e o callback.
type estadoOAuth struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Volta    string `json:"r,omitempty"` // caminho local para depois do login
}

// Entrar redireciona o navegador para a tela de consentimento do Google.
func (g *Google) Entrar(w http.ResponseWriter, r *http.Request) {
	est := estadoOAuth{
		State: aleatorio(), Nonce: aleatorio(), Verifier: oauth2.GenerateVerifier(),
		Volta: VoltaSegura(r.URL.Query().Get(ParamVolta)),
	}
	if err := g.sessoes.gravar(w, cookieOAuth, est, validadeOAuth); err != nil {
		g.falhar(w, r, est.Volta, "gravar estado OAuth", err)
		return
	}
	url := g.oauth.AuthCodeURL(est.State,
		oidc.Nonce(est.Nonce),
		oauth2.S256ChallengeOption(est.Verifier),
		oauth2.SetAuthURLParam("prompt", "select_account"),
	)
	http.Redirect(w, r, url, http.StatusFound)
}

// Callback recebe o código do Google, valida o ID token e inicia a sessão.
func (g *Google) Callback(w http.ResponseWriter, r *http.Request) {
	var est estadoOAuth
	_, err := g.sessoes.ler(r, cookieOAuth, &est)
	g.sessoes.apagar(w, cookieOAuth)
	if err != nil {
		g.falhar(w, r, "", "estado OAuth ausente ou expirado", err)
		return
	}
	volta := VoltaSegura(est.Volta)

	q := r.URL.Query()
	if !iguais(q.Get("state"), est.State) {
		g.falhar(w, r, volta, "state não confere", nil)
		return
	}
	if e := q.Get("error"); e != "" { // ex.: usuário cancelou
		g.falhar(w, r, volta, "Google devolveu erro", errors.New(e))
		return
	}

	tok, err := g.oauth.Exchange(r.Context(), q.Get("code"), oauth2.VerifierOption(est.Verifier))
	if err != nil {
		g.falhar(w, r, volta, "trocar código por token", err)
		return
	}
	bruto, ok := tok.Extra("id_token").(string)
	if !ok {
		g.falhar(w, r, volta, "resposta sem id_token", nil)
		return
	}
	idt, err := g.verificador.Verify(r.Context(), bruto)
	if err != nil {
		g.falhar(w, r, volta, "verificar ID token", err)
		return
	}
	if !iguais(idt.Nonce, est.Nonce) {
		g.falhar(w, r, volta, "nonce não confere", nil)
		return
	}

	var claims struct {
		Email           string `json:"email"`
		EmailVerificado bool   `json:"email_verified"`
		Nome            string `json:"name"`
	}
	if err := idt.Claims(&claims); err != nil {
		g.falhar(w, r, volta, "ler claims", err)
		return
	}
	email := domain.NormalizarEmail(claims.Email)
	// E-mail não verificado nunca entra, mesmo que esteja numa lista.
	permitido := false
	if email != "" && claims.EmailVerificado {
		if permitido, err = g.acesso.PodeEntrar(r.Context(), email); err != nil {
			g.falhar(w, r, volta, "conferir acesso", err)
			return
		}
	}
	if !permitido {
		// Só o domínio: o e-mail de quem não tem acesso não vai para o log.
		_, dominio, _ := strings.Cut(email, "@")
		g.log.WarnContext(r.Context(), "login recusado", "dominio", dominio, "verificado", claims.EmailVerificado)
		http.Redirect(w, r, URLEntrar(volta, ErroLoginNaoPermitido), http.StatusSeeOther)
		return
	}
	nome := claims.Nome
	if nome == "" {
		nome, _, _ = strings.Cut(email, "@")
	}

	u, err := g.usuarios.RegistrarLogin(r.Context(), email, nome)
	if err != nil {
		g.falhar(w, r, volta, "salvar usuário", err)
		return
	}
	if err := g.sessoes.Iniciar(w, u); err != nil {
		g.falhar(w, r, volta, "iniciar sessão", err)
		return
	}
	g.log.InfoContext(r.Context(), "login", "usuario_id", u.ID)
	if volta == "" {
		volta = "/"
	}
	http.Redirect(w, r, volta, http.StatusSeeOther)
}

// falhar volta para /entrar com a mensagem de falha (inclui cancelamento na
// tela do Google), mantendo volta para a nova tentativa.
func (g *Google) falhar(w http.ResponseWriter, r *http.Request, volta, motivo string, err error) {
	g.log.WarnContext(r.Context(), "falha no login com Google", "motivo", motivo, "erro", err)
	http.Redirect(w, r, URLEntrar(volta, ErroLoginFalhou), http.StatusSeeOther)
}

// iguais compara em tempo constante e recusa vazios (um estado sem state ou
// nonce nunca confere).
func iguais(recebido, esperado string) bool {
	return esperado != "" && subtle.ConstantTimeCompare([]byte(recebido), []byte(esperado)) == 1
}

func aleatorio() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b) // crypto/rand.Read nunca falha (Go 1.24+)
	return base64.RawURLEncoding.EncodeToString(b)
}
