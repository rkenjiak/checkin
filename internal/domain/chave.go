package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Chaves de conexão para assistentes de IA (MCP, RN-28 a RN-35). O domínio
// conhece só as regras do formulário e da validade; gerar, guardar o hash e
// verificar a chave é com auth.Tokens.

// MaxChavesAtivas é o limite de chaves ativas por usuário (RN-28).
const MaxChavesAtivas = 5

// TamanhoMaxNomeChave é o limite do nome de uma chave (RF-16), em caracteres.
const TamanhoMaxNomeChave = 40

// EscopoChave é o que o assistente pode fazer com a chave (RN-29).
type EscopoChave string

const (
	// EscopoEscrita: "Consultar e registrar" (inclui leitura). Padrão.
	EscopoEscrita EscopoChave = "ESCRITA"
	// EscopoLeitura: "Só consultar".
	EscopoLeitura EscopoChave = "LEITURA"
)

// Valido informa se e é um dos escopos conhecidos.
func (e EscopoChave) Valido() bool { return e == EscopoEscrita || e == EscopoLeitura }

// PodeEscrever informa se a chave pode registrar (tools de escrita do MCP).
func (e EscopoChave) PodeEscrever() bool { return e == EscopoEscrita }

// Rotulo é o texto da tela para o escopo (docs/UX.md §3.9.2).
func (e EscopoChave) Rotulo() string {
	if e == EscopoLeitura {
		return "Só consultar"
	}
	return "Consultar e registrar"
}

// ValidadeChave é a validade escolhida na criação (RN-29).
type ValidadeChave string

const (
	Validade90Dias        ValidadeChave = "90d"
	Validade1Ano          ValidadeChave = "1a" // padrão
	ValidadeSemVencimento ValidadeChave = "sem"
)

// Valida informa se v é uma das validades conhecidas.
func (v ValidadeChave) Valida() bool {
	return v == Validade90Dias || v == Validade1Ano || v == ValidadeSemVencimento
}

// Rotulo é o texto da tela para a validade.
func (v ValidadeChave) Rotulo() string {
	switch v {
	case Validade90Dias:
		return "90 dias"
	case ValidadeSemVencimento:
		return "Sem vencimento"
	}
	return "1 ano"
}

// ExpiraEm é o instante em que uma chave criada em criada vence; o zero
// quer dizer sem vencimento (expira_em NULL). "1 ano" é a mesma data no ano
// seguinte (29/02 vira 01/03), "90 dias" são 90 × 24 h.
func (v ValidadeChave) ExpiraEm(criada time.Time) time.Time {
	switch v {
	case Validade90Dias:
		return criada.Add(90 * 24 * time.Hour)
	case ValidadeSemVencimento:
		return time.Time{}
	}
	return criada.AddDate(1, 0, 0)
}

// NovaChave são os dados já validados para criar uma chave.
type NovaChave struct {
	Nome     string
	Escopo   EscopoChave
	Validade ValidadeChave
}

// ChaveConexao é uma chave como a tela a lista: nunca tem o segredo nem o
// hash, só o sufixo (4 últimos caracteres) para reconhecê-la (RN-28).
type ChaveConexao struct {
	ID        int64
	UsuarioID int64
	Nome      string
	Sufixo    string
	Escopo    EscopoChave
	ExpiraEm  time.Time // zero = sem vencimento
	UltimoUso time.Time // zero = nunca usada
	CriadaEm  time.Time
}

// SemVencimento informa se a chave não vence.
func (c ChaveConexao) SemVencimento() bool { return c.ExpiraEm.IsZero() }

// Vencida informa se a chave já venceu em agora.
func (c ChaveConexao) Vencida(agora time.Time) bool {
	return !c.ExpiraEm.IsZero() && !agora.Before(c.ExpiraEm)
}

// ContarAtivas conta as chaves que ainda valem em agora (limite da RN-28).
func ContarAtivas(chaves []ChaveConexao, agora time.Time) int {
	n := 0
	for _, c := range chaves {
		if !c.Vencida(agora) {
			n++
		}
	}
	return n
}

// ErrLimiteChaves: o usuário já tem 5 chaves ativas (RN-28).
var ErrLimiteChaves = &ErroRegra{
	Campo:    CampoGeral,
	Mensagem: fmt.Sprintf("Você já tem %d conexões ativas. Desconecte uma antiga para criar outra.", MaxChavesAtivas),
}

// ValidarNovaChave normaliza e valida o formulário de nova chave (RF-16):
// nome de 1 a 40 caracteres (sem controles; espaços das pontas removidos),
// escopo e validade conhecidos. Escopo e validade vazios usam o padrão
// ("Consultar e registrar", "1 ano").
func ValidarNovaChave(nome, escopo, validade string) (NovaChave, ErrosValidacao) {
	erros := ErrosValidacao{}
	n := strings.TrimSpace(nome)
	switch {
	case n == "":
		erros["nome"] = "Dê um nome para reconhecer a conexão."
	case utf8.RuneCountInString(n) > TamanhoMaxNomeChave:
		erros["nome"] = fmt.Sprintf("Use até %d caracteres.", TamanhoMaxNomeChave)
	case strings.ContainsFunc(n, unicode.IsControl) || !utf8.ValidString(n):
		erros["nome"] = "Use só letras, números e pontuação."
	}
	e := EscopoChave(strings.TrimSpace(escopo))
	if e == "" {
		e = EscopoEscrita
	}
	if !e.Valido() {
		erros["escopo"] = "Escolha o que o assistente pode fazer."
	}
	v := ValidadeChave(strings.TrimSpace(validade))
	if v == "" {
		v = Validade1Ano
	}
	if !v.Valida() {
		erros["validade"] = "Escolha a validade."
	}
	if len(erros) > 0 {
		return NovaChave{}, erros
	}
	return NovaChave{Nome: n, Escopo: e, Validade: v}, nil
}
