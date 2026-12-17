package views

import (
	"testing"
	"time"

	"checkin/internal/domain"
)

func TestStatusAcessoEmail(t *testing.T) {
	casos := []struct {
		nome     string
		primeiro time.Time
		ultimo   time.Time
		quero    string
	}{
		{
			nome:  "ainda não entrou",
			quero: "Ainda não entrou",
		},
		{
			nome:     "entrou e último login",
			primeiro: time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC),
			ultimo:   time.Date(2027, 1, 2, 15, 0, 0, 0, time.UTC),
			quero:    "Entrou em 18/12 · último login 02/01",
		},
		{
			// 01h UTC de 19/12 ainda é 22h de 18/12 em São Paulo (RN-01).
			nome:     "virada do dia UTC para São Paulo",
			primeiro: time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC),
			ultimo:   time.Date(2027, 1, 3, 2, 0, 0, 0, time.UTC),
			quero:    "Entrou em 18/12 · último login 02/01",
		},
		{
			nome:     "entrou sem último login gravado",
			primeiro: time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC),
			quero:    "Entrou em 18/12",
		},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			got := statusAcessoEmail(domain.EmailAutorizado{PrimeiroLogin: c.primeiro, UltimoLogin: c.ultimo})
			if got != c.quero {
				t.Errorf("statusAcessoEmail() = %q, quero %q", got, c.quero)
			}
		})
	}
}

func TestPaginaConta_LinkAdminSoParaAdmin(t *testing.T) {
	comum := renderizar(t, PaginaConta(Pagina{
		Usuario: &domain.Usuario{ID: 1, Nome: "Bia", Email: "bia@exemplo.com", Admin: false},
		Aba:     AbaConta,
	}, OpConta{Versao: "0.3.0"}))
	naoContemNenhum(t, comum, `href="/admin"`, "Administração")

	admin := renderizar(t, PaginaConta(Pagina{
		Usuario: &domain.Usuario{ID: 1, Nome: "Ana", Email: "ana@exemplo.com", Admin: true},
		Aba:     AbaConta,
	}, OpConta{Versao: "0.3.0"}))
	contemTodos(t, admin, `href="/admin"`, "Administração")
}
