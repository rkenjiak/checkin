// Package store é a camada de dados: abre o banco (SQLite local ou Turso/libSQL
// remoto, ambos com o dialeto do SQLite), aplica migrações e expõe
// repositórios que convertem entre o código gerado pelo sqlc (pacote db) e os
// tipos do domínio.
//
// Sem transações interativas no app: o Turso por HTTP não guarda sessão entre
// requisições (ver remoto.go). Operações que precisam ser atômicas viram um
// comando SQL só.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/tursodatabase/libsql-client-go/libsql"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"checkin/internal/store/db"
	"checkin/internal/store/migrations"
)

// Memoria é o caminho especial para um banco em memória (usado nos testes).
const Memoria = ":memory:"

// Abrir abre o banco indicado por banco: uma URL libSQL (Turso, com token) ou
// o caminho de um arquivo SQLite local (token ignorado).
func Abrir(ctx context.Context, banco, token string) (*sql.DB, error) {
	if ehURLRemota(banco) {
		return abrirRemoto(ctx, banco, token)
	}
	return abrirArquivo(ctx, banco)
}

// ehURLRemota informa se banco é uma URL de servidor libSQL e não um caminho de
// arquivo. Tem de aceitar os mesmos esquemas que ehURLRemota em internal/config.
func ehURLRemota(banco string) bool {
	for _, esquema := range []string{"libsql://", "https://", "http://", "wss://", "ws://"} {
		if strings.HasPrefix(banco, esquema) {
			return true
		}
	}
	return false
}

// abrirRemoto conecta a um servidor libSQL (Turso) por HTTP, repetindo a
// conexão se a falha for passageira (ver conectar.go).
func abrirRemoto(ctx context.Context, url, token string) (*sql.DB, error) {
	var opts []libsql.Option
	if token != "" {
		opts = append(opts, libsql.WithAuthToken(token))
	}
	conector, err := libsql.NewConnector(url, opts...)
	if err != nil {
		return nil, fmt.Errorf("configurar banco remoto: %w", err)
	}
	return abrirRemotoCom(ctx, url, conectorRemoto{base: conector}, opcoesConectarPadrao())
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

const (
	migrarTentativas = 3
	migrarEsperaBase = 150 * time.Millisecond
	migrarJitterMax  = 200 * time.Millisecond
)

type opcoesMigrar struct {
	tentativas int
	esperar    func(ctx context.Context, tentativa int) error
	log        *slog.Logger
}

// Migrar aplica as migrações pendentes embutidas no binário. Se duas
// instâncias sobem ao mesmo tempo contra o mesmo banco (ex.: partidas a frio na
// Vercel contra o Turso), a que perder a corrida espera um pouco, verifica se
// ainda há algo pendente e tenta de novo antes de falhar.
func Migrar(ctx context.Context, sqlDB *sql.DB) ([]*goose.MigrationResult, error) {
	return migrarFS(ctx, sqlDB, migrations.FS, opcoesMigrar{
		tentativas: migrarTentativas,
		esperar:    esperarComJitter,
		log:        slog.Default(),
	})
}

func migrarFS(ctx context.Context, sqlDB *sql.DB, fsys fs.FS, opts opcoesMigrar) ([]*goose.MigrationResult, error) {
	if opts.tentativas < 1 {
		opts.tentativas = 1
	}
	if opts.log == nil {
		opts.log = slog.Default()
	}

	var aplicadas []*goose.MigrationResult
	for tentativa := 1; ; tentativa++ {
		provider, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, fsys)
		if err != nil {
			return aplicadas, fmt.Errorf("preparar migrações: %w", err)
		}

		res, err := executarMigrar(ctx, sqlDB, provider)
		if err == nil {
			aplicadas = append(aplicadas, res...)
			if tentativa > 1 {
				opts.log.WarnContext(ctx, "migração concluída após nova tentativa",
					"tentativa", tentativa,
					"aplicadas", len(aplicadas),
				)
			}
			return aplicadas, nil
		}

		if pe, ok := errors.AsType[*goose.PartialError](err); ok {
			aplicadas = append(aplicadas, pe.Applied...)
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return aplicadas, erroMigrar(err, ctxErr)
		}

		if opts.esperar != nil {
			if errEspera := opts.esperar(ctx, tentativa); errEspera != nil {
				return aplicadas, erroMigrar(err, errEspera)
			}
		}

		pendente, errPendente := provider.HasPending(ctx)
		if errPendente == nil && !pendente {
			opts.log.WarnContext(ctx, "migração já aplicada por outra instância",
				"tentativa", tentativa,
				"erro", err,
			)
			return aplicadas, nil
		}

		if tentativa >= opts.tentativas {
			return aplicadas, fmt.Errorf("aplicar migrações: %w", err)
		}

		opts.log.WarnContext(ctx, "migração falhou com pendências; tentando novamente",
			"tentativa", tentativa,
			"erro", err,
		)
	}
}

func executarMigrar(ctx context.Context, sqlDB *sql.DB, provider *goose.Provider) ([]*goose.MigrationResult, error) {
	pendente, err := provider.HasPending(ctx)
	if err != nil || !pendente {
		return nil, err
	}
	// O goose cria goose_db_version sem UNIQUE em version_id. Sem esse índice,
	// uma migração re-executável (ex.: DROP+CREATE ou INSERT/UPDATE) rodada por
	// duas instâncias ao mesmo tempo passaria duas vezes. Com o índice único, a
	// 2ª instância falha no INSERT da versão dentro da mesma transação e o banco
	// desfaz tudo com ROLLBACK.
	if err := garantirIndiceUnicoVersao(ctx, sqlDB); err != nil {
		return nil, err
	}
	return provider.Up(ctx)
}

func garantirIndiceUnicoVersao(ctx context.Context, sqlDB *sql.DB) error {
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("iniciar transação do índice de versões: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		DELETE FROM goose_db_version
		WHERE id NOT IN (SELECT MIN(id) FROM goose_db_version GROUP BY version_id)
	`); err != nil {
		return fmt.Errorf("deduplicar goose_db_version: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		CREATE UNIQUE INDEX IF NOT EXISTS goose_db_version_version_id
		ON goose_db_version (version_id)
	`); err != nil {
		return fmt.Errorf("criar índice único em goose_db_version: %w", err)
	}
	return tx.Commit()
}

func erroMigrar(err, extra error) error {
	if extra != nil && !errors.Is(err, extra) {
		return fmt.Errorf("aplicar migrações: %w", errors.Join(err, extra))
	}
	return fmt.Errorf("aplicar migrações: %w", err)
}

func esperarComJitter(ctx context.Context, tentativa int) error {
	return dormir(ctx, time.Duration(tentativa)*migrarEsperaBase+jitterAleatorio(migrarJitterMax))
}

// dormir espera pela duração indicada ou até o ctx encerrar.
func dormir(ctx context.Context, espera time.Duration) error {
	timer := time.NewTimer(espera)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func jitterAleatorio(maximo time.Duration) time.Duration {
	if maximo <= 0 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(maximo)))
	if err != nil {
		return maximo / 2
	}
	return time.Duration(n.Int64())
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

// ComRelogio troca o relógio dos timestamps técnicos (criado_em,
// arquivada_em…); nil mantém time.Now. Os testes injetam um fixo.
func (s *Store) ComRelogio(agora func() time.Time) *Store {
	if agora != nil {
		s.agora = agora
	}
	return s
}

// Ping verifica se o banco responde (usado pelo /health).
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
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
