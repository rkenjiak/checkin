package mcp

import (
	"checkin/internal/domain"
	"checkin/internal/formato"
)

// numero e meta são as formas comuns às saídas do app (internal/formato).
type (
	numero = formato.Numero
	meta   = formato.Meta
)

// calendario é o "agora" do servidor em São Paulo (RN-01), em toda resposta:
// a LLM nunca calcula datas pelo relógio dela.
type calendario struct {
	Fuso              string `json:"fuso"`
	Hoje              string `json:"hoje"`
	DiaSemanaHoje     string `json:"dia_semana_hoje"`
	Ontem             string `json:"ontem"`
	InicioSemanaAtual string `json:"inicio_semana_atual"`
}

func calendarioDe(hoje domain.Data) calendario {
	return calendario{
		Fuso:              domain.Fuso.String(),
		Hoje:              hoje.String(),
		DiaSemanaHoje:     domain.NomeDia(hoje.DiaSemana()),
		Ontem:             hoje.SomarDias(-1).String(),
		InicioSemanaAtual: domain.InicioSemana(hoje).String(),
	}
}

// metaDe é a meta sem o alvo no Sim/não, onde ele é sempre "feito".
func metaDe(t domain.TipoRegistro, m domain.Meta) meta {
	out := formato.MetaDe(m)
	if t == domain.TipoSimNao {
		out.AlvoDia = nil
	}
	return out
}

func unidade(a domain.Atividade) *string { return formato.Unidade(a) }

func valoresRapidos(a domain.Atividade) []numero { return formato.ValoresRapidos(a) }

// total é o total do dia: bool no Sim/não, número nos demais.
func total(t domain.TipoRegistro, v domain.Centesimos) any {
	if t == domain.TipoSimNao {
		return v >= domain.ValorFeito
	}
	return numero(v)
}

// Situações de um dia (docs/MCP.md §5.1), em vocabulário neutro (P2).
const (
	situacaoFeito         = "feito"
	situacaoParcial       = "parcial"
	situacaoNaoCumprido   = "nao_cumprido"
	situacaoPendente      = "pendente"
	situacaoExtra         = "extra"
	situacaoNaoProgramado = "nao_programado"
	situacaoSemRegistro   = "sem_registro"
)

// situacao traduz o estado do dia do calendário. O neutro vira
// nao_programado num dia que os Dias fixos não pedem e sem_registro nos
// demais (X por semana, Sem meta, antes do início da avaliação).
func situacao(e domain.EstadoDia, m domain.Meta, d domain.Data) string {
	switch e {
	case domain.DiaFeito:
		return situacaoFeito
	case domain.DiaParcial:
		return situacaoParcial
	case domain.DiaNaoCumprido:
		return situacaoNaoCumprido
	case domain.DiaPendente:
		return situacaoPendente
	case domain.DiaExtra:
		return situacaoExtra
	}
	if m.Modo == domain.MetaDiasFixos && !m.DiasSemana.Tem(d.DiaSemana()) {
		return situacaoNaoProgramado
	}
	return situacaoSemRegistro
}
