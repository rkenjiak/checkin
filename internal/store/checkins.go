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

// SomarCheckin soma delta ao total do dia (Contagem e Quantidade), com o
// teto do tipo (domain.TetoDia, repetido no SQL). Um comando só, como DefinirCheckin; delta já vem
// validado pelo domínio. Devolve o total novo. Mesmos erros de DefinirCheckin.
func (s *Store) SomarCheckin(ctx context.Context, usuarioID, atividadeID int64, data domain.Data, delta domain.Centesimos) (domain.Centesimos, error) {
	v, err := s.q.SomarCheckin(ctx, db.SomarCheckinParams{
		Data:        data.String(),
		Delta:       int64(delta),
		Agora:       s.agoraMs(),
		AtividadeID: atividadeID,
		UsuarioID:   usuarioID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, s.porQueNaoRegistrou(ctx, usuarioID, atividadeID)
	}
	if err != nil {
		return 0, fmt.Errorf("somar check-in da atividade %d em %s: %w", atividadeID, data, err)
	}
	return domain.Centesimos(v), nil
}

// SubtrairCheckin subtrai delta do total do dia (o "−" e o desfazer), com
// piso 0. Dia sem registro continua 0 (nada a subtrair, sem erro). Devolve o
// total novo. Mesmos erros de DefinirCheckin.
func (s *Store) SubtrairCheckin(ctx context.Context, usuarioID, atividadeID int64, data domain.Data, delta domain.Centesimos) (domain.Centesimos, error) {
	v, err := s.q.SubtrairCheckin(ctx, db.SubtrairCheckinParams{
		Delta:       int64(delta),
		Agora:       s.agoraMs(),
		AtividadeID: atividadeID,
		Data:        data.String(),
		UsuarioID:   usuarioID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		// Sem linha no dia: ou a atividade não aceita registro (erro), ou
		// simplesmente não havia nada para subtrair (total 0).
		a, err := s.ObterAtividade(ctx, usuarioID, atividadeID)
		if err != nil {
			return 0, err
		}
		if a.Arquivada() {
			return 0, domain.ErrAtividadeArquivada
		}
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("subtrair check-in da atividade %d em %s: %w", atividadeID, data, err)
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

// ListarCheckinsAtividade devolve todos os registros (valor > 0) de uma
// atividade do usuário, ativa ou arquivada (vazio se for de outro usuário):
// a página da atividade (calendário, sequência e recorde, RF-11).
func (s *Store) ListarCheckinsAtividade(ctx context.Context, usuarioID, atividadeID int64) (domain.Registros, error) {
	linhas, err := s.q.ListarCheckinsAtividade(ctx, db.ListarCheckinsAtividadeParams{AtividadeID: atividadeID, UsuarioID: usuarioID})
	if err != nil {
		return nil, fmt.Errorf("listar check-ins da atividade %d: %w", atividadeID, err)
	}
	out := make(domain.Registros, len(linhas))
	for _, l := range linhas {
		d, err := domain.ParseData(l.Data)
		if err != nil {
			return nil, fmt.Errorf("check-in da atividade %d: %w", atividadeID, err)
		}
		out[d] = domain.Centesimos(l.Valor)
	}
	return out, nil
}

// TemCheckin diz se o usuário já registrou algo (valor > 0) em qualquer
// atividade dele, ativa ou arquivada: a dica inline da Hoje só aparece
// enquanto não (RF-07). A Hoje só pergunta quando os registros que ela já leu
// (das ativas) estão vazios (RNF-04: no máximo 3 consultas).
func (s *Store) TemCheckin(ctx context.Context, usuarioID int64) (bool, error) {
	tem, err := s.q.TemCheckin(ctx, usuarioID)
	if err != nil {
		return false, fmt.Errorf("procurar check-ins do usuário %d: %w", usuarioID, err)
	}
	return tem, nil
}
