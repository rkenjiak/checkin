package views

import (
	"fmt"

	"github.com/a-h/templ"

	"checkin/internal/domain"
)

// ConfirmarExclusao são os dados da confirmação de excluir (docs/UX.md §3.8):
// a atividade, quantos dias com registro se perdem e para onde "Cancelar"
// volta.
type ConfirmarExclusao struct {
	Atividade domain.Atividade
	Dias      int    // dias com registro (valor > 0)
	Voltar    string // VoltarArquivadas ou vazio (a atividade)
}

// URLExcluir é a confirmação (GET) e a exclusão (POST) da atividade.
func URLExcluir(id int64) string { return urlAtividade(id) + "/excluir" }

// urlExcluirDeArquivadas é o "Excluir…" de Arquivadas: cancelar volta para lá.
func urlExcluirDeArquivadas(id int64) string { return URLExcluir(id) + "?voltar=" + VoltarArquivadas }

// IDFolhaConteudo é o alvo do htmx dentro do <dialog> da folha (UX §5.4).
const IDFolhaConteudo = "folha-conteudo"

// alvoFolha são os atributos de um link que, com htmx, abre a URL na folha
// (o app.js chama showModal depois da troca). Sem JS, o href abre a página.
func alvoFolha(url string) templ.Attributes {
	return templ.Attributes{
		"hx-get":    url,
		"hx-target": "#" + IDFolhaConteudo,
		"hx-swap":   "innerHTML",
	}
}

// atributosExcluir: os da folha e, se houver, o aria-label do link.
func atributosExcluir(url, rotulo string) templ.Attributes {
	attrs := alvoFolha(url)
	if rotulo != "" {
		attrs["aria-label"] = rotulo
	}
	return attrs
}

// cancelar é para onde "Cancelar" leva sem JS: Arquivadas, a edição (ativa)
// ou a página da atividade (arquivada é somente leitura, sem edição).
func (c ConfirmarExclusao) cancelar() string {
	switch {
	case c.Voltar == VoltarArquivadas:
		return URLArquivadas
	case c.Atividade.Arquivada():
		return urlAtividade(c.Atividade.ID)
	default:
		return urlAtividade(c.Atividade.ID) + "/editar"
	}
}

// pergunta é o título da confirmação: Excluir “Academia”?
func (c ConfirmarExclusao) pergunta() string {
	return fmt.Sprintf("Excluir “%s”?", c.Atividade.Nome)
}

// perda diz o que se perde: "Isso apaga 37 dias de registro. Não dá para
// desfazer." Sem registros, só "Não dá para desfazer." (RF-06).
func (c ConfirmarExclusao) perda() string {
	const definitivo = "Não dá para desfazer."
	switch {
	case c.Dias <= 0:
		return definitivo
	case c.Dias == 1:
		return "Isso apaga 1 dia de registro. " + definitivo
	default:
		n := domain.Centesimos(c.Dias * 100).String() // milhar com ponto: 1.234
		return "Isso apaga " + n + " dias de registro. " + definitivo
	}
}
