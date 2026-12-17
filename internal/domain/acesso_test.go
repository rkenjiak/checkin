package domain_test

import (
	"strings"
	"testing"

	"checkin/internal/domain"
)

func TestPodeEntrar(t *testing.T) {
	admins := []string{"Dono@Exemplo.com "}
	autorizados := []string{"bia@exemplo.com", " "}
	legado := []string{" velho@exemplo.com"}

	casos := []struct {
		nome                        string
		email                       string
		admins, autorizados, legado []string
		quero                       bool
	}{
		{nome: "admin", email: "dono@exemplo.com", admins: admins, quero: true},
		{nome: "admin com maiúsculas e espaços no login", email: "  DONO@exemplo.COM ", admins: admins, quero: true},
		{nome: "na tabela", email: "bia@exemplo.com", admins: admins, autorizados: autorizados, quero: true},
		{nome: "na tabela, e-mail com maiúsculas", email: "Bia@Exemplo.com", autorizados: autorizados, quero: true},
		{nome: "legado ALLOWED_EMAILS", email: "VELHO@exemplo.com", legado: legado, quero: true},
		{nome: "fora de todas as listas", email: "estranho@exemplo.com", admins: admins, autorizados: autorizados, legado: legado, quero: false},
		{nome: "listas vazias não liberam ninguém (RN-24)", email: "qualquer@exemplo.com", quero: false},
		{nome: "listas nil", email: "dono@exemplo.com", quero: false},
		{nome: "e-mail vazio nunca entra, nem com item vazio na lista", email: "", autorizados: []string{"", " "}, quero: false},
		{nome: "e-mail só com espaços", email: "   ", autorizados: autorizados, quero: false},
		{nome: "parte do e-mail não basta", email: "bia@exemplo.co", autorizados: autorizados, quero: false},
		{nome: "domínio parecido não basta", email: "bia@exemplo.com.evil", autorizados: autorizados, quero: false},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := domain.PodeEntrar(c.email, c.admins, c.autorizados, c.legado); got != c.quero {
				t.Errorf("PodeEntrar(%q) = %v, quero %v", c.email, got, c.quero)
			}
		})
	}
}

func TestEhAdmin(t *testing.T) {
	admins := []string{"dono@exemplo.com"}
	for _, c := range []struct {
		email string
		quero bool
	}{
		{"dono@exemplo.com", true},
		{" Dono@Exemplo.com", true},
		{"bia@exemplo.com", false},
		{"", false},
	} {
		if got := domain.EhAdmin(c.email, admins); got != c.quero {
			t.Errorf("EhAdmin(%q) = %v, quero %v", c.email, got, c.quero)
		}
	}
	if domain.EhAdmin("dono@exemplo.com", nil) {
		t.Error("sem ADMIN_EMAILS ninguém é admin")
	}
}

func TestNormalizarEmail(t *testing.T) {
	if got := domain.NormalizarEmail("  Bia@Gmail.com \t"); got != "bia@gmail.com" {
		t.Errorf("NormalizarEmail = %q", got)
	}
}

func TestValidarEmailAutorizado(t *testing.T) {
	casos := []struct {
		nome    string
		entrada string
		quero   string
		erro    string
	}{
		{nome: "válido simples", entrada: "bia@gmail.com", quero: "bia@gmail.com"},
		{nome: "normaliza maiúsculas e espaços", entrada: "  Bia.Souza+1@Sub.Exemplo.COM.br \t", quero: "bia.souza+1@sub.exemplo.com.br"},
		{nome: "domínio com hífen e dígitos", entrada: "bia@sub-1.exemplo2.com", quero: "bia@sub-1.exemplo2.com"},
		{nome: "rótulo de domínio no limite de 63 bytes", entrada: "bia@" + strings.Repeat("a", 63) + ".com", quero: "bia@" + strings.Repeat("a", 63) + ".com"},
		{nome: "vazio", entrada: "", erro: domain.ErrEmailAutorizadoVazio.Mensagem},
		{nome: "só espaços", entrada: "   \t ", erro: domain.ErrEmailAutorizadoVazio.Mensagem},
		{nome: "sem arroba", entrada: "biagmail.com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "sem parte local", entrada: "@gmail.com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "sem domínio", entrada: "bia@", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "duas arrobas", entrada: "a@b@gmail.com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "domínio sem ponto", entrada: "bia@localhost", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "ponto no início do domínio", entrada: "bia@.gmail.com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "ponto no fim do domínio", entrada: "bia@gmail.com.", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "pontos seguidos no domínio", entrada: "bia@gmail..com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "hífen no início de rótulo", entrada: "bia@-gmail.com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "hífen no fim de rótulo", entrada: "bia@gmail-.com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "rótulo de domínio maior que 63 bytes", entrada: "bia@" + strings.Repeat("a", 64) + ".com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "domain-literal", entrada: "a@[1.2.3.4]", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "caractere inválido no domínio", entrada: "a@b!c.com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "sublinhado no domínio", entrada: "a@b_c.com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "espaço no meio", entrada: "bia silva@gmail.com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "nome de exibição", entrada: "Bia <bia@gmail.com>", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "caractere de controle", entrada: "bia\x00@gmail.com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "parte local longa demais", entrada: strings.Repeat("a", 65) + "@exemplo.com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
		{nome: "endereço longo demais", entrada: "a@" + strings.Repeat("b.", 127) + "com", erro: domain.ErrEmailAutorizadoInvalido.Mensagem},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got, erros := domain.ValidarEmailAutorizado(c.entrada)
			if c.erro == "" {
				if erros != nil || got != c.quero {
					t.Errorf("ValidarEmailAutorizado(%q) = (%q, %v), quero (%q, nil)", c.entrada, got, erros, c.quero)
				}
				return
			}
			if got != "" || erros == nil || erros["email"] != c.erro {
				t.Errorf("ValidarEmailAutorizado(%q) = (%q, %v), quero erro %q", c.entrada, got, erros, c.erro)
			}
		})
	}
}
