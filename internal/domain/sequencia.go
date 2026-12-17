package domain

// Motor de períodos (§8.4 e §8.5): transforma os registros de uma atividade
// na lista de períodos exigidos (dias ou semanas), cada um cumprido, não
// cumprido ou pendente; sequência e recorde são contagens sobre essa lista.
// Funções puras: quem chama passa hoje (RN-01).
//
// A meta entra como MetaNoDia, a meta vigente em cada data: na Hoje, a meta
// da época (MetaDaEpoca, das versões em metas_anteriores, RN-14); MetaUnica
// avalia todo o passado com uma meta só.

// EstadoPeriodo é o resultado de um período exigido.
type EstadoPeriodo int

const (
	// PeriodoCumprido: o período bateu a meta.
	PeriodoCumprido EstadoPeriodo = iota + 1
	// PeriodoNaoCumprido: período encerrado sem bater a meta (quebra).
	PeriodoNaoCumprido
	// PeriodoPendente: o período atual, ainda não cumprido (não quebra).
	PeriodoPendente
)

// Periodo é um período exigido pela meta: um dia (Diária, Dias fixos) ou uma
// semana de segunda a domingo (X por semana). Inicio e Fim são inclusivos.
type Periodo struct {
	Inicio, Fim Data
	// Feitos são os dias cumpridos no período e Exigidos os que a meta pede
	// (dia: 0 ou 1 de 1; semana: dias cumpridos de X).
	Feitos, Exigidos int
	Estado           EstadoPeriodo
}

// MetaNoDia devolve a meta vigente na data d (RN-14).
type MetaNoDia func(d Data) Meta

// MetaUnica é a MetaNoDia que vale m em qualquer data: avalia todo o passado
// com a meta atual.
func MetaUnica(m Meta) MetaNoDia { return func(Data) Meta { return m } }

// MetaDaEpoca é a MetaNoDia da atividade a: em cada data, a meta vigente
// nela (RN-14), a atual desde a.MetaDesde e, antes, a versão anterior que
// valia (anteriores na ordem de Desde, como o store devolve). Assim aumentar
// a meta não apaga uma sequência nem pinta o passado de cinza (Q7): cada dia
// passado continua avaliado com o alvo da época. Sem versões, é a
// MetaUnica da meta atual.
func MetaDaEpoca(a Atividade, anteriores []VersaoMeta) MetaNoDia {
	atual := a.Meta()
	if len(anteriores) == 0 {
		return MetaUnica(atual)
	}
	return func(d Data) Meta { return MetaVigente(atual, a.MetaDesde, anteriores, d) }
}

// InicioAvaliacao é o primeiro dia avaliado (RN-19): sequenciaDesde, se houver
// (troca de modo, RN-18); senão o primeiro dia com registro, inclusive
// retroativo. Zero = nada a avaliar (sequência 0).
func InicioAvaliacao(sequenciaDesde Data, r Registros) Data {
	if !sequenciaDesde.Zero() {
		return sequenciaDesde
	}
	var inicio Data
	for d, v := range r {
		if v > 0 && (inicio.Zero() || d.Antes(inicio)) {
			inicio = d
		}
	}
	return inicio
}

// AvaliarPeriodos lista, em ordem, os períodos exigidos pelo modo entre o
// período que contém inicio e o que contém hoje (§8.4):
//
//   - Diária: cada dia, cumprido com v(d) ≥ A(d);
//   - Dias fixos: só os dias programados na meta vigente em d (os outros não
//     contam nem quebram), cumpridos com v(d) ≥ A(d);
//   - X por semana: cada semana seg–dom, a partir da semana inteira que
//     contém inicio, com X da meta vigente em ref = min(domingo, hoje) e
//     cumprida com #{d em [segunda, ref] : v(d) ≥ A(d)} ≥ X (RN-15): cada
//     dia com o alvo vigente nele, e nunca um dia depois de hoje. Um dia da
//     semana com meta de outro modo (a semana da troca de modo, que conta
//     inteira, RN-18) é avaliado com a meta da semana (a de ref): a troca
//     de modo recomeça a sequência no modo novo, e a semana dela é
//     avaliada como semana desse modo;
//   - Sem meta: nenhum período.
//
// O período que contém hoje e ainda não foi cumprido fica pendente: não
// quebra a sequência. inicio zero ou depois de hoje: nenhum período.
func AvaliarPeriodos(modo ModoMeta, metaEm MetaNoDia, r Registros, inicio, hoje Data) []Periodo {
	if inicio.Zero() || inicio.Depois(hoje) {
		return nil
	}
	var ps []Periodo
	switch modo {
	case MetaDiaria, MetaDiasFixos:
		for d := inicio; !d.Depois(hoje); d = d.SomarDias(1) {
			m := metaEm(d)
			if modo == MetaDiasFixos && !m.DiasSemana.Tem(d.DiaSemana()) {
				continue
			}
			p := Periodo{Inicio: d, Fim: d, Exigidos: 1}
			if m.CumpridoNoDia(r[d]) {
				p.Feitos = 1
			}
			ps = append(ps, fechar(p, d == hoje))
		}
	case MetaSemanal:
		for seg := InicioSemana(inicio); !seg.Depois(hoje); seg = seg.SomarDias(7) {
			dom := seg.SomarDias(6)
			ref := dom
			if hoje.Antes(dom) {
				ref = hoje
			}
			m := metaEm(ref)
			p := Periodo{Inicio: seg, Fim: dom, Exigidos: max(m.VezesSemana, 1)}
			for d := seg; !d.Depois(ref); d = d.SomarDias(1) {
				md := metaEm(d)
				if md.Modo != m.Modo {
					md = m
				}
				if md.CumpridoNoDia(r[d]) {
					p.Feitos++
				}
			}
			ps = append(ps, fechar(p, !hoje.Depois(dom)))
		}
	}
	return ps
}

