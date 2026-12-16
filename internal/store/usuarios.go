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
		Email: strings.ToLower(strings.TrimSpace(email)),
		Nome:  strings.TrimSpace(nome),
		Agora: s.agoraMs(),
	})
	if err != nil {
		return domain.Usuario{}, fmt.Errorf("salvar usuário: %w", err)
	}
	return domain.Usuario{ID: u.ID, Email: u.Email, Nome: u.Nome}, nil
}
