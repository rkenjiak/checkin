package domain

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Frequencia é o período em que a meta de check-ins de uma atividade é contada.
type Frequencia string

const (
	FrequenciaDiaria  Frequencia = "DIARIA"
	FrequenciaSemanal Frequencia = "SEMANAL"
)

// Frequencias lista os valores válidos, na ordem em que aparecem na tela.
var Frequencias = []Frequencia{FrequenciaDiaria, FrequenciaSemanal}

// Rotulo devolve o nome da frequência para exibir ao usuário.
func (f Frequencia) Rotulo() string {
	switch f {
	case FrequenciaDiaria:
		return "Diária"
	case FrequenciaSemanal:
		return "Semanal"
	default:
		return string(f)
	}
}

func (f Frequencia) periodo() string {
	if f == FrequenciaSemanal {
		return "semana"
	}
	return "dia"
}

// Valida informa se f é uma das frequências conhecidas.
func (f Frequencia) Valida() bool {
	return f == FrequenciaDiaria || f == FrequenciaSemanal
}

// Limites das regras de negócio de atividades.
const (
	TamanhoMaxNome          = 60
	TamanhoMaxDescricao     = 280
	MetaMin                 = 1
	MetaMax                 = 99
	MaxAtividadesPorUsuario = 100
)

// Atividade é algo em que o usuário quer fazer check-in (academia, beber água...).
type Atividade struct {
	ID           int64
	UsuarioID    int64
	Nome         string
	Descricao    string
	Frequencia   Frequencia
	Meta         int // quantidade de check-ins esperada por período
	CriadoEm     time.Time
	AtualizadoEm time.Time
}

// ResumoMeta descreve a meta em texto, ex.: "3 vezes por semana".
func (a Atividade) ResumoMeta() string {
	vezes := "vezes"
	if a.Meta == 1 {
		vezes = "vez"
	}
	return fmt.Sprintf("%d %s por %s", a.Meta, vezes, a.Frequencia.periodo())
}

// EntradaAtividade são os dados crus, como vieram do formulário.
type EntradaAtividade struct {
	Nome       string
	Descricao  string
	Frequencia string
	Meta       string
}

// DadosAtividade são os dados já validados e normalizados, prontos para gravar.
type DadosAtividade struct {
	Nome       string
	Descricao  string
	Frequencia Frequencia
	Meta       int
}

// ValidarAtividade normaliza a entrada (espaços, caixa da frequência) e aplica
// as regras. Devolve erros por campo; se ErrosValidacao for nil, os dados são válidos.
func ValidarAtividade(e EntradaAtividade) (DadosAtividade, ErrosValidacao) {
	erros := ErrosValidacao{}
	d := DadosAtividade{
		Nome:       strings.Join(strings.Fields(e.Nome), " "),
		Descricao:  strings.TrimSpace(e.Descricao),
		Frequencia: Frequencia(strings.ToUpper(strings.TrimSpace(e.Frequencia))),
	}

	switch n := utf8.RuneCountInString(d.Nome); {
	case n == 0:
		erros["nome"] = "Informe o nome da atividade."
	case n > TamanhoMaxNome:
		erros["nome"] = fmt.Sprintf("Use no máximo %d caracteres.", TamanhoMaxNome)
	}

	if utf8.RuneCountInString(d.Descricao) > TamanhoMaxDescricao {
		erros["descricao"] = fmt.Sprintf("Use no máximo %d caracteres.", TamanhoMaxDescricao)
	}

	if !d.Frequencia.Valida() {
		erros["frequencia"] = "Escolha uma frequência."
	}

	meta, err := strconv.Atoi(strings.TrimSpace(e.Meta))
	switch {
	case err != nil:
		erros["meta"] = "Informe um número inteiro."
	case meta < MetaMin || meta > MetaMax:
		erros["meta"] = fmt.Sprintf("A meta deve ficar entre %d e %d.", MetaMin, MetaMax)
	default:
		d.Meta = meta
	}

	if erros.Vazio() {
		return d, nil
	}
	return d, erros
}

// ErrNomeDuplicado: cada usuário só pode ter uma atividade com o mesmo nome
// (sem diferenciar maiúsculas/minúsculas).
var ErrNomeDuplicado = &ErroRegra{Campo: "nome", Mensagem: "Você já tem uma atividade com esse nome."}

// ErrLimiteAtividades: proteção contra abuso, já que qualquer conta Google pode entrar
// se ALLOWED_EMAILS não estiver definido.
var ErrLimiteAtividades = &ErroRegra{
	Campo:    CampoGeral,
	Mensagem: fmt.Sprintf("Você atingiu o limite de %d atividades.", MaxAtividadesPorUsuario),
}

// PodeCriarAtividade verifica se o usuário, que já tem `existentes` atividades,
// pode criar mais uma.
func PodeCriarAtividade(existentes int) error {
	if existentes >= MaxAtividadesPorUsuario {
		return ErrLimiteAtividades
	}
	return nil
}
