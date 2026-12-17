package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/pressly/goose/v3"

	"checkin/internal/store/migrations"
)

func TestMigrarConcorrente(t *testing.T) {
	ctx := context.Background()
	caminho := filepath.Join(t.TempDir(), "concorrente.db")

	const instancias = 4
	bancos := make([]*sql.DB, instancias)
	for i := range instancias {
		db, err := Abrir(ctx, caminho, "")
		if err != nil {
			t.Fatalf("abrir banco %d: %v", i, err)
		}
		t.Cleanup(func() { _ = db.Close() })
		bancos[i] = db
	}

	largada := make(chan struct{})
	erros := make([]error, instancias)
	aplicadas := make([]int, instancias)
	var wg sync.WaitGroup
	for i := range instancias {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-largada
			res, err := Migrar(ctx, bancos[idx])
			erros[idx] = err
			aplicadas[idx] = len(res)
		}(i)
	}
	close(largada)
	wg.Wait()

	totalAplicadas := 0
	for i := range instancias {
		if erros[i] != nil {
			t.Errorf("instância %d falhou: %v", i, erros[i])
		}
		totalAplicadas += aplicadas[i]
	}
	if totalAplicadas == 0 {
		t.Fatal("nenhuma instância aplicou migrações")
	}

	provider, err := goose.NewProvider(goose.DialectSQLite3, bancos[0], migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	pendente, err := provider.HasPending(ctx)
	if err != nil || pendente {
		t.Fatalf("HasPending = %v (%v); esperava false", pendente, err)
	}

	var duplicadas int
	if err := bancos[0].QueryRowContext(ctx, `
		SELECT count(*) FROM (
			SELECT version_id FROM goose_db_version
			WHERE version_id > 0
			GROUP BY version_id
			HAVING count(*) > 1
		)
	`).Scan(&duplicadas); err != nil || duplicadas != 0 {
		t.Fatalf("versões duplicadas em goose_db_version: %d (%v)", duplicadas, err)
	}

	var gatilhos int
	if err := bancos[0].QueryRowContext(ctx, `
		SELECT count(*) FROM sqlite_master
		WHERE type = 'trigger' AND name = 'guarda_meta_anterior'
	`).Scan(&gatilhos); err != nil || gatilhos != 1 {
		t.Fatalf("trigger guarda_meta_anterior: %d (%v)", gatilhos, err)
	}
}

