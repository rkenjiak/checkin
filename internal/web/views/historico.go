package views

import (
	"fmt"
	"time"

	"github.com/a-h/templ"

	"checkin/internal/domain"
)

// Página da atividade com o calendário mensal (RF-11, docs/UX.md §3.4).

// IDCalendario é o id do corpo do calendário (tabela e legenda): o ‹ mês ›
// com htmx troca só ele (HX-Target), com o título e as setas por OOB, e o
// check-in feito na página o recarrega (EventoCheckinGravado), com os
// números por OOB. O título do mês (idTituloMes, aria-live) e a <section>
// ficam no DOM: só o texto do título muda, e o leitor de tela o anuncia.
const (
	IDCalendario  = "calendario-corpo"
	idTituloMes   = "calendario-mes"
	idNavAnterior = "nav-mes-anterior"
	idNavProximo  = "nav-mes-proximo"
	idNumeros     = "numeros-atividade"
	// Seletor de mês (#142): o <details>, o <summary> (o título; recebe o
	// foco quando o seletor fecha ou a seta usada some), o painel (‹ ano › e
	// os meses; IDPainelMes é o HX-Target do ‹ ano ›) e o "Ir para".
	idSeletorMes         = "seletor-mes"
	idAbrirSeletor       = "abrir-seletor-mes"
	IDPainelMes          = "seletor-mes-painel"
	idIrMesAtual         = "ir-mes-atual"
	idBlocoHoje          = "hoje-atividade"
	EventoCheckinGravado = "checkin-gravado"
)

// OpAtividade é o que a página da atividade mostra.
type OpAtividade struct {
	Atividade  domain.Atividade
	Anteriores []domain.VersaoMeta // versões anteriores da meta, da mais antiga à mais recente
	Historico  domain.Historico
	Hoje       domain.Data
	// AnoSeletor: o seletor de mês abre neste ano (?seletor=AAAA, o ‹ ano ›
	// sem JS); 0, fechado no ano do mês exibido.
	AnoSeletor int
}

// URLMes é a página da atividade no mês de mes.
func URLMes(id int64, mes domain.Data) string {
	return fmt.Sprintf("%s?mes=%04d-%02d", urlAtividade(id), mes.Ano(), int(mes.Mes()))
}

// URLDia é o editor do dia (CI-23).
func URLDia(id int64, d domain.Data) string { return urlAtividade(id) + "/dias/" + d.String() }

// nomeMes: "dezembro 2026".
func nomeMes(mes domain.Data) string { return fmt.Sprintf("%s %d", nomesMes[mes.Mes()-1], mes.Ano()) }

// dataDaMeta: "02/11", ou "02/11/2025" fora do ano de hoje.
func dataDaMeta(d, hoje domain.Data) string {
	if d.Ano() == hoje.Ano() {
		return diaCurto(d)
	}
	return d.FormatarBR()
}

func (o OpAtividade) card() cardHoje {
	c := novoCardHoje(o.Historico.Hoje, o.Hoje, o.Hoje)
	c.Voltar = URLAtividade(o.Atividade.ID)
	return c
}

func (o OpAtividade) semMeta() bool { return o.Atividade.ModoMeta == domain.MetaSemMeta }

// textoMeta: "Meta: 2.000 ml por dia desde 02/11" (sem "desde" quando não se
// sabe; em Sem meta, "Sem meta desde …").
func (o OpAtividade) textoMeta() string {
	a := o.Atividade
	s := "Meta: " + a.DescricaoMeta()
	if a.ModoMeta == domain.MetaSemMeta {
		s = "Sem meta"
	}
	if !a.MetaDesde.Zero() {
		s += " desde " + dataDaMeta(a.MetaDesde, o.Hoje)
	}
	return s
}

// metasAnteriores: "até 01/11: 3x por semana", da mais recente à mais antiga.
func (o OpAtividade) metasAnteriores() []string {
	out := make([]string, 0, len(o.Anteriores))
	for i := len(o.Anteriores) - 1; i >= 0; i-- {
		v := o.Anteriores[i]
		out = append(out, "até "+dataDaMeta(v.Ate.SomarDias(-1), o.Hoje)+": "+o.Atividade.DescricaoDe(v.Meta))
	}
	return out
}

