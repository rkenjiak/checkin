package views

import (
	"fmt"

	"checkin/internal/domain"
)

// Últimas semanas da atividade (#147, docs/UX.md §3.4): a linha de acesso
// na página da atividade e a página /atividades/{id}/semanas. Só números
// comparáveis: nenhum texto afirma melhora, piora ou estabilidade, sem
// porcentagem nem vermelho (P2, P4, #146).

const (
	// idAcessoSemanas é o contêiner da linha de acesso: existe sempre,
	// vazio quando não há o que mostrar, para o OOB do editor de dia.
	idAcessoSemanas = "acesso-semanas"
	// VoltarSemanas: o [Desarquivar] da página /semanas volta para ela.
	VoltarSemanas = "semanas"
)

// URLSemanas é a página Últimas semanas da atividade.
func URLSemanas(id int64) string { return urlAtividade(id) + "/semanas" }

func (o OpAtividade) semanas() domain.UltimasSemanas { return o.Historico.Semanas }

// tituloSemanas: "Últimas 8 semanas" (o número real); começando ou
// parada, "Últimas semanas".
func (o OpAtividade) tituloSemanas() string {
	u := o.semanas()
	if !u.ComDados() {
		return "Últimas semanas"
	}
	return fmt.Sprintf("Últimas %d semanas", len(u.Semanas))
}

// textoRegularidade: "Meta cumprida em 38 de 56 dias" (Diária), "… dias
// programados" (Dias fixos), "… semanas" (X por semana). Com o modo trocado
// no período, ela cobre menos semanas que o título e diz quantas: "… de 35
// dias (últimas 5 semanas)"; X por semana já diz. "" sem
// regularidade (Sem meta, modo trocado há menos de 4 semanas).
func (o OpAtividade) textoRegularidade() string {
	g := o.semanas().Regularidade
	if g == nil {
		return ""
	}
	unidade := plural(g.Exigidos, "dia", "dias")
	switch g.Modo {
	case domain.MetaDiasFixos:
		unidade = plural(g.Exigidos, "dia programado", "dias programados")
	case domain.MetaSemanal:
		unidade = plural(g.Exigidos, "semana", "semanas")
	}
	t := fmt.Sprintf("Meta cumprida em %d de %d %s", g.Feitos, g.Exigidos, unidade)
	if g.Modo != domain.MetaSemanal && g.Semanas < len(o.semanas().Semanas) {
		t += fmt.Sprintf(" (últimas %d semanas)", g.Semanas)
	}
	return t
}

// textoDias: "24 dias" / "1 dia".
func textoDias(n int) string { return fmt.Sprintf("%d %s", n, plural(n, "dia", "dias")) }

// segundaLinhaAcesso: a regularidade ou, sem ela, "24 dias nas últimas 4
// semanas" (as mesmas palavras do bloco da página).
func (o OpAtividade) segundaLinhaAcesso() string {
	if t := o.textoRegularidade(); t != "" {
		return t
	}
	return textoDias(o.semanas().Recente.Dias) + " nas últimas 4 semanas"
}

// mostrarParada: só a frase, sem link; arquivada e parada, nada.
func (o OpAtividade) mostrarParada() bool {
	return o.semanas().Parada() && !o.Atividade.Arquivada()
}

// partesBloco: "24 dias", "44.400 ml", "média 1.850 ml"; Sim/não, só os
// dias; a média a partir de 2 dias.
func (o OpAtividade) partesBloco(b domain.BlocoSemanas) []string {
	partes := []string{textoDias(b.Dias)}
	a := o.Atividade
	if a.Tipo == domain.TipoSimNao || b.Dias == 0 {
		return partes
	}
	u := a.UnidadeExibida()
	partes = append(partes, b.Total.ComUnidade(u))
	if m, ok := b.Media(); ok {
		partes = append(partes, "média "+m.ComUnidade(u))
	}
	return partes
}

// rotuloSemana é o que o leitor de tela ouve em cada barra: "14 a 20 de
// dezembro: 7 dias com registro", "30 de novembro a 6 de dezembro: 1 dia
// com registro", com o ano dos dois lados na virada de ano.
func rotuloSemana(s domain.SemanaRegistros) string {
	ini, fim := s.Segunda, s.Domingo()
	var periodo string
	switch {
	case ini.Ano() != fim.Ano():
		periodo = fmt.Sprintf("%d de %s de %d a %d de %s de %d", ini.Dia(), nomesMes[ini.Mes()-1], ini.Ano(), fim.Dia(), nomesMes[fim.Mes()-1], fim.Ano())
	case ini.Mes() != fim.Mes():
		periodo = fmt.Sprintf("%d de %s a %d de %s", ini.Dia(), nomesMes[ini.Mes()-1], fim.Dia(), nomesMes[fim.Mes()-1])
	default:
		periodo = fmt.Sprintf("%d a %d de %s", ini.Dia(), fim.Dia(), nomesMes[fim.Mes()-1])
	}
	return periodo + ": " + textoDias(s.Dias) + " com registro"
}

// datasPontas: "26 out" e "20 dez", o primeiro dia da primeira semana e o
// último da última; com o ano quando as pontas são de anos diferentes.
func (o OpAtividade) datasPontas() (string, string) {
	u := o.semanas().Semanas
	ini, fim := u[0].Segunda, u[len(u)-1].Domingo()
	curta := func(d domain.Data) string {
		s := fmt.Sprintf("%d %s", d.Dia(), nomesMes[d.Mes()-1][:3])
		if ini.Ano() != fim.Ano() {
			s += fmt.Sprintf(" %d", d.Ano())
		}
		return s
	}
	return curta(ini), curta(fim)
}

// TituloPaginaSemanas é o <title>: "Últimas 8 semanas · Beber água" (o
// layout acrescenta "· CheckIn").
func TituloPaginaSemanas(o OpAtividade) string {
	return o.tituloSemanas() + " · " + o.Atividade.Nome
}
