package domain

import (
	"maps"
	"math/rand/v2"
	"testing"
	"time"
)

// Testes de propriedade determinísticos (CI-21; §8.1–§8.5) cobrindo todos os
// modos (Diária, X por semana, Dias fixos, Sem meta) e todos os tipos
// (Sim/não, Contagem, Quantidade em centésimos), com datas, valores e trocas
// de meta aleatórios. Sementes fixas garantem reprodutibilidade exata.

type cenarioAleatorio struct {
	atividade  Atividade
	anteriores []VersaoMeta
	registros  Registros
	hoje       Data
	janelaIni  Data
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
				return alvo // exatamente no alvo
			}
			return 100
		case 3:
			return alvo + Centesimos(rng.IntN(5)+1)*100
		case 4:
			return TetoDia(TipoContagem)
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
				return alvo // exatamente no alvo
			}
			return 1
		case 3:
			return alvo + Centesimos(rng.IntN(500)+1)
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
	// Gera registros em [janelaIni - 10, hoje] (incluindo dias antes da 1ª versão).
	r := Registros{}
	densidade := rng.IntN(5) // 0=vazio, 1..4=denso a esparso
	if densidade > 0 {
		inicioReg := janelaIni.SomarDias(-rng.IntN(15))
		for d := inicioReg; !d.Depois(hoje); d = d.SomarDias(1) {
			if rng.IntN(5) < densidade {
				r[d] = sortearValor(rng, tipo, metaEm(d).AlvoDia)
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
	rng := rand.New(rand.NewPCG(2026_12_16, 21_28_04))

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
		t.Fatalf("modo=%s tipo=%s iter=%d: violou recorde ≥ sequência ≥ 0: %+v", a.ModoMeta, a.Tipo, iter, e)
	}

	// 2. Sem meta (RN-21): nunca tem sequência nem recorde nem períodos.
	if a.ModoMeta == MetaSemMeta {
		if e.TemSequencia || e.Atual != 0 || e.Recorde != 0 || e.EmRisco || e.AtualPendente ||
			e.Faltam != 0 || e.FeitosAtual != 0 || e.ComeceHoje() || e.NoRecorde() {
			t.Fatalf("Sem meta iter=%d: estado inválido %+v", iter, e)
		}
		if ps := AvaliarPeriodos(MetaSemMeta, metaEm, c.registros, c.janelaIni, c.hoje); ps != nil {
			t.Fatalf("Sem meta iter=%d: AvaliarPeriodos deveria ser nil, got %d", iter, len(ps))
		}
	} else {
		// Coerência dos campos de EstadoSequencia (RF-10, §8.4, §8.5).
		if !e.TemSequencia {
			t.Fatalf("modo=%s iter=%d: deveria ter TemSequencia=true", a.ModoMeta, iter)
		}
		if e.EmRisco != (e.Atual > 0 && e.AtualPendente) {
			t.Fatalf("modo=%s iter=%d: EmRisco incoerente: %+v", a.ModoMeta, iter, e)
		}
		if e.AtualPendente && e.Faltam < 1 {
			t.Fatalf("modo=%s iter=%d: pendente com Faltam=%d < 1", a.ModoMeta, iter, e.Faltam)
		}
		if !e.AtualPendente && e.Faltam != 0 {
			t.Fatalf("modo=%s iter=%d: não pendente com Faltam=%d != 0", a.ModoMeta, iter, e.Faltam)
		}
		if e.NoRecorde() != (e.Atual > 1 && e.Atual == e.Recorde) {
			t.Fatalf("modo=%s iter=%d: NoRecorde incoerente: %+v", a.ModoMeta, iter, e)
		}
		if e.ComeceHoje() != (e.Atual == 0 && e.HojeConta && e.FeitosAtual == 0) {
			t.Fatalf("modo=%s iter=%d: ComeceHoje incoerente: %+v", a.ModoMeta, iter, e)
		}
		if e.FeitosAtual < 0 {
			t.Fatalf("modo=%s iter=%d: FeitosAtual negativo: %d", a.ModoMeta, iter, e.FeitosAtual)
		}
	}

	// 3. Invariantes estruturais de AvaliarPeriodos.
	inicio := InicioAvaliacao(a.SequenciaDesde, c.registros)
	if inicio.Zero() || inicio.Depois(c.hoje) {
		inicio = c.hoje
	}
	ps := AvaliarPeriodos(a.ModoMeta, metaEm, c.registros, inicio, c.hoje)
	if s, rec := Sequencia(ps), Recorde(ps); rec < s || s < 0 || s > len(ps) || rec > len(ps) {
		t.Fatalf("modo=%s iter=%d: Sequencia=%d Recorde=%d len=%d", a.ModoMeta, iter, s, rec, len(ps))
	}
	for i, p := range ps {
		if p.Inicio.Depois(p.Fim) || p.Exigidos < 1 || p.Feitos < 0 {
			t.Fatalf("modo=%s iter=%d: período[%d] inválido: %+v", a.ModoMeta, iter, i, p)
		}
		if i > 0 && !ps[i-1].Fim.Antes(p.Inicio) {
			t.Fatalf("modo=%s iter=%d: períodos fora de ordem: %+v → %+v", a.ModoMeta, iter, ps[i-1], p)
		}
		if p.Estado == PeriodoPendente && i != len(ps)-1 {
			t.Fatalf("modo=%s iter=%d: período não-final pendente em %d/%d", a.ModoMeta, iter, i, len(ps))
		}
		if (p.Estado == PeriodoCumprido) != (p.Feitos >= p.Exigidos) {
			t.Fatalf("modo=%s iter=%d: estado incoerente com Feitos/Exigidos: %+v", a.ModoMeta, iter, p)
		}
		switch a.ModoMeta {
		case MetaDiaria:
			if p.Inicio != p.Fim || p.Exigidos != 1 || p.Feitos > 1 {
				t.Fatalf("diária iter=%d: período inválido %+v", iter, p)
			}
			if i > 0 && p.Inicio != ps[i-1].Inicio.SomarDias(1) {
				t.Fatalf("diária iter=%d: lacuna entre %s e %s", iter, ps[i-1].Inicio, p.Inicio)
			}
		case MetaDiasFixos:
			if p.Inicio != p.Fim || p.Exigidos != 1 || p.Feitos > 1 {
				t.Fatalf("dias fixos iter=%d: período inválido %+v", iter, p)
			}
			if !metaEm(p.Inicio).DiasSemana.Tem(p.Inicio.DiaSemana()) {
				t.Fatalf("dias fixos iter=%d: emitiu dia não programado %s", iter, p.Inicio)
			}
		case MetaSemanal:
			if p.Inicio != InicioSemana(p.Inicio) || p.Fim != p.Inicio.SomarDias(6) || p.Feitos > 7 {
				t.Fatalf("semanal iter=%d: período semanal inválido %+v", iter, p)
			}
			if i > 0 && p.Inicio != ps[i-1].Inicio.SomarDias(7) {
				t.Fatalf("semanal iter=%d: semanas não contíguas %s → %s", iter, ps[i-1].Inicio, p.Inicio)
			}
		}
	}

	// 4. Consistência entre card da Hoje (dia == hoje) e selo de sequência.
	regsMapa := map[int64]Registros{a.ID: c.registros}
	antMapa := map[int64][]VersaoMeta{a.ID: c.anteriores}
	h := MontarHoje([]Atividade{a}, regsMapa, antMapa, c.hoje, c.hoje)
	card, ok := h.Card(a.ID)
	if !ok {
		t.Fatalf("modo=%s iter=%d: card ausente na Hoje", a.ModoMeta, iter)
	}
	switch a.ModoMeta {
	case MetaSemanal:
		if card.Sequencia.FeitosAtual != card.NaSemana {
			t.Fatalf("semanal iter=%d: selo FeitosAtual=%d != card NaSemana=%d", iter, card.Sequencia.FeitosAtual, card.NaSemana)
		}
		if card.Sequencia.AtualPendente && card.Sequencia.Faltam != card.Meta.VezesSemana-card.NaSemana {
			t.Fatalf("semanal iter=%d: Faltam=%d != X(%d)-NaSemana(%d)", iter, card.Sequencia.Faltam, card.Meta.VezesSemana, card.NaSemana)
		}
		if card.BatidaAntes != (card.Secao == SecaoForaDeHoje) {
			t.Fatalf("semanal iter=%d: BatidaAntes=%v != ForaDeHoje(%v)", iter, card.BatidaAntes, card.Secao == SecaoForaDeHoje)
		}
	case MetaDiaria:
		if card.Secao != SecaoParaHoje || !card.Sequencia.HojeConta {
			t.Fatalf("diária iter=%d: seção=%d HojeConta=%v", iter, card.Secao, card.Sequencia.HojeConta)
		}
		if card.Feito != (card.Sequencia.FeitosAtual == 1) || card.Sequencia.AtualPendente != !card.Feito {
			t.Fatalf("diária iter=%d: feito=%v vs selo=%+v", iter, card.Feito, card.Sequencia)
		}
	case MetaDiasFixos:
		if card.Programado != card.Sequencia.HojeConta || card.Programado != (card.Secao == SecaoParaHoje) {
			t.Fatalf("dias fixos iter=%d: Programado=%v HojeConta=%v Secao=%d", iter, card.Programado, card.Sequencia.HojeConta, card.Secao)
		}
		if card.Programado {
			if card.Feito != (card.Sequencia.FeitosAtual == 1) || card.Sequencia.AtualPendente != !card.Feito {
				t.Fatalf("dias fixos programado iter=%d: feito=%v vs selo=%+v", iter, card.Feito, card.Sequencia)
			}
		} else if card.Sequencia.AtualPendente || card.Sequencia.FeitosAtual != 0 {
			t.Fatalf("dias fixos não programado iter=%d: selo=%+v", iter, card.Sequencia)
		}
	case MetaSemMeta:
		if card.Secao != SecaoParaHoje || h.Resumo != (ResumoHoje{}) {
			t.Fatalf("sem meta iter=%d: seção=%d resumo=%+v", iter, card.Secao, h.Resumo)
		}
	}

	// MontarHoje == MontarHojeSemSequencia + AvaliarSequenciaDe.
	hSem := MontarHojeSemSequencia([]Atividade{a}, regsMapa, antMapa, c.hoje, c.hoje)
	hSem.AvaliarSequenciaDe(a.ID, c.registros, c.anteriores, c.hoje)
	cardSem, _ := hSem.Card(a.ID)
	if cardSem.Sequencia != card.Sequencia || cardSem.NaSemana != card.NaSemana || cardSem.Secao != card.Secao || cardSem.Feito != card.Feito {
		t.Fatalf("modo=%s iter=%d: MontarHoje divergiu de MontarHojeSemSequencia+AvaliarSequenciaDe", a.ModoMeta, iter)
	}

	// 5. Independência de registros posteriores a hoje (RN-07 / §8.4 / §8.5).
	comFuturo := maps.Clone(c.registros)
	for delta := 1; delta <= 14; delta += rng.IntN(4) + 1 {
		comFuturo[c.hoje.SomarDias(delta)] = sortearValor(rng, a.Tipo, a.AlvoDia) + 100
	}
	if ef := AvaliarSequencia(a, metaEm, comFuturo, c.hoje); ef != e {
		t.Fatalf("modo=%s iter=%d: registro futuro alterou sequência: %+v → %+v", a.ModoMeta, iter, e, ef)
	}
	if cf, _ := MontarHoje([]Atividade{a}, map[int64]Registros{a.ID: comFuturo}, antMapa, c.hoje, c.hoje).Card(a.ID); cf.Sequencia != card.Sequencia || cf.NaSemana != card.NaSemana || cf.DiasNoMes != card.DiasNoMes {
		t.Fatalf("modo=%s iter=%d: registro futuro alterou card", a.ModoMeta, iter)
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
		t.Fatalf("modo=%s iter=%d: remover zeros alterou sequência: %+v → %+v", a.ModoMeta, iter, e, ez)
	}
	if ez := AvaliarSequencia(a, metaEm, comZeros, c.hoje); ez != e {
		t.Fatalf("modo=%s iter=%d: adicionar zeros alterou sequência: %+v → %+v", a.ModoMeta, iter, e, ez)
	}

	// Fechou é idempotente (repetir o mesmo card nunca celebra de novo).
	if Fechou(card, card) != FechouNada {
		t.Fatalf("modo=%s iter=%d: Fechou(card, card) deveria ser FechouNada", a.ModoMeta, iter)
	}

	// 7. Seção na Hoje não muda ao fazer ou desfazer check-in no próprio dia (RN-16).
	secAntes := SecaoHoje(metaEm, c.hoje, c.hoje, c.registros)
	rZeradoHoje := maps.Clone(c.registros)
	rZeradoHoje[c.hoje] = 0
	rAltoHoje := maps.Clone(c.registros)
	rAltoHoje[c.hoje] = max(a.AlvoDia, 100) + 500
	if SecaoHoje(metaEm, c.hoje, c.hoje, rZeradoHoje) != secAntes || SecaoHoje(metaEm, c.hoje, c.hoje, rAltoHoje) != secAntes {
		t.Fatalf("modo=%s iter=%d: check-in no dia alterou SecaoHoje", a.ModoMeta, iter)
	}

	// 8. Monotonicidade: aumentar o valor em um dia <= hoje nunca diminui
	// sequência nem recorde.
	diaAlvo := c.hoje.SomarDias(-rng.IntN(15))
	rMais := maps.Clone(c.registros)
	rMais[diaAlvo] = max(rMais[diaAlvo], 0) + max(metaEm(diaAlvo).AlvoDia, 100)
	eMais := AvaliarSequencia(a, metaEm, rMais, c.hoje)
	if eMais.Atual < e.Atual || eMais.Recorde < e.Recorde {
		t.Fatalf("modo=%s iter=%d: aumentar valor em %s reduziu sequência/recorde: %+v → %+v", a.ModoMeta, iter, diaAlvo, e, eMais)
	}

	// 9. MetaDaEpoca sem versões == MetaUnica(a.Meta()) (RN-14); com versões,
	// fronteiras respeitadas.
	if len(c.anteriores) == 0 {
		for _, d := range []Data{c.janelaIni.SomarDias(-30), a.MetaDesde.SomarDias(-1), a.MetaDesde, c.hoje} {
			if got := metaEm(d); got != a.Meta() {
				t.Fatalf("iter=%d: MetaDaEpoca sem versões em %s = %+v, quero %+v", iter, d, got, a.Meta())
			}
		}
		if eu := AvaliarSequencia(a, MetaUnica(a.Meta()), c.registros, c.hoje); eu != e {
			t.Fatalf("iter=%d: MetaDaEpoca sem versões divergiu de MetaUnica: %+v × %+v", iter, e, eu)
		}
	} else {
		primeira := c.anteriores[0]
		if got := metaEm(primeira.Desde.SomarDias(-5)); got != primeira.Meta {
			t.Fatalf("iter=%d: antes da 1ª versão devolveu %+v, quero %+v", iter, got, primeira.Meta)
		}
		for _, v := range c.anteriores {
			if got := metaEm(v.Desde); got != v.Meta {
				t.Fatalf("iter=%d: em Desde(%s) devolveu %+v, quero %+v", iter, v.Desde, got, v.Meta)
			}
			if got := metaEm(v.Ate.SomarDias(-1)); got != v.Meta {
				t.Fatalf("iter=%d: em Ate-1(%s) devolveu %+v, quero %+v", iter, v.Ate.SomarDias(-1), got, v.Meta)
			}
		}
		if got := metaEm(a.MetaDesde); got != a.Meta() {
			t.Fatalf("iter=%d: em MetaDesde(%s) devolveu %+v, quero %+v", iter, a.MetaDesde, got, a.Meta())
		}
		if got := metaEm(c.hoje); got != a.Meta() {
			t.Fatalf("iter=%d: em hoje(%s) devolveu %+v, quero %+v", iter, c.hoje, got, a.Meta())
		}
	}
}

// Listas arbitrárias de Periodo (inclusive com PeriodoPendente fora do fim) e
// combinações adversariais de SequenciaDesde / MetaDesde nunca podem violar
// recorde ≥ sequência ≥ 0.
func TestPropriedade_PeriodosEEntradasAdversariais(t *testing.T) {
	rng := rand.New(rand.NewPCG(98765, 43210))
	estados := []EstadoPeriodo{PeriodoCumprido, PeriodoNaoCumprido, PeriodoPendente}

	for iter := range 2000 {
		n := rng.IntN(60)
		ps := make([]Periodo, n)
		for i := range n {
			ps[i].Estado = estados[rng.IntN(len(estados))]
		}
		seq, rec := Sequencia(ps), Recorde(ps)
		if rec < seq || seq < 0 || seq > n || rec > n {
			t.Fatalf("lista arbitrária iter=%d (len=%d): seq=%d rec=%d", iter, n, seq, rec)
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
			t.Fatalf("adversarial iter=%d: recorde=%d < sequencia=%d (%+v)", iter, e.Recorde, e.Atual, e)
		}
	}
}

// RN-22: invariantes do ResumoHoje com múltiplas atividades de todos os modos e tipos.
func TestPropriedade_ResumoHoje(t *testing.T) {
	rng := rand.New(rand.NewPCG(112233, 445566))

	for iter := range 300 {
		hoje := NovaData(2026, time.January, 1).SomarDias(rng.IntN(900))
		nAtiv := rng.IntN(12) + 1
		atividades := make([]Atividade, 0, nAtiv)
		regs := make(map[int64]Registros, nAtiv)
		anteriores := make(map[int64][]VersaoMeta, nAtiv)

		for i := range nAtiv {
			tipo := TiposRegistro[rng.IntN(len(TiposRegistro))]
			modo := ModosMeta[rng.IntN(len(ModosMeta))]
			c := gerarCenarioParaHoje(rng, tipo, modo, hoje)
			c.atividade.ID = int64(i + 1)
			atividades = append(atividades, c.atividade)
			regs[c.atividade.ID] = c.registros
			anteriores[c.atividade.ID] = c.anteriores
		}

		h := MontarHoje(atividades, regs, anteriores, hoje, hoje)
		if len(h.ParaHoje)+len(h.ForaDeHoje) != len(atividades) {
			t.Fatalf("iter=%d: total de cards %d != %d", iter, len(h.ParaHoje)+len(h.ForaDeHoje), len(atividades))
		}
		esperadoTotal, esperadoFeitas := 0, 0
		for _, c := range h.ParaHoje {
			if c.Meta.Modo != MetaSemMeta {
				esperadoTotal++
				if c.Feito {
					esperadoFeitas++
				}
			}
			if c.Sequencia.Recorde < c.Sequencia.Atual || c.Sequencia.Atual < 0 {
				t.Fatalf("iter=%d atividade=%d: recorde < sequência", iter, c.Atividade.ID)
			}
		}
		for _, c := range h.ForaDeHoje {
			if c.Sequencia.Recorde < c.Sequencia.Atual || c.Sequencia.Atual < 0 {
				t.Fatalf("iter=%d atividade=%d: recorde < sequência", iter, c.Atividade.ID)
			}
		}
		if h.Resumo.Total != esperadoTotal || h.Resumo.Feitas != esperadoFeitas {
			t.Fatalf("iter=%d: resumo=%+v, quero %d de %d", iter, h.Resumo, esperadoFeitas, esperadoTotal)
		}
		if h.Resumo.TudoFeito() != (esperadoTotal > 0 && esperadoFeitas == esperadoTotal) {
			t.Fatalf("iter=%d: TudoFeito incoerente: %+v", iter, h.Resumo)
		}
	}
}
