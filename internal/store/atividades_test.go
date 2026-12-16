package store_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"checkin/internal/domain"
	"checkin/internal/store"
)

func TestCriarAtividadeRespeitaLimite(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := store.Abrir(ctx, store.Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if _, err := store.Migrar(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	st := store.Novo(sqlDB)
	ana, err := st.SalvarUsuario(ctx, "ana@exemplo.com", "Ana")
	if err != nil {
		t.Fatal(err)
	}
	bia, err := st.SalvarUsuario(ctx, "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}

	criar := func(u domain.Usuario, i int) error {
		_, err := st.CriarAtividade(ctx, u.ID, domain.DadosAtividade{Nome: fmt.Sprintf("Atividade %d", i), Frequencia: domain.FrequenciaDiaria, Meta: 1})
		return err
	}
	for i := range domain.MaxAtividadesPorUsuario {
		if err := criar(ana, i); err != nil {
			t.Fatalf("atividade %d: %v", i, err)
		}
	}
	if err := criar(ana, domain.MaxAtividadesPorUsuario); !errors.Is(err, domain.ErrLimiteAtividades) {
		t.Fatalf("esperava ErrLimiteAtividades, veio %v", err)
	}
	// O limite é por usuário.
	if err := criar(bia, 0); err != nil {
		t.Fatalf("outro usuário deveria poder criar: %v", err)
	}
}
