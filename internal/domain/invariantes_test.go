package domain

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

// Testes de propriedade determinísticos (CI-21; §8.1–§8.5) cobrindo todos os
// modos (Diária, X por semana, Dias fixos, Sem meta) e todos os tipos
// (Sim/não, Contagem, Quantidade em centésimos), com datas, valores e trocas
// de meta aleatórios. Sementes fixas garantem reprodutibilidade exata.

const (
	sementeSeqA, sementeSeqB       uint64 = 2026_12_16, 21_28_04
	sementeAdvA, sementeAdvB       uint64 = 98765, 43210
	sementeResumoA, sementeResumoB uint64 = 112233, 445566
)

type cenarioAleatorio struct {
	atividade  Atividade
	anteriores []VersaoMeta
	registros  Registros
	hoje       Data
	janelaIni  Data
}

func (c cenarioAleatorio) String() string {
	a := c.atividade
	var b strings.Builder
	fmt.Fprintf(&b, "hoje=%s modo=%s tipo=%s meta=%+v SequenciaDesde=%s MetaDesde=%s",
		c.hoje, a.ModoMeta, a.Tipo, a.Meta(), a.SequenciaDesde, a.MetaDesde)
	b.WriteString(" anteriores=[")
	for i, v := range c.anteriores {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s..%s:%+v", v.Desde, v.Ate, v.Meta)
	}
	b.WriteByte(']')
	datas := slices.Collect(maps.Keys(c.registros))
	slices.SortFunc(datas, func(x, y Data) int {
		switch {
		case x.Antes(y):
			return -1
		case x.Depois(y):
			return 1
		default:
			return 0
		}
	})
	fmt.Fprintf(&b, " registros(%d)={", len(datas))
	for i, d := range datas {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s:%d", d, c.registros[d])
	}
	b.WriteByte('}')
	return b.String()
}

func diasEntre(de, ate Data) int {
	return int(ate.tempo().Sub(de.tempo()) / (24 * time.Hour))
}

// valorCumprindo devolve um valor dentro do domínio válido do tipo (RN-04,
// RN-06) que cumpre alvo (> 0 e ≥ alvo) e respeita TetoDia(tipo).
func valorCumprindo(tipo TipoRegistro, alvo, extra Centesimos) Centesimos {
	if tipo == TipoSimNao {
		return ValorFeito
	}
	teto := TetoDia(tipo)
	v := max(alvo, 1)
	if tipo == TipoContagem {
		v = max(alvo, 100)
		extra -= extra % 100
	}
	if v >= teto || extra <= 0 {
		return min(v, teto)
	}
	return min(v+extra, teto)
}

func sortearMeta(rng *rand.Rand, tipo TipoRegistro, modo ModoMeta) Meta {
	m := Meta{Modo: modo}
	if modo == MetaSemMeta {
		return m
	}
	switch tipo {
	case TipoSimNao:
		m.AlvoDia = ValorFeito
	case TipoContagem:
		m.AlvoDia = Centesimos(rng.IntN(20)+1) * 100
	case TipoQuantidade:
		// Inclui centésimos pequenos (0,01–0,99) e alvos variados até 500,00.
		if rng.IntN(4) == 0 {
			m.AlvoDia = Centesimos(rng.IntN(99) + 1)
		} else {
			m.AlvoDia = Centesimos(rng.IntN(50_000) + 1)
		}
	}
	switch modo {
	case MetaSemanal:
		m.VezesSemana = rng.IntN(VezesSemanaMax-VezesSemanaMin+1) + VezesSemanaMin
	case MetaDiasFixos:
		m.DiasSemana = DiasSemana(rng.IntN(int(TodosOsDias)) + 1) // 1..127
	}
	return m
}

func sortearValor(rng *rand.Rand, tipo TipoRegistro, alvo Centesimos) Centesimos {
	switch tipo {
	case TipoSimNao:
		if rng.IntN(2) == 0 {
			return ValorNaoFeito
		}
		return ValorFeito
	case TipoContagem:
		teto := TetoDia(TipoContagem)
		switch rng.IntN(6) {
		case 0:
			return 0
		case 1:
			if alvo > 100 {
				return alvo - 100 // exatamente 1 unidade abaixo do alvo
			}
			return 0
		case 2:
			if alvo > 0 {
				return min(alvo, teto) // exatamente no alvo
			}
			return 100
		case 3:
			return min(alvo+Centesimos(rng.IntN(5)+1)*100, teto)
		case 4:
			return teto
		default:
			return Centesimos(rng.IntN(25)+1) * 100
		}
	default: // TipoQuantidade
		switch rng.IntN(7) {
		case 0:
			return 0
		case 1:
			if alvo > 1 {
				return alvo - 1 // 0,01 abaixo do alvo
			}
			return 0
		case 2:
			if alvo > 0 {
				return min(alvo, ValorMaximoDia) // exatamente no alvo
			}
			return 1
		case 3:
			return min(alvo+Centesimos(rng.IntN(500)+1), ValorMaximoDia)
		case 4:
			return 1 // 0,01
		case 5:
			return ValorMaximoDia
		default:
			return Centesimos(rng.IntN(60_000) + 1)
		}
	}
}

