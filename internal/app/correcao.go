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
	// SequenciaAntes é a sequência em hoje antes da correção.
	SequenciaAntes domain.EstadoSequencia
	// Recuperada: a correção religou a sequência (RF-12, E7).
	Recuperada bool
	// Eventos: dia ou semana fechados, novo recorde e sequência recuperada.
	// Sem TUDO_FEITO_HOJE: a correção só lê a atividade corrigida.
	Eventos []Evento
}

// DefinirTotalDia define o total do dia de a (correção retroativa, RF-12):
// o estado do Sim/não (0 ou 100) ou o total de Contagem e Quantidade (de 0
// ao teto do tipo; 0 zera o dia). a vem lida por quem chama (outro usuário
// já respondido); hoje é calculado uma vez na operação (RN-01). Recusa
// (domain.ErroRegra): data inválida, futura ou antiga (RN-07; antes da
// criação é aceito, RN-19/E12), arquivada (RN-08) e total fora do tipo. Do
// store: ErrNaoEncontrado e ErrAtividadeArquivada.
//
// Três consultas: as metas anteriores e os registros da atividade (antes de
// gravar: a sequência de antes, para saber se a correção a religou) e a
// gravação.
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
	h, err := s.LerHistoricoAtividade(ctx, usuarioID, a)
	if err != nil {
		return ResultadoCorrecao{}, err
	}
	total, err = s.store.DefinirCheckin(ctx, usuarioID, a.ID, dia, total)
	if err != nil {
		return ResultadoCorrecao{}, err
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
	}
	res.Recuperada = domain.SequenciaRecuperada(res.SequenciaAntes, res.Historico.Hoje.Sequencia)
	res.CardAntes = cardDoDia(a, h.Anteriores, h.Registros, dia, hoje)
	res.Card = cardDoDia(a, h.Anteriores, depois, dia, hoje)
	res.Card.Sequencia = res.Historico.Hoje.Sequencia

	switch domain.Fechou(res.CardAntes, res.Card) {
	case domain.FechouDia:
		res.Eventos = append(res.Eventos, EventoMetaDiaFechada)
	case domain.FechouSemana:
		res.Eventos = append(res.Eventos, EventoSemanaCumprida)
	}
	if novoRecorde(res.SequenciaAntes, res.Card.Sequencia) {
		res.Eventos = append(res.Eventos, EventoNovoRecorde)
	}
	if res.Recuperada {
		res.Eventos = append(res.Eventos, EventoSequenciaRecuperada)
	}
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
