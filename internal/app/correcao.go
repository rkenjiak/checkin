package app

import (
	"context"
	"maps"

	"checkin/internal/domain"
)

// ResultadoCorrecao é o recibo de DefinirTotalDia.
type ResultadoCorrecao struct {
	// TotalAnterior é o total lido antes de gravar; TotalNovo, o gravado.
	TotalAnterior, TotalNovo domain.Centesimos
	// Anteriores são as versões anteriores da meta da atividade (lidas
	// para a meta da época).
	Anteriores []domain.VersaoMeta
	// Registros é todo o histórico depois da correção.
	Registros domain.Registros
	// Historico é a página da atividade no mês do dia corrigido, depois da
	// correção (o card de hoje tem a sequência atual).
	Historico domain.Historico
	// CardAntes e Card são o card da atividade no dia corrigido antes e
	// depois (com a meta da época e, no Card, a sequência em hoje).
	CardAntes, Card domain.CardHoje
	// EstadoAntes e Estado são o estado do dia corrigido antes e depois,
	// como no calendário (domain.StatusDia).
	EstadoAntes, Estado domain.EstadoDia
	// SequenciaAntes é a sequência em hoje antes da correção.
	SequenciaAntes domain.EstadoSequencia
	// Recuperada: a correção religou a sequência (RF-12, E7).
	Recuperada bool
	// Eventos: dia ou semana fechados, novo recorde, "Tudo feito hoje"
	// (só quando o dia corrigido é hoje) e sequência recuperada.
	Eventos []Evento
}

// DefinirTotalDia define o total do dia de a (correção retroativa, RF-12):
// o estado do Sim/não (0 ou 100) ou o total de Contagem e Quantidade (de 0
// ao teto do tipo; 0 zera o dia). a vem lida por quem chama (outro usuário
// já respondido); hoje é calculado uma vez na operação (RN-01). Recusa
// (domain.ErroRegra): data inválida, futura ou antiga (RN-07; antes da
// criação é aceito, RN-19/E12), arquivada (domain.ErrCheckinArquivada,
// RN-08, também quando arquivada entre a leitura e o comando) e total fora
// do tipo (domain.ErrCheckinAcao). Do store: domain.ErrNaoEncontrado.
//
// Três consultas: duas leituras antes de gravar (a sequência de antes,
// para saber se a correção a religou) e a gravação. Num dia passado, as
// metas anteriores e os registros só da atividade; em hoje, as ativas com
// as metas e os registros de todas (o mesmo custo), para o "Tudo feito
// hoje" que a correção pode fechar.
func (s *Servico) DefinirTotalDia(ctx context.Context, usuarioID int64, a domain.Atividade, dia domain.Data, total domain.Centesimos, hoje domain.Data) (ResultadoCorrecao, error) {
	if err := conferirData(dia, hoje); err != nil {
		return ResultadoCorrecao{}, err
	}
	if a.Arquivada() {
		return ResultadoCorrecao{}, domain.ErrCheckinArquivada
	}
	if !totalDoTipo(a.Tipo, total) {
		return ResultadoCorrecao{}, domain.ErrCheckinAcao
	}

	var h HistoricoAtividade
	var todas dadosHoje // só em hoje
	if dia == hoje {
		var err error
		if todas, err = s.lerHoje(ctx, usuarioID, domain.DataMinimaCheckin); err != nil {
			return ResultadoCorrecao{}, err
		}
		h = HistoricoAtividade{Anteriores: todas.anteriores[a.ID], Registros: todas.registros[a.ID]}
		if h.Registros == nil {
			h.Registros = domain.Registros{}
		}
	} else {
		var err error
		if h, err = s.LerHistoricoAtividade(ctx, usuarioID, a); err != nil {
			return ResultadoCorrecao{}, err
		}
	}
	total, err := s.store.DefinirCheckin(ctx, usuarioID, a.ID, dia, total)
	if err != nil {
		return ResultadoCorrecao{}, erroGravacao(err)
	}

	metaEm := domain.MetaDaEpoca(a, h.Anteriores)
	depois := maps.Clone(h.Registros)
	depois[dia] = total
	res := ResultadoCorrecao{
		TotalAnterior:  h.Registros[dia],
		TotalNovo:      total,
		Anteriores:     h.Anteriores,
		Registros:      depois,
		Historico:      domain.MontarHistorico(a, h.Anteriores, depois, domain.InicioMes(dia), hoje),
		SequenciaAntes: domain.AvaliarSequencia(a, metaEm, h.Registros, hoje),
		EstadoAntes:    estadoDoDia(metaEm, h.Registros, dia, hoje),
		Estado:         estadoDoDia(metaEm, depois, dia, hoje),
	}
	res.Recuperada = domain.SequenciaRecuperada(res.SequenciaAntes, res.Historico.Hoje.Sequencia)
	res.CardAntes = cardDoDia(a, h.Anteriores, h.Registros, dia, hoje)
	res.Card = cardDoDia(a, h.Anteriores, depois, dia, hoje)
	res.Card.Sequencia = res.Historico.Hoje.Sequencia

	seg := domain.InicioSemana(dia)
	t := transicao{
		diaFechado:    domain.Fechou(res.CardAntes, res.Card) == domain.FechouDia,
		semanaFechada: !domain.SemanaCumprida(metaEm, h.Registros, seg, hoje) && domain.SemanaCumprida(metaEm, depois, seg, hoje),
		novoRecorde:   novoRecorde(res.SequenciaAntes, res.Card.Sequencia),
		recuperada:    res.Recuperada,
	}
	if dia == hoje {
		resumoAntes := domain.MontarHojeSemSequencia(todas.atividades, todas.registros, todas.anteriores, hoje, hoje).Resumo
		todas.registros[a.ID] = depois
		resumoDepois := domain.MontarHojeSemSequencia(todas.atividades, todas.registros, todas.anteriores, hoje, hoje).Resumo
		t.tudoFeito = !resumoAntes.TudoFeito() && resumoDepois.TudoFeito()
	}
	res.Eventos = eventos(t)
	return res, nil
}

// cardDoDia é o card de a no dia, sem a sequência, com a meta da época.
func cardDoDia(a domain.Atividade, anteriores []domain.VersaoMeta, r domain.Registros, dia, hoje domain.Data) domain.CardHoje {
	v := domain.MontarHojeSemSequencia([]domain.Atividade{a},
		map[int64]domain.Registros{a.ID: r}, map[int64][]domain.VersaoMeta{a.ID: anteriores}, dia, hoje)
	c, _ := v.Card(a.ID)
	return c
}

// totalDoTipo: o total cabe no tipo (Sim/não: 0 ou 100; Contagem, inteiro
// de 0 ao teto; Quantidade, de 0 ao teto). domain.LerFeito e
// domain.LerTotalDia já garantem isso a partir do texto.
func totalDoTipo(t domain.TipoRegistro, v domain.Centesimos) bool {
	switch t {
	case domain.TipoSimNao:
		return v == domain.ValorFeito || v == domain.ValorNaoFeito
	case domain.TipoContagem:
		return v >= 0 && v <= domain.TetoDia(t) && v.Inteiro()
	case domain.TipoQuantidade:
		return v >= 0 && v <= domain.TetoDia(t)
	}
	return false
}
