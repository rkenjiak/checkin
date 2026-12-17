// Package views tem os componentes Templ: layout, páginas e os fragmentos que
// o htmx troca na página.
package views

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/a-h/templ"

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

// FormAtividade é o estado do formulário de criar/editar atividade. Guarda o
// texto como foi digitado, para reexibir com os erros.
type FormAtividade struct {
	ID             int64 // 0 = nova
	Nome           string
	Descricao      string
	Tipo           string
	Unidade        string
	ValoresRapidos [domain.MaxValoresRapidos]string
	ModoMeta       string
	AlvoDia        string
	VezesSemana    string
	DiasSemana     []string // índices marcados: "0" = segunda … "6" = domingo
	Erros          domain.ErrosValidacao
}

// FormDeEntrada reexibe o que o usuário enviou (com os erros).
func FormDeEntrada(id int64, e domain.EntradaAtividade, erros domain.ErrosValidacao) FormAtividade {
	f := FormAtividade{
		ID: id, Nome: e.Nome, Descricao: e.Descricao, Tipo: e.Tipo, Unidade: e.Unidade,
		ModoMeta: e.ModoMeta, AlvoDia: e.AlvoDia, VezesSemana: e.VezesSemana,
		DiasSemana: e.DiasSemana, Erros: erros,
	}
	copy(f.ValoresRapidos[:], e.ValoresRapidos)
	return f
}

// FormDeAtividade preenche o formulário de edição com uma atividade existente.
// Os números saem sem milhar e com "," decimal (Centesimos.Entrada), que o
// domínio lê de volta sem ambiguidade.
func FormDeAtividade(a domain.Atividade) FormAtividade {
	f := FormAtividade{
		ID:        a.ID,
		Nome:      a.Nome,
		Descricao: a.Descricao,
		Tipo:      string(a.Tipo),
		Unidade:   a.Unidade,
		ModoMeta:  string(a.ModoMeta),
	}
	for i, v := range a.ValoresRapidos {
		if i < len(f.ValoresRapidos) {
			f.ValoresRapidos[i] = v.Entrada()
		}
	}
	if a.Tipo != domain.TipoSimNao && a.AlvoDia > 0 {
		f.AlvoDia = a.AlvoDia.Entrada()
	}
	if a.VezesSemana > 0 {
		f.VezesSemana = strconv.Itoa(a.VezesSemana)
	}
	for i, d := range domain.DiasDaSemana {
		if a.DiasSemana.Tem(d) {
			f.DiasSemana = append(f.DiasSemana, strconv.Itoa(i))
		}
	}
	return f
}

// FormVazio é o formulário de nova atividade com valores iniciais.
func FormVazio() FormAtividade {
	return FormAtividade{Tipo: string(domain.TipoSimNao), ModoMeta: string(domain.MetaDiaria)}
}

// attrsErro marca o campo (input/select/checkbox) como inválido e o liga à
// mensagem de erro.
func (f FormAtividade) attrsErro(campo string) templ.Attributes {
	if f.Erros[campo] == "" {
		return nil
	}
	return templ.Attributes{"aria-invalid": "true", "aria-describedby": f.idCampo(campo + "-erro")}
}

// attrsErroGrupo liga um <fieldset> à mensagem de erro (aria-invalid fica nos
// campos de dentro).
func (f FormAtividade) attrsErroGrupo(campo string) templ.Attributes {
	if f.Erros[campo] == "" {
		return nil
	}
	return templ.Attributes{"aria-describedby": f.idCampo(campo + "-erro")}
}

func (f FormAtividade) diaMarcado(i int) bool {
	return slices.Contains(f.DiasSemana, strconv.Itoa(i))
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
