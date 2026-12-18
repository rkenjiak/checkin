package mcp

import (
	"strconv"
	"time"

	"checkin/internal/domain"
)

// numero é um valor em centésimos que vai para o JSON como número humano
// (250, 5.2, 8.55): os centésimos do armazenamento nunca vazam (docs/MCP.md
// §1) e o texto é montado sem passar por float64.
type numero domain.Centesimos

// MarshalJSON escreve a parte inteira e, se houver, a fração sem zeros à
// direita.
func (n numero) MarshalJSON() ([]byte, error) {
	c := int64(n)
	var b []byte
	if c < 0 {
		b, c = append(b, '-'), -c
	}
	b = strconv.AppendInt(b, c/100, 10)
	if f := c % 100; f != 0 {
		b = append(b, '.', byte('0'+f/10))
		if f%10 != 0 {
			b = append(b, byte('0'+f%10))
		}
	}
	return b, nil
}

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

// meta é o objeto discriminado de meta (docs/MCP.md §6): só os campos do
// modo, sem bitmask nem null.
type meta struct {
	Modo        domain.ModoMeta `json:"modo"`
	AlvoDia     *numero         `json:"alvo_dia,omitempty"`
	VezesSemana int             `json:"vezes_semana,omitempty"`
	DiasSemana  []string        `json:"dias_semana,omitempty"`
}

// siglasDia são os dias em ASCII, de segunda a domingo.
var siglasDia = map[time.Weekday]string{
	time.Monday: "seg", time.Tuesday: "ter", time.Wednesday: "qua", time.Thursday: "qui",
	time.Friday: "sex", time.Saturday: "sab", time.Sunday: "dom",
}

func metaDe(t domain.TipoRegistro, m domain.Meta) meta {
	out := meta{Modo: m.Modo}
	if m.Modo == domain.MetaSemMeta {
		return out
	}
	if t != domain.TipoSimNao {
		alvo := numero(m.AlvoDia)
		out.AlvoDia = &alvo
	}
	switch m.Modo {
	case domain.MetaSemanal:
		out.VezesSemana = m.VezesSemana
	case domain.MetaDiasFixos:
		out.DiasSemana = []string{}
		for _, d := range domain.DiasDaSemana {
			if m.DiasSemana.Tem(d) {
				out.DiasSemana = append(out.DiasSemana, siglasDia[d])
			}
		}
	}
	return out
}

// unidade é a unidade exibida (Contagem sem unidade: "vezes"); nil em
// Sim/não.
func unidade(a domain.Atividade) *string {
	if a.Tipo == domain.TipoSimNao {
		return nil
	}
	u := a.UnidadeExibida()
	return &u
}

func valoresRapidos(a domain.Atividade) []numero {
	out := make([]numero, len(a.ValoresRapidos))
	for i, v := range a.ValoresRapidos {
		out[i] = numero(v)
	}
	return out
}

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

// progressoTexto é o progresso do dia em pt-BR, com os números e a unidade
// cadastrada, como na Hoje: "1.250 de 2.000 ml", "Feito", "3 copos", "Sem registro".
func progressoTexto(a domain.Atividade, m domain.Meta, v domain.Centesimos) string {
	if a.Tipo == domain.TipoSimNao {
		if v >= domain.ValorFeito {
			return "Feito"
		}
		return "Sem registro"
	}
	u := a.UnidadeExibida()
	if m.Modo == domain.MetaSemMeta {
		if v == 0 {
			return "Sem registro"
		}
		return v.ComUnidade(u)
	}
	s := v.String() + " de " + m.AlvoDia.ComUnidade(u)
	if v > m.AlvoDia { // acima do alvo, como na Hoje
		s += " ✓"
	}
	return s
}
