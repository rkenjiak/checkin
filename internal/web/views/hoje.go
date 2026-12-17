package views

import (
	"fmt"
	"strings"

	"github.com/a-h/templ"

	"checkin/internal/domain"
)

// Ids estáveis da Hoje: o htmx troca o card pelo id e devolve o foco ao botão
// de mesmo id (docs/UX.md §5.1); o resumo é atualizado por OOB.
const idResumoHoje = "resumo-hoje"

func idCard(id int64) string         { return fmt.Sprintf("atividade-%d", id) }
func idBotaoCheckin(id int64) string { return fmt.Sprintf("checkin-%d", id) }

// URLCheckin é o POST de check-in da atividade.
func URLCheckin(id int64) string { return urlAtividade(id) + "/checkin" }

// AcaoDefinir é a ação do check-in que define o total do dia (Sim/não: feito
// 1 ou 0). Somar e subtrair entram com a CI-15.
const AcaoDefinir = "definir"

var nomesMes = [...]string{
	"janeiro", "fevereiro", "março", "abril", "maio", "junho",
	"julho", "agosto", "setembro", "outubro", "novembro", "dezembro",
}

// dataPorExtenso: "Quarta, 16 de dezembro" (RF-07).
func dataPorExtenso(d domain.Data) string {
	dia := strings.TrimSuffix(domain.NomeDia(d.DiaSemana()), "-feira")
	return strings.ToUpper(dia[:1]) + dia[1:] + fmt.Sprintf(", %d de %s", d.Dia(), nomesMes[d.Mes()-1])
}

// diaCurto: "15/12".
func diaCurto(d domain.Data) string { return fmt.Sprintf("%02d/%02d", d.Dia(), int(d.Mes())) }

// MensagemRegistrado confirma um check-in fora de hoje (RF-08):
// "Registrado em 15/12 (ontem)"; mais antigo, com o dia da semana ("(sáb)").
func MensagemRegistrado(data, hoje domain.Data) string {
	quando := domain.NomeCurtoDia(data.DiaSemana())
	if data == hoje.SomarDias(-1) {
		quando = "ontem"
	}
	return fmt.Sprintf("Registrado em %s (%s)", diaCurto(data), quando)
}

// textoResumo é o "X de Y feitas" (RN-22); vazio quando nada conta.
func textoResumo(r domain.ResumoHoje) string {
	switch {
	case r.Total == 0:
		return ""
	case r.TudoFeito():
		return "Tudo feito hoje ✓"
	}
	return fmt.Sprintf("%d de %d feitas", r.Feitas, r.Total)
}

// cardHoje é um card da Hoje com o dia exibido (hoje ou, vindo de uma página
// aberta ontem, a data que ela mostra).
type cardHoje struct {
	domain.CardHoje
	Dia    domain.Data
	EhHoje bool
}

func cardsDe(h domain.Hoje, hoje domain.Data, cs []domain.CardHoje) []cardHoje {
	out := make([]cardHoje, len(cs))
	for i, c := range cs {
		out[i] = cardHoje{CardHoje: c, Dia: h.Dia, EhHoje: h.Dia == hoje}
	}
	return out
}

// quando: "hoje" ou "em 15/12".
func (c cardHoje) quando() string {
	if c.EhHoje {
		return "hoje"
	}
	return "em " + diaCurto(c.Dia)
}

// rotuloDia é "Hoje" ou o dia exibido ("15/12"), no início de uma linha.
func (c cardHoje) rotuloDia() string {
	if c.EhHoje {
		return "Hoje"
	}
	return diaCurto(c.Dia)
}

func (c cardHoje) simNao() bool { return c.Atividade.Tipo == domain.TipoSimNao }

// rotuloCheckin é o rótulo ESTÁVEL do botão: "Academia feita hoje". O estado
// fica no aria-pressed, não no texto.
func (c cardHoje) rotuloCheckin() string { return c.Atividade.Nome + " feita " + c.quando() }

// feitoDesejado é o estado que o toque pede (o oposto do atual).
func (c cardHoje) feitoDesejado() string {
	if c.Valor > 0 {
		return "0"
	}
	return "1"
}

func (c cardHoje) feitoNoDia() string { return "Feito " + c.quando() }

// progresso é o texto principal do card (RF-09).
func (c cardHoje) progresso() string {
	a := c.Atividade
	if !c.simNao() {
		// Contagem e Quantidade: os controles entram com a CI-15.
		unidade := a.UnidadeExibida()
		if a.ModoMeta == domain.MetaSemMeta {
			if c.Valor == 0 {
				return "Nada " + c.quando()
			}
			return c.rotuloDia() + ": " + c.Valor.ComUnidade(unidade)
		}
		return c.Valor.String() + " de " + a.AlvoDia.ComUnidade(unidade)
	}
	switch a.ModoMeta {
	case domain.MetaSemanal:
		if c.BatidaAntes {
			return "Meta da semana batida"
		}
		return fmt.Sprintf("%d de %d nesta semana", c.NaSemana, a.VezesSemana)
	case domain.MetaDiasFixos:
		if c.Feito {
			return c.feitoNoDia()
		}
		if !c.Programado {
			return "Próxima: " + domain.NomeCurtoDia(c.Proxima)
		}
		return c.rotuloDia() + ": pendente"
	case domain.MetaSemMeta:
		if c.Feito {
			return c.feitoNoDia()
		}
		return "Nada " + c.quando()
	}
	if c.Feito {
		return c.feitoNoDia()
	}
	return "Pendente"
}

// detalhe é a linha secundária: o estado do dia no X por semana e os dias no
// mês em Sem meta (RF-09).
func (c cardHoje) detalhe() string {
	switch c.Atividade.ModoMeta {
	case domain.MetaSemanal:
		if c.simNao() && c.Feito {
			return c.feitoNoDia()
		}
	case domain.MetaSemMeta:
		if c.DiasNoMes == 1 {
			return "1 dia neste mês"
		}
		return fmt.Sprintf("%d dias neste mês", c.DiasNoMes)
	}
	return ""
}

// barra: só onde há progresso a acompanhar (X por semana; Contagem e
// Quantidade com meta). Sim/não diário e Sem meta não têm barra (UX §3.1).
func (c cardHoje) barra() (valor, maximo float64, ok bool) {
	a := c.Atividade
	switch {
	case a.ModoMeta == domain.MetaSemMeta:
		return 0, 0, false
	case a.ModoMeta == domain.MetaSemanal && c.simNao():
		return float64(c.NaSemana), float64(a.VezesSemana), true
	case !c.simNao():
		return float64(c.Valor), float64(a.AlvoDia), true
	}
	return 0, 0, false
}

// atributosFormCheckin: com htmx, troca só o card (outerHTML) e ignora um
// segundo toque enquanto o primeiro está em voo (this:drop, RF-08).
func (c cardHoje) atributosFormCheckin() templ.Attributes {
	return templ.Attributes{
		"hx-post":   URLCheckin(c.Atividade.ID),
		"hx-target": "#" + idCard(c.Atividade.ID),
		"hx-swap":   "outerHTML",
		"hx-sync":   "this:drop",
	}
}
