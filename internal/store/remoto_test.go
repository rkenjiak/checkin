package store_test

import (
	"context"
	"os"
	"sync"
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

	// Começa do zero e confere que duas instâncias migrando juntas sobem sem erro
	// e que as migrações são idempotentes.
	for _, ddl := range []string{"DROP TABLE IF EXISTS tokens_api", "DROP TABLE IF EXISTS emails_autorizados", "DROP TABLE IF EXISTS checkins_dia", "DROP TABLE IF EXISTS metas_anteriores", "DROP TABLE IF EXISTS atividades", "DROP TABLE IF EXISTS usuarios", "DROP TABLE IF EXISTS goose_db_version"} {
		if _, err := sqlDB.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	sqlDB2, err := store.Abrir(ctx, url, os.Getenv("CHECKIN_TESTE_LIBSQL_TOKEN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB2.Close() })

	largada := make(chan struct{})
	var (
		wg         sync.WaitGroup
		err1, err2 error
		qtd1, qtd2 int
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-largada
		res, err := store.Migrar(ctx, sqlDB)
		qtd1, err1 = len(res), err
	}()
	go func() {
		defer wg.Done()
		<-largada
		res, err := store.Migrar(ctx, sqlDB2)
		qtd2, err2 = len(res), err
	}()
	close(largada)
	wg.Wait()
	if err1 != nil || err2 != nil || qtd1+qtd2 == 0 {
		t.Fatalf("migração concorrente: inst1=(%d, %v) inst2=(%d, %v)", qtd1, err1, qtd2, err2)
	}
	if aplicadas, err := store.Migrar(ctx, sqlDB); err != nil || len(aplicadas) != 0 {
		t.Fatalf("2ª migração deveria ser vazia: %v (aplicadas: %d)", err, len(aplicadas))
	}
	var duplicadas int
	if err := sqlDB.QueryRowContext(ctx, `
		SELECT count(*) FROM (
			SELECT version_id FROM goose_db_version
			WHERE version_id > 0
			GROUP BY version_id
			HAVING count(*) > 1
		)
	`).Scan(&duplicadas); err != nil || duplicadas != 0 {
		t.Fatalf("versões duplicadas em goose_db_version: %d (%v)", duplicadas, err)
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

	// Cor (1.1.0): ADD COLUMN sobre dados da 1.0.0, e a 1.0.0 usando o schema novo.
	testarMigracaoCor(t, sqlDB, st)
	testarCor(t, sqlDB, st)

	// Versionamento da meta: o trigger criado pelo goose em lote funciona aqui.
	var gatilhos int
	if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND name = 'guarda_meta_anterior'").Scan(&gatilhos); err != nil || gatilhos != 1 {
		t.Fatalf("trigger guarda_meta_anterior: %d (%v)", gatilhos, err)
	}
	testarVersionamentoMeta(t, st)

	// Check-in: upsert INSERT … SELECT … ON CONFLICT e a guarda do tipo (RN-11).
	testarCheckins(t, sqlDB, st)
	testarPlanoCheckinsDesde(t, sqlDB)
	testarSomarSubtrair(t, st)
	testarArquivadasComRegistro(t, st)

	// Baixar meus dados no pior caso: 99 atividades mais a do teste (o limite é
	// 100) por 10 anos têm de caber nos 10 MB por resposta do servidor.
	testarExportar(t, sqlDB, st, 99, 3653)

	// Excluir: a contagem da confirmação e a cascata (checkins_dia, metas_anteriores).
	testarExcluir(t, sqlDB, st)

	// Allow list: UNIQUE sem maiúsculas, limite de 500 e ultimo_login_em.
	testarEmailsAutorizados(t, sqlDB)

	// Chaves de conexão: limite atômico de 5 ativas (em paralelo), CHECKs,
	// isolamento, 1×/h do último uso e o trigger apaga_tokens_ao_remover_email.
	var gatilhoTokens int
	if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND name = 'apaga_tokens_ao_remover_email'").Scan(&gatilhoTokens); err != nil || gatilhoTokens != 1 {
		t.Fatalf("trigger apaga_tokens_ao_remover_email: %d (%v)", gatilhoTokens, err)
	}
	testarChaves(t, sqlDB, st)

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

	// Comentário "--" no fim de cada comando: o lote inteiro grava, com COMMIT.
	tx, err = sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"comentario1@exemplo.com", "comentario2@exemplo.com"} {
		if _, err := tx.ExecContext(ctx, "INSERT INTO usuarios (email, nome, criado_em, atualizado_em) VALUES (?, ?, 0, 0) -- comentário", email, "Lote"); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("lote com comentário no fim dos comandos: %v", err)
	}
	if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM usuarios WHERE email LIKE 'comentario%'").Scan(&n); err != nil || n != 2 {
		t.Fatalf("o lote com comentários deveria ter gravado 2 linhas: %d (%v)", n, err)
	}

	// Limpa, para não deixar nada num banco de verdade.
	for _, ddl := range []string{"DROP TABLE tokens_api", "DROP TABLE emails_autorizados", "DROP TABLE checkins_dia", "DROP TABLE metas_anteriores", "DROP TABLE atividades", "DROP TABLE usuarios", "DROP TABLE goose_db_version"} {
		if _, err := sqlDB.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
}