// gerarCenarioAleatorio monta uma atividade com histórico contíguo de 0 a 4
// versões anteriores de meta (como o trigger guarda_meta_anterior produz) e
// registros aleatórios em datas que incluem viradas de ano e 29/02/2028.
func gerarCenarioAleatorio(rng *rand.Rand, tipo TipoRegistro, modoFinal ModoMeta) cenarioAleatorio {
	// Datas de hoje variando entre dez/2025 e abr/2029 (~1.220 dias), com viés
	// ocasional para viradas de ano e fevereiro bissexto de 2028.
	base := NovaData(2025, time.December, 1)
	var hoje Data
	switch rng.IntN(6) {
	case 0:
		// Perto da virada 2026→2027
		hoje = NovaData(2026, time.December, 24).SomarDias(rng.IntN(20))
	case 1:
		// Perto de 29/02/2028
		hoje = NovaData(2028, time.February, 20).SomarDias(rng.IntN(20))
	default:
		hoje = base.SomarDias(rng.IntN(1220))
	}
	return gerarCenarioParaHoje(rng, tipo, modoFinal, hoje)
}

func gerarCenarioParaHoje(rng *rand.Rand, tipo TipoRegistro, modoFinal ModoMeta, hoje Data) cenarioAleatorio {
	janelaDias := rng.IntN(150) + 14 // 14..163 dias
	janelaIni := hoje.SomarDias(-janelaDias)

	// 0 a 4 versões anteriores contíguas, todas terminando em <= hoje.
	nAnteriores := rng.IntN(5)
	pontos := make([]Data, 0, nAnteriores+1)
	if nAnteriores == 0 {
		pontos = append(pontos, janelaIni.SomarDias(rng.IntN(janelaDias+1)))
	} else {
		// Escolhe nAnteriores+1 datas estritamente crescentes em [janelaIni, hoje].
		cur := janelaIni
		restante := janelaDias
		for i := range nAnteriores + 1 {
			faltam := nAnteriores - i
			folga := max(restante-faltam, 0)
			passo := 0
			if i > 0 {
				passo = 1
			}
			if folga > 0 {
				passo += rng.IntN(min(folga, 35) + 1)
			}
			cur = cur.SomarDias(passo)
			if cur.Depois(hoje) {
				cur = hoje
			}
			if len(pontos) == 0 || cur.Depois(pontos[len(pontos)-1]) {
				pontos = append(pontos, cur)
			}
			restante = max(restante-passo, 0)
		}
	}

	nVersoes := len(pontos)
	metas := make([]Meta, nVersoes)
	for i := range nVersoes - 1 {
		modo := ModosMeta[rng.IntN(len(ModosMeta))]
		metas[i] = sortearMeta(rng, tipo, modo)
	}
	metas[nVersoes-1] = sortearMeta(rng, tipo, modoFinal)

	var anteriores []VersaoMeta
	var seqDesde Data
	for i := range nVersoes - 1 {
		anteriores = append(anteriores, VersaoMeta{
			Meta:  metas[i],
			Desde: pontos[i],
			Ate:   pontos[i+1],
		})
		if metas[i+1].Modo != metas[i].Modo {
			seqDesde = pontos[i+1]
		}
	}

	atual := metas[nVersoes-1]
	a := Atividade{
		ID:             1,
		Nome:           "Atividade",
		Tipo:           tipo,
		ModoMeta:       atual.Modo,
		AlvoDia:        atual.AlvoDia,
		VezesSemana:    atual.VezesSemana,
		DiasSemana:     atual.DiasSemana,
		MetaDesde:      pontos[nVersoes-1],
		SequenciaDesde: seqDesde,
	}

	metaEm := MetaDaEpoca(a, anteriores)
	// Gera registros em [janelaIni - 14, hoje] (incluindo dias antes da 1ª versão).
	// Inclui um ramo "denso" (quase todo dia ≥ alvo, falha ocasional) para
	// exercitar sequências longas, NoRecorde, EmRisco e fronteiras da RN-18.
	r := Registros{}
	perfil := rng.IntN(6) // 0=vazio, 1..3=esparso a médio, 4..5=denso
	if perfil > 0 {
		inicioReg := janelaIni.SomarDias(-rng.IntN(15))
		for d := inicioReg; !d.Depois(hoje); d = d.SomarDias(1) {
			alvo := metaEm(d).AlvoDia
			if perfil >= 4 {
				// Deixa hoje pendente parte das vezes para exercitar EmRisco/RN-17.
				if d == hoje && rng.IntN(3) == 0 {
					continue
				}
				if rng.IntN(12) != 0 {
					r[d] = valorCumprindo(tipo, alvo, Centesimos(rng.IntN(4))*100)
				} else if rng.IntN(2) == 0 {
					r[d] = sortearValor(rng, tipo, alvo)
				}
				continue
			}
			if rng.IntN(5) < perfil+1 {
				r[d] = sortearValor(rng, tipo, alvo)
			}
		}
	}

	return cenarioAleatorio{
		atividade:  a,
		anteriores: anteriores,
		registros:  r,
		hoje:       hoje,
		janelaIni:  janelaIni,
	}
}

