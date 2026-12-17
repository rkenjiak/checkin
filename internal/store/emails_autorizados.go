package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"checkin/internal/domain"
	"checkin/internal/store/db"
)

// AdicionarEmailAutorizado grava email (normalizado) na allow list. A
// contagem do limite (RN-27) e a inserção são um comando só, atômico sem
// transação. Erros: domain.ErrEmailAutorizadoVazio,
// domain.ErrLimiteEmailsAutorizados e domain.ErrEmailJaAutorizado (inclusive
// com outras maiúsculas).
func (s *Store) AdicionarEmailAutorizado(ctx context.Context, email, adicionadoPor string) (domain.EmailAutorizado, error) {
	email = domain.NormalizarEmail(email)
	if email == "" {
		return domain.EmailAutorizado{}, domain.ErrEmailAutorizadoVazio
	}
	e, err := s.q.AdicionarEmailAutorizado(ctx, db.AdicionarEmailAutorizadoParams{
		Email:         email,
		AdicionadoPor: domain.NormalizarEmail(adicionadoPor),
		Agora:         s.agoraMs(),
		Limite:        domain.MaxEmailsAutorizados,
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return domain.EmailAutorizado{}, domain.ErrLimiteEmailsAutorizados
	case violaUnicidade(err):
		return domain.EmailAutorizado{}, domain.ErrEmailJaAutorizado
	case err != nil:
		return domain.EmailAutorizado{}, fmt.Errorf("adicionar e-mail autorizado: %w", err)
	}
	return domain.EmailAutorizado{ID: e.ID, Email: e.Email, AdicionadoPor: e.AdicionadoPor, CriadoEm: deMs(e.CriadoEm)}, nil
}

// ObterEmailAutorizado lê uma entrada da allow list pelo id (confirmação de
// remover). Inexistente: domain.ErrNaoEncontrado.
func (s *Store) ObterEmailAutorizado(ctx context.Context, id int64) (domain.EmailAutorizado, error) {
	e, err := s.q.ObterEmailAutorizado(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.EmailAutorizado{}, domain.ErrNaoEncontrado
	}
	if err != nil {
		return domain.EmailAutorizado{}, fmt.Errorf("obter e-mail autorizado %d: %w", id, err)
	}
	return domain.EmailAutorizado{ID: e.ID, Email: e.Email, AdicionadoPor: e.AdicionadoPor, CriadoEm: deMs(e.CriadoEm)}, nil
}

// ListarEmailsAutorizados devolve a allow list em ordem alfabética, com o
// primeiro e o último login de quem já entrou (tela de administração).
func (s *Store) ListarEmailsAutorizados(ctx context.Context) ([]domain.EmailAutorizado, error) {
	linhas, err := s.q.ListarEmailsAutorizados(ctx)
	if err != nil {
		return nil, fmt.Errorf("listar e-mails autorizados: %w", err)
	}
	lista := make([]domain.EmailAutorizado, 0, len(linhas))
	for _, l := range linhas {
		e := domain.EmailAutorizado{ID: l.ID, Email: l.Email, AdicionadoPor: l.AdicionadoPor, CriadoEm: deMs(l.CriadoEm)}
		if l.PrimeiroLoginEm.Valid {
			e.PrimeiroLogin = deMs(l.PrimeiroLoginEm.Int64)
		}
		if l.UltimoLoginEm.Valid {
			e.UltimoLogin = deMs(l.UltimoLoginEm.Int64)
		}
		lista = append(lista, e)
	}
	return lista, nil
}

// EmailsLiberados devolve só os e-mails da allow list (cache de acesso do
// middleware, auth.Acesso).
func (s *Store) EmailsLiberados(ctx context.Context) ([]string, error) {
	emails, err := s.q.ListarEmailsLiberados(ctx)
	if err != nil {
		return nil, fmt.Errorf("listar e-mails liberados: %w", err)
	}
	return emails, nil
}

// RemoverEmailAutorizado tira o e-mail da lista. Não apaga o usuário nem os
// dados dele (RN-27). Inexistente: domain.ErrNaoEncontrado.
func (s *Store) RemoverEmailAutorizado(ctx context.Context, id int64) error {
	n, err := s.q.RemoverEmailAutorizado(ctx, id)
	if err != nil {
		return fmt.Errorf("remover e-mail autorizado %d: %w", id, err)
	}
	if n == 0 {
		return domain.ErrNaoEncontrado
	}
	return nil
}
