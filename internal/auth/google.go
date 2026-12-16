package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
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
)

// RepositorioUsuarios é o que o login precisa do store.
type RepositorioUsuarios interface {
	SalvarUsuario(ctx context.Context, email, nome string) (domain.Usuario, error)
}

// ConfigGoogle são as credenciais do cliente OAuth criado no Google Cloud Console.
type ConfigGoogle struct {
	ClientID         string
	ClientSecret     string
	BaseURL          string   // o callback é BaseURL + /auth/google/callback
	EmailsPermitidos []string // vazio = qualquer conta Google com e-mail verificado
}

// Google implementa o fluxo Authorization Code + PKCE do OpenID Connect.
type Google struct {
	oauth       oauth2.Config
	verificador *oidc.IDTokenVerifier
	permitidos  []string
	sessoes     *Sessoes
	usuarios    RepositorioUsuarios
	log         *slog.Logger
}

// NovoGoogle busca a configuração do provedor (discovery) e monta o cliente.
func NovoGoogle(ctx context.Context, cfg ConfigGoogle, sessoes *Sessoes, usuarios RepositorioUsuarios, log *slog.Logger) (*Google, error) {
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
		permitidos:  cfg.EmailsPermitidos,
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
}

// Entrar redireciona o navegador para a tela de consentimento do Google.
func (g *Google) Entrar(w http.ResponseWriter, r *http.Request) {
	est := estadoOAuth{State: aleatorio(), Nonce: aleatorio(), Verifier: oauth2.GenerateVerifier()}
	if err := g.sessoes.gravar(w, cookieOAuth, est, validadeOAuth); err != nil {
		g.falhar(w, r, "gravar estado OAuth", err)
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
	err := g.sessoes.ler(r, cookieOAuth, &est)
	g.sessoes.apagar(w, cookieOAuth)
	if err != nil {
		g.falhar(w, r, "estado OAuth ausente ou expirado", err)
		return
	}

	q := r.URL.Query()
	if q.Get("state") != est.State {
		g.falhar(w, r, "state não confere", nil)
		return
	}
	if e := q.Get("error"); e != "" { // ex.: usuário cancelou
		g.falhar(w, r, "Google devolveu erro", errors.New(e))
		return
	}

	tok, err := g.oauth.Exchange(r.Context(), q.Get("code"), oauth2.VerifierOption(est.Verifier))
	if err != nil {
		g.falhar(w, r, "trocar código por token", err)
		return
	}
	bruto, ok := tok.Extra("id_token").(string)
	if !ok {
		g.falhar(w, r, "resposta sem id_token", nil)
		return
	}
	idt, err := g.verificador.Verify(r.Context(), bruto)
	if err != nil {
		g.falhar(w, r, "verificar ID token", err)
		return
	}
	if idt.Nonce != est.Nonce {
		g.falhar(w, r, "nonce não confere", nil)
		return
	}

	var claims struct {
		Email           string `json:"email"`
		EmailVerificado bool   `json:"email_verified"`
		Nome            string `json:"name"`
	}
	if err := idt.Claims(&claims); err != nil {
		g.falhar(w, r, "ler claims", err)
		return
	}
	email := strings.ToLower(claims.Email)
	if email == "" || !claims.EmailVerificado || !g.permitido(email) {
		g.log.WarnContext(r.Context(), "login recusado", "email", email, "verificado", claims.EmailVerificado)
		http.Redirect(w, r, CaminhoLogin+"?erro="+ErroLoginNaoPermitido, http.StatusSeeOther)
		return
	}
	nome := claims.Nome
	if nome == "" {
		nome, _, _ = strings.Cut(email, "@")
	}

	u, err := g.usuarios.SalvarUsuario(r.Context(), email, nome)
	if err != nil {
		g.falhar(w, r, "salvar usuário", err)
		return
	}
	if err := g.sessoes.Iniciar(w, u); err != nil {
		g.falhar(w, r, "iniciar sessão", err)
		return
	}
	g.log.InfoContext(r.Context(), "login", "usuario_id", u.ID)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (g *Google) permitido(email string) bool {
	return len(g.permitidos) == 0 || slices.Contains(g.permitidos, email)
}

func (g *Google) falhar(w http.ResponseWriter, r *http.Request, motivo string, err error) {
	g.log.WarnContext(r.Context(), "falha no login com Google", "motivo", motivo, "erro", err)
	http.Redirect(w, r, CaminhoLogin+"?erro="+ErroLoginFalhou, http.StatusSeeOther)
}

func aleatorio() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b) // crypto/rand.Read nunca falha (Go 1.24+)
	return base64.RawURLEncoding.EncodeToString(b)
}