func TestPropriedade_SequenciaERecorde(t *testing.T) {
	rng := rand.New(rand.NewPCG(sementeSeqA, sementeSeqB))

	// 12 combinações (4 modos × 3 tipos) × 150 iterações = 1.800 cenários determinísticos.
	const iteracoesPorPar = 150
	for _, modo := range ModosMeta {
		for _, tipo := range TiposRegistro {
			for iter := range iteracoesPorPar {
				c := gerarCenarioAleatorio(rng, tipo, modo)
				verificarInvariantesCenario(t, rng, c, iter)
			}
		}
	}
}

func verificarInvariantesCenario(t *testing.T, rng *rand.Rand, c cenarioAleatorio, iter int) {
	t.Helper()
	a := c.atividade
	metaEm := MetaDaEpoca(a, c.anteriores)
	e := AvaliarSequencia(a, metaEm, c.registros, c.hoje)

	// 1. Invariante central (RN-20): recorde ≥ sequência ≥ 0.
	if e.Recorde < e.Atual || e.Atual < 0 || e.Recorde < 0 {
		t.Fatalf("semente=(%d,%d) iter=%d: violou recorde ≥ sequência ≥ 0: %+v\ncenário: %s",
			sementeSeqA, sementeSeqB, iter, e, c)
	}

	// 2. Sem meta (RN-21): nunca tem sequência nem recorde nem períodos.
	if a.ModoMeta == MetaSemMeta {
		if e.TemSequencia || e.Atual != 0 || e.Recorde != 0 || e.EmRisco || e.AtualPendente ||
			e.Faltam != 0 || e.FeitosAtual != 0 || e.ComeceHoje() || e.NoRecorde() {
			t.Fatalf("semente=(%d,%d) iter=%d: Sem meta com estado inválido %+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, e, c)
		}
		if ps := AvaliarPeriodos(MetaSemMeta, metaEm, c.registros, c.janelaIni, c.hoje); ps != nil {
			t.Fatalf("semente=(%d,%d) iter=%d: Sem meta deveria devolver nil em AvaliarPeriodos, got %d\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, len(ps), c)
		}
	} else {
		// Coerência dos campos de EstadoSequencia (RF-10, §8.4, §8.5).
		if !e.TemSequencia {
			t.Fatalf("semente=(%d,%d) iter=%d: deveria ter TemSequencia=true\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, c)
		}
		if e.EmRisco != (e.Atual > 0 && e.AtualPendente) {
			t.Fatalf("semente=(%d,%d) iter=%d: EmRisco incoerente: %+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, e, c)
		}
		if e.AtualPendente && e.Faltam < 1 {
			t.Fatalf("semente=(%d,%d) iter=%d: pendente com Faltam=%d < 1\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, e.Faltam, c)
		}
		if !e.AtualPendente && e.Faltam != 0 {
			t.Fatalf("semente=(%d,%d) iter=%d: não pendente com Faltam=%d != 0\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, e.Faltam, c)
		}
		if e.NoRecorde() != (e.Atual > 1 && e.Atual == e.Recorde) {
			t.Fatalf("semente=(%d,%d) iter=%d: NoRecorde incoerente: %+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, e, c)
		}
		if e.ComeceHoje() != (e.Atual == 0 && e.HojeConta && e.FeitosAtual == 0) {
			t.Fatalf("semente=(%d,%d) iter=%d: ComeceHoje incoerente: %+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, e, c)
		}
		if e.FeitosAtual < 0 {
			t.Fatalf("semente=(%d,%d) iter=%d: FeitosAtual negativo: %d\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, e.FeitosAtual, c)
		}
	}

	// 2b. RN-18: com SequenciaDesde não zero, sequência e recorde só consideram
	// períodos a partir do período que contém SequenciaDesde (semanal: a semana
	// inteira). O recorde nunca excede o número de períodos nesse intervalo, e
	// registros anteriores ao período de corte não alteram o resultado.
	if a.ModoMeta != MetaSemMeta && !a.SequenciaDesde.Zero() && !a.SequenciaDesde.Depois(c.hoje) {
		var corte Data
		var maxPeriodos int
		switch a.ModoMeta {
		case MetaDiaria:
			corte = a.SequenciaDesde
			maxPeriodos = diasEntre(a.SequenciaDesde, c.hoje) + 1
		case MetaSemanal:
			corte = InicioSemana(a.SequenciaDesde)
			maxPeriodos = diasEntre(corte, InicioSemana(c.hoje))/7 + 1
		case MetaDiasFixos:
			corte = a.SequenciaDesde
			for d := a.SequenciaDesde; !d.Depois(c.hoje); d = d.SomarDias(1) {
				if metaEm(d).DiasSemana.Tem(d.DiaSemana()) {
					maxPeriodos++
				}
			}
		}
		if e.Recorde > maxPeriodos {
			t.Fatalf("semente=(%d,%d) iter=%d: RN-18 violada: Recorde=%d excede máximo de períodos desde SequenciaDesde (%d)\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, e.Recorde, maxPeriodos, c)
		}
		semAntesCorte := Registros{}
		for d, v := range c.registros {
			if !d.Antes(corte) {
				semAntesCorte[d] = v
			}
		}
		if ec := AvaliarSequencia(a, metaEm, semAntesCorte, c.hoje); ec != e {
			t.Fatalf("semente=(%d,%d) iter=%d: RN-18 violada: registros antes de %s alteraram sequência: %+v → %+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, corte, e, ec, c)
		}
	}

	// 3. Invariantes estruturais de AvaliarPeriodos.
	inicio := InicioAvaliacao(a.SequenciaDesde, c.registros)
	if inicio.Zero() || inicio.Depois(c.hoje) {
		inicio = c.hoje
	}
	ps := AvaliarPeriodos(a.ModoMeta, metaEm, c.registros, inicio, c.hoje)
	if s, rec := Sequencia(ps), Recorde(ps); rec < s || s < 0 || s > len(ps) || rec > len(ps) {
		t.Fatalf("semente=(%d,%d) iter=%d: Sequencia=%d Recorde=%d len=%d\ncenário: %s",
			sementeSeqA, sementeSeqB, iter, s, rec, len(ps), c)
	}
	for i, p := range ps {
		if p.Inicio.Depois(p.Fim) || p.Exigidos < 1 || p.Feitos < 0 {
			t.Fatalf("semente=(%d,%d) iter=%d: período[%d] inválido: %+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, i, p, c)
		}
		if i > 0 && !ps[i-1].Fim.Antes(p.Inicio) {
			t.Fatalf("semente=(%d,%d) iter=%d: períodos fora de ordem: %+v → %+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, ps[i-1], p, c)
		}
		if p.Estado == PeriodoPendente && i != len(ps)-1 {
			t.Fatalf("semente=(%d,%d) iter=%d: período não-final pendente em %d/%d\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, i, len(ps), c)
		}
		if (p.Estado == PeriodoCumprido) != (p.Feitos >= p.Exigidos) {
			t.Fatalf("semente=(%d,%d) iter=%d: estado incoerente com Feitos/Exigidos: %+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, p, c)
		}
		switch a.ModoMeta {
		case MetaDiaria:
			if p.Inicio != p.Fim || p.Exigidos != 1 || p.Feitos > 1 {
				t.Fatalf("semente=(%d,%d) iter=%d: período diário inválido %+v\ncenário: %s",
					sementeSeqA, sementeSeqB, iter, p, c)
			}
			if i > 0 && p.Inicio != ps[i-1].Inicio.SomarDias(1) {
				t.Fatalf("semente=(%d,%d) iter=%d: lacuna diária entre %s e %s\ncenário: %s",
					sementeSeqA, sementeSeqB, iter, ps[i-1].Inicio, p.Inicio, c)
			}
		case MetaDiasFixos:
			if p.Inicio != p.Fim || p.Exigidos != 1 || p.Feitos > 1 {
				t.Fatalf("semente=(%d,%d) iter=%d: período de dias fixos inválido %+v\ncenário: %s",
					sementeSeqA, sementeSeqB, iter, p, c)
			}
			if !metaEm(p.Inicio).DiasSemana.Tem(p.Inicio.DiaSemana()) {
				t.Fatalf("semente=(%d,%d) iter=%d: dias fixos emitiu dia não programado %s\ncenário: %s",
					sementeSeqA, sementeSeqB, iter, p.Inicio, c)
			}
		case MetaSemanal:
			if p.Inicio != InicioSemana(p.Inicio) || p.Fim != p.Inicio.SomarDias(6) || p.Feitos > 7 {
				t.Fatalf("semente=(%d,%d) iter=%d: período semanal inválido %+v\ncenário: %s",
					sementeSeqA, sementeSeqB, iter, p, c)
			}
			if i > 0 && p.Inicio != ps[i-1].Inicio.SomarDias(7) {
				t.Fatalf("semente=(%d,%d) iter=%d: semanas não contíguas %s → %s\ncenário: %s",
					sementeSeqA, sementeSeqB, iter, ps[i-1].Inicio, p.Inicio, c)
			}
		}
	}

	// 4. Consistência entre card da Hoje (dia == hoje) e selo de sequência.
	regsMapa := map[int64]Registros{a.ID: c.registros}
	antMapa := map[int64][]VersaoMeta{a.ID: c.anteriores}
	h := MontarHoje([]Atividade{a}, regsMapa, antMapa, c.hoje, c.hoje)
	card, ok := h.Card(a.ID)
	if !ok {
		t.Fatalf("semente=(%d,%d) iter=%d: card ausente na Hoje\ncenário: %s",
			sementeSeqA, sementeSeqB, iter, c)
	}
	switch a.ModoMeta {
	case MetaSemanal:
		if card.Sequencia.FeitosAtual != card.NaSemana {
			t.Fatalf("semente=(%d,%d) iter=%d: semanal selo FeitosAtual=%d != card NaSemana=%d\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, card.Sequencia.FeitosAtual, card.NaSemana, c)
		}
		if card.Sequencia.AtualPendente && card.Sequencia.Faltam != card.Meta.VezesSemana-card.NaSemana {
			t.Fatalf("semente=(%d,%d) iter=%d: semanal Faltam=%d != X(%d)-NaSemana(%d)\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, card.Sequencia.Faltam, card.Meta.VezesSemana, card.NaSemana, c)
		}
		if card.BatidaAntes != (card.Secao == SecaoForaDeHoje) {
			t.Fatalf("semente=(%d,%d) iter=%d: semanal BatidaAntes=%v != ForaDeHoje(%v)\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, card.BatidaAntes, card.Secao == SecaoForaDeHoje, c)
		}
	case MetaDiaria:
		if card.Secao != SecaoParaHoje || !card.Sequencia.HojeConta {
			t.Fatalf("semente=(%d,%d) iter=%d: diária seção=%d HojeConta=%v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, card.Secao, card.Sequencia.HojeConta, c)
		}
		if card.Feito != (card.Sequencia.FeitosAtual == 1) || card.Sequencia.AtualPendente != !card.Feito {
			t.Fatalf("semente=(%d,%d) iter=%d: diária feito=%v vs selo=%+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, card.Feito, card.Sequencia, c)
		}
	case MetaDiasFixos:
		if card.Programado != card.Sequencia.HojeConta || card.Programado != (card.Secao == SecaoParaHoje) {
			t.Fatalf("semente=(%d,%d) iter=%d: dias fixos Programado=%v HojeConta=%v Secao=%d\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, card.Programado, card.Sequencia.HojeConta, card.Secao, c)
		}
		if card.Programado {
			if card.Feito != (card.Sequencia.FeitosAtual == 1) || card.Sequencia.AtualPendente != !card.Feito {
				t.Fatalf("semente=(%d,%d) iter=%d: dias fixos programado feito=%v vs selo=%+v\ncenário: %s",
					sementeSeqA, sementeSeqB, iter, card.Feito, card.Sequencia, c)
			}
		} else if card.Sequencia.AtualPendente || card.Sequencia.FeitosAtual != 0 {
			t.Fatalf("semente=(%d,%d) iter=%d: dias fixos não programado selo=%+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, card.Sequencia, c)
		}
	case MetaSemMeta:
		if card.Secao != SecaoParaHoje || h.Resumo != (ResumoHoje{}) {
			t.Fatalf("semente=(%d,%d) iter=%d: sem meta seção=%d resumo=%+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, card.Secao, h.Resumo, c)
		}
	}

	// 4b. RN-17 e celebração (docs/UX.md §5.3): com o período atual pendente
	// em Diária, Dias fixos (com hoje programado) ou Semanal faltando 1 dia
	// (com hoje ainda não cumprido), registrar hoje um valor ≥ alvo vigente
	// fecha o período: Atual' == Atual + 1 e Fechou != FechouNada.
	podeFecharHoje := e.AtualPendente && (a.ModoMeta == MetaDiaria ||
		(a.ModoMeta == MetaDiasFixos && e.HojeConta) ||
		(a.ModoMeta == MetaSemanal && e.Faltam == 1 && !card.Feito))
	if podeFecharHoje {
		rCumpridoHoje := maps.Clone(c.registros)
		rCumpridoHoje[c.hoje] = valorCumprindo(a.Tipo, metaEm(c.hoje).AlvoDia, Centesimos(rng.IntN(3))*100)
		eDepois := AvaliarSequencia(a, metaEm, rCumpridoHoje, c.hoje)
		if eDepois.Atual != e.Atual+1 {
			t.Fatalf("semente=(%d,%d) iter=%d: RN-17 violada: cumprir período pendente hoje deu Atual=%d, quero %d (antes=%+v, depois=%+v)\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, eDepois.Atual, e.Atual+1, e, eDepois, c)
		}
		cardDepois, _ := MontarHojeSemSequencia([]Atividade{a}, map[int64]Registros{a.ID: rCumpridoHoje}, antMapa, c.hoje, c.hoje).Card(a.ID)
		esperadoFechou := FechouDia
		if a.ModoMeta == MetaSemanal {
			esperadoFechou = FechouSemana
		}
		if got := Fechou(card, cardDepois); got != esperadoFechou {
			t.Fatalf("semente=(%d,%d) iter=%d: RN-17/UX §5.3: fechar período pendente hoje deu Fechou=%d, quero %d\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, got, esperadoFechou, c)
		}
	}

	// MontarHoje == MontarHojeSemSequencia + AvaliarSequenciaDe.
	hSem := MontarHojeSemSequencia([]Atividade{a}, regsMapa, antMapa, c.hoje, c.hoje)
	hSem.AvaliarSequenciaDe(a.ID, c.registros, c.anteriores, c.hoje)
	cardSem, _ := hSem.Card(a.ID)
	if cardSem.Sequencia != card.Sequencia || cardSem.NaSemana != card.NaSemana || cardSem.Secao != card.Secao || cardSem.Feito != card.Feito {
		t.Fatalf("semente=(%d,%d) iter=%d: MontarHoje divergiu de MontarHojeSemSequencia+AvaliarSequenciaDe\ncenário: %s",
			sementeSeqA, sementeSeqB, iter, c)
	}

	// 5. Independência de registros posteriores a hoje (RN-07 / §8.4 / §8.5).
	comFuturo := maps.Clone(c.registros)
	for delta := 1; delta <= 14; delta += rng.IntN(4) + 1 {
		comFuturo[c.hoje.SomarDias(delta)] = valorCumprindo(a.Tipo, a.AlvoDia, Centesimos(rng.IntN(5))*100)
	}
	if ef := AvaliarSequencia(a, metaEm, comFuturo, c.hoje); ef != e {
		t.Fatalf("semente=(%d,%d) iter=%d: registro futuro alterou sequência: %+v → %+v\ncenário: %s",
			sementeSeqA, sementeSeqB, iter, e, ef, c)
	}
	if cf, _ := MontarHoje([]Atividade{a}, map[int64]Registros{a.ID: comFuturo}, antMapa, c.hoje, c.hoje).Card(a.ID); cf.Sequencia != card.Sequencia || cf.NaSemana != card.NaSemana || cf.DiasNoMes != card.DiasNoMes {
		t.Fatalf("semente=(%d,%d) iter=%d: registro futuro alterou card\ncenário: %s",
			sementeSeqA, sementeSeqB, iter, c)
	}

	// 6. Valor 0 equivale a dia ausente (RN-03).
	semZeros := Registros{}
	for d, v := range c.registros {
		if v > 0 {
			semZeros[d] = v
		}
	}
	comZeros := maps.Clone(semZeros)
	for _, d := range []Data{c.janelaIni.SomarDias(-20), c.hoje.SomarDias(-1), c.hoje} {
		if _, existe := comZeros[d]; !existe {
			comZeros[d] = 0
		}
	}
	if ez := AvaliarSequencia(a, metaEm, semZeros, c.hoje); ez != e {
		t.Fatalf("semente=(%d,%d) iter=%d: remover zeros alterou sequência: %+v → %+v\ncenário: %s",
			sementeSeqA, sementeSeqB, iter, e, ez, c)
	}
	if ez := AvaliarSequencia(a, metaEm, comZeros, c.hoje); ez != e {
		t.Fatalf("semente=(%d,%d) iter=%d: adicionar zeros alterou sequência: %+v → %+v\ncenário: %s",
			sementeSeqA, sementeSeqB, iter, e, ez, c)
	}

	// 7. Seção na Hoje não muda ao fazer ou desfazer check-in no próprio dia (RN-16).
	secAntes := SecaoHoje(metaEm, c.hoje, c.hoje, c.registros)
	rZeradoHoje := maps.Clone(c.registros)
	rZeradoHoje[c.hoje] = 0
	rAltoHoje := maps.Clone(c.registros)
	rAltoHoje[c.hoje] = valorCumprindo(a.Tipo, metaEm(c.hoje).AlvoDia, 500)
	if SecaoHoje(metaEm, c.hoje, c.hoje, rZeradoHoje) != secAntes || SecaoHoje(metaEm, c.hoje, c.hoje, rAltoHoje) != secAntes {
		t.Fatalf("semente=(%d,%d) iter=%d: check-in no dia alterou SecaoHoje\ncenário: %s",
			sementeSeqA, sementeSeqB, iter, c)
	}

	// 8. Monotonicidade: aumentar o valor em um dia <= hoje (respeitando o
	// teto do domínio) nunca diminui sequência nem recorde.
	diaAlvo := c.hoje.SomarDias(-rng.IntN(15))
	rMais := maps.Clone(c.registros)
	if a.Tipo == TipoSimNao {
		rMais[diaAlvo] = ValorFeito
	} else {
		teto := TetoDia(a.Tipo)
		atual := max(rMais[diaAlvo], 0)
		soma := max(metaEm(diaAlvo).AlvoDia, 100)
		rMais[diaAlvo] = min(atual+soma, teto)
	}
	eMais := AvaliarSequencia(a, metaEm, rMais, c.hoje)
	if eMais.Atual < e.Atual || eMais.Recorde < e.Recorde {
		t.Fatalf("semente=(%d,%d) iter=%d: aumentar valor em %s reduziu sequência/recorde: %+v → %+v\ncenário: %s",
			sementeSeqA, sementeSeqB, iter, diaAlvo, e, eMais, c)
	}

	// 9. MetaDaEpoca sem versões == MetaUnica(a.Meta()) (RN-14); com versões,
	// fronteiras respeitadas.
	if len(c.anteriores) == 0 {
		for _, d := range []Data{c.janelaIni.SomarDias(-30), a.MetaDesde.SomarDias(-1), a.MetaDesde, c.hoje} {
			if got := metaEm(d); got != a.Meta() {
				t.Fatalf("semente=(%d,%d) iter=%d: MetaDaEpoca sem versões em %s = %+v, quero %+v\ncenário: %s",
					sementeSeqA, sementeSeqB, iter, d, got, a.Meta(), c)
			}
		}
		if eu := AvaliarSequencia(a, MetaUnica(a.Meta()), c.registros, c.hoje); eu != e {
			t.Fatalf("semente=(%d,%d) iter=%d: MetaDaEpoca sem versões divergiu de MetaUnica: %+v × %+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, e, eu, c)
		}
	} else {
		primeira := c.anteriores[0]
		if got := metaEm(primeira.Desde.SomarDias(-5)); got != primeira.Meta {
			t.Fatalf("semente=(%d,%d) iter=%d: antes da 1ª versão devolveu %+v, quero %+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, got, primeira.Meta, c)
		}
		for _, v := range c.anteriores {
			if got := metaEm(v.Desde); got != v.Meta {
				t.Fatalf("semente=(%d,%d) iter=%d: em Desde(%s) devolveu %+v, quero %+v\ncenário: %s",
					sementeSeqA, sementeSeqB, iter, v.Desde, got, v.Meta, c)
			}
			if got := metaEm(v.Ate.SomarDias(-1)); got != v.Meta {
				t.Fatalf("semente=(%d,%d) iter=%d: em Ate-1(%s) devolveu %+v, quero %+v\ncenário: %s",
					sementeSeqA, sementeSeqB, iter, v.Ate.SomarDias(-1), got, v.Meta, c)
			}
		}
		if got := metaEm(a.MetaDesde); got != a.Meta() {
			t.Fatalf("semente=(%d,%d) iter=%d: em MetaDesde(%s) devolveu %+v, quero %+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, a.MetaDesde, got, a.Meta(), c)
		}
		if got := metaEm(c.hoje); got != a.Meta() {
			t.Fatalf("semente=(%d,%d) iter=%d: em hoje(%s) devolveu %+v, quero %+v\ncenário: %s",
				sementeSeqA, sementeSeqB, iter, c.hoje, got, a.Meta(), c)
		}
	}
}

// Listas arbitrárias de Periodo (inclusive com PeriodoPendente fora do fim) e
// combinações adversariais de SequenciaDesde / MetaDesde nunca podem violar
// recorde ≥ sequência ≥ 0.
func TestPropriedade_PeriodosEEntradasAdversariais(t *testing.T) {
	rng := rand.New(rand.NewPCG(sementeAdvA, sementeAdvB))
	estados := []EstadoPeriodo{PeriodoCumprido, PeriodoNaoCumprido, PeriodoPendente}

	for iter := range 2000 {
		n := rng.IntN(60)
		ps := make([]Periodo, n)
		for i := range n {
			ps[i].Estado = estados[rng.IntN(len(estados))]
		}
		seq, rec := Sequencia(ps), Recorde(ps)
		if rec < seq || seq < 0 || seq > n || rec > n {
			t.Fatalf("semente=(%d,%d) lista arbitrária iter=%d (len=%d): seq=%d rec=%d ps=%+v",
				sementeAdvA, sementeAdvB, iter, n, seq, rec, ps)
		}
	}

	// Entradas adversariais em AvaliarSequencia (ex.: sequencia_desde no futuro,
	// meta_desde no futuro, troca de modo sem sequencia_desde).
	for iter := range 500 {
		tipo := TiposRegistro[rng.IntN(len(TiposRegistro))]
		modo := ModosMeta[rng.IntN(len(ModosMeta))]
		c := gerarCenarioAleatorio(rng, tipo, modo)
		switch rng.IntN(3) {
		case 0:
			c.atividade.SequenciaDesde = c.hoje.SomarDias(rng.IntN(10) + 1)
		case 1:
			c.atividade.SequenciaDesde = Data{}
		case 2:
			c.atividade.MetaDesde = c.hoje.SomarDias(rng.IntN(10) + 1)
		}
		e := AvaliarSequencia(c.atividade, MetaDaEpoca(c.atividade, c.anteriores), c.registros, c.hoje)
		if e.Recorde < e.Atual || e.Atual < 0 {
			t.Fatalf("semente=(%d,%d) adversarial iter=%d: recorde=%d < sequencia=%d (%+v)\ncenário: %s",
				sementeAdvA, sementeAdvB, iter, e.Recorde, e.Atual, e, c)
		}
	}
}

// RN-22: invariantes do ResumoHoje com múltiplas atividades de todos os modos e tipos.
func TestPropriedade_ResumoHoje(t *testing.T) {
	rng := rand.New(rand.NewPCG(sementeResumoA, sementeResumoB))

	for iter := range 300 {
		hoje := NovaData(2026, time.January, 1).SomarDias(rng.IntN(900))
		nAtiv := rng.IntN(12) + 1
		atividades := make([]Atividade, 0, nAtiv)
		cenarios := make([]cenarioAleatorio, 0, nAtiv)
		regs := make(map[int64]Registros, nAtiv)
		anteriores := make(map[int64][]VersaoMeta, nAtiv)

		for i := range nAtiv {
			tipo := TiposRegistro[rng.IntN(len(TiposRegistro))]
			modo := ModosMeta[rng.IntN(len(ModosMeta))]
			c := gerarCenarioParaHoje(rng, tipo, modo, hoje)
			c.atividade.ID = int64(i + 1)
			cenarios = append(cenarios, c)
			atividades = append(atividades, c.atividade)
			regs[c.atividade.ID] = c.registros
			anteriores[c.atividade.ID] = c.anteriores
		}

		h := MontarHoje(atividades, regs, anteriores, hoje, hoje)
		if len(h.ParaHoje)+len(h.ForaDeHoje) != len(atividades) {
			t.Fatalf("semente=(%d,%d) iter=%d hoje=%s: total de cards %d != %d\ncenários: %v",
				sementeResumoA, sementeResumoB, iter, hoje, len(h.ParaHoje)+len(h.ForaDeHoje), len(atividades), cenarios)
		}
		esperadoTotal, esperadoFeitas := 0, 0
		for _, card := range h.ParaHoje {
			if card.Meta.Modo != MetaSemMeta {
				esperadoTotal++
				if card.Feito {
					esperadoFeitas++
				}
			}
			if card.Sequencia.Recorde < card.Sequencia.Atual || card.Sequencia.Atual < 0 {
				t.Fatalf("semente=(%d,%d) iter=%d atividade=%d: recorde < sequência (%+v)\ncenário: %s",
					sementeResumoA, sementeResumoB, iter, card.Atividade.ID, card.Sequencia, cenarios[card.Atividade.ID-1])
			}
		}
		for _, card := range h.ForaDeHoje {
			if card.Sequencia.Recorde < card.Sequencia.Atual || card.Sequencia.Atual < 0 {
				t.Fatalf("semente=(%d,%d) iter=%d atividade=%d: recorde < sequência (%+v)\ncenário: %s",
					sementeResumoA, sementeResumoB, iter, card.Atividade.ID, card.Sequencia, cenarios[card.Atividade.ID-1])
			}
		}
		if h.Resumo.Total != esperadoTotal || h.Resumo.Feitas != esperadoFeitas {
			t.Fatalf("semente=(%d,%d) iter=%d hoje=%s: resumo=%+v, quero %d de %d\ncenários: %v",
				sementeResumoA, sementeResumoB, iter, hoje, h.Resumo, esperadoFeitas, esperadoTotal, cenarios)
		}
		if h.Resumo.TudoFeito() != (esperadoTotal > 0 && esperadoFeitas == esperadoTotal) {
			t.Fatalf("semente=(%d,%d) iter=%d hoje=%s: TudoFeito incoerente: %+v\ncenários: %v",
				sementeResumoA, sementeResumoB, iter, hoje, h.Resumo, cenarios)
		}
	}
}
