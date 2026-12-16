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
	"net/http"
	"strings"
	"time"

	"checkin/internal/domain"
)

const (
	cookieSessao  = "checkin_sessao"
	duracaoSessao = 30 * 24 * time.Hour
)

var (
	ErrSemSessao      = errors.New("sem sessão")
	errCookieInvalido = errors.New("cookie inválido")
	errCookieExpirado = errors.New("cookie expirado")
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

// Usuario lê a sessão da requisição.
func (s *Sessoes) Usuario(r *http.Request) (domain.Usuario, error) {
	var d dadosSessao
	if err := s.ler(r, cookieSessao, &d); err != nil {
		return domain.Usuario{}, err
	}
	return domain.Usuario{ID: d.UsuarioID, Email: d.Email, Nome: d.Nome}, nil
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

func (s *Sessoes) ler(r *http.Request, nome string, dst any) error {
	c, err := r.Cookie(nome)
	if err != nil {
		return ErrSemSessao
	}
	conteudo, err := s.verificar(nome, c.Value)
	if err != nil {
		return err
	}
	var env envelope
	if err := json.Unmarshal(conteudo, &env); err != nil {
		return errCookieInvalido
	}
	if s.agora().Unix() >= env.Expira {
		return errCookieExpirado
	}
	if err := json.Unmarshal(env.Dados, dst); err != nil {
		return errCookieInvalido
	}
	return nil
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
