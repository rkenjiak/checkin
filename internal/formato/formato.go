// Package formato tem as formas em JSON dos dados do domínio comuns às saídas
// do app: o servidor MCP e o arquivo de Baixar meus dados. Aqui só há
// formatação; as regras ficam em internal/domain.
package formato

import (
	"strconv"
	"time"

	"checkin/internal/domain"
)

// Numero é um valor em centésimos que vai para o JSON como número humano
// (250, 5.2, 8.55): os centésimos do armazenamento nunca vazam (docs/MCP.md
// §1) e o texto é montado sem passar por float64.
type Numero domain.Centesimos

// MarshalJSON escreve a parte inteira e, se houver, a fração sem zeros à
// direita.
func (n Numero) MarshalJSON() ([]byte, error) { return n.Anexar(nil), nil }

// Anexar acrescenta o número a b, como MarshalJSON.
func (n Numero) Anexar(b []byte) []byte {
	c := int64(n)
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
	return b
}

// Meta é o objeto discriminado de meta (docs/MCP.md §6): só os campos do
// modo, sem bitmask nem null.
type Meta struct {
	Modo        domain.ModoMeta `json:"modo"`
	AlvoDia     *Numero         `json:"alvo_dia,omitempty"`
	VezesSemana int             `json:"vezes_semana,omitempty"`
	DiasSemana  []string        `json:"dias_semana,omitempty"`
}

// siglasDia são os dias em ASCII, de segunda a domingo.
var siglasDia = map[time.Weekday]string{
	time.Monday: "seg", time.Tuesday: "ter", time.Wednesday: "qua", time.Thursday: "qui",
	time.Friday: "sex", time.Saturday: "sab", time.Sunday: "dom",
}

// MetaDe converte a meta, com o alvo do dia em todo modo que tem meta.
func MetaDe(m domain.Meta) Meta {
	out := Meta{Modo: m.Modo}
	if m.Modo == domain.MetaSemMeta {
		return out
	}
	alvo := Numero(m.AlvoDia)
	out.AlvoDia = &alvo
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

// Unidade é a unidade exibida (Contagem sem unidade: "vezes"); nil em
// Sim/não.
func Unidade(a domain.Atividade) *string {
	if a.Tipo == domain.TipoSimNao {
		return nil
	}
	u := a.UnidadeExibida()
	return &u
}

// ValoresRapidos são os atalhos de registro; nunca nil.
func ValoresRapidos(a domain.Atividade) []Numero {
	out := make([]Numero, len(a.ValoresRapidos))
	for i, v := range a.ValoresRapidos {
		out[i] = Numero(v)
	}
	return out
}
