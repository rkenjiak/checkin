package domain_test

import (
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
