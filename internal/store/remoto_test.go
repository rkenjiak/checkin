package store_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"checkin/internal/domain"
	"checkin/internal/store"
)

// TestBancoRemoto exercita o store contra um servidor libSQL de verdade.
// Só roda com CHECKIN_TESTE_LIBSQL_URL definida (ver `make test-turso`); use
// um banco descartável, porque o teste cria e apaga tabelas.
func TestBancoRemoto(t *testing.T) {
	url := os.Getenv("CHECKIN_TESTE_LIBSQL_URL")
	if url == "" {
		t.Skip("CHECKIN_TESTE_LIBSQL_URL não definida")
	}
	ctx := context.Background()

	sqlDB, err := store.Abrir(ctx, url, os.Getenv("CHECKIN_TESTE_LIBSQL_TOKEN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	// O servidor libSQL liga as chaves estrangeiras por padrão; o ON DELETE
	// CASCADE do schema depende disso (o pragma por conexão não persiste no
	// driver HTTP, que abre um stream novo a cada uso do pool).
	var fk int
	if err := sqlDB.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d (%v); esperava 1", fk, err)
	}

	// Começa do zero e confere que as migrações são idempotentes.
	for _, ddl := range []string{"DROP TABLE IF EXISTS atividades", "DROP TABLE IF EXISTS usuarios", "DROP TABLE IF EXISTS goose_db_version"} {
		if _, err := sqlDB.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	if aplicadas, err := store.Migrar(ctx, sqlDB); err != nil || len(aplicadas) == 0 {
		t.Fatalf("1ª migração: %v (aplicadas: %d)", err, len(aplicadas))
	}
	if aplicadas, err := store.Migrar(ctx, sqlDB); err != nil || len(aplicadas) != 0 {
		t.Fatalf("2ª migração deveria ser vazia: %v (aplicadas: %d)", err, len(aplicadas))
	}

	st := store.Novo(sqlDB)
	u, err := st.SalvarUsuario(ctx, "ana@exemplo.com", "Ana")
	if err != nil {
		t.Fatal(err)
	}
	if deNovo, err := st.SalvarUsuario(ctx, "ANA@exemplo.com", "Ana Souza"); err != nil || deNovo.ID != u.ID {
		t.Fatalf("upsert do usuário: %v (id %d ≠ %d)", err, deNovo.ID, u.ID)
	}

	dados := domain.DadosAtividade{Nome: "Ler", Frequencia: domain.FrequenciaDiaria, Meta: 1}
	a, err := st.CriarAtividade(ctx, u.ID, dados)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CriarAtividade(ctx, u.ID, domain.DadosAtividade{Nome: "LER", Frequencia: domain.FrequenciaSemanal, Meta: 2}); !errors.Is(err, domain.ErrNomeDuplicado) {
		t.Fatalf("esperava ErrNomeDuplicado, veio %v", err)
	}

	dados.Meta = 3
	if a, err = st.AtualizarAtividade(ctx, u.ID, a.ID, dados); err != nil || a.Meta != 3 {
		t.Fatalf("atualizar: %v (meta %d)", err, a.Meta)
	}
	lista, err := st.ListarAtividades(ctx, u.ID)
	if err != nil || len(lista) != 1 {
		t.Fatalf("listar: %v (%d itens)", err, len(lista))
	}
	if err := st.ExcluirAtividade(ctx, u.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.ExcluirAtividade(ctx, u.ID, a.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Fatalf("excluir de novo: esperava ErrNaoEncontrado, veio %v", err)
	}
}
