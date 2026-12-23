package views

import (
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"

	"github.com/a-h/templ"

	"checkin/internal/domain"
)

// Ids estáveis da Hoje: o htmx troca o card pelo id e devolve o foco ao botão
// de mesmo id (docs/UX.md §5.1); o resumo é atualizado por OOB.
const idResumoHoje = "resumo-hoje"

func idCard(id int64) string         { return fmt.Sprintf("atividade-%d", id) }
func idBotaoCheckin(id int64) string { return fmt.Sprintf("checkin-%d", id) }

// Contagem e Quantidade: o POST troca só o corpo do card (#corpo-N) e o [−]
// (#menos-N, por OOB). Os formulários de [+] ficam no lugar: a fila do htmx
// (hx-sync="closest article:queue all") guarda o formulário que disparou, e
// um formulário trocado no meio da fila faria os toques seguintes se perderem.
func idCorpo(id int64) string     { return fmt.Sprintf("corpo-%d", id) }
func idProgresso(id int64) string { return fmt.Sprintf("progresso-%d", id) }
func idMenos(id int64) string     { return fmt.Sprintf("menos-%d", id) }
func idBotaoMais(id int64) string { return fmt.Sprintf("mais-%d", id) }
func idDetalhe(id int64) string   { return fmt.Sprintf("detalhe-%d", id) }
func idFormValor(id int64) string { return fmt.Sprintf("valor-%d", id) }

// IDFormValor é o id do formulário com campo livre no card (Quantidade sem
// valores rápidos), alvo da troca quando o valor digitado é inválido.
func IDFormValor(id int64) string { return idFormValor(id) }

// URLCheckin é o POST de check-in da atividade.
func URLCheckin(id int64) string { return urlAtividade(id) + "/checkin" }

// URLRegistrar é a folha [⋯] (com htmx) ou a página (sem JS) do dia exibido.
func URLRegistrar(id int64, data domain.Data) string {
	return urlAtividade(id) + "/registrar?data=" + data.String()
}

// Ações do check-in (docs/ARQUITETURA.md): definir o total (Sim/não: feito
// 1 ou 0), somar e subtrair (Contagem e Quantidade: valor).
const (
	AcaoDefinir  = "definir"
	AcaoSomar    = "somar"
	AcaoSubtrair = "subtrair"
)

// De onde veio o valor do check-in (campo origem): decide onde um valor
// inválido é mostrado (na folha ou no campo do card).
const (
	OrigemFolha = "folha"
	OrigemCard  = "card"
)

var nomesMes = [...]string{
	"janeiro", "fevereiro", "março", "abril", "maio", "junho",
	"julho", "agosto", "setembro", "outubro", "novembro", "dezembro",
}

// dataPorExtenso: "Quarta, 16 de dezembro" (RF-07).
func dataPorExtenso(d domain.Data) string {
	dia := strings.TrimSuffix(domain.NomeDia(d.DiaSemana()), "-feira")
	return strings.ToUpper(dia[:1]) + dia[1:] + fmt.Sprintf(", %d de %s", d.Dia(), nomesMes[d.Mes()-1])
}

// URLHojeDia é a Hoje do dia d: / (hoje) ou /?data=AAAA-MM-DD (um dos
// últimos 7 dias, RF-12).
func URLHojeDia(d, hoje domain.Data) string {
	if d == hoje {
		return URLHoje
	}
	return URLHoje + "?data=" + d.String()
}

// navDia é um dos botões ‹ › do cabeçalho da Hoje (RF-12): o dia para onde
// vai e se está desabilitado (‹ em hoje−7, › em hoje).
type navDia struct {
	Href     string
	Rotulo   string
	Desligar bool
}

