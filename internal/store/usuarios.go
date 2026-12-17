package store

import (
	"context"
	"fmt"
	"strings"

	"checkin/internal/domain"
	"checkin/internal/store/db"
)

// SalvarUsuario cria o usuário pelo e-mail ou atualiza o nome se ele já existir.
func (s *Store) SalvarUsuario(ctx context.Context, email, nome string) (domain.Usuario, error) {
	u, err := s.q.SalvarUsuario(ctx, db.SalvarUsuarioParams{
		Email: domain.NormalizarEmail(email),
		Nome:  strings.TrimSpace(nome),
		Agora: s.agoraMs(),
	})
	if err != nil {
		return domain.Usuario{}, fmt.Errorf("salvar usuário: %w", err)
	}
	return domain.Usuario{ID: u.ID, Email: u.Email, Nome: u.Nome}, nil
}

// RegistrarLogin é o SalvarUsuario do callback do Google: cria ou atualiza o
// usuário e grava ultimo_login_em, num comando só.
func (s *Store) RegistrarLogin(ctx context.Context, email, nome string) (domain.Usuario, error) {
	u, err := s.q.RegistrarLogin(ctx, db.RegistrarLoginParams{
		Email: domain.NormalizarEmail(email),
		Nome:  strings.TrimSpace(nome),
		Agora: s.agoraMs(),
	})
	if err != nil {
		return domain.Usuario{}, fmt.Errorf("registrar login: %w", err)
	}
	return domain.Usuario{ID: u.ID, Email: u.Email, Nome: u.Nome}, nil
}
