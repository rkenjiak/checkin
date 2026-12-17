package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"checkin/internal/domain"
	"checkin/internal/store/db"
)

func paraAtividade(a db.Atividade) (domain.Atividade, error) {
	valores, err := domain.LerValoresRapidos(a.ValoresRapidos)
	if err != nil {
		return domain.Atividade{}, fmt.Errorf("atividade %d: %w", a.ID, err)
	}
	metaDesde, err := domain.ParseData(a.MetaDesde)
	if err != nil {
		return domain.Atividade{}, fmt.Errorf("atividade %d: meta_desde: %w", a.ID, err)
	}
	var sequenciaDesde domain.Data
	if a.SequenciaDesde.Valid {
		if sequenciaDesde, err = domain.ParseData(a.SequenciaDesde.String); err != nil {
			return domain.Atividade{}, fmt.Errorf("atividade %d: sequencia_desde: %w", a.ID, err)
		}
	}
	var arquivadaEm time.Time
	if a.ArquivadaEm.Valid {
		arquivadaEm = deMs(a.ArquivadaEm.Int64)
	}
	return domain.Atividade{
		ID:             a.ID,
		UsuarioID:      a.UsuarioID,
		Nome:           a.Nome,
		Descricao:      a.Descricao,
		Tipo:           domain.TipoRegistro(a.Tipo),
		Unidade:        a.Unidade,
		ValoresRapidos: valores,
		ModoMeta:       domain.ModoMeta(a.ModoMeta),
		AlvoDia:        domain.Centesimos(a.AlvoDia.Int64),
		VezesSemana:    int(a.VezesSemana.Int64),
		DiasSemana:     domain.DiasSemana(a.DiasSemana.Int64), //nolint:gosec // CHECK garante 1..127
		MetaDesde:      metaDesde,
		SequenciaDesde: sequenciaDesde,
		ArquivadaEm:    arquivadaEm,
		CriadoEm:       deMs(a.CriadoEm),
		AtualizadoEm:   deMs(a.AtualizadoEm),
	}, nil
}

// nulo converte zero em NULL (colunas que só valem para alguns tipos/modos).
func nulo[T ~int | ~int64 | ~uint8](v T) sql.NullInt64 {
	return sql.NullInt64{Int64: int64(v), Valid: v != 0}
}

// ListarAtividades devolve as atividades ativas (não arquivadas) do usuário,
// em ordem alfabética (sem diferenciar maiúsculas nem acentos).
func (s *Store) ListarAtividades(ctx context.Context, usuarioID int64) ([]domain.Atividade, error) {
	linhas, err := s.q.ListarAtividades(ctx, usuarioID)
	if err != nil {
		return nil, fmt.Errorf("listar atividades: %w", err)
	}
	out := make([]domain.Atividade, len(linhas))
	for i, l := range linhas {
		if out[i], err = paraAtividade(l); err != nil {
			return nil, err
		}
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
	return paraAtividade(a)
}

// CriarAtividade grava uma atividade já validada. A contagem do limite e a
// inserção são um comando só (INSERT ... SELECT ... WHERE), atômico sem
// transação: requisições simultâneas não furam o limite, e funciona no Turso
// por HTTP, que não tem transação interativa. A meta passa a valer em hoje
// (data de São Paulo, calculada pelo handler).
func (s *Store) CriarAtividade(ctx context.Context, usuarioID int64, d domain.DadosAtividade, hoje domain.Data) (domain.Atividade, error) {
	criada, err := s.q.CriarAtividade(ctx, db.CriarAtividadeParams{
		UsuarioID:      usuarioID,
		Nome:           d.Nome,
		NomeChave:      d.NomeChave,
		Descricao:      d.Descricao,
		Tipo:           string(d.Tipo),
		Unidade:        d.Unidade,
		ValoresRapidos: d.ValoresRapidos.Serializar(),
		ModoMeta:       string(d.ModoMeta),
		AlvoDia:        nulo(d.AlvoDia),
		VezesSemana:    nulo(d.VezesSemana),
		DiasSemana:     nulo(d.DiasSemana),
		MetaDesde:      hoje.String(),
		Agora:          s.agoraMs(),
		Limite:         domain.MaxAtividadesPorUsuario,
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return domain.Atividade{}, domain.ErrLimiteAtividades
	case violaUnicidade(err):
		return domain.Atividade{}, domain.ErrNomeDuplicado
	case err != nil:
		return domain.Atividade{}, fmt.Errorf("criar atividade: %w", err)
	}
	return paraAtividade(criada)
}

// AtualizarAtividade substitui os dados de uma atividade do usuário.
// meta_desde e sequencia_desde ainda não mudam aqui: o versionamento da meta
// (UPDATE com CASE + metas_anteriores) vem na CI-07.
func (s *Store) AtualizarAtividade(ctx context.Context, usuarioID, id int64, d domain.DadosAtividade) (domain.Atividade, error) {
	a, err := s.q.AtualizarAtividade(ctx, db.AtualizarAtividadeParams{
		ID:             id,
		UsuarioID:      usuarioID,
		Nome:           d.Nome,
		NomeChave:      d.NomeChave,
		Descricao:      d.Descricao,
		Tipo:           string(d.Tipo),
		Unidade:        d.Unidade,
		ValoresRapidos: d.ValoresRapidos.Serializar(),
		ModoMeta:       string(d.ModoMeta),
		AlvoDia:        nulo(d.AlvoDia),
		VezesSemana:    nulo(d.VezesSemana),
		DiasSemana:     nulo(d.DiasSemana),
		Agora:          s.agoraMs(),
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return domain.Atividade{}, domain.ErrNaoEncontrado
	case violaUnicidade(err):
		return domain.Atividade{}, domain.ErrNomeDuplicado
	case err != nil:
		return domain.Atividade{}, fmt.Errorf("atualizar atividade %d: %w", id, err)
	}
	return paraAtividade(a)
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
