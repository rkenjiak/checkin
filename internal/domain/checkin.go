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
