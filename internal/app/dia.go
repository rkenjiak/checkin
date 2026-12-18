package app

import (
	"context"

	"checkin/internal/domain"
)

// Dia é a Hoje de uma data (RF-07): os cards nas duas seções, com a
// sequência de cada atividade em hoje, e o que a tela precisa saber quando
// não há o que mostrar.
type Dia struct {
	domain.Hoje
	// Arquivadas: quantas atividades arquivadas o usuário tem. Só é contado
	// sem atividade ativa (primeiro uso ou "só arquivadas"); senão, 0.
	Arquivadas int
	// NenhumCheckin: o usuário não registrou nada em atividade nenhuma,
	// ativa ou arquivada (a dica inline, RF-07). Só é consultado quando há
	// atividade ativa e nenhuma tem registro; sem ativa, false.
	NenhumCheckin bool
	// Estados é o estado do dia de cada atividade ativa, por ID (feito,
	// parcial, não cumprido, pendente, extra ou neutro), com a meta da época
	// e o início da avaliação (RN-19), como no calendário: distingue "não
	// cumprido" de "sem registro" (docs/MCP.md §5.1).
	Estados map[int64]domain.EstadoDia
}

// LerDia monta a Hoje de dia (de 2000-01-01 a hoje) em no máximo três
// consultas, sem N+1 (RNF-04): as atividades ativas já com as versões
// anteriores da meta de cada uma, todos os registros delas e, só quando o
// que foi lido não basta, uma 3ª barata: sem atividade ativa (os registros
// nem são lidos), quantas arquivadas; com ativas e nenhum registro nelas, se
// há algum check-in (pode haver nas arquivadas). Seções, progresso, resumo,
// sequência e recorde em Go puro, cada dia com a meta da época (RN-14,
// RN-15, Q7); a sequência é sempre a de hoje.
func (s *Servico) LerDia(ctx context.Context, usuarioID int64, dia, hoje domain.Data) (Dia, error) {
	if err := conferirData(dia, hoje); err != nil {
		return Dia{}, err
	}
	d, err := s.lerHoje(ctx, usuarioID, domain.DataMinimaCheckin)
	if err != nil {
		return Dia{}, err
	}
	out := Dia{
		Hoje:    domain.MontarHoje(d.atividades, d.registros, d.anteriores, dia, hoje),
		Estados: make(map[int64]domain.EstadoDia, len(d.atividades)),
	}
	for _, a := range d.atividades {
		out.Estados[a.ID] = estadoDoDia(domain.MetaDaEpoca(a, d.anteriores[a.ID]), d.registros[a.ID], dia, hoje)
	}
	switch {
	case len(d.atividades) == 0:
		if out.Arquivadas, err = s.store.ContarArquivadas(ctx, usuarioID); err != nil {
			return Dia{}, err
		}
	case len(d.registros) == 0:
		tem, err := s.store.TemCheckin(ctx, usuarioID)
		if err != nil {
			return Dia{}, err
		}
		out.NenhumCheckin = !tem
	}
	return out, nil
}

// LerDiaSemSequencia monta os cards da Hoje de dia sem a sequência (que
// olha todo o histórico): lê só a janela do dia (domain.InicioJanelaHoje),
// em duas consultas. Para quem não mostra o selo (folha [⋯], campo com
// erro). O dia é exibido com a meta vigente nele (RN-14).
func (s *Servico) LerDiaSemSequencia(ctx context.Context, usuarioID int64, dia, hoje domain.Data) (domain.Hoje, error) {
	if err := conferirData(dia, hoje); err != nil {
		return domain.Hoje{}, err
	}
	d, err := s.lerHoje(ctx, usuarioID, domain.InicioJanelaHoje(dia))
	if err != nil {
		return domain.Hoje{}, err
	}
	return domain.MontarHojeSemSequencia(d.atividades, d.registros, d.anteriores, dia, hoje), nil
}

// dadosHoje são as duas leituras da Hoje: atividades ativas com as versões
// anteriores da meta de cada uma (anteriores, por ID: a meta da época de
// cada dia, RN-14) e o histórico de registros delas desde desde:
// DataMinimaCheckin quando a sequência é avaliada (ela começa no primeiro
// registro, RN-19; o recorde olha o histórico inteiro, RN-20), senão só a
// janela do dia (InicioJanelaHoje).
type dadosHoje struct {
	atividades []domain.Atividade
	anteriores map[int64][]domain.VersaoMeta
	registros  map[int64]domain.Registros // nunca nil
}

func (s *Servico) lerHoje(ctx context.Context, usuarioID int64, desde domain.Data) (dadosHoje, error) {
	atividades, anteriores, err := s.store.ListarAtividadesComMetas(ctx, usuarioID)
	if err != nil {
		return dadosHoje{}, err
	}
	if len(atividades) == 0 {
		// Sem atividade ativa não há card: os registros não importam.
		return dadosHoje{anteriores: anteriores, registros: map[int64]domain.Registros{}}, nil
	}
	registros, err := s.store.ListarCheckinsDesde(ctx, usuarioID, desde)
	if err != nil {
		return dadosHoje{}, err
	}
	return dadosHoje{atividades: atividades, anteriores: anteriores, registros: registros}, nil
}