// navegacaoDia são o ‹ (dia anterior) e o › (dia seguinte) do dia exibido.
func navegacaoDia(dia, hoje domain.Data) (anterior, proximo navDia) {
	antes, depois := dia.SomarDias(-1), dia.SomarDias(1)
	anterior = navDia{Rotulo: "Dia anterior"}
	if !dia.Depois(domain.PrimeiroDiaHoje(hoje)) {
		anterior.Desligar = true
	} else {
		anterior.Href = URLHojeDia(antes, hoje)
		anterior.Rotulo += ", " + dataPorExtenso(antes)
	}
	proximo = navDia{Rotulo: "Dia seguinte"}
	if !dia.Antes(hoje) {
		proximo.Desligar = true
	} else {
		proximo.Href = URLHojeDia(depois, hoje)
		if depois == hoje {
			proximo.Rotulo += ", hoje"
		} else {
			proximo.Rotulo += ", " + dataPorExtenso(depois)
		}
	}
	return anterior, proximo
}

// TituloDia é o título da aba Hoje no dia exibido (<h1> e <title>): "Hoje",
// "Ontem", "Há 3 dias".
func TituloDia(dia, hoje domain.Data) string {
	if dia == hoje {
		return "Hoje"
	}
	n := 0
	for d := dia; d.Antes(hoje); d = d.SomarDias(1) {
		n++
	}
	if n == 1 {
		return "Ontem"
	}
	return fmt.Sprintf("Há %d dias", n)
}

// textoEditando: "Editando seg, 15 dez" (faixa da Hoje fora de hoje).
func textoEditando(d domain.Data) string {
	return fmt.Sprintf("Editando %s, %d %s", domain.NomeCurtoDia(d.DiaSemana()), d.Dia(), nomesMes[d.Mes()-1][:3])
}

// diaCurto: "15/12".
func diaCurto(d domain.Data) string { return fmt.Sprintf("%02d/%02d", d.Dia(), int(d.Mes())) }

// emDia: "em 15/12 (ontem)"; mais antigo, com o dia da semana ("(sáb)").
func emDia(data, hoje domain.Data) string {
	quando := domain.NomeCurtoDia(data.DiaSemana())
	if data == hoje.SomarDias(-1) {
		quando = "ontem"
	}
	return fmt.Sprintf("em %s (%s)", diaCurto(data), quando)
}

// OpRegistro descreve um check-in já gravado, para o aviso (docs/UX.md §5.2):
// a atividade, a ação, o valor (somar/subtrair: o que foi somado ou
// subtraído; definir: domain.ValorFeito ou 0), o dia registrado e o período
// que ele fechou (com htmx; sem JS, nada se celebra).
type OpRegistro struct {
	Atividade domain.Atividade
	Acao      string
	Valor     domain.Centesimos
	Dia, Hoje domain.Data
	Fechou    domain.Fechamento
}

// Mensagem é o texto do aviso, só com dados da atividade e do registro:
// "Beber água +250 ml", "Questões −1", "Academia · feito hoje", "Academia ·
// desmarcado hoje"; fora de hoje, "… em 15/12 (ontem)"; quando fecha o
// período, "… · Meta de hoje fechada" / "… · Semana cumprida".
func (o OpRegistro) Mensagem() string {
	a := o.Atividade
	ehHoje := o.Dia == o.Hoje
	quando := "hoje"
	if !ehHoje {
		quando = emDia(o.Dia, o.Hoje)
	}
	var s string
	switch {
	case o.Acao == AcaoSomar && o.Valor == 0:
		// Já estava no teto: nada somado, nada a desfazer.
		s = a.Nome + " · o total do dia já está no máximo"
		if !ehHoje {
			s = a.Nome + " · o total " + quando + " já está no máximo"
		}
		return s
	case o.Acao == AcaoDefinir && o.Valor > 0:
		s = a.Nome + " · feito " + quando
	case o.Acao == AcaoDefinir:
		s = a.Nome + " · desmarcado " + quando
	default:
		sinal := "+"
		if o.Acao == AcaoSubtrair {
			sinal = "−"
		}
		s = a.Nome + " " + sinal + quantoValor(a, o.Valor)
		if !ehHoje {
			s += " " + quando
		}
	}
	switch o.Fechou {
	case domain.FechouDia:
		if ehHoje {
			s += " · Meta de hoje fechada"
		} else {
			s += " · Meta do dia fechada"
		}
	case domain.FechouSemana:
		s += " · Semana cumprida"
	}
	return s
}

// quantoValor: Contagem "5"; Quantidade "250 ml" (a unidade cadastrada, como
// nos valores rápidos).
func quantoValor(a domain.Atividade, v domain.Centesimos) string {
	if a.Tipo == domain.TipoContagem {
		return v.String()
	}
	return v.ComUnidade(a.Unidade)
}

