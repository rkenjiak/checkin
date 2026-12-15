package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"checkin/internal/domain"
	"checkin/internal/store/db"
)

func paraAtividade(a db.Atividade) domain.Atividade {
	return domain.Atividade{
		ID:           a.ID,
		UsuarioID:    a.UsuarioID,
		Nome:         a.Nome,
		Descricao:    a.Descricao,
		Frequencia:   domain.Frequencia(a.Frequencia),
		Meta:         int(a.Meta),
		CriadoEm:     deMs(a.CriadoEm),
		AtualizadoEm: deMs(a.AtualizadoEm),
	}
}

// ListarAtividades devolve as atividades do usuário em ordem alfabética.
func (s *Store) ListarAtividades(ctx context.Context, usuarioID int64) ([]domain.Atividade, error) {
	linhas, err := s.q.ListarAtividades(ctx, usuarioID)
	if err != nil {
		return nil, fmt.Errorf("listar atividades: %w", err)
	}
	out := make([]domain.Atividade, len(linhas))
	for i, l := range linhas {
		out[i] = paraAtividade(l)
	}
	return out, nil
}

// ObterAtividade devolve domain.ErrNaoEncontrado se a atividade não existir
// ou for de outro usuário.
func (s *Store) ObterAtividade(ctx context.Context, usuarioID, id int64) (domain.Atividade, error) {
	a, err := s.q.ObterAtividade(ctx, db.ObterAtividadeParams{ID: id, UsuarioID: usuarioID})
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Atividade{}, domain.ErrNaoEncontrado
	}
	if err != nil {
		return domain.Atividade{}, fmt.Errorf("obter atividade %d: %w", id, err)
	}
	return paraAtividade(a), nil
}

// CriarAtividade grava uma atividade já validada. Conta e insere na mesma
// transação para que o limite por usuário não seja furado por requisições
// simultâneas.
func (s *Store) CriarAtividade(ctx context.Context, usuarioID int64, d domain.DadosAtividade) (domain.Atividade, error) {
	var criada db.Atividade
	err := s.emTransacao(ctx, func(q *db.Queries) error {
		qtd, err := q.ContarAtividades(ctx, usuarioID)
		if err != nil {
			return fmt.Errorf("contar atividades: %w", err)
		}
		if err := domain.PodeCriarAtividade(int(qtd)); err != nil {
			return err
		}
		criada, err = q.CriarAtividade(ctx, db.CriarAtividadeParams{
			UsuarioID:  usuarioID,
			Nome:       d.Nome,
			Descricao:  d.Descricao,
			Frequencia: string(d.Frequencia),
			Meta:       int64(d.Meta),
			Agora:      s.agoraMs(),
		})
		if violaUnicidade(err) {
			return domain.ErrNomeDuplicado
		}
		if err != nil {
			return fmt.Errorf("criar atividade: %w", err)
		}
		return nil
	})
	if err != nil {
		return domain.Atividade{}, err
	}
	return paraAtividade(criada), nil
}

// AtualizarAtividade substitui os dados de uma atividade do usuário.
func (s *Store) AtualizarAtividade(ctx context.Context, usuarioID, id int64, d domain.DadosAtividade) (domain.Atividade, error) {
	a, err := s.q.AtualizarAtividade(ctx, db.AtualizarAtividadeParams{
		ID:         id,
		UsuarioID:  usuarioID,
		Nome:       d.Nome,
		Descricao:  d.Descricao,
		Frequencia: string(d.Frequencia),
		Meta:       int64(d.Meta),
		Agora:      s.agoraMs(),
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return domain.Atividade{}, domain.ErrNaoEncontrado
	case violaUnicidade(err):
		return domain.Atividade{}, domain.ErrNomeDuplicado
	case err != nil:
		return domain.Atividade{}, fmt.Errorf("atualizar atividade %d: %w", id, err)
	}
	return paraAtividade(a), nil
}

// ExcluirAtividade remove a atividade; domain.ErrNaoEncontrado se não existir.
func (s *Store) ExcluirAtividade(ctx context.Context, usuarioID, id int64) error {
	n, err := s.q.ExcluirAtividade(ctx, db.ExcluirAtividadeParams{ID: id, UsuarioID: usuarioID})
	if err != nil {
		return fmt.Errorf("excluir atividade %d: %w", id, err)
	}
	if n == 0 {
		return domain.ErrNaoEncontrado
	}
	return nil
}
