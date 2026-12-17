package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"checkin/internal/domain"
	"checkin/internal/store/db"
)

// DefinirCheckin define o total do dia de uma atividade do usuário (Sim/não:
// 0 ou 100). Idempotente: definir de novo o mesmo valor não muda nada. Um
// comando só (INSERT … SELECT … ON CONFLICT), sem transação, que também
// funciona no Turso por HTTP. A data já vem validada pelo domínio (RN-07).
// Erros: domain.ErrNaoEncontrado (inexistente ou de outro usuário) e
// domain.ErrAtividadeArquivada (RN-08).
func (s *Store) DefinirCheckin(ctx context.Context, usuarioID, atividadeID int64, data domain.Data, valor domain.Centesimos) (domain.Centesimos, error) {
	v, err := s.q.DefinirCheckin(ctx, db.DefinirCheckinParams{
		Data:        data.String(),
		Valor:       int64(valor),
		Agora:       s.agoraMs(),
		AtividadeID: atividadeID,
		UsuarioID:   usuarioID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, s.porQueNaoRegistrou(ctx, usuarioID, atividadeID)
	}
	if err != nil {
		return 0, fmt.Errorf("definir check-in da atividade %d em %s: %w", atividadeID, data, err)
	}
	return domain.Centesimos(v), nil
}

// porQueNaoRegistrou distingue, depois de um check-in sem linhas, a
// atividade inexistente (ou de outro usuário) da arquivada.
func (s *Store) porQueNaoRegistrou(ctx context.Context, usuarioID, id int64) error {
	a, err := s.ObterAtividade(ctx, usuarioID, id)
	if err != nil {
		return err
	}
	if a.Arquivada() {
		return domain.ErrAtividadeArquivada
	}
	return fmt.Errorf("check-in da atividade %d: nenhuma linha gravada", id)
}

// ListarCheckinsDesde devolve os registros (valor > 0) de todas as atividades
// ativas do usuário a partir de desde, agrupados por atividade: uma consulta
// para a Hoje inteira (RNF-04).
func (s *Store) ListarCheckinsDesde(ctx context.Context, usuarioID int64, desde domain.Data) (map[int64]domain.Registros, error) {
	linhas, err := s.q.ListarCheckinsDesde(ctx, db.ListarCheckinsDesdeParams{UsuarioID: usuarioID, Desde: desde.String()})
	if err != nil {
		return nil, fmt.Errorf("listar check-ins desde %s: %w", desde, err)
	}
	out := make(map[int64]domain.Registros)
	for _, l := range linhas {
		d, err := domain.ParseData(l.Data)
		if err != nil {
			return nil, fmt.Errorf("check-in da atividade %d: %w", l.AtividadeID, err)
		}
		if out[l.AtividadeID] == nil {
			out[l.AtividadeID] = domain.Registros{}
		}
		out[l.AtividadeID][d] = domain.Centesimos(l.Valor)
	}
	return out, nil
}