// unidadeSequencia: "dias", "semanas", "seguidos" (como o selo do card).
func unidadeSequencia(modo domain.ModoMeta, n int) string {
	um, varios := "dia", "dias"
	switch modo {
	case domain.MetaSemanal:
		um, varios = "semana", "semanas"
	case domain.MetaDiasFixos:
		um, varios = "seguido", "seguidos"
	}
	if n == 1 {
		return um
	}
	return varios
}

// numeroAtividade é um dos números da página (RF-11).
type numeroAtividade struct {
	Valor   int
	Prefixo string // só para leitores de tela ("Sequência em")
	Rotulo  string
	Chama   bool // ícone de sequência
	Coroa   bool // a sequência é o recorde
}

// numeros: Sequência, Recorde e Cumpridos no mês; em Sem meta (sem
// sequência nem recorde, RN-21), só Dias no mês, que já é o mesmo que os
// cumpridos.
func (o OpAtividade) numeros() []numeroAtividade {
	h := o.Historico
	if o.semMeta() {
		return []numeroAtividade{{Valor: h.DiasNoMes, Rotulo: plural(h.DiasNoMes, "dia neste mês", "dias neste mês")}}
	}
	s := h.Hoje.Sequencia
	return []numeroAtividade{
		{Valor: s.Atual, Prefixo: "Sequência em", Rotulo: unidadeSequencia(s.Modo, s.Atual), Chama: true, Coroa: s.NoRecorde()},
		{Valor: s.Recorde, Rotulo: "recorde"},
		{Valor: h.CumpridosNoMes, Rotulo: plural(h.CumpridosNoMes, "cumprido neste mês", "cumpridos neste mês")},
	}
}

func plural(n int, um, varios string) string {
	if n == 1 {
		return um
	}
	return varios
}

// colunasSemana: segunda a domingo (RN-02).
var colunasSemana = [7]time.Weekday{
	time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday,
}

// celula é um dia do calendário com o que a view precisa.
type celula struct {
	domain.DiaCalendario
	Atividade domain.Atividade
	Link      bool // dia até hoje numa atividade ativa: abre o editor do dia
}

func (o OpAtividade) celula(d domain.DiaCalendario) celula {
	return celula{
		DiaCalendario: d,
		Atividade:     o.Atividade,
		Link:          d.Estado != domain.DiaFuturo && !o.Atividade.Arquivada(),
	}
}

// estado é o data-estado: neutro e pendente têm a mesma forma (só o número).
func (c celula) estado() string {
	switch c.Estado {
	case domain.DiaNeutro, domain.DiaPendente:
		return "nao-programado"
	}
	return c.Estado.String()
}

// textoEstado é o estado por extenso do rótulo acessível.
func (c celula) textoEstado() string {
	switch c.Estado {
	case domain.DiaFeito:
		return "feito"
	case domain.DiaParcial:
		return "parcial"
	case domain.DiaNaoCumprido:
		return "não cumprido"
	case domain.DiaExtra:
		return "extra"
	case domain.DiaPendente:
		return "pendente"
	case domain.DiaFuturo:
		return "futuro"
	}
	if c.Meta.Modo == domain.MetaDiasFixos && !c.Meta.DiasSemana.Tem(c.Data.DiaSemana()) {
		return "não programado"
	}
	return "sem registro"
}

// quanto é o total do dia no rótulo: "1.250 de 2.000 ml" (com alvo), "3
// copos" (Sem meta); nada em Sim/não ou sem registro e sem alvo.
func (c celula) quanto() string {
	a := c.Atividade
	if a.Tipo == domain.TipoSimNao {
		return ""
	}
	unidade := a.UnidadeExibida()
	switch {
	case c.Estado == domain.DiaNeutro && c.Valor == 0:
		return ""
	case c.Estado == domain.DiaExtra:
		// Dia não exigido: o alvo não se aplica.
		return c.Valor.ComUnidade(unidade)
	}
	if c.Meta.AlvoDia > 0 && c.Meta.Modo != domain.MetaSemMeta {
		return c.Valor.String() + " de " + c.Meta.AlvoDia.ComUnidade(unidade)
	}
	if c.Valor > 0 {
		return c.Valor.ComUnidade(unidade)
	}
	return ""
}

