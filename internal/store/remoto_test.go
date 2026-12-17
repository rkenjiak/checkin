package store_test

import (
	"context"
	"os"
	"testing"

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
	for _, ddl := range []string{"DROP TABLE IF EXISTS metas_anteriores", "DROP TABLE IF EXISTS atividades", "DROP TABLE IF EXISTS usuarios", "DROP TABLE IF EXISTS goose_db_version"} {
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

	// Mesmo roteiro do driver local: CHECKs, nome_chave (ÁGUA × água), NULLs.
	testarAtividades(t, sqlDB, st)

	// Versionamento da meta: o trigger criado pelo goose em lote funciona aqui.
	var gatilhos int
	if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND name = 'guarda_meta_anterior'").Scan(&gatilhos); err != nil || gatilhos != 1 {
		t.Fatalf("trigger guarda_meta_anterior: %d (%v)", gatilhos, err)
	}
	testarVersionamentoMeta(t, st)

	// Transação em lote: um comando que falha desfaz os anteriores.
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO usuarios (email, nome, criado_em, atualizado_em) VALUES (?, ?, 0, 0)", "lote@exemplo.com", "Lote"); err != nil {
		t.Fatal(err)
	}
	lerNoLote := func() error {
		linhas, err := tx.QueryContext(ctx, "SELECT 1")
		if err != nil {
			return err
		}
		defer func() { _ = linhas.Close() }()
		return nil
	}
	if lerNoLote() == nil {
		t.Error("leitura dentro da transação em lote deveria falhar")
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO tabela_que_nao_existe VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err == nil {
		t.Fatal("commit deveria falhar")
	}
	var n int
	if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM usuarios WHERE email = ?", "lote@exemplo.com").Scan(&n); err != nil || n != 0 {
		t.Fatalf("o lote deveria ter sido desfeito: %d linhas (%v)", n, err)
	}

	// Limpa, para não deixar nada num banco de verdade.
	for _, ddl := range []string{"DROP TABLE metas_anteriores", "DROP TABLE atividades", "DROP TABLE usuarios", "DROP TABLE goose_db_version"} {
		if _, err := sqlDB.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
}
