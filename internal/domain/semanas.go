package domain

// Últimas semanas da atividade (#147): a regularidade, os dias com registro
// por semana e os dois blocos de 4 semanas. Funções puras sobre o histórico
// que a página da atividade já lê (nenhuma consulta a mais): quem chama passa
// hoje (RN-01) e a meta da época (MetaDaEpoca, RN-14). Só números
// comparáveis, sem veredito, porcentagem nem tendência (P2, P4, #146).
//
// Duas janelas, que não se misturam:
//
//   - a da regularidade começa no início da avaliação (RN-19: recomeça na
//     troca de modo, como a sequência), mas nunca antes do primeiro registro;
//   - a das barras e dos blocos começa no primeiro dia com registro: trocar
//     a meta ou o modo não as reinicia.
//
// As duas contam só semanas completas, de segunda a domingo (RN-02), a
// partir da primeira segunda-feira igual ou posterior ao início; a semana de
// hoje nunca entra. Semanas vazias contam, como no calendário.

const (
	// MaxSemanas é o número de barras (e de semanas da regularidade).
	MaxSemanas = 8
	// SemanasBloco é o tamanho de cada bloco ("Últimas 4 semanas") e o
	// mínimo de semanas para mostrar qualquer coisa.
	SemanasBloco = 4
)

// SemanaRegistros é uma barra: a semana que começa na segunda Segunda e os
// dias dela com registro (0 a 7).
type SemanaRegistros struct {
	Segunda Data
	Dias    int
}

// Domingo é o último dia da semana.
func (s SemanaRegistros) Domingo() Data { return s.Segunda.SomarDias(6) }

// BlocoSemanas é um bloco de 4 semanas: os dias com registro e o total, na
// unidade cadastrada (RF-09).
type BlocoSemanas struct {
	Dias  int
	Total Centesimos
}

// Media é total ÷ dias com registro, a partir de 2 dias (como ResumoMes).
func (b BlocoSemanas) Media() (Centesimos, bool) {
	return ResumoMes{Total: b.Total, Dias: b.Dias}.Media()
}

// Regularidade é a meta cumprida nas últimas semanas da janela RN-19, com a
// meta da época: Diária e Dias fixos contam dias (cumpridos de exigidos);
// X por semana, semanas.
type Regularidade struct {
	Modo             ModoMeta
	Semanas          int // semanas avaliadas (4 a 8)
	Feitos, Exigidos int
}

// UltimasSemanas é o que a linha de acesso e a página /semanas mostram.
type UltimasSemanas struct {
	// Semanas são as barras, da mais antiga à mais recente: as últimas até 8
	// semanas completas desde o primeiro registro. Menos de 4: começando
	// (Disponivel false), nada é mostrado.
	Semanas []SemanaRegistros
	// Recente: as últimas 4 semanas. Anterior: as 4 antes delas, só com 8
	// semanas e registro nos dois blocos (TemAnterior).
	Recente, Anterior BlocoSemanas
	TemAnterior       bool
	// Regularidade: nil em Sem meta ou com menos de 4 semanas desde o início
	// da avaliação (modo trocado há pouco).
	Regularidade *Regularidade
}

// Disponivel: há pelo menos 4 semanas completas desde o primeiro registro.
func (u UltimasSemanas) Disponivel() bool { return len(u.Semanas) >= SemanasBloco }

// Parada: disponível, mas sem registro nas últimas 4 semanas. Só a frase.
func (u UltimasSemanas) Parada() bool { return u.Disponivel() && u.Recente.Dias == 0 }

// ComDados: há barras e blocos para mostrar (nem começando nem parada).
func (u UltimasSemanas) ComDados() bool { return u.Disponivel() && !u.Parada() }

// janelaSemanas é a primeira segunda-feira igual ou posterior a inicio e o
// número de semanas completas dela até o domingo antes da semana de hoje,
// limitado a MaxSemanas (as mais recentes). inicio zero: nenhuma.
func janelaSemanas(inicio, hoje Data) (primeira Data, n int) {
	if inicio.Zero() {
		return Data{}, 0
	}
	seg := InicioSemana(inicio)
	if seg.Antes(inicio) {
		seg = seg.SomarDias(7)
	}
	atual := InicioSemana(hoje)
	for d := atual.SomarDias(-7); n < MaxSemanas && !d.Antes(seg); d = d.SomarDias(-7) {
		n++
	}
	return atual.SomarDias(-7 * n), n
}

// MontarUltimasSemanas calcula as últimas semanas da atividade a com todo o
// histórico de registros (r) e a meta da época (metaEm).
func MontarUltimasSemanas(a Atividade, metaEm MetaNoDia, r Registros, hoje Data) UltimasSemanas {
	var u UltimasSemanas
	primeiroRegistro := InicioAvaliacao(Data{}, r)
	primeira, n := janelaSemanas(primeiroRegistro, hoje)
	if n < SemanasBloco {
		return u
	}
	u.Semanas = make([]SemanaRegistros, n)
	blocos := [2]BlocoSemanas{} // 0: recente, 1: anterior
	for i := range n {
		s := SemanaRegistros{Segunda: primeira.SomarDias(7 * i)}
		b := &blocos[min((n-1-i)/SemanasBloco, 1)]
		for d := range 7 {
			if v := r[s.Segunda.SomarDias(d)]; v > 0 {
				s.Dias++
				b.Dias++
				b.Total += v
			}
		}
		u.Semanas[i] = s
	}
	u.Recente = blocos[0]
	if n == MaxSemanas && blocos[0].Dias > 0 && blocos[1].Dias > 0 {
		u.Anterior, u.TemAnterior = blocos[1], true
	}
	u.Regularidade = regularidade(a, metaEm, r, primeiroRegistro, hoje)
	return u
}

// regularidade avalia, com AvaliarPeriodos, as últimas até 8 semanas
// completas desde o início da avaliação (RN-19) ou, se o modo foi trocado
// antes dele, desde o primeiro registro: antes disso nada era exigido. Nil em Sem meta ou com
// menos de 4 semanas.
func regularidade(a Atividade, metaEm MetaNoDia, r Registros, primeiroRegistro, hoje Data) *Regularidade {
	if a.ModoMeta == MetaSemMeta {
		return nil
	}
	inicio := InicioAvaliacao(a.SequenciaDesde, r)
	if inicio.Antes(primeiroRegistro) {
		inicio = primeiroRegistro
	}
	primeira, n := janelaSemanas(inicio, hoje)
	if n < SemanasBloco {
		return nil
	}
	// Até o domingo anterior à semana de hoje: todos os períodos encerrados
	// (o último, se pendente, conta só pelo que tem; Feitos já diz).
	fim := InicioSemana(hoje).SomarDias(-1)
	g := &Regularidade{Modo: a.ModoMeta, Semanas: n}
	for _, p := range AvaliarPeriodos(a.ModoMeta, metaEm, r, primeira, fim) {
		g.Exigidos++
		if p.Feitos >= p.Exigidos {
			g.Feitos++
		}
	}
	return g
}
