package domain

// Valores do Sim/não (RN-04): marcar define 100, desmarcar define 0.
const (
	ValorFeito    Centesimos = 100
	ValorNaoFeito Centesimos = 0
)

// DataMinimaCheckin é a data mais antiga aceita num check-in (RN-07).
var DataMinimaCheckin = NovaData(2000, 1, 1)

// Erros do check-in (RF-08). Todos viram 422 com a mensagem (Error()) para
// o usuário.
var (
	ErrCheckinFuturo     = &ErroRegra{Mensagem: "Não dá para registrar no futuro."}
	ErrCheckinDataAntiga = &ErroRegra{Mensagem: "Data muito antiga."}
	ErrCheckinData       = &ErroRegra{Mensagem: "Data inválida."}
	ErrCheckinArquivada  = &ErroRegra{Mensagem: "Desarquive a atividade para registrar."}
	ErrCheckinAcao       = &ErroRegra{Mensagem: "Registro inválido."}
)

// ValidarDataCheckin lê a data enviada pelo formulário (a data exibida) e
// confere 2000-01-01 ≤ data ≤ hoje (RN-07). hoje vem do handler (RN-01).
func ValidarDataCheckin(s string, hoje Data) (Data, error) {
	d, err := ParseData(s)
	if err != nil {
		return Data{}, ErrCheckinData
	}
	switch {
	case d.Depois(hoje):
		return Data{}, ErrCheckinFuturo
	case d.Antes(DataMinimaCheckin):
		return Data{}, ErrCheckinDataAntiga
	}
	return d, nil
}

// LerFeito lê o estado desejado do Sim/não ("1" ou "0"): o botão envia o
// estado, não "inverter", então reenvios não desfazem o toque (RF-08).
func LerFeito(s string) (Centesimos, error) {
	switch s {
	case "1":
		return ValorFeito, nil
	case "0":
		return ValorNaoFeito, nil
	}
	return 0, ErrCheckinAcao
}

// ValorMaximoDia é o teto do total de um dia (o CHECK de checkins_dia):
// somar além disso fica no teto.
const ValorMaximoDia Centesimos = 99_999_999

// TetoDia é o teto do total do dia do tipo: Quantidade, 999.999,99 (RN-06);
// Contagem, 999.999 — inteiro, para o total, o aviso e o Desfazer nunca
// ficarem fracionários.
func TetoDia(t TipoRegistro) Centesimos {
	if t == TipoContagem {
		return ValorMaximoDia - ValorMaximoDia%1_00
	}
	return ValorMaximoDia
}

// DeltaSomado é quanto um somar de fato acrescentou, sabendo o total que o
// comando devolveu (atômico) e o total lido antes dele. Abaixo do teto, o
// comando somou exatamente valor (vale mesmo com outro registro no meio);
// no teto, só o que cabia: min(valor, total − antes), nunca negativo. Na
// Contagem, arredonda para baixo a um inteiro. 0 = nada mudou.
func DeltaSomado(t TipoRegistro, valor, antes, total Centesimos) Centesimos {
	d := valor
	if total >= TetoDia(t) {
		d = max(min(valor, total-antes), 0)
	}
	return inteiroNaContagem(t, d)
}

// DeltaSubtraido é quanto um subtrair de fato tirou: acima do piso,
// exatamente valor; no piso 0, só o que havia: min(valor, antes), nunca
// negativo. Na Contagem, arredonda para baixo a um inteiro.
func DeltaSubtraido(t TipoRegistro, valor, antes, total Centesimos) Centesimos {
	d := valor
	if total <= 0 {
		d = max(min(valor, antes), 0)
	}
	return inteiroNaContagem(t, d)
}

func inteiroNaContagem(t TipoRegistro, d Centesimos) Centesimos {
	if t == TipoContagem {
		return d - d%1_00
	}
	return d
}

// CampoValorCheckin é o campo do formulário com o valor a somar ou subtrair.
const CampoValorCheckin = "valor"

// LerValorCheckin lê o valor a somar ou subtrair (valor rápido ou digitado)
// com as regras do tipo (RF-03): Contagem, inteiro de 1 a 999; Quantidade,
// de 0,01 a 99.999,99. Sim/não não soma: ErrCheckinAcao. Valor inválido vira
// um ErroRegra no campo "valor", com a mensagem para o usuário.
func LerValorCheckin(tipo TipoRegistro, s string) (Centesimos, error) {
	if tipo != TipoContagem && tipo != TipoQuantidade {
		return 0, ErrCheckinAcao
	}
	v, msg := ValorDoTipo(tipo, s)
	if msg != "" {
		return 0, &ErroRegra{Campo: CampoValorCheckin, Mensagem: msg}
	}
	return v, nil
}

// ValorCheckinValido diz se um valor já lido cabe num somar ou subtrair do
// tipo (RF-03): Contagem, inteiro de 1 a 999; Quantidade, de 0,01 a
// 99.999,99; Sim/não não soma. É a regra de LerValorCheckin para quem recebe
// o número em vez do texto.
func ValorCheckinValido(tipo TipoRegistro, v Centesimos) bool {
	switch tipo {
	case TipoContagem:
		return v >= ContagemMin && v <= ContagemMax && v.Inteiro()
	case TipoQuantidade:
		return v >= QuantidadeMin && v <= QuantidadeMax
	}
	return false
}

// PassoMenos é o que o [−] da Contagem subtrai: sempre 1 (RN-05).
const PassoMenos Centesimos = 1_00

// Passo é o valor do botão principal do card (RF-03): o 1º valor rápido ou,
// sem valores rápidos, 1 na Contagem. Quantidade sem valores rápidos não tem
// passo (o card mostra o campo + Adicionar): 0.
func (a Atividade) Passo() Centesimos {
	if len(a.ValoresRapidos) > 0 {
		return a.ValoresRapidos[0]
	}
	if a.Tipo == TipoContagem {
		return 1_00
	}
	return 0
}

// Maior é o maior valor rápido (0 sem valores).
func (v ValoresRapidos) Maior() Centesimos {
	var m Centesimos
	for _, c := range v {
		m = max(m, c)
	}
	return m
}

// Faltam é quanto falta para o alvo do dia (o da meta m vigente nele) com o
// total dado (0 se já cumpriu, em Sem meta e no Sim/não).
func (a Atividade) Faltam(m Meta, total Centesimos) Centesimos {
	if a.Tipo == TipoSimNao || m.Modo == MetaSemMeta {
		return 0
	}
	return max(m.AlvoDia-total, 0)
}

// ChipFaltam diz se a folha "registrar" mostra o chip "faltam X" (RF-08), com
// a meta m do dia exibido (CardHoje.Meta, RN-14): só quando falta alguma
// coisa e menos que o maior valor rápido (senão um valor rápido já resolve,
// ou passa do alvo de uma vez).
func (a Atividade) ChipFaltam(m Meta, total Centesimos) (Centesimos, bool) {
	f := a.Faltam(m, total)
	return f, f > 0 && f < a.ValoresRapidos.Maior()
}
