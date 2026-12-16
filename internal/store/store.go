// Package store é a camada de dados: abre o banco (SQLite local ou Turso/libSQL
// remoto, ambos com o dialeto do SQLite), aplica migrações e expõe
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
	"strings"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/tursodatabase/libsql-client-go/libsql"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"checkin/internal/config"
	"checkin/internal/store/db"
	"checkin/internal/store/migrations"
)

// Memoria é o caminho especial para um banco em memória (usado nos testes).
const Memoria = ":memory:"

// Abrir abre o banco indicado por banco: uma URL libSQL (Turso, com token) ou
// o caminho de um arquivo SQLite local (token ignorado).
func Abrir(ctx context.Context, banco, token string) (*sql.DB, error) {
	if config.EhURLRemota(banco) {
		return abrirRemoto(ctx, banco, token)
	}
	return abrirArquivo(ctx, banco)
}

// abrirRemoto conecta a um servidor libSQL (Turso) por HTTP.
func abrirRemoto(ctx context.Context, url, token string) (*sql.DB, error) {
	var opts []libsql.Option
	if token != "" {
		opts = append(opts, libsql.WithAuthToken(token))
	}
	conector, err := libsql.NewConnector(url, opts...)
	if err != nil {
		return nil, fmt.Errorf("configurar banco remoto: %w", err)
	}
	sqlDB := sql.OpenDB(conector)
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		// A URL não tem segredo (o token vai à parte), então pode ir para o log.
		return nil, fmt.Errorf("conectar ao banco %s: %w", url, err)
	}
	return sqlDB, nil
}

// abrirArquivo abre o SQLite local em modo WAL, com chaves estrangeiras ligadas
// e transações IMMEDIATE (evita SQLITE_BUSY ao promover leitura para escrita).
func abrirArquivo(ctx context.Context, caminho string) (*sql.DB, error) {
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

// violaUnicidade informa se err é uma violação de UNIQUE do SQLite. O driver
// local devolve o código tipado; o remoto (libSQL) só a mensagem do servidor.
func violaUnicidade(err error) bool {
	if err == nil {
		return false
	}
	if se, ok := errors.AsType[*sqlite.Error](err); ok {
		return se.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}