// fechar decide o estado do período: cumprido; senão pendente se é o atual,
// ou não cumprido se já se encerrou.
func fechar(p Periodo, atual bool) Periodo {
	switch {
	case p.Feitos >= p.Exigidos:
		p.Estado = PeriodoCumprido
	case atual:
		p.Estado = PeriodoPendente
	default:
		p.Estado = PeriodoNaoCumprido
	}
	return p
}

// Sequencia conta os períodos cumpridos seguidos que terminam no último (se
// cumprido) ou no anterior a ele (se o último está pendente) (RN-17).
func Sequencia(ps []Periodo) int {
	n := 0
	for i := len(ps) - 1; i >= 0; i-- {
		switch ps[i].Estado {
		case PeriodoCumprido:
			n++
		case PeriodoPendente:
			if i != len(ps)-1 {
				return n
			}
		default:
			return n
		}
	}
	return n
}

// Recorde é o maior bloco de períodos cumpridos seguidos (RN-20), incluindo
// o atual se cumprido. Sempre ≥ Sequencia.
func Recorde(ps []Periodo) int {
	maior, n := 0, 0
	for _, p := range ps {
		if p.Estado == PeriodoCumprido {
			n++
			maior = max(maior, n)
			continue
		}
		n = 0
	}
	return maior
}

// EstadoSequencia é a sequência de uma atividade para exibir (RF-10).
type EstadoSequencia struct {
	// TemSequencia: o modo tem sequência (todos menos Sem meta, RN-21).
	TemSequencia bool
	Modo         ModoMeta
	Atual        int
	Recorde      int
	// EmRisco: sequência > 0 e o período atual ainda pendente.
	EmRisco bool
	// Faltam são os dias que faltam para cumprir o período atual pendente
	// (X por semana: "faltam 2 até domingo").
	Faltam int
	// AtualPendente: o período atual existe e está pendente (o dia de hoje
	// é exigido e ainda não foi cumprido, ou a semana ainda não fechou).
	AtualPendente bool
	// HojeConta: um registro hoje conta para a meta (Dias fixos: hoje é
	// programado; Diária e X por semana: sempre).
	HojeConta bool
	// FeitosAtual são os dias cumpridos no período que contém hoje (X por
	// semana: os dias da semana atual até hoje; dia: 0 ou 1).
	FeitosAtual int
}

// ComeceHoje: sem sequência e nada cumprido ainda no período atual, mas hoje
// dá para começar uma ("Comece hoje", sem destaque de erro, RF-10). Com hoje
// já feito numa semana ainda não cumprida (X ≥ 2), a sequência já começou a
// andar: nada de "Comece hoje" ao lado de "Feito hoje".
func (e EstadoSequencia) ComeceHoje() bool {
	return e.TemSequencia && e.Atual == 0 && e.HojeConta && e.FeitosAtual == 0
}

// NoRecorde: a sequência atual é o recorde e passa de 1 (o indicador do
// card, RF-10).
func (e EstadoSequencia) NoRecorde() bool { return e.Atual > 1 && e.Atual == e.Recorde }

// AvaliarSequencia calcula sequência, recorde e risco de uma atividade em
// hoje, com a meta vigente dada por metaEm (na Hoje, MetaDaEpoca) e os
// registros de todo o histórico dela. Sem nada a avaliar (sem
// registro, ou o início depois de hoje), avalia só o período atual: fica
// como uma sequência quebrada (0, período atual pendente com o que falta),
// sem histórico.
func AvaliarSequencia(a Atividade, metaEm MetaNoDia, r Registros, hoje Data) EstadoSequencia {
	e := EstadoSequencia{Modo: a.ModoMeta, TemSequencia: a.ModoMeta != MetaSemMeta && a.ModoMeta.Valido()}
	if !e.TemSequencia {
		return e
	}
	e.HojeConta = a.ModoMeta != MetaDiasFixos || metaEm(hoje).DiasSemana.Tem(hoje.DiaSemana())
	inicio := InicioAvaliacao(a.SequenciaDesde, r)
	if inicio.Zero() || inicio.Depois(hoje) {
		inicio = hoje
	}
	ps := AvaliarPeriodos(a.ModoMeta, metaEm, r, inicio, hoje)
	e.Atual, e.Recorde = Sequencia(ps), Recorde(ps)
	n := len(ps)
	if n > 0 && !ps[n-1].Fim.Antes(hoje) {
		e.FeitosAtual = ps[n-1].Feitos
	}
	if n > 0 && ps[n-1].Estado == PeriodoPendente {
		ultimo := ps[n-1]
		e.AtualPendente = true
		e.Faltam = ultimo.Exigidos - ultimo.Feitos
		e.EmRisco = e.Atual > 0
	}
	return e
}