// temAviso: subtrair que não tirou nada (o total já era 0) não confirma
// nada; somar no teto avisa que o total está no máximo.
func (o OpRegistro) temAviso() bool { return o.Acao != AcaoSubtrair || o.Valor > 0 }

// tipoAviso: sucesso, ou info quando nada foi somado (no teto).
func (o OpRegistro) tipoAviso() TipoAviso {
	if o.Acao == AcaoSomar && o.Valor == 0 {
		return AvisoInfo
	}
	return AvisoSucesso
}

// seqAviso numera os ids das mensagens de aviso: dois avisos podem estar na
// página ao mesmo tempo por um instante (o novo chega antes de o antigo
// sair).
var seqAviso atomic.Uint64

func novoIDMensagemAviso() string { return fmt.Sprintf("aviso-msg-%d", seqAviso.Add(1)) }

// podeDesfazer: só o que acabou de marcar ou somar tem Desfazer (RF-08).
// Desmarcar e subtrair (inclusive o próprio Desfazer) não têm: sim/não toca
// de novo e contagem usa o [−].
func (o OpRegistro) podeDesfazer() bool {
	return o.Valor > 0 && (o.Acao == AcaoSomar || o.Acao == AcaoDefinir)
}

// acaoDesfazer e o campo/valor que desfazem o registro, sem id de registro:
// sim/não define 0; contagem/quantidade subtraem o mesmo valor (piso 0).
func (o OpRegistro) acaoDesfazer() (acao, campo, valor string) {
	if o.Acao == AcaoDefinir {
		return AcaoDefinir, "feito", "0"
	}
	return AcaoSubtrair, "valor", o.Valor.Entrada()
}

// atributosDesfazer: subtrair não é idempotente; o 2º toque em voo é
// descartado e o botão fica desabilitado até a resposta (UX §5.1), que fecha
// este aviso (um por vez). Troca o mesmo fragmento que o check-in trocou e
// devolve o foco ao card (data-foco-apos: o botão do Sim/não ou o corpo).
func (o OpRegistro) atributosDesfazer() templ.Attributes {
	id := o.Atividade.ID
	alvo, foco := "#"+idCorpo(id), idCorpo(id)
	if o.Atividade.Tipo == domain.TipoSimNao {
		alvo, foco = "#"+idCard(id), idBotaoCheckin(id)
	}
	return templ.Attributes{
		// O aviso sai da página com a resposta: o foco volta para o card.
		"data-foco-apos":  foco,
		"hx-post":         URLCheckin(id),
		"hx-target":       alvo,
		"hx-swap":         "outerHTML",
		"hx-sync":         "this:drop",
		"hx-disabled-elt": "this",
	}
}

// textoResumo é o "X de Y feitas" (RN-22) do dia exibido; vazio quando
// nada conta. "Tudo feito hoje ✓" só hoje; outro dia, "Tudo feito ✓".
func textoResumo(h domain.Hoje, hoje domain.Data) string {
	r := h.Resumo
	switch {
	case r.Total == 0:
		return ""
	case r.TudoFeito() && h.Dia == hoje:
		return "Tudo feito hoje ✓"
	case r.TudoFeito():
		return "Tudo feito ✓"
	}
	return fmt.Sprintf("%d de %d feitas", r.Feitas, r.Total)
}

// tituloParaHoje e tituloForaDeHoje são os títulos das seções (RN-16); fora
// de hoje, falam do dia exibido.
func tituloParaHoje(dia, hoje domain.Data) string {
	if dia == hoje {
		return "Para hoje"
	}
	return "Para este dia"
}

func tituloForaDeHoje(dia, hoje domain.Data) string {
	if dia == hoje {
		return "Fora de hoje"
	}
	return "Fora deste dia"
}