func TestMigrarRecuperaQuandoOutraInstanciaJaAplicou(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := Abrir(ctx, Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	fsys := fstest.MapFS{
		"00001_cria_itens.sql": &fstest.MapFile{
			Data: []byte("-- +goose Up\nCREATE TABLE itens (id INTEGER PRIMARY KEY);\n-- +goose Down\nDROP TABLE itens;\n"),
		},
	}

	// Inicializa goose_db_version e cria a tabela antes do registro da versão,
	// forçando a 1ª tentativa de Up a falhar com "table itens already exists".
	p, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, fsys)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.HasPending(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, "CREATE TABLE itens (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	esperas := 0
	aplicadas, err := migrarFS(ctx, sqlDB, fsys, opcoesMigrar{
		tentativas: 2,
		esperar: func(ctx context.Context, _ int) error {
			esperas++
			// Simula a outra instância concluindo o registro na goose_db_version.
			_, err := sqlDB.ExecContext(ctx, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (1, 1)")
			return err
		},
		log: slog.New(slog.NewTextHandler(&logs, nil)),
	})
	if err != nil {
		t.Fatalf("esperava sucesso após outra instância aplicar, veio erro: %v", err)
	}
	if len(aplicadas) != 0 {
		t.Fatalf("aplicadas = %d; esperava 0", len(aplicadas))
	}
	if esperas != 1 {
		t.Fatalf("esperas = %d; esperava 1", esperas)
	}
	saidaLog := logs.String()
	if !strings.Contains(saidaLog, "level=WARN") || !strings.Contains(saidaLog, "migração já aplicada por outra instância") {
		t.Errorf("esperava aviso no log, veio:\n%s", saidaLog)
	}
}

func TestMigrarTentaNovamenteQuandoAindaHaPendencias(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := Abrir(ctx, Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	fsys := fstest.MapFS{
		"00001_primeira.sql": &fstest.MapFile{
			Data: []byte("-- +goose Up\nCREATE TABLE primeira (id INTEGER PRIMARY KEY);\n-- +goose Down\nDROP TABLE primeira;\n"),
		},
		"00002_segunda.sql": &fstest.MapFile{
			Data: []byte("-- +goose Up\nCREATE TABLE segunda (id INTEGER PRIMARY KEY);\n-- +goose Down\nDROP TABLE segunda;\n"),
		},
	}

	p, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, fsys)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.HasPending(ctx); err != nil {
		t.Fatal(err)
	}
	// Simula colisão na migração 1: outra instância aplicou a 1, mas ainda falta a 2.
	if _, err := sqlDB.ExecContext(ctx, "CREATE TABLE primeira (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	aplicadas, err := migrarFS(ctx, sqlDB, fsys, opcoesMigrar{
		tentativas: 2,
		esperar: func(ctx context.Context, _ int) error {
			_, err := sqlDB.ExecContext(ctx, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (1, 1)")
			return err
		},
		log: slog.New(slog.NewTextHandler(&logs, nil)),
	})
	if err != nil {
		t.Fatalf("esperava aplicar a 2ª migração na nova tentativa, veio erro: %v", err)
	}
	if len(aplicadas) != 1 || aplicadas[0].Source.Version != 2 {
		t.Fatalf("aplicadas = %+v; esperava apenas a versão 2", aplicadas)
	}

	var tabelas int
	if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'segunda'").Scan(&tabelas); err != nil || tabelas != 1 {
		t.Fatalf("tabela segunda deveria existir: %d (%v)", tabelas, err)
	}
}

func TestMigrarFalhaComSQLInvalido(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := Abrir(ctx, Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	fsys := fstest.MapFS{
		"00001_quebrada.sql": &fstest.MapFile{
			Data: []byte("-- +goose Up\nCREATE TABL quebrada (id INTEGER);\n-- +goose Down\n"),
		},
	}

	esperas := 0
	_, err = migrarFS(ctx, sqlDB, fsys, opcoesMigrar{
		tentativas: 2,
		esperar: func(context.Context, int) error {
			esperas++
			return nil
		},
		log: slog.New(slog.DiscardHandler),
	})
	if err == nil {
		t.Fatal("esperava erro para SQL inválido")
	}
	if !strings.Contains(err.Error(), "aplicar migrações") || !strings.Contains(err.Error(), "syntax error") {
		t.Fatalf("erro pouco claro: %v", err)
	}
	if esperas != 2 {
		t.Fatalf("esperas = %d; esperava 2", esperas)
	}
}

func TestMigrarRespeitaCancelamentoDoContexto(t *testing.T) {
	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()

	sqlDB, err := Abrir(ctx, Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	fsys := fstest.MapFS{
		"00001_quebrada.sql": &fstest.MapFile{
			Data: []byte("-- +goose Up\nCREATE TABL quebrada (id INTEGER);\n-- +goose Down\n"),
		},
	}

	_, err = migrarFS(ctx, sqlDB, fsys, opcoesMigrar{
		tentativas: 3,
		esperar: func(ctx context.Context, _ int) error {
			cancelar()
			return esperarComJitter(ctx, 1)
		},
		log: slog.New(slog.DiscardHandler),
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("esperava context.Canceled, veio: %v", err)
	}
}

func TestMigrarDeduplicaEImpedeReexecucao(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := Abrir(ctx, Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	fsys := fstest.MapFS{
		"00001_cria_contador.sql": &fstest.MapFile{
			Data: []byte("-- +goose Up\nCREATE TABLE contador (n INTEGER NOT NULL);\n-- +goose Down\nDROP TABLE contador;\n"),
		},
		"00002_insere_linha.sql": &fstest.MapFile{
			Data: []byte("-- +goose Up\nINSERT INTO contador (n) VALUES (1);\n-- +goose Down\nDELETE FROM contador;\n"),
		},
	}

	// Simula banco existente com versão 1 duplicada em goose_db_version
	// (como aconteceu em produção antes do índice único).
	p, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, fsys)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.HasPending(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, "CREATE TABLE contador (n INTEGER NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := sqlDB.ExecContext(ctx, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (1, 1)"); err != nil {
			t.Fatal(err)
		}
	}

	aplicadas, err := migrarFS(ctx, sqlDB, fsys, opcoesMigrar{
		tentativas: 2,
		esperar:    func(context.Context, int) error { return nil },
		log:        slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("migrarFS falhou: %v", err)
	}
	if len(aplicadas) != 1 || aplicadas[0].Source.Version != 2 {
		t.Fatalf("aplicadas = %+v; esperava apenas versão 2", aplicadas)
	}

	var linhasVersao int
	if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM goose_db_version WHERE version_id = 1").Scan(&linhasVersao); err != nil || linhasVersao != 1 {
		t.Fatalf("versão 1 em goose_db_version = %d (%v); esperava 1 após deduplicação", linhasVersao, err)
	}

	// Tentar reaplicar a migração 2 numa transação deve falhar no índice único
	// e desfazer o INSERT em contador com ROLLBACK.
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO contador (n) VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	_, errInsert := tx.ExecContext(ctx, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (2, 1)")
	if errInsert == nil {
		_ = tx.Commit()
		t.Fatal("esperava violação de UNIQUE ao duplicar version_id")
	}
	if !violaUnicidade(errInsert) {
		t.Fatalf("esperava erro de unicidade, veio: %v", errInsert)
	}
	_ = tx.Rollback()

	var total int
	if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM contador").Scan(&total); err != nil || total != 1 {
		t.Fatalf("contador = %d (%v); esperava 1 linha", total, err)
	}
}

func TestMigrarConcorrenteNaoDuplicaMigracaoReexecutavel(t *testing.T) {
	ctx := context.Background()
	caminho := filepath.Join(t.TempDir(), "reexecutavel.db")

	fsys := fstest.MapFS{
		"00001_cria_contador.sql": &fstest.MapFile{
			Data: []byte("-- +goose Up\nCREATE TABLE contador (n INTEGER NOT NULL);\n-- +goose Down\nDROP TABLE contador;\n"),
		},
		"00002_insere_linha.sql": &fstest.MapFile{
			Data: []byte("-- +goose Up\nINSERT INTO contador (n) VALUES (1);\n-- +goose Down\nDELETE FROM contador;\n"),
		},
		"00003_recria_aux.sql": &fstest.MapFile{
			Data: []byte("-- +goose Up\nDROP TABLE IF EXISTS aux;\nCREATE TABLE aux (id INTEGER PRIMARY KEY);\n-- +goose Down\nDROP TABLE aux;\n"),
		},
	}

	const instancias = 4
	bancos := make([]*sql.DB, instancias)
	for i := range instancias {
		db, err := Abrir(ctx, caminho, "")
		if err != nil {
			t.Fatalf("abrir banco %d: %v", i, err)
		}
		t.Cleanup(func() { _ = db.Close() })
		bancos[i] = db
	}

	largada := make(chan struct{})
	erros := make([]error, instancias)
	var wg sync.WaitGroup
	for i := range instancias {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-largada
			_, erros[idx] = migrarFS(ctx, bancos[idx], fsys, opcoesMigrar{
				tentativas: migrarTentativas,
				esperar:    esperarComJitter,
				log:        slog.New(slog.DiscardHandler),
			})
		}(i)
	}
	close(largada)
	wg.Wait()

	for i, err := range erros {
		if err != nil {
			t.Errorf("instância %d falhou: %v", i, err)
		}
	}

	var total int
	if err := bancos[0].QueryRowContext(ctx, "SELECT count(*) FROM contador").Scan(&total); err != nil || total != 1 {
		t.Fatalf("contador = %d (%v); migração re-executável deveria rodar uma única vez", total, err)
	}

	var duplicadas int
	if err := bancos[0].QueryRowContext(ctx, `
		SELECT count(*) FROM (
			SELECT version_id FROM goose_db_version
			WHERE version_id > 0
			GROUP BY version_id
			HAVING count(*) > 1
		)
	`).Scan(&duplicadas); err != nil || duplicadas != 0 {
		t.Fatalf("versões duplicadas em goose_db_version: %d (%v)", duplicadas, err)
	}
}
