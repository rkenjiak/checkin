package domain

import (
	"errors"
	"maps"
	"slices"
	"strings"
)

// ErrNaoEncontrado indica que o registro não existe (ou não pertence ao usuário).
var ErrNaoEncontrado = errors.New("registro não encontrado")

// CampoGeral é a chave de ErrosValidacao para erros que não pertencem a um campo.
const CampoGeral = ""

// ErrosValidacao mapeia o nome do campo do formulário para a mensagem de erro.
// Um mapa vazio (ou nil) significa que não há erros.
type ErrosValidacao map[string]string

func (e ErrosValidacao) Error() string {
	partes := make([]string, 0, len(e))
	for _, campo := range slices.Sorted(maps.Keys(e)) {
		if campo == CampoGeral {
			partes = append(partes, e[campo])
			continue
		}
		partes = append(partes, campo+": "+e[campo])
	}
	return "dados inválidos: " + strings.Join(partes, "; ")
}

// Vazio informa se não há nenhum erro.
func (e ErrosValidacao) Vazio() bool { return len(e) == 0 }

// ErroRegra é a violação de uma regra de negócio detectada fora da validação
// do formulário (por exemplo, pelo banco). Campo indica onde exibir a mensagem.
type ErroRegra struct {
	Campo    string
	Mensagem string
}

func (e *ErroRegra) Error() string { return e.Mensagem }

// ComoErrosValidacao converte um ErroRegra (ou ErrosValidacao) em ErrosValidacao,
// para que o handler exiba tudo no formulário do mesmo jeito.
func ComoErrosValidacao(err error) (ErrosValidacao, bool) {
	if ev, ok := errors.AsType[ErrosValidacao](err); ok {
		return ev, true
	}
	if er, ok := errors.AsType[*ErroRegra](err); ok {
		return ErrosValidacao{er.Campo: er.Mensagem}, true
	}
	return nil, false
}