// cardHoje é um card da Hoje com o dia exibido (hoje ou, vindo de uma página
// aberta ontem, a data que ela mostra). Crie sempre com novoCardHoje, que
// preenche o que depende da data real.
type cardHoje struct {
	domain.CardHoje
	Dia    domain.Data
	EhHoje bool
	// SemanaAtual e MesAtual: o dia exibido está na semana (segunda a
	// domingo) e no mês de hoje. São independentes: na virada do mês, um dia
	// pode ser desta semana e do mês anterior.
	SemanaAtual, MesAtual bool
	// Celebrar marca o fragmento do registro que fechou o dia ou a semana
	// (data-celebrar): só na resposta desse POST, nunca ao carregar a página.
	Celebrar bool
	// Voltar é para onde o check-in sem JS volta (vazio = a Hoje).
	Voltar string
}

// novoCardHoje é o card do dia exibido; hoje é a data real, no fuso do app.
func novoCardHoje(c domain.CardHoje, dia, hoje domain.Data) cardHoje {
	return cardHoje{
		CardHoje:    c,
		Dia:         dia,
		EhHoje:      dia == hoje,
		SemanaAtual: domain.InicioSemana(dia) == domain.InicioSemana(hoje),
		MesAtual:    domain.InicioMes(dia) == domain.InicioMes(hoje),
	}
}

