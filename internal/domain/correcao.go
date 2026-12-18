package domain

import (
	"errors"
	"fmt"
	"strings"
)

// Correção retroativa (RF-12): o editor de dia define o total do dia.

// CampoTotalDia é o campo do editor de dia com o total (Contagem e
// Quantidade).
const CampoTotalDia = "total"

// LerTotalDia lê o "Total do dia" do editor de dia (RF-12): o total que o
// dia passa a ter, de 0 ao teto do tipo (TetoDia). Contagem, inteiro de 0 a
// 999.999; Quantidade, de 0 a 999.999,99 com até 2 casas. Sim/não não tem
// campo: ErrCheckinAcao. Valor inválido vira um ErroRegra no campo "total".
func LerTotalDia(tipo TipoRegistro, s string) (Centesimos, error) {
	if tipo != TipoContagem && tipo != TipoQuantidade {
		return 0, ErrCheckinAcao
	}
	erro := func(msg string) error { return &ErroRegra{Campo: CampoTotalDia, Mensagem: msg} }
	if strings.TrimSpace(s) == "" {
		return 0, erro("Informe o total do dia.")
	}
	teto := TetoDia(tipo)
	c, err := ParseCentesimos(s)
	if errors.Is(err, ErrNumeroGrande) {
		c, err = teto+1_00, nil // vai para a mensagem de intervalo
	}
	switch tipo {
	case TipoContagem:
		if err != nil || !c.Inteiro() {
			return 0, erro("Use um número inteiro.")
		}
		if c > teto {
			return 0, erro(fmt.Sprintf("Use um número de 0 a %s.", teto))
		}
	default:
		switch {
		case errors.Is(err, ErrCasasDecimais):
			return 0, erro("Use no máximo 2 casas decimais.")
		case err != nil:
			return 0, erro("Informe um número, como 5 ou 5,2.")
		case c > teto:
			return 0, erro(fmt.Sprintf("Use um valor de 0 a %s.", teto))
		}
	}
	return c, nil
}

// SequenciaRecuperada diz se uma correção religou a sequência (RF-12, E7):
// a sequência depois passa da de antes mais um período. Um período a mais
// é só o registro estendendo a sequência pela ponta (inclusive antes da
// criação, E12); dois ou mais só acontecem quando o dia corrigido emenda a
// sequência com outra que já existia.
func SequenciaRecuperada(antes, depois EstadoSequencia) bool {
	return depois.TemSequencia && depois.Atual >= antes.Atual+2
}
