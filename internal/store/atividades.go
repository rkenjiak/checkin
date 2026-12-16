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

// CriarAtividade grava uma atividade já validada. A contagem do limite e a
// inserção são um comando só (INSERT ... SELECT ... WHERE), atômico sem
// transação: requisições simultâneas não furam o limite, e funciona no Turso
// por HTTP, que não tem transação interativa.
func (s *Store) CriarAtividade(ctx context.Context, usuarioID int64, d domain.DadosAtividade) (domain.Atividade, error) {
	criada, err := s.q.CriarAtividade(ctx, db.CriarAtividadeParams{
		UsuarioID:  usuarioID,
		Nome:       d.Nome,
		Descricao:  d.Descricao,
		Frequencia: string(d.Frequencia),
		Meta:       int64(d.Meta),
		Agora:      s.agoraMs(),
		Limite:     domain.MaxAtividadesPorUsuario,
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return domain.Atividade{}, domain.ErrLimiteAtividades
	case violaUnicidade(err):
		return domain.Atividade{}, domain.ErrNomeDuplicado
	case err != nil:
		return domain.Atividade{}, fmt.Errorf("criar atividade: %w", err)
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
