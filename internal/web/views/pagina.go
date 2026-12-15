// Package views tem os componentes Templ: layout, páginas e os fragmentos que
// o htmx troca na página.
package views

import (
	"fmt"
	"strconv"

	"checkin/internal/domain"
)

// Pagina são os dados comuns a todas as páginas completas.
type Pagina struct {
	Titulo  string
	Usuario *domain.Usuario // nil na tela de login
	// PodeSair é falso no modo sem autenticação (não há sessão para encerrar).
	PodeSair bool
}

// htmxConfig: por padrão o htmx 2 não troca o conteúdo em respostas 4xx;
// liberamos o 422 para exibir os erros de validação do formulário.
// includeIndicatorStyles=false evita o <style> inline (bloqueado pela CSP).
const htmxConfig = `{"includeIndicatorStyles":false,"responseHandling":[` +
	`{"code":"204","swap":false},{"code":"[23]..","swap":true},` +
	`{"code":"422","swap":true},{"code":"[45]..","swap":false,"error":true}]}`

// FormAtividade é o estado do formulário de criar/editar atividade.
type FormAtividade struct {
	ID         int64 // 0 = nova
	Nome       string
	Descricao  string
	Frequencia string
	Meta       string
	Erros      domain.ErrosValidacao
}

// FormDeAtividade preenche o formulário de edição com uma atividade existente.
func FormDeAtividade(a domain.Atividade) FormAtividade {
	return FormAtividade{
		ID:         a.ID,
		Nome:       a.Nome,
		Descricao:  a.Descricao,
		Frequencia: string(a.Frequencia),
		Meta:       strconv.Itoa(a.Meta),
	}
}

// FormVazio é o formulário de nova atividade com valores iniciais.
func FormVazio() FormAtividade {
	return FormAtividade{Frequencia: string(domain.FrequenciaDiaria), Meta: "1"}
}

func (f FormAtividade) novo() bool { return f.ID == 0 }

func (f FormAtividade) prefixoID() string {
	if f.novo() {
		return "nova"
	}
	return fmt.Sprintf("atividade-%d", f.ID)
}

func (f FormAtividade) idCampo(campo string) string { return f.prefixoID() + "-" + campo }

func (f FormAtividade) acao() string {
	if f.novo() {
		return "/atividades"
	}
	return urlAtividade(f.ID)
}

func urlAtividade(id int64) string { return fmt.Sprintf("/atividades/%d", id) }

func idLinha(id int64) string { return fmt.Sprintf("atividade-%d", id) }