// rotulo: "10 de dezembro, quarta-feira: parcial, 1.250 de 2.000 ml"; hoje
// começa com "Hoje, ".
func (c celula) rotulo() string {
	d := c.Data
	s := fmt.Sprintf("%d de %s, %s: %s", d.Dia(), nomesMes[d.Mes()-1], domain.NomeDia(d.DiaSemana()), c.textoEstado())
	if q := c.quanto(); q != "" && c.Estado != domain.DiaFuturo {
		s += ", " + q
	}
	if c.Hoje {
		s = "Hoje, " + s
	}
	return s
}

// total é o valor mostrado na célula de 64 px do PC ("1.250"): só Contagem e
// Quantidade com registro.
func (c celula) total() string {
	if c.Atividade.Tipo == domain.TipoSimNao || c.Valor == 0 {
		return ""
	}
	return c.Valor.String()
}

func (c celula) atributos() templ.Attributes {
	attrs := templ.Attributes{"data-estado": c.estado()}
	if c.Hoje {
		attrs["aria-current"] = "date"
	}
	if c.Link {
		attrs["aria-label"] = c.rotulo()
		attrs["id"] = idDia(c.Data)
		for k, v := range AlvoFolha(URLDia(c.Atividade.ID, c.Data)) {
			attrs[k] = v
		}
	}
	return attrs
}

// itemLegenda é um estado da legenda, com o mesmo ícone da célula.
type itemLegenda struct {
	Estado string
	Texto  string
	Hoje   bool
}

// legenda: os estados que o mês exibido pode ter, pelos modos e o tipo da
// atividade (parcial só em Contagem e Quantidade; não cumprido em Diária e
// Dias fixos; extra em Dias fixos), a semana cumprida e hoje.
func (o OpAtividade) legenda() (itens []itemLegenda, semana bool) {
	modos := map[domain.ModoMeta]bool{}
	temHoje := false
	for _, s := range o.Historico.Calendario.Semanas {
		for _, d := range s.Dias {
			if !d.Vazio() {
				modos[d.Meta.Modo] = true
				temHoje = temHoje || d.Hoje
			}
		}
	}
	exige := modos[domain.MetaDiaria] || modos[domain.MetaDiasFixos]
	itens = append(itens, itemLegenda{Estado: "feito", Texto: "feito"})
	if o.Atividade.Tipo != domain.TipoSimNao && (exige || modos[domain.MetaSemanal]) {
		itens = append(itens, itemLegenda{Estado: "parcial", Texto: "parcial"})
	}
	if exige {
		itens = append(itens, itemLegenda{Estado: "nao-cumprido", Texto: "não cumprido"})
	}
	if modos[domain.MetaDiasFixos] {
		itens = append(itens, itemLegenda{Estado: "extra", Texto: "extra"})
	}
	if temHoje {
		itens = append(itens, itemLegenda{Estado: "nao-programado", Texto: "hoje", Hoje: true})
	}
	return itens, o.Historico.Calendario.ColunaSemana
}

// atributosMes: ‹ mês ›, os meses do seletor e o "Ir para" trocam só o
// calendário (htmx) e põem o mês na URL (uma entrada no histórico);
// sem JS, o link carrega a página do mês.
func atributosMes(id int64, mes domain.Data, idLink string) templ.Attributes {
	u := URLMes(id, mes)
	attrs := templ.Attributes{
		"hx-get":      u,
		"hx-target":   "#" + IDCalendario,
		"hx-swap":     "outerHTML",
		"hx-push-url": "true",
		// O app.js leva o foco ao título se esta seta sumir (limite).
		"data-nav-mes": "",
	}
	if idLink != "" {
		attrs["id"] = idLink
	}
	return attrs
}

// anoMinimo: o calendário vai de 2000-01 (domain.DataMinimaCheckin) ao mês
// de hoje.
var anoMinimo = domain.DataMinimaCheckin.Ano()

// anoSeletor é o ano que o painel do seletor mostra.
func (o OpAtividade) anoSeletor() int {
	if o.AnoSeletor != 0 {
		return o.AnoSeletor
	}
	return o.Historico.Calendario.Mes.Ano()
}

