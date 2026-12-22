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
	"sync"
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

	// prazoGoogle limita cada requisição HTTP ao Google e, no total, a parte de
	// rede de um Entrar ou de um Callback (discovery + token + chaves públicas).
	prazoGoogle = 10 * time.Second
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
	cfg      ConfigGoogle
	emissor  string
	http     *http.Client
	prazo    time.Duration
	acesso   *Acesso
	sessoes  *Sessoes
	usuarios RepositorioUsuarios
	log      *slog.Logger

	mu      sync.Mutex   // protege cliente e busca; nunca fica preso durante a rede
	cliente *clienteOIDC // nil até o primeiro discovery que der certo
	busca   *buscaOIDC   // discovery em andamento, se houver
}

// clienteOIDC é o que depende do discovery; não muda depois de pronto.
type clienteOIDC struct {
	oauth       oauth2.Config
	verificador *oidc.IDTokenVerifier
}

// buscaOIDC é um discovery em andamento, compartilhado por quem chegar durante
// ele. cliente e err só podem ser lidos depois que pronto fechar.
type buscaOIDC struct {
	pronto  chan struct{}
	cliente *clienteOIDC
	err     error
}

// NovoGoogle monta o login sem acessar a rede: o discovery do provedor só
// acontece no primeiro login, para o Google fora do ar não impedir a partida
// do app. Quem pode entrar é decidido por acesso (RN-23).
func NovoGoogle(cfg ConfigGoogle, acesso *Acesso, sessoes *Sessoes, usuarios RepositorioUsuarios, log *slog.Logger) *Google {
	if acesso == nil {
		panic("auth.NovoGoogle: o controle de acesso é obrigatório")
	}
	return &Google{
		cfg:      cfg,
		emissor:  emissorGoogle,
		http:     &http.Client{Timeout: prazoGoogle},
		prazo:    prazoGoogle,
		acesso:   acesso,
		sessoes:  sessoes,
		usuarios: usuarios,
		log:      log,
	}
}

// contextoRede deriva o contexto das chamadas ao Google: prazo próprio e o
// cliente HTTP com timeout (oauth2 e go-oidc o leem do contexto).
func (g *Google) contextoRede(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(oidc.ClientContext(ctx, g.http), g.prazo)
}

// obterCliente devolve o cliente pronto ou espera o discovery, iniciando um se
// não houver outro em andamento. Falha não fica guardada: a próxima chamada
// tenta de novo. Cada chamador espera no máximo até o fim do próprio ctx.
func (g *Google) obterCliente(ctx context.Context) (*clienteOIDC, error) {
	g.mu.Lock()
	if g.cliente != nil {
		defer g.mu.Unlock()
		return g.cliente, nil
	}
	b := g.busca
	if b == nil {
		b = &buscaOIDC{pronto: make(chan struct{})}
		g.busca = b
		// Sem o cancelamento nem o prazo de quem pediu primeiro: se ele
		// desistir, os outros que esperam o mesmo discovery não falham junto.
		go g.buscar(context.WithoutCancel(ctx), b)
	}
	g.mu.Unlock()

	select {
	case <-b.pronto:
		return b.cliente, b.err
	case <-ctx.Done():
		return nil, fmt.Errorf("esperar o discovery OIDC do Google: %w", ctx.Err())
	}
}

func (g *Google) buscar(ctx context.Context, b *buscaOIDC) {
	ctx, cancelar := g.contextoRede(ctx)
	defer cancelar()
	b.cliente, b.err = g.descobrir(ctx)

	g.mu.Lock()
	g.cliente, g.busca = b.cliente, nil
	g.mu.Unlock()
	close(b.pronto)
}

// descobrir lê a configuração do provedor. Do ctx, o provedor guarda só o
// cliente HTTP, que o RemoteKeySet reusa para buscar as chaves públicas (JWKS).
//
// Roda numa goroutine própria, fora do middleware Recuperar: um panic aqui vira
// erro do login em vez de derrubar o processo.
func (g *Google) descobrir(ctx context.Context) (_ *clienteOIDC, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic no discovery OIDC do Google: %v", p)
		}
	}()
	provedor, err := oidc.NewProvider(ctx, g.emissor)
	if err != nil {
		return nil, fmt.Errorf("descobrir provedor OIDC do Google: %w", err)
	}
	return &clienteOIDC{
		oauth: oauth2.Config{
			ClientID:     g.cfg.ClientID,
			ClientSecret: g.cfg.ClientSecret,
			Endpoint:     provedor.Endpoint(),
			RedirectURL:  g.cfg.BaseURL + CaminhoCallback,
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
		},
		verificador: provedor.Verifier(&oidc.Config{ClientID: g.cfg.ClientID}),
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
	ctx, cancelar := g.contextoRede(r.Context())
	defer cancelar()
	cliente, err := g.obterCliente(ctx)
	if err != nil {
		g.falhar(w, r, est.Volta, "preparar login", err)
		return
	}
	if err := g.sessoes.gravar(w, cookieOAuth, est, validadeOAuth); err != nil {
		g.falhar(w, r, est.Volta, "gravar estado OAuth", err)
		return
	}
	url := cliente.oauth.AuthCodeURL(est.State,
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

	// Um prazo só para toda a conversa com o Google. O resto (banco) segue o
	// contexto da requisição.
	ctx, cancelar := g.contextoRede(r.Context())
	defer cancelar()
	cliente, err := g.obterCliente(ctx)
	if err != nil {
		g.falhar(w, r, volta, "preparar login", err)
		return
	}
	tok, err := cliente.oauth.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(est.Verifier))
	if err != nil {
		g.falhar(w, r, volta, "trocar código por token", err)
		return
	}
	bruto, ok := tok.Extra("id_token").(string)
	if !ok {
		g.falhar(w, r, volta, "resposta sem id_token", nil)
		return
	}
	idt, err := cliente.verificador.Verify(ctx, bruto)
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
