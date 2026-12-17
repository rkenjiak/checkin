package domain

import (
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"
)

// MaxEmailsAutorizados limita a tabela emails_autorizados (RN-27, proteção
// contra abuso).
const MaxEmailsAutorizados = 500

// TamanhoMaxEmail é o limite técnico de um endereço de e-mail (RFC 5321).
const TamanhoMaxEmail = 254

// ErrLimiteEmailsAutorizados: a lista de e-mails autorizados está cheia (RN-27).
var ErrLimiteEmailsAutorizados = &ErroRegra{
	Campo:    "email",
	Mensagem: fmt.Sprintf("A lista chegou ao limite de %d e-mails.", MaxEmailsAutorizados),
}

// ErrEmailAutorizadoVazio: o e-mail a autorizar ficou vazio depois de
// normalizado (RF-15).
var ErrEmailAutorizadoVazio = &ErroRegra{Campo: "email", Mensagem: "Informe um e-mail."}

// ErrEmailAutorizadoInvalido: o texto não tem formato de e-mail (RF-15).
var ErrEmailAutorizadoInvalido = &ErroRegra{Campo: "email", Mensagem: "Informe um e-mail válido."}

// ErrEmailJaAutorizado: o e-mail já está na lista (RF-15).
var ErrEmailJaAutorizado = &ErroRegra{Campo: "email", Mensagem: "Esse e-mail já está na lista."}

// NormalizarEmail é a forma canônica de um e-mail em todo o app (login,
// middleware, tabela): sem espaços nas pontas e em minúsculas (RN-23).
func NormalizarEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ValidarEmailAutorizado normaliza e valida um e-mail antes de gravar na allow
// list (RF-15). Aceita só endereço puro ("nome@dominio.tld"): recusa vazio,
// espaços internos, nome de exibição e domínio sem ponto.
func ValidarEmailAutorizado(bruto string) (string, ErrosValidacao) {
	email := NormalizarEmail(bruto)
	if email == "" {
		return "", ErrosValidacao{"email": ErrEmailAutorizadoVazio.Mensagem}
	}
	if !emailValido(email) {
		return "", ErrosValidacao{"email": ErrEmailAutorizadoInvalido.Mensagem}
	}
	return email, nil
}

func emailValido(email string) bool {
	if len(email) > TamanhoMaxEmail {
		return false
	}
	for _, r := range email {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	local, dominio, ok := strings.Cut(email, "@")
	if !ok || local == "" || len(local) > 64 || dominio == "" || strings.Contains(dominio, "@") {
		return false
	}
	if !strings.Contains(dominio, ".") || strings.HasPrefix(dominio, ".") || strings.HasSuffix(dominio, ".") || strings.Contains(dominio, "..") {
		return false
	}
	for parte := range strings.SplitSeq(dominio, ".") {
		if parte == "" || len(parte) > 63 || strings.HasPrefix(parte, "-") || strings.HasSuffix(parte, "-") {
			return false
		}
		for i := range len(parte) {
			c := parte[i]
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email
}

// PodeEntrar aplica a RN-23: entra quem está em admins (ADMIN_EMAILS), em
// autorizados (tabela emails_autorizados) ou em legado (ALLOWED_EMAILS),
// comparando sem maiúsculas e sem espaços nas pontas. Listas vazias não
// liberam ninguém (RN-24), e um e-mail vazio nunca entra.
func PodeEntrar(email string, admins, autorizados, legado []string) bool {
	e := NormalizarEmail(email)
	if e == "" {
		return false
	}
	return contemEmail(admins, e) || contemEmail(autorizados, e) || contemEmail(legado, e)
}

// EhAdmin informa se email está em admins (RN-26: admin é só quem está em
// ADMIN_EMAILS).
func EhAdmin(email string, admins []string) bool {
	e := NormalizarEmail(email)
	return e != "" && contemEmail(admins, e)
}

// contemEmail procura e (já normalizado) na lista, normalizando cada item.
// Para itens já normalizados, NormalizarEmail não aloca.
func contemEmail(lista []string, e string) bool {
	for _, item := range lista {
		if NormalizarEmail(item) == e {
			return true
		}
	}
	return false
}

// EmailAutorizado é uma linha da allow list (tabela emails_autorizados).
type EmailAutorizado struct {
	ID            int64
	Email         string
	AdicionadoPor string // e-mail do admin
	CriadoEm      time.Time
	// PrimeiroLogin e UltimoLogin vêm do usuário com o mesmo e-mail; zero =
	// ainda não entrou.
	PrimeiroLogin time.Time
	UltimoLogin   time.Time
}