func cardsDe(h domain.Hoje, hoje domain.Data, cs []domain.CardHoje) []cardHoje {
	out := make([]cardHoje, len(cs))
	for i, c := range cs {
		out[i] = novoCardHoje(c, h.Dia, hoje)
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

// voltar é para onde o check-in sem JS volta: o Voltar, se preenchido (a
// página da atividade); senão a Hoje do dia exibido (/?data=…) fora de
// hoje; "" hoje (o padrão, /).
func (c cardHoje) voltar() string {
	if c.Voltar != "" {
		return c.Voltar
	}
	if c.EhHoje {
		return ""
	}
	return c.urlHoje()
}

// urlHoje é a Hoje do dia exibido: / ou /?data=AAAA-MM-DD.
func (c cardHoje) urlHoje() string {
	if c.EhHoje {
		return URLHoje
	}
	return URLHoje + "?data=" + c.Dia.String()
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

// periodoSemana e periodoMes: "nesta semana" e "neste mês" só quando o dia
// exibido é da semana ou do mês atual; antes disso, "na semana" e "no mês".
func (c cardHoje) periodoSemana() string {
	if c.SemanaAtual {
		return "nesta semana"
	}
	return "na semana"
}

func (c cardHoje) periodoMes() string {
	if c.MesAtual {
		return "neste mês"
	}
	return "no mês"
}

// progresso é o texto principal do card (RF-09).
func (c cardHoje) progresso() string {
	m := c.Meta
	switch m.Modo {
	case domain.MetaSemanal:
		if c.BatidaAntes {
			return "Meta da semana batida"
		}
		return fmt.Sprintf("%d de %d %s", c.NaSemana, m.VezesSemana, c.periodoSemana())
	case domain.MetaDiasFixos:
		if c.Feito && c.simNao() {
			return c.feitoNoDia()
		}
		if !c.Programado && c.Valor == 0 {
			return "Próxima: " + domain.NomeCurtoDia(c.Proxima)
		}
		if c.simNao() {
			return c.rotuloDia() + ": pendente"
		}
	case domain.MetaSemMeta:
		if c.simNao() && c.Feito {
			return c.feitoNoDia()
		}
	}
	if c.simNao() {
		if c.Feito {
			return c.feitoNoDia()
		}
		if m.Modo == domain.MetaSemMeta {
			return "Nada " + c.quando()
		}
		return "Pendente"
	}
	return c.progressoDia()
}

// progressoDia é o total do dia de Contagem e Quantidade: "1.250 de 2.000
// ml", com " ✓" acima do alvo ("2.300 de 2.000 ml ✓"); em Sem meta, "Hoje: 3
// copos" / "Nada hoje" (RF-09). Números em pt-BR e a unidade cadastrada.
func (c cardHoje) progressoDia() string {
	if c.Meta.Modo == domain.MetaSemMeta {
		if c.Valor == 0 {
			return "Nada " + c.quando()
		}
		return c.rotuloDia() + ": " + c.Atividade.ProgressoDia(c.Meta, c.Valor)
	}
	return c.Atividade.ProgressoDia(c.Meta, c.Valor)
}

// detalhe é a linha secundária: o estado do dia no X por semana e os dias no
// mês em Sem meta (RF-09).
func (c cardHoje) detalhe() string {
	switch c.Meta.Modo {
	case domain.MetaSemanal:
		if c.simNao() {
			if c.Feito {
				return c.feitoNoDia()
			}
			return ""
		}
		return c.rotuloDia() + ": " + c.progressoDia()
	case domain.MetaSemMeta:
		return fmt.Sprintf("%d %s %s", c.DiasNoMes, plural(c.DiasNoMes, "dia", "dias"), c.periodoMes())
	}
	return ""
}

// selo é o texto do selo de sequência (RF-10): "12 dias", "3 semanas", "5
// seguidos" (Dias fixos); vazio quando não há sequência (0 ou Sem meta).
func (c cardHoje) selo() string {
	e := c.Sequencia
	if !e.TemSequencia || e.Atual == 0 {
		return ""
	}
	um, varios := "dia", "dias"
	switch e.Modo {
	case domain.MetaSemanal:
		um, varios = "semana", "semanas"
	case domain.MetaDiasFixos:
		um, varios = "seguido", "seguidos"
	}
	if e.Atual == 1 {
		return "1 " + um
	}
	return fmt.Sprintf("%d %s", e.Atual, varios)
}

// varianteSelo: neutra quando em risco (nada de alarme, RF-10); senão a
// da marca.
func (c cardHoje) varianteSelo() VarianteSelo {
	if c.Sequencia.EmRisco {
		return SeloPendente
	}
	return SeloMarca
}

// risco é a dica neutra ao lado do selo em risco: "faça hoje para manter" /
// "faltam 2 até domingo" (X por semana). Só no card de hoje: em dia passado,
// o botão registra naquele dia, não hoje.
func (c cardHoje) risco() string {
	e := c.Sequencia
	switch {
	case !c.EhHoje || !e.EmRisco:
		return ""
	case e.Modo == domain.MetaSemanal && e.Faltam == 1:
		return "falta 1 até domingo"
	case e.Modo == domain.MetaSemanal:
		return fmt.Sprintf("faltam %d até domingo", e.Faltam)
	}
	return "faça hoje para manter"
}

// barra: só onde há progresso a acompanhar (X por semana: os dias da
// semana; Contagem e Quantidade: o total do dia). Sim/não diário, Sem meta e
// Dias fixos fora do dia sem registro não têm barra (UX §3.1).
func (c cardHoje) barra() (valor, maximo float64, ok bool) {
	m := c.Meta
	switch {
	case m.Modo == domain.MetaSemMeta:
		return 0, 0, false
	case m.Modo == domain.MetaSemanal:
		return float64(c.NaSemana), float64(m.VezesSemana), true
	case c.simNao():
		return 0, 0, false
	case m.Modo == domain.MetaDiasFixos && !c.Programado && c.Valor == 0:
		return 0, 0, false
	}
	return float64(c.Valor), float64(m.AlvoDia), true
}

// Reservas de altura (#127): um check-in não pode mudar a altura do card, ou
// os de baixo saem do lugar sob o dedo. Elas dependem só da atividade, do dia
// e da largura, nunca do total registrado. O espaço vazio não é anunciado.

// semRegistro ocupa, no X por semana do Sim/não, a linha que vira "Feito
// hoje": "Sem registro hoje" ou "Sem registro em 15/12". Só visual
// (aria-hidden): o botão já anuncia o estado. Vazio nos outros cards.
func (c cardHoje) semRegistro() string {
	if !c.simNao() || c.Meta.Modo != domain.MetaSemanal {
		return ""
	}
	return "Sem registro " + c.quando()
}

// linhaDaBarra: o card tem (ou pode ter) barra. Sem meta não tem barra nem
// selo; Sim/não só tem barra no X por semana.
func (c cardHoje) linhaDaBarra() bool {
	return c.Meta.Modo == domain.MetaSemanal || (!c.simNao() && c.Meta.Modo != domain.MetaSemMeta)
}

// progressoCurto é o progresso num card muito estreito, ao lado do selo, sem o
// dia que o título da página já diz: "Hoje: pendente" → "Pendente", "Feito em
// 15/12" → "Feito". Vazio quando o texto inteiro cabe.
func (c cardHoje) progressoCurto() string {
	switch {
	case c.linhaDaBarra() || !c.Sequencia.TemSequencia:
		return ""
	case c.Feito && !c.EhHoje:
		return "Feito"
	case !c.Feito && c.Meta.Modo == domain.MetaDiasFixos && c.Programado:
		return "Pendente"
	}
	return ""
}

// maiorProgresso é um texto com um algarismo a mais que o alvo e o ✓, para
// reservar as linhas do total do dia (.reserva-texto) num corpo estreito.
// Vazio no Sim/não, em que o texto não cresce.
func (c cardHoje) maiorProgresso() string {
	switch {
	case c.simNao():
		return ""
	case c.Meta.Modo == domain.MetaSemMeta:
		return c.rotuloDia() + ": " + c.Atividade.ProgressoDia(c.Meta, 100*max(c.Atividade.Passo(), domain.PassoMenos))
	}
	return c.Atividade.ProgressoDia(c.Meta, 10*c.Meta.AlvoDia)
}

// maiorTexto é o do progresso; no X por semana, o total do dia fica no
// detalhe, e é ele que cresce (maiorDetalhe). No Sim/não de Dias fixos fora do
// dia, "Próxima: dom" guarda a largura para "Feito hoje": se o selo já estava
// na linha de baixo, continua lá.
func (c cardHoje) maiorTexto() string {
	switch {
	case c.Meta.Modo == domain.MetaSemanal:
		return ""
	case c.simNao() && c.Meta.Modo == domain.MetaDiasFixos && !c.Programado:
		return "Próxima: " + domain.NomeCurtoDia(c.Proxima)
	}
	return c.maiorProgresso()
}

// maiorDetalhe: "Hoje: 100 de 10 questões ✓" (Contagem e Quantidade no X por
// semana) ou o texto sem registro do Sim/não, mais longo que "Feito hoje".
func (c cardHoje) maiorDetalhe() string {
	switch {
	case c.Meta.Modo != domain.MetaSemanal:
		return ""
	case c.simNao():
		return c.semRegistro()
	}
	return c.rotuloDia() + ": " + c.maiorProgresso()
}

// podeTerDica: o card de hoje pode mostrar "Comece hoje" ou a dica de risco,
// antes ou depois de um registro. Fora do dia (Dias fixos) e com a semana já
// batida, nunca.
func (c cardHoje) podeTerDica() bool {
	return c.EhHoje && c.Sequencia.TemSequencia && c.Sequencia.HojeConta && !c.BatidaAntes
}

func (c cardHoje) contagem() bool { return c.Atividade.Tipo == domain.TipoContagem }

// rotuloValor é o rótulo de um valor rápido, vindo só da atividade (nunca de
// um mapa por unidade): Contagem "+5"; Quantidade "+250 ml".
func (c cardHoje) rotuloValor(v domain.Centesimos) string {
	if c.contagem() {
		return "+" + v.String()
	}
	return "+" + v.ComUnidade(c.Atividade.Unidade)
}

// noDia: "" hoje; " em 15/12" em outro dia (para os rótulos acessíveis).
func (c cardHoje) noDia() string {
	if c.EhHoje {
		return ""
	}
	return " em " + diaCurto(c.Dia)
}

// quantoValor: Contagem "5"; Quantidade "250 ml" (rótulos acessíveis).
func (c cardHoje) quantoValor(v domain.Centesimos) string { return quantoValor(c.Atividade, v) }

// rotuloAdicionar: "Adicionar 250 ml a Beber água" (UX §7); o progresso vem
// por aria-describedby, que acompanha as trocas do corpo do card.
func (c cardHoje) rotuloAdicionar(v domain.Centesimos) string {
	return "Adicionar " + c.quantoValor(v) + " a " + c.Atividade.Nome + c.noDia()
}

// rotuloRemover: "Remover 1 de Questões".
func (c cardHoje) rotuloRemover(v domain.Centesimos) string {
	return "Remover " + c.quantoValor(v) + " de " + c.Atividade.Nome + c.noDia()
}

// rotuloMais é o [⋯]: "Mais valores para Beber água".
func (c cardHoje) rotuloMais() string { return "Mais valores para " + c.Atividade.Nome + c.noDia() }

// modoNumero é o teclado do campo livre: inteiro na Contagem.
func (c cardHoje) modoNumero() string {
	if c.contagem() {
		return "numeric"
	}
	return "decimal"
}

// temMais: o [⋯] aparece quando há valores rápidos (RF-03).
func (c cardHoje) temMais() bool { return len(c.Atividade.ValoresRapidos) > 0 }

// chipFaltam: "faltam 750 ml" na folha, quando faltar menos que o maior
// valor rápido (RF-08).
func (c cardHoje) chipFaltam() (domain.Centesimos, bool) {
	return c.Atividade.ChipFaltam(c.Meta, c.Valor)
}

func (c cardHoje) rotuloFaltam(f domain.Centesimos) string {
	return "faltam " + f.ComUnidade(c.Atividade.UnidadeExibida())
}

func (c cardHoje) rotuloAdicionarFaltam(f domain.Centesimos) string {
	return "Adicionar o que falta, " + f.ComUnidade(c.Atividade.UnidadeExibida()) + ", a " + c.Atividade.Nome + c.noDia()
}

// tituloFolha: "Beber água · hoje" / "Beber água · em 15/12".
func (c cardHoje) tituloFolha() string { return c.Atividade.Nome + " · " + c.quando() }

// atributosSomar: o [+] e os chips do card trocam só o corpo; toques rápidos
// entram em fila no card e todos somam (UX §5.1).
func (c cardHoje) atributosSomar() templ.Attributes {
	return templ.Attributes{
		"hx-post":   URLCheckin(c.Atividade.ID),
		"hx-target": "#" + idCorpo(c.Atividade.ID),
		"hx-swap":   "outerHTML",
		"hx-sync":   "closest article:queue all",
	}
}

// atributosSubtrair: subtrair não é idempotente; o 2º toque em voo é
// descartado e o botão fica desabilitado até a resposta (UX §5.1).
func (c cardHoje) atributosSubtrair() templ.Attributes {
	return templ.Attributes{
		"id":               idMenos(c.Atividade.ID) + "-botao",
		"hx-post":          URLCheckin(c.Atividade.ID),
		"hx-target":        "#" + idCorpo(c.Atividade.ID),
		"hx-swap":          "outerHTML",
		"hx-sync":          "this:drop",
		"hx-disabled-elt":  "this",
		"aria-label":       c.rotuloRemover(domain.PassoMenos),
		"aria-describedby": c.descricaoAcoes(),
	}
}

// descricaoAcoes é o aria-describedby dos botões do card: o progresso e a
// linha de detalhe (ex.: "Hoje: 3 de 10 vezes" no X por semana).
func (c cardHoje) descricaoAcoes() string {
	return idProgresso(c.Atividade.ID) + " " + idDetalhe(c.Atividade.ID)
}

// atributosCampoCard: o campo livre do card (Quantidade sem valores
// rápidos). Em erro, a resposta troca só este formulário.
func (c cardHoje) atributosCampoCard() templ.Attributes {
	return templ.Attributes{
		"hx-post":   URLCheckin(c.Atividade.ID),
		"hx-target": "#" + idCorpo(c.Atividade.ID),
		"hx-swap":   "outerHTML",
		"hx-sync":   "this:drop",
	}
}

// atributosFolha: os formulários da folha trocam o corpo do card na Hoje; o
// app.js fecha a folha depois de um 2xx. Chips e campo livre sincronizam na
// folha inteira: um segundo envio em voo (de qualquer formulário) é
// descartado, nunca somado em paralelo.
func (c cardHoje) atributosFolha() templ.Attributes {
	return templ.Attributes{
		"hx-post":   URLCheckin(c.Atividade.ID),
		"hx-target": "#" + idCorpo(c.Atividade.ID),
		"hx-swap":   "outerHTML",
		"hx-sync":   "#" + IDFolhaConteudo + ":drop",
	}
}

// OpValor é o estado de um campo livre de valor com erro: o texto digitado
// e a mensagem. Voltar é a página de onde a folha sem JS foi aberta (vazio =
// a Hoje), já validada pelo handler: o ✕ e o 303 do check-in levam a ela.
type OpValor struct {
	Digitado string
	Erro     string
	Voltar   string
}

// urlRegistrar é o [⋯] do card: a folha do dia exibido, levando o voltar
// (sem JS, a página da folha volta para onde estava).
func (c cardHoje) urlRegistrar() string {
	u := URLRegistrar(c.Atividade.ID, c.Dia)
	if c.Voltar != "" {
		u += "&voltar=" + url.QueryEscape(c.Voltar)
	}
	return u
}

// destinoFechar é o ✕ da folha como página: o voltar (página da
// atividade), ou a Hoje do dia exibido.
func (c cardHoje) destinoFechar() string {
	if c.Voltar != "" {
		return c.Voltar
	}
	return c.urlHoje()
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

// atributosChipFolha: cada chip é um submit com o próprio valor (o htmx 2
// envia o botão que submeteu); o 1º recebe o foco ao abrir a folha.
func atributosChipFolha(v domain.Centesimos, foco bool) templ.Attributes {
	attrs := templ.Attributes{"name": "valor", "value": v.Entrada()}
	if foco {
		attrs["autofocus"] = true
	}
	return attrs
}

// OpHoje é o que a Hoje mostra além das seções (RF-07).
type OpHoje struct {
	// Aviso é a confirmação de um check-in sem JS (303 com ?aviso=): fixa no
	// topo, sem Desfazer e sem celebração.
	Aviso string
	// Arquivadas é quantas atividades arquivadas o usuário tem; só é lida
	// com a Hoje vazia (> 0: "Nenhuma atividade ativa", senão o primeiro uso).
	Arquivadas int
	// Dica: o usuário ainda não tem nenhum check-in (dica inline).
	Dica bool
	// Modelos são os modelos prontos do primeiro uso (vêm dos handlers).
	Modelos []AtalhoModelo
}

// IDDicaHoje é o id da dica inline. EventoLimparDica (HX-Trigger da
// resposta do 1º check-in) faz o app.js removê-la, se estiver na página.
const (
	IDDicaHoje       = "dica-hoje"
	EventoLimparDica = "limpar-dica"
)

// comDataHoje marca a página com a data de hoje (<body data-hoje>).
func comDataHoje(p Pagina, hoje domain.Data) Pagina {
	p.DataHoje = hoje.String()
	return p
}

// saudacao: "Olá, Ana!" com o primeiro nome; sem nome (ou só espaços de
// qualquer tipo) e no modo sem autenticação (o usuário local se chama
// "Você"), "Olá!".
func saudacao(p Pagina) string {
	if p.Usuario == nil || !p.PodeSair {
		return "Olá!"
	}
	partes := strings.Fields(p.Usuario.Nome)
	if len(partes) == 0 {
		return "Olá!"
	}
	return "Olá, " + partes[0] + "!"
}

// textoSoArquivadas explica o estado "só arquivadas".
func textoSoArquivadas(n int) string {
	if n == 1 {
		return "Sua única atividade está arquivada. Desarquive para voltar a registrar, ou crie outra."
	}
	return fmt.Sprintf("Suas %d atividades estão arquivadas. Desarquive uma para voltar a registrar, ou crie outra.", n)
}

// textoDica é a dica inline (RF-07). Fala do círculo quando a primeira
// atividade visível é Sim/não; de Quantidade sem valores rápidos, do campo e
// do [Adicionar]; nas outras, do botão de valor. As de valor lembram do
// Desfazer.
func textoDica(h domain.Hoje) string {
	cards := h.ParaHoje
	if len(cards) == 0 {
		cards = h.ForaDeHoje
	}
	if len(cards) == 0 || cards[0].Atividade.Tipo == domain.TipoSimNao {
		return "Toque no círculo para marcar. Tocou sem querer? Toque de novo."
	}
	if cards[0].Atividade.Passo() == 0 {
		return "Digite o valor no card e toque em Adicionar. Registrou errado? Toque em Desfazer no aviso."
	}
	return "Toque no valor do card para registrar. Registrou errado? Toque em Desfazer no aviso."
}
