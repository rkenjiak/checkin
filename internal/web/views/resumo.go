package views

import (
	"fmt"

	"checkin/internal/app"
	"checkin/internal/domain"
)

// Resumo da semana (#144, docs/UX.md §3.7.1): uma linha de texto por
// atividade, sem porcentagem, nota, gráfico nem vermelho (P2, P4).

// URLResumo é o resumo da semana atual; URLResumoSemana, o de uma semana
// (?semana=AAAA-MM-DD, a segunda; o servidor aceita qualquer dia dela).
const URLResumo = "/atividades/resumo"

func URLResumoSemana(seg domain.Data) string { return URLResumo + "?semana=" + seg.String() }

// OpResumo é o que a página do resumo mostra.
type OpResumo struct {
	Resumo app.ResumoSemana
	Hoje   domain.Data
	// TemArquivadas: a pessoa tem atividades arquivadas (sem nenhuma na
	// semana, a mensagem é a de semana vazia, não a de quem não tem nada).
	TemArquivadas bool
}

func (o OpResumo) domingo() domain.Data { return o.Resumo.Segunda.SomarDias(6) }

// EmAndamento: a semana exibida é a atual.
func (o OpResumo) emAndamento() bool { return !o.domingo().Antes(o.Hoje) }

// anterior e proximo são os links das setas; "" = sem link (não há
// "próxima" além da semana atual nem "anterior" antes de 2000).
func (o OpResumo) anterior() string {
	dom := o.Resumo.Segunda.SomarDias(-1)
	if dom.Antes(domain.DataMinimaCheckin) {
		return ""
	}
	seg := domain.InicioSemana(dom)
	if seg.Antes(domain.DataMinimaCheckin) {
		return URLResumo + "?semana=" + domain.DataMinimaCheckin.String()
	}
	return URLResumoSemana(seg)
}

func (o OpResumo) proximo() string {
	seg := o.Resumo.Segunda.SomarDias(7)
	if seg.Depois(o.Hoje) {
		return ""
	}
	if seg == domain.InicioSemana(o.Hoje) {
		return URLResumo
	}
	return URLResumoSemana(seg)
}

// tituloSemana: "14 a 20 de dezembro", "30 de novembro a 6 de dezembro",
// "28 de dezembro de 2026 a 3 de janeiro de 2027"; fora do ano de hoje,
// com o ano no fim.
func tituloSemana(seg, hoje domain.Data) string {
	dom := seg.SomarDias(6)
	mesDom := nomesMes[dom.Mes()-1]
	switch {
	case seg.Ano() != dom.Ano():
		return fmt.Sprintf("%d de %s de %d a %d de %s de %d", seg.Dia(), nomesMes[seg.Mes()-1], seg.Ano(), dom.Dia(), mesDom, dom.Ano())
	case seg.Mes() != dom.Mes():
		s := fmt.Sprintf("%d de %s a %d de %s", seg.Dia(), nomesMes[seg.Mes()-1], dom.Dia(), mesDom)
		return comAno(s, dom, hoje)
	}
	return comAno(fmt.Sprintf("%d a %d de %s", seg.Dia(), dom.Dia(), mesDom), dom, hoje)
}

func comAno(s string, d, hoje domain.Data) string {
	if d.Ano() != hoje.Ano() {
		return fmt.Sprintf("%s de %d", s, d.Ano())
	}
	return s
}

// urlAtividadeNaSemana leva ao calendário da atividade no mês do último dia
// contado da semana (domingo, ou hoje na semana atual).
func (o OpResumo) urlAtividadeNaSemana(a domain.Atividade) string {
	ref := o.domingo()
	if o.Hoje.Antes(ref) {
		return URLAtividade(a.ID)
	}
	return URLMes(a.ID, ref)
}

// contagem: "1 dia", "3 dias".
func contagem(n int, um, varios string) string { return fmt.Sprintf("%d %s", n, plural(n, um, varios)) }

// textoSemana é a linha da atividade na semana, por modo da meta da época:
//
//   - Diária: "5 de 7 dias"; na semana atual, "2 de 3 dias até agora";
//   - Dias fixos: "2 de 3 dias programados", e "· 1 extra";
//   - X por semana: "3 de 3 na semana ✓" (atual: "nesta semana");
//   - Sem meta: "4 dias com registro" (atual: "… até agora").
//
// Sem nenhum dia exigido mas com registro (ex.: semana de X por semana que
// virou Diária no domingo), os dias com registro, como em Sem meta.
//
// Em Contagem e Quantidade, "· 12.450 ml", o total na unidade cadastrada.
// Antes do início (RN-19) ou sem nada a contar: textos neutros.
func textoSemana(a domain.Atividade, s domain.ResumoSemana) string {
	agora := ""
	if s.EmAndamento {
		agora = " até agora"
	}
	var t string
	switch {
	case !s.Iniciada && s.DiasComRegistro == 0:
		t = "Sem registros na semana"
		if s.EmAndamento {
			t = "Sem registros nesta semana"
		}
	case s.Meta.Modo == domain.MetaSemMeta:
		t = contagem(s.Feitos, "dia com registro", "dias com registro") + agora
	case s.Meta.Modo == domain.MetaSemanal:
		t = fmt.Sprintf("%d de %d na semana", s.Feitos, s.Exigidos)
		if s.EmAndamento {
			t = fmt.Sprintf("%d de %d nesta semana", s.Feitos, s.Exigidos)
		}
	case s.Exigidos == 0 && s.DiasComRegistro > 0:
		t = contagem(s.DiasComRegistro, "dia com registro", "dias com registro") + agora
	case s.Exigidos == 0:
		t = "Nenhum dia contado ainda"
		if !s.EmAndamento {
			t = "Nenhum dia exigido na semana"
		}
	case s.Meta.Modo == domain.MetaDiasFixos:
		t = fmt.Sprintf("%d de %s", s.Feitos, contagem(s.Exigidos, "dia programado", "dias programados")) + agora
	default:
		t = fmt.Sprintf("%d de %s", s.Feitos, contagem(s.Exigidos, "dia", "dias")) + agora
	}
	if s.Cumprida {
		t += " ✓"
	}
	// Sem dia exigido, os dias com registro já incluem os extras.
	if s.Extras > 0 && s.Exigidos > 0 {
		t += " · " + contagem(s.Extras, "extra", "extras")
	}
	if a.Tipo != domain.TipoSimNao && s.Total > 0 {
		t += " · " + s.Total.ComUnidade(a.UnidadeExibida())
	}
	return t
}

// textoMes é a linha do mês exibido na página da atividade (Contagem e
// Quantidade): "38,5 km no mês · média de 4,3 km em 9 dias"; com 1 dia,
// só o total. Sem registros no mês (ou Sim/não), "".
func (o OpAtividade) textoMes() string {
	a, m := o.Atividade, o.Historico.Mes
	if a.Tipo == domain.TipoSimNao || m.Dias == 0 {
		return ""
	}
	u := a.UnidadeExibida()
	s := m.Total.ComUnidade(u) + " no mês"
	if media, ok := m.Media(); ok {
		s += fmt.Sprintf(" · média de %s em %d dias", media.ComUnidade(u), m.Dias)
	}
	return s
}
