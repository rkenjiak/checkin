// Package auth cuida da sessão (cookie assinado com HMAC) e do login com
// Google via OpenID Connect.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"checkin/internal/domain"
)

const (
	cookieSessao  = "checkin_sessao"
	duracaoSessao = 30 * 24 * time.Hour
	// Sessão deslizante: quando faltam menos que isto, a resposta leva um
	// cookie novo de duracaoSessao (quem usa o app ao menos a cada 15 dias
	// nunca precisa entrar de novo).
	limiarRenovacao = 15 * 24 * time.Hour
)

var (
	// ErrSemSessao: a requisição não trouxe cookie de sessão.
	ErrSemSessao = errors.New("sem sessão")
	// ErrSessaoExpirada: trouxe cookie, mas ele venceu ou não vale mais
	// (assinatura inválida, ex.: AUTH_SECRET trocado).
	ErrSessaoExpirada = errors.New("sessão expirada")
	errCookieInvalido = fmt.Errorf("%w: cookie inválido", ErrSessaoExpirada)
	errCookieExpirado = fmt.Errorf("%w: cookie vencido", ErrSessaoExpirada)
)

// Sessoes grava e lê cookies assinados. O conteúdo é JSON em base64 (legível,
// não secreto), seguido da assinatura HMAC-SHA256: o servidor não guarda estado.
type Sessoes struct {
	chave   []byte
	seguros bool
	agora   func() time.Time
}

// NovasSessoes cria o gerenciador. seguros liga a flag Secure (use com HTTPS).
func NovasSessoes(segredo string, seguros bool) *Sessoes {
	return &Sessoes{chave: []byte(segredo), seguros: seguros, agora: time.Now}
}

// ComRelogio troca o relógio (testes); nil mantém o atual.
func (s *Sessoes) ComRelogio(agora func() time.Time) *Sessoes {
	if agora != nil {
		s.agora = agora
	}
	return s
}

type dadosSessao struct {
	UsuarioID int64  `json:"uid"`
	Email     string `json:"email"`
	Nome      string `json:"nome"`
}

// envelope carrega a validade junto do conteúdo, para que um cookie antigo
// não possa ser reaproveitado após expirar (mesmo que o navegador o guarde).
type envelope struct {
	Expira int64           `json:"exp"`
	Dados  json.RawMessage `json:"d"`
}

// Iniciar grava o cookie de sessão do usuário.
func (s *Sessoes) Iniciar(w http.ResponseWriter, u domain.Usuario) error {
	return s.gravar(w, cookieSessao, dadosSessao{UsuarioID: u.ID, Email: u.Email, Nome: u.Nome}, duracaoSessao)
}

// Usuario lê a sessão da requisição. Erros: ErrSemSessao (sem cookie) ou
// um que satisfaz errors.Is(err, ErrSessaoExpirada).
func (s *Sessoes) Usuario(r *http.Request) (domain.Usuario, error) {
	u, _, err := s.lerSessao(r)
	return u, err
}

// UsuarioRenovando lê a sessão como Usuario e, se faltam menos de 15 dias
// para ela vencer, grava em w um cookie novo de 30 dias (sessão deslizante).
func (s *Sessoes) UsuarioRenovando(w http.ResponseWriter, r *http.Request) (domain.Usuario, error) {
	u, expira, err := s.UsuarioEValidade(r)
	if err != nil {
		return u, err
	}
	return u, s.Renovar(w, u, expira)
}

// UsuarioEValidade lê a sessão como Usuario e devolve também quando ela vence
// (para Renovar depois de outras checagens).
func (s *Sessoes) UsuarioEValidade(r *http.Request) (domain.Usuario, time.Time, error) {
	return s.lerSessao(r)
}

// Renovar grava em w um cookie novo de 30 dias se faltam menos de 15 dias
// para a sessão que vence em expira (sessão deslizante).
func (s *Sessoes) Renovar(w http.ResponseWriter, u domain.Usuario, expira time.Time) error {
	if expira.Sub(s.agora()) < limiarRenovacao {
		return s.Iniciar(w, u)
	}
	return nil
}

