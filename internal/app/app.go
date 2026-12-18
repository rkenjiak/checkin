// Package app tem os casos de uso compartilhados entre a web e o servidor
// MCP: ler o dia (a Hoje de qualquer data), listar atividades, o histórico de
// um período, registrar um check-in e definir o total de um dia (correção
// retroativa). Cada caso de uso orquestra store e domain com as mesmas
// regras para os dois lados (meta da época, delta no piso/teto, sequência
// recuperada, zero N+1), sem conhecer HTTP: quem chama lê a entrada (form ou
// JSON), valida o formato com o domínio e formata a saída.
//
// O relógio é do Servico: Hoje() é chamado uma vez por operação (RN-01) e a
// data passa adiante, para a validação de quem chama e o caso de uso verem o
// mesmo dia mesmo na virada da meia-noite.
package app

import (
	"context"
	"time"

	"checkin/internal/domain"
	"checkin/internal/store"
)

// Servico reúne os casos de uso sobre um store e um relógio.
type Servico struct {
	store *store.Store
	agora func() time.Time
}

// Novo cria o serviço. agora nil = time.Now; os testes injetam um fixo.
func Novo(s *store.Store, agora func() time.Time) *Servico {
	if agora == nil {
		agora = time.Now
	}
	return &Servico{store: s, agora: agora}
}

// Hoje é a data de São Paulo agora (RN-01). Cada operação chama uma vez e
// passa adiante: o domínio não lê o relógio.
func (s *Servico) Hoje() domain.Data { return domain.DataDe(s.agora()) }

// ObterAtividade lê uma atividade do usuário, ativa ou arquivada.
// domain.ErrNaoEncontrado se não existe ou é de outro usuário.
func (s *Servico) ObterAtividade(ctx context.Context, usuarioID, id int64) (domain.Atividade, error) {
	return s.store.ObterAtividade(ctx, usuarioID, id)
}

// ListarAtividades devolve as atividades ativas do usuário em ordem
// alfabética (Q5) e, com incluirArquivadas, as arquivadas depois delas. Uma
// consulta (duas com as arquivadas).
func (s *Servico) ListarAtividades(ctx context.Context, usuarioID int64, incluirArquivadas bool) ([]domain.Atividade, error) {
	ativas, err := s.store.ListarAtividades(ctx, usuarioID)
	if err != nil || !incluirArquivadas {
		return ativas, err
	}
	arquivadas, err := s.store.ListarArquivadas(ctx, usuarioID)
	if err != nil {
		return nil, err
	}
	return append(ativas, arquivadas...), nil
}

// HistoricoAtividade são as versões anteriores da meta de uma atividade e
// todo o histórico de registros dela: a meta da época de cada dia (RN-14) e
// a sequência e o recorde (RN-19, RN-20).
type HistoricoAtividade struct {
	Anteriores []domain.VersaoMeta
	Registros  domain.Registros // nunca nil
}

// LerHistoricoAtividade lê o histórico da atividade a (ativa ou arquivada)
// do usuário: duas consultas.
func (s *Servico) LerHistoricoAtividade(ctx context.Context, usuarioID int64, a domain.Atividade) (HistoricoAtividade, error) {
	anteriores, err := s.store.ListarMetasAnteriores(ctx, usuarioID, a.ID)
	if err != nil {
		return HistoricoAtividade{}, err
	}
	registros, err := s.store.ListarCheckinsAtividade(ctx, usuarioID, a.ID)
	if err != nil {
		return HistoricoAtividade{}, err
	}
	if registros == nil {
		registros = domain.Registros{}
	}
	return HistoricoAtividade{Anteriores: anteriores, Registros: registros}, nil
}

// conferirData confere 2000-01-01 ≤ d ≤ hoje (RN-07), com os mesmos erros
// de domain.ValidarDataCheckin.
func conferirData(d, hoje domain.Data) error {
	switch {
	case d.Zero():
		return domain.ErrCheckinData
	case d.Depois(hoje):
		return domain.ErrCheckinFuturo
	case d.Antes(domain.DataMinimaCheckin):
		return domain.ErrCheckinDataAntiga
	}
	return nil
}