// urlSeletor: a página no mês exibido com o seletor aberto no ano.
func (o OpAtividade) urlSeletor(ano int) string {
	return fmt.Sprintf("%s&seletor=%04d", URLMes(o.Atividade.ID, o.Historico.Calendario.Mes), ano)
}

// atributosAno: o ‹ ano › troca só o painel, sem entrar no histórico.
func (o OpAtividade) atributosAno(ano int, idLink string) templ.Attributes {
	return templ.Attributes{
		"id":        idLink,
		"hx-get":    o.urlSeletor(ano),
		"hx-target": "#" + IDPainelMes,
		"hx-swap":   "innerHTML",
		// O app.js devolve o foco a este id (ou ao ano, se ele some).
		"data-nav-ano": "",
	}
}

// mesSeletor é um mês do painel do seletor.
type mesSeletor struct {
	Mes     domain.Data
	Link    bool // até o mês de hoje (o ano começa em 2000: nada antes de 2000-01)
	Exibido bool
	Atual   bool
}

// mesesSeletor: os 12 meses do ano do painel.
func (o OpAtividade) mesesSeletor() []mesSeletor {
	ano := o.anoSeletor()
	atual := domain.InicioMes(o.Hoje)
	out := make([]mesSeletor, 0, 12)
	for m := time.January; m <= time.December; m++ {
		mes := domain.NovaData(ano, m, 1)
		out = append(out, mesSeletor{
			Mes:     mes,
			Link:    !mes.Depois(atual) && !mes.Antes(domain.DataMinimaCheckin),
			Exibido: mes == o.Historico.Calendario.Mes,
			Atual:   mes == atual,
		})
	}
	return out
}

// curto: "dez".
func (m mesSeletor) curto() string { return nomesMes[m.Mes.Mes()-1][:3] }

// rotulo: "dezembro 2026", com ", mês exibido" e ", mês atual"; futuro diz
// "indisponível".
func (m mesSeletor) rotulo() string {
	s := nomeMes(m.Mes)
	if m.Exibido {
		s += ", mês exibido"
	}
	if m.Atual {
		s += ", mês atual"
	}
	if !m.Link {
		s += ", indisponível"
	}
	return s
}

// atributos: como o ‹ mês ›; o mês exibido não troca nada nem entra no
// histórico: com JS, só fecha o seletor (data-fechar-seletor); sem JS, é
// um link comum.
func (m mesSeletor) atributos(id int64) templ.Attributes {
	attrs := templ.Attributes{"aria-current": "true", "data-fechar-seletor": ""}
	if !m.Exibido {
		attrs = atributosMes(id, m.Mes, "")
	}
	if m.Atual {
		attrs["data-atual"] = ""
	}
	return attrs
}

// textoIrMesAtual: "Ir para dezembro"; "Ir para dezembro de 2026" se o mês
// exibido é de outro ano (senão "dezembro" seria o do ano exibido); vazio
// no mês atual.
func (o OpAtividade) textoIrMesAtual() string {
	atual := domain.InicioMes(o.Hoje)
	exibido := o.Historico.Calendario.Mes
	if exibido == atual {
		return ""
	}
	s := "Ir para " + nomesMes[atual.Mes()-1]
	if exibido.Ano() != atual.Ano() {
		s += fmt.Sprintf(" de %d", atual.Ano())
	}
	return s
}

// atributosCalendario: um check-in feito na página (bloco Hoje ou Desfazer)
// recarrega o calendário do mês exibido e os números (OOB).
func (o OpAtividade) atributosCalendario() templ.Attributes {
	return templ.Attributes{
		"hx-get":     URLMes(o.Atividade.ID, o.Historico.Calendario.Mes),
		"hx-trigger": EventoCheckinGravado + " from:body",
		"hx-target":  "this",
		"hx-swap":    "outerHTML",
	}
}

// diaSemanaCurto: a letra do cabeçalho (S T Q Q S S D) e o nome por extenso.
func diaSemanaCurto(d time.Weekday) (letra, nome string) {
	return domain.LetraDia(d), domain.NomeDia(d)
}