func (s *Sessoes) lerSessao(r *http.Request) (domain.Usuario, time.Time, error) {
	var d dadosSessao
	expira, err := s.ler(r, cookieSessao, &d)
	if err != nil {
		return domain.Usuario{}, time.Time{}, err
	}
	return domain.Usuario{ID: d.UsuarioID, Email: d.Email, Nome: d.Nome}, expira, nil
}

// Encerrar apaga o cookie de sessão.
func (s *Sessoes) Encerrar(w http.ResponseWriter) { s.apagar(w, cookieSessao) }

func (s *Sessoes) gravar(w http.ResponseWriter, nome string, v any, validade time.Duration) error {
	dados, err := json.Marshal(v)
	if err != nil {
		return err
	}
	env, err := json.Marshal(envelope{Expira: s.agora().Add(validade).Unix(), Dados: dados})
	if err != nil {
		return err
	}
	// Secure depende de BASE_URL ser https (em dev, http://localhost).
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure configurável, ver acima
		Name:     nome,
		Value:    s.assinar(nome, env),
		Path:     "/",
		MaxAge:   int(validade.Seconds()),
		HttpOnly: true,
		Secure:   s.seguros,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// ler valida o cookie e devolve quando ele vence.
func (s *Sessoes) ler(r *http.Request, nome string, dst any) (time.Time, error) {
	c, err := r.Cookie(nome)
	if err != nil || c.Value == "" {
		return time.Time{}, ErrSemSessao
	}
	conteudo, err := s.verificar(nome, c.Value)
	if err != nil {
		return time.Time{}, err
	}
	var env envelope
	if err := json.Unmarshal(conteudo, &env); err != nil {
		return time.Time{}, errCookieInvalido
	}
	if s.agora().Unix() >= env.Expira {
		return time.Time{}, errCookieExpirado
	}
	if err := json.Unmarshal(env.Dados, dst); err != nil {
		return time.Time{}, errCookieInvalido
	}
	return time.Unix(env.Expira, 0), nil
}

func (s *Sessoes) apagar(w http.ResponseWriter, nome string) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure configurável
		Name: nome, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.seguros, SameSite: http.SameSiteLaxMode,
	})
}

// O nome do cookie entra no MAC: um valor assinado para um cookie não vale em outro.
func (s *Sessoes) mac(nome string, conteudo []byte) []byte {
	h := hmac.New(sha256.New, s.chave)
	h.Write([]byte(nome))
	h.Write([]byte{0})
	h.Write(conteudo)
	return h.Sum(nil)
}

func (s *Sessoes) assinar(nome string, conteudo []byte) string {
	b64 := base64.RawURLEncoding
	return b64.EncodeToString(conteudo) + "." + b64.EncodeToString(s.mac(nome, conteudo))
}

func (s *Sessoes) verificar(nome, valor string) ([]byte, error) {
	b64 := base64.RawURLEncoding
	parteConteudo, parteMAC, ok := strings.Cut(valor, ".")
	if !ok {
		return nil, errCookieInvalido
	}
	conteudo, err1 := b64.DecodeString(parteConteudo)
	mac, err2 := b64.DecodeString(parteMAC)
	if err1 != nil || err2 != nil || !hmac.Equal(mac, s.mac(nome, conteudo)) {
		return nil, errCookieInvalido
	}
	return conteudo, nil
}

// ---- usuário no contexto da requisição ----

type chaveUsuario struct{}

// ComUsuario devolve um contexto que carrega o usuário autenticado.
func ComUsuario(ctx context.Context, u domain.Usuario) context.Context {
	return context.WithValue(ctx, chaveUsuario{}, u)
}

// UsuarioDe devolve o usuário autenticado do contexto, se houver.
func UsuarioDe(ctx context.Context) (domain.Usuario, bool) {
	u, ok := ctx.Value(chaveUsuario{}).(domain.Usuario)
	return u, ok
}
