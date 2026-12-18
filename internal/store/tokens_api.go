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

// Chaves de conexão para assistentes de IA (tabela tokens_api, RN-28 a
// RN-34). O store só vê o hash da chave, nunca a chave: gerar e verificar é
// com auth.Tokens, que usa estes métodos pela interface auth.FonteTokens.

// CriarChave grava uma chave nova com o hash e o sufixo já calculados. A
// contagem do limite de chaves ativas (RN-28) e a inserção são um comando só,
// atômico sem transação. Limite atingido: domain.ErrLimiteChaves.
func (s *Store) CriarChave(ctx context.Context, usuarioID int64, nova domain.NovaChave, hash, sufixo string, agora time.Time) (domain.ChaveConexao, error) {
	var expira sql.NullInt64
	if e := nova.Validade.ExpiraEm(agora); !e.IsZero() {
		expira = sql.NullInt64{Int64: e.UTC().UnixMilli(), Valid: true}
	}
	l, err := s.q.CriarTokenAPI(ctx, db.CriarTokenAPIParams{
		UsuarioID: usuarioID,
		Nome:      nova.Nome,
		Hash:      hash,
		Sufixo:    sufixo,
		Escopo:    string(nova.Escopo),
		ExpiraEm:  expira,
		Agora:     agora.UTC().UnixMilli(),
		Limite:    domain.MaxChavesAtivas,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ChaveConexao{}, domain.ErrLimiteChaves
	}
	if err != nil {
		// Sem o hash na mensagem: ele identifica a chave.
		return domain.ChaveConexao{}, fmt.Errorf("criar chave de conexão: %w", err)
	}
	return chaveDe(l.ID, l.UsuarioID, l.Nome, l.Sufixo, l.Escopo, l.ExpiraEm, l.UltimoUsoEm, l.CriadoEm), nil
}

// ListarChaves devolve as chaves do usuário, das mais novas para as mais
// antigas, inclusive as vencidas (a tela permite desconectá-las). Nunca traz
// o hash.
func (s *Store) ListarChaves(ctx context.Context, usuarioID int64) ([]domain.ChaveConexao, error) {
	linhas, err := s.q.ListarTokensAPI(ctx, usuarioID)
	if err != nil {
		return nil, fmt.Errorf("listar chaves de conexão: %w", err)
	}
	lista := make([]domain.ChaveConexao, 0, len(linhas))
	for _, l := range linhas {
		lista = append(lista, chaveDe(l.ID, l.UsuarioID, l.Nome, l.Sufixo, l.Escopo, l.ExpiraEm, l.UltimoUsoEm, l.CriadoEm))
	}
	return lista, nil
}

// ObterChave lê uma chave do usuário (confirmação de desconectar). De outro
// usuário ou inexistente: domain.ErrNaoEncontrado.
func (s *Store) ObterChave(ctx context.Context, usuarioID, id int64) (domain.ChaveConexao, error) {
	l, err := s.q.ObterTokenAPI(ctx, db.ObterTokenAPIParams{ID: id, UsuarioID: usuarioID})
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ChaveConexao{}, domain.ErrNaoEncontrado
	}
	if err != nil {
		return domain.ChaveConexao{}, fmt.Errorf("obter chave de conexão %d: %w", id, err)
	}
	return chaveDe(l.ID, l.UsuarioID, l.Nome, l.Sufixo, l.Escopo, l.ExpiraEm, l.UltimoUsoEm, l.CriadoEm), nil
}

// ChavePorHash lê a chave e o dono pelo hash (verificação no /mcp).
// Inexistente: domain.ErrNaoEncontrado.
func (s *Store) ChavePorHash(ctx context.Context, hash string) (domain.ChaveConexao, domain.Usuario, error) {
	l, err := s.q.TokenAPIPorHash(ctx, hash)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ChaveConexao{}, domain.Usuario{}, domain.ErrNaoEncontrado
	}
	if err != nil {
		return domain.ChaveConexao{}, domain.Usuario{}, fmt.Errorf("verificar chave de conexão: %w", err)
	}
	c := chaveDe(l.ID, l.UsuarioID, "", "", l.Escopo, l.ExpiraEm, l.UltimoUsoEm, 0)
	return c, domain.Usuario{ID: l.UsuarioID, Email: l.Email, Nome: l.Nome}, nil
}

// RemoverChave apaga a chave do usuário e devolve o hash dela (para o cache
// de auth.Tokens). De outro usuário ou inexistente: domain.ErrNaoEncontrado.
func (s *Store) RemoverChave(ctx context.Context, usuarioID, id int64) (string, error) {
	hash, err := s.q.RemoverTokenAPI(ctx, db.RemoverTokenAPIParams{ID: id, UsuarioID: usuarioID})
	if errors.Is(err, sql.ErrNoRows) {
		return "", domain.ErrNaoEncontrado
	}
	if err != nil {
		return "", fmt.Errorf("desconectar chave %d: %w", id, err)
	}
	return hash, nil
}

// MarcarUsoChave grava ultimo_uso_em = agora se o último uso gravado tem
// pelo menos intervalo (RN-34: 1 h). Informa se gravou.
func (s *Store) MarcarUsoChave(ctx context.Context, id int64, agora time.Time, intervalo time.Duration) (bool, error) {
	n, err := s.q.MarcarUsoTokenAPI(ctx, db.MarcarUsoTokenAPIParams{
		ID:         id,
		Agora:      sql.NullInt64{Int64: agora.UTC().UnixMilli(), Valid: true},
		GravadoAte: sql.NullInt64{Int64: agora.Add(-intervalo).UTC().UnixMilli(), Valid: true},
	})
	if err != nil {
		return false, fmt.Errorf("marcar uso da chave %d: %w", id, err)
	}
	return n > 0, nil
}

func chaveDe(id, usuarioID int64, nome, sufixo, escopo string, expira, uso sql.NullInt64, criada int64) domain.ChaveConexao {
	c := domain.ChaveConexao{
		ID:        id,
		UsuarioID: usuarioID,
		Nome:      nome,
		Sufixo:    sufixo,
		Escopo:    domain.EscopoChave(escopo),
	}
	if criada != 0 {
		c.CriadaEm = deMs(criada)
	}
	if expira.Valid {
		c.ExpiraEm = deMs(expira.Int64)
	}
	if uso.Valid {
		c.UltimoUso = deMs(uso.Int64)
	}
	return c
}
