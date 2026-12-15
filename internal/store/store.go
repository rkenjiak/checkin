// Package store é a camada de dados: abre o SQLite, aplica migrações e expõe
// repositórios que convertem entre o código gerado pelo sqlc (pacote db) e os
// tipos do domínio. Transações começam e terminam aqui.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/pressly/goose/v3"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"checkin/internal/store/db"
	"checkin/internal/store/migrations"
)

// Memoria é o caminho especial para um banco em memória (usado nos testes).
const Memoria = ":memory:"

// Abrir abre o banco SQLite em modo WAL, com chaves estrangeiras ligadas e
// transações IMMEDIATE (evita SQLITE_BUSY ao promover leitura para escrita).
func Abrir(ctx context.Context, caminho string) (*sql.DB, error) {
	pragmas := "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"

	if caminho == Memoria {
		sqlDB, err := sql.Open("sqlite", "file::memory:?"+pragmas)
		if err != nil {
			return nil, err
		}
		// Cada conexão teria o próprio banco em memória: usamos só uma, que nunca expira.
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetConnMaxLifetime(0)
		sqlDB.SetConnMaxIdleTime(0)
		return sqlDB, nil
	}

	if err := os.MkdirAll(filepath.Dir(caminho), 0o750); err != nil {
		return nil, fmt.Errorf("criar diretório do banco: %w", err)
	}
	dsn := "file:" + caminho + "?" + pragmas +
		"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("abrir banco %s: %w", caminho, err)
	}
	return sqlDB, nil
}

// Migrar aplica as migrações pendentes embutidas no binário.
func Migrar(ctx context.Context, sqlDB *sql.DB) ([]*goose.MigrationResult, error) {
	provider, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, migrations.FS)
	if err != nil {
		return nil, fmt.Errorf("preparar migrações: %w", err)
	}
	resultados, err := provider.Up(ctx)
	if err != nil {
		return resultados, fmt.Errorf("aplicar migrações: %w", err)
	}
	return resultados, nil
}

// Store reúne os repositórios do app.
type Store struct {
	db    *sql.DB
	q     *db.Queries
	agora func() time.Time
}

// Novo cria o Store sobre um banco já aberto e migrado.
func Novo(sqlDB *sql.DB) *Store {
	return &Store{db: sqlDB, q: db.New(sqlDB), agora: time.Now}
}

// Ping verifica se o banco responde (usado pelo /health).
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// emTransacao executa fn numa transação; faz commit se fn devolver nil e
// rollback caso contrário.
func (s *Store) emTransacao(ctx context.Context, fn func(q *db.Queries) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("iniciar transação: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // sem efeito após o commit

	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

func (s *Store) agoraMs() int64 { return s.agora().UTC().UnixMilli() }

func deMs(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

// violaUnicidade informa se err é uma violação de UNIQUE do SQLite.
func violaUnicidade(err error) bool {
	if se, ok := errors.AsType[*sqlite.Error](err); ok {
		return se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE
	}
	return false
}
