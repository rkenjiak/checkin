package app

import (
	"context"
	"fmt"

	"checkin/internal/domain"
)

// MaxDiasHistorico é o maior período de HistoricoPeriodo, inclusive
// (docs/MCP.md §5.3).
const MaxDiasHistorico = 31

// ErrIntervaloInvalido: início depois do fim ou período maior que
// MaxDiasHistorico.
var ErrIntervaloInvalido = &domain.ErroRegra{
	Mensagem: fmt.Sprintf("Intervalo inválido: o início vem antes do fim, em até %d dias.", MaxDiasHistorico),
}

// Periodo é o histórico de um período de dias (inclusive), cada dia com a
// meta da época (RN-14, RN-15, Q7).
type Periodo struct {
	Inicio, Fim domain.Data
	Atividades  []HistoricoPeriodo
}

// HistoricoPeriodo é uma atividade no período.
type HistoricoPeriodo struct {
	Atividade domain.Atividade
	// Anteriores são as versões anteriores da meta (a meta de cada dia).
	Anteriores []domain.VersaoMeta
	// Sequencia é a sequência e o recorde em hoje (RF-10).
	Sequencia domain.EstadoSequencia
	// Dias são os dias do período, em ordem.
	Dias []domain.DiaCalendario
	// Cumpridos são os dias do período que cumpriram o alvo (DiaFeito).
	Cumpridos int
}

// HistoricoPeriodo lê o histórico de inicio a fim (inclusive; de
// 2000-01-01 a hoje, no máximo MaxDiasHistorico dias), sem N+1 (RNF-04):
//
//   - com atividadeID, só ela, ativa ou arquivada: a atividade, as metas
//     anteriores e os registros dela (três consultas); ≤ 0 é
//     domain.ErrNaoEncontrado;
//   - com atividadeID nil, todas as ativas e, depois delas, as arquivadas
//     com registro no período (docs/MCP.md §5.3): as ativas com as metas
//     anteriores, os registros delas e as arquivadas já com as metas e os
//     registros (três consultas; duas sem atividade ativa).
//
// Todo o histórico é lido (a sequência e o recorde olham desde o primeiro
// registro, RN-19, RN-20); cada dia é avaliado com a meta da época, sem
// contagem de "falhas" (P2). Recusa (domain.ErroRegra): datas inválidas
// (RN-07) e ErrIntervaloInvalido; atividade de outro usuário:
// domain.ErrNaoEncontrado.
func (s *Servico) HistoricoPeriodo(ctx context.Context, usuarioID int64, inicio, fim domain.Data, atividadeID *int64, hoje domain.Data) (Periodo, error) {
	if err := conferirData(inicio, hoje); err != nil {
		return Periodo{}, err
	}
	if err := conferirData(fim, hoje); err != nil {
		return Periodo{}, err
	}
	if fim.Antes(inicio) || !fim.Antes(inicio.SomarDias(MaxDiasHistorico)) {
		return Periodo{}, ErrIntervaloInvalido
	}
	p := Periodo{Inicio: inicio, Fim: fim}
	if atividadeID != nil {
		if *atividadeID <= 0 {
			return Periodo{}, domain.ErrNaoEncontrado
		}
		a, err := s.store.ObterAtividade(ctx, usuarioID, *atividadeID)
		if err != nil {
			return Periodo{}, err
		}
		h, err := s.LerHistoricoAtividade(ctx, usuarioID, a)
		if err != nil {
			return Periodo{}, err
		}
		p.Atividades = []HistoricoPeriodo{historicoNoPeriodo(a, h.Anteriores, h.Registros, inicio, fim, hoje)}
		return p, nil
	}
	d, err := s.lerHoje(ctx, usuarioID, domain.DataMinimaCheckin)
	if err != nil {
		return Periodo{}, err
	}
	arquivadas, antArquivadas, regArquivadas, err := s.store.ListarArquivadasComRegistro(ctx, usuarioID, inicio, fim)
	if err != nil {
		return Periodo{}, err
	}
	p.Atividades = make([]HistoricoPeriodo, 0, len(d.atividades)+len(arquivadas))
	for _, a := range d.atividades {
		p.Atividades = append(p.Atividades, historicoNoPeriodo(a, d.anteriores[a.ID], d.registros[a.ID], inicio, fim, hoje))
	}
	for _, a := range arquivadas {
		p.Atividades = append(p.Atividades, historicoNoPeriodo(a, antArquivadas[a.ID], regArquivadas[a.ID], inicio, fim, hoje))
	}
	return p, nil
}

func historicoNoPeriodo(a domain.Atividade, anteriores []domain.VersaoMeta, r domain.Registros, inicio, fim, hoje domain.Data) HistoricoPeriodo {
	if r == nil {
		r = domain.Registros{}
	}
	metaEm := domain.MetaDaEpoca(a, anteriores)
	h := HistoricoPeriodo{
		Atividade:  a,
		Anteriores: anteriores,
		Sequencia:  domain.AvaliarSequencia(a, metaEm, r, hoje),
	}
	desde := domain.InicioAvaliacao(domain.Data{}, r)
	for d := inicio; !d.Depois(fim); d = d.SomarDias(1) {
		dia := domain.DiaCalendario{
			Data:   d,
			Estado: domain.StatusDia(metaEm, r, desde, d, hoje),
			Valor:  r[d],
			Meta:   domain.MetaDoCard(metaEm, d, hoje),
			Hoje:   d == hoje,
		}
		if dia.Estado == domain.DiaFeito {
			h.Cumpridos++
		}
		h.Dias = append(h.Dias, dia)
	}
	return h
}
