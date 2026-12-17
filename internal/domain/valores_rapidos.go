package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// MaxValoresRapidos é quantos valores rápidos uma atividade pode ter (RN-12).
const MaxValoresRapidos = 3

// ValoresRapidos são os atalhos de registro da atividade, em centésimos e na
// ordem escolhida pelo usuário; o 1º vira o botão do card (RF-03).
type ValoresRapidos []Centesimos

// Serializar devolve o formato gravado em atividades.valores_rapidos:
// inteiros separados por vírgula, sem espaços ("25000,50000,100000"; vazio = "").
func (v ValoresRapidos) Serializar() string {
	partes := make([]string, len(v))
	for i, c := range v {
		partes[i] = strconv.FormatInt(int64(c), 10)
	}
	return strings.Join(partes, ",")
}

// LerValoresRapidos lê o formato gravado no banco (ver Serializar).
func LerValoresRapidos(s string) (ValoresRapidos, error) {
	if s == "" {
		return nil, nil
	}
	partes := strings.Split(s, ",")
	if len(partes) > MaxValoresRapidos {
		return nil, fmt.Errorf("valores rápidos %q: mais de %d", s, MaxValoresRapidos)
	}
	v := make(ValoresRapidos, len(partes))
	for i, p := range partes {
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("valores rápidos %q: valor inválido %q", s, p)
		}
		v[i] = Centesimos(n)
	}
	return v, nil
}

// ValidarValoresRapidos converte o que foi digitado no formulário (campos
// vazios são ignorados) nos valores rápidos de uma atividade do tipo dado
// (RN-12). Em Sim/não os valores são ignorados. Devolve a mensagem de erro
// para o campo, ou "" se estiver tudo certo.
func ValidarValoresRapidos(tipo TipoRegistro, entradas []string) (ValoresRapidos, string) {
	if tipo == TipoSimNao {
		return nil, ""
	}
	var v ValoresRapidos
	for _, e := range entradas {
		if strings.TrimSpace(e) == "" {
			continue
		}
		c, msg := ValorDoTipo(tipo, e)
		if msg != "" {
			return nil, msg
		}
		v = append(v, c)
	}
	if len(v) > MaxValoresRapidos {
		return nil, fmt.Sprintf("Use no máximo %d valores rápidos.", MaxValoresRapidos)
	}
	for i := range v {
		for j := range i {
			if v[i] == v[j] {
				return nil, "Valores repetidos."
			}
		}
	}
	return v, ""
}

// Limites de valor por tipo (RF-03, RN-06), em centésimos.
const (
	ContagemMin   Centesimos = 1_00
	ContagemMax   Centesimos = 999_00
	QuantidadeMin Centesimos = 1
	QuantidadeMax Centesimos = 99_999_99
)

// ValorDoTipo lê um valor digitado (alvo do dia ou valor rápido) e confere
// o intervalo do tipo: Contagem é inteiro de 1 a 999; Quantidade vai de
// 0,01 a 99.999,99. Devolve a mensagem de erro, ou "" se for válido.
// Sim/não não tem valor digitado: devolve sempre o "feito" (100).
func ValorDoTipo(tipo TipoRegistro, s string) (Centesimos, string) {
	if tipo == TipoSimNao {
		return 100, ""
	}
	if strings.TrimSpace(s) == "" {
		return 0, "Informe um valor."
	}
	c, err := ParseCentesimos(s)
	switch tipo {
	case TipoContagem:
		switch {
		case errors.Is(err, ErrNumeroGrande):
			c = ContagemMax + 1 // vai para a mensagem de intervalo
		case err != nil || !c.Inteiro():
			return 0, "Use um número inteiro."
		}
		if c < ContagemMin || c > ContagemMax {
			return 0, fmt.Sprintf("Use um número de %s a %s.", ContagemMin, ContagemMax)
		}
	case TipoQuantidade:
		switch {
		case errors.Is(err, ErrNumeroGrande):
			c = QuantidadeMax + 1
		case errors.Is(err, ErrCasasDecimais):
			return 0, "Use no máximo 2 casas decimais."
		case err != nil:
			return 0, "Informe um número, como 5 ou 5,2."
		}
		if c < QuantidadeMin || c > QuantidadeMax {
			return 0, fmt.Sprintf("Use um valor de %s a %s.", formatarFixo(QuantidadeMin), QuantidadeMax)
		}
	default:
		return 0, "Escolha um tipo."
	}
	return c, ""
}

// formatarFixo mostra sempre 2 casas (0,01), para mensagens de limite.
func formatarFixo(c Centesimos) string {
	s := Centesimos(int64(c) / 100 * 100).String()
	return fmt.Sprintf("%s,%02d", s, int64(c)%100)
}
