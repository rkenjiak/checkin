package views

import (
	"fmt"

	"github.com/a-h/templ"

	"checkin/internal/domain"
)

// URLAdmin é a página de administração de e-mails autorizados (RF-15).
const URLAdmin = "/admin"

const (
	idFormAdminEmail = "form-admin-email"
	idListaEmails    = "lista-emails"
)

// URLRemoverEmail é a confirmação (GET) e a remoção (POST) de um e-mail
// autorizado.
func URLRemoverEmail(id int64) string { return fmt.Sprintf("/admin/emails/%d/remover", id) }

// FormAdminEmail é o estado do formulário de adicionar e-mail em /admin.
type FormAdminEmail struct {
	Email string
	Erro  string
	// Foco mantém o foco no campo após um POST via htmx (nunca no GET inicial).
	Foco bool
}

func (f FormAdminEmail) campo() OpCampo {
	return OpCampo{
		ID:     "admin-email",
		Nome:   "email",
		Rotulo: "Adicionar e-mail",
		Erro:   f.Erro,
		Foco:   f.Erro != "" || f.Foco,
	}
}

// DadosAdmin reúne tudo que a tela /admin exibe: admins (ADMIN_EMAILS), lista
// legada (ALLOWED_EMAILS) e e-mails da tabela emails_autorizados (RF-15).
type DadosAdmin struct {
	Admins      []string
	Legado      []string
	Autorizados []domain.EmailAutorizado
	Form        FormAdminEmail
	// SemAuth indica modo local sem Google (o usuário local é o admin).
	SemAuth bool
}

func (d DadosAdmin) vazio() bool {
	return len(d.Admins) == 0 && len(d.Legado) == 0 && len(d.Autorizados) == 0
}

func (d DadosAdmin) origemAdmin() string {
	if d.SemAuth {
		return "Usuário local"
	}
	return "Variável de ambiente"
}

// statusAcessoEmail diz se a pessoa já entrou e quando foi o último login
// (RF-15, docs/UX.md §3.9.1). Datas no fuso de São Paulo.
func statusAcessoEmail(e domain.EmailAutorizado) string {
	if e.PrimeiroLogin.IsZero() {
		return "Ainda não entrou"
	}
	primeiro := diaCurto(domain.DataDe(e.PrimeiroLogin))
	if e.UltimoLogin.IsZero() {
		return "Entrou em " + primeiro
	}
	return fmt.Sprintf("Entrou em %s · último login %s", primeiro, diaCurto(domain.DataDe(e.UltimoLogin)))
}

// origemEmail diz quem adicionou o e-mail e quando (RF-15).
func origemEmail(e domain.EmailAutorizado) string {
	data := domain.FormatarDataBR(e.CriadoEm)
	if e.AdicionadoPor == "" {
		return "Adicionado em " + data
	}
	return fmt.Sprintf("Adicionado por %s em %s", e.AdicionadoPor, data)
}

func atributosListaEmails(oob bool) templ.Attributes {
	if !oob {
		return nil
	}
	return templ.Attributes{"hx-swap-oob": "outerHTML"}
}

func atributosTituloListaEmails(focar bool) templ.Attributes {
	if !focar {
		return nil
	}
	return templ.Attributes{"tabindex": "-1", "autofocus": true}
}

func atributosRemoverEmail(e domain.EmailAutorizado) templ.Attributes {
	attrs := AlvoFolha(URLRemoverEmail(e.ID))
	attrs["aria-label"] = "Remover " + e.Email
	return attrs
}

func atributosFormRemover(id int64, emFolha bool) templ.Attributes {
	if !emFolha {
		return nil
	}
	return templ.Attributes{
		"hx-post":         URLRemoverEmail(id),
		"hx-swap":         "none",
		"hx-sync":         "this:drop",
		"hx-disabled-elt": "find button",
	}
}

func atributosRemoverConfirmar(emFolha bool) templ.Attributes {
	if !emFolha {
		return nil
	}
	return templ.Attributes{"aria-describedby": IDFolhaDescricao}
}

func perguntaRemoverEmail(email string) string {
	return fmt.Sprintf("Remover “%s”?", email)
}

func avisoRemoverEmail(email string) string {
	return fmt.Sprintf("%s perde o acesso em até 1 minuto; os dados não são apagados.", email)
}
