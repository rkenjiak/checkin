package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/tursodatabase/libsql-client-go/sqliteparserutils"
)

// conectorRemotoFalso faz o papel do driver libSQL: registra o que chega e, se
// trava, só responde quando o ctx acaba.
type conectorRemotoFalso struct {
	trava    bool
	entrou   chan struct{} // recebe um aviso a cada comando
	comandos []string
	prazos   []time.Duration // quanto faltava; 0 = sem prazo
	abertas  int
}

func (c *conectorRemotoFalso) Connect(context.Context) (driver.Conn, error) {
	c.abertas++
	return &connRemotaFalsa{c}, nil
}
func (c *conectorRemotoFalso) Driver() driver.Driver { return nil }

type connRemotaFalsa struct{ c *conectorRemotoFalso }

func (f *connRemotaFalsa) Prepare(string) (driver.Stmt, error) { return nil, errors.New("não usado") }
func (f *connRemotaFalsa) Begin() (driver.Tx, error)           { return nil, errors.New("não usado") }
func (f *connRemotaFalsa) Close() error                        { f.c.abertas--; return nil }

func (f *connRemotaFalsa) rodar(ctx context.Context, query string) error {
	f.c.comandos = append(f.c.comandos, query)
	var falta time.Duration
	if fim, ok := ctx.Deadline(); ok {
		falta = time.Until(fim)
	}
	f.c.prazos = append(f.c.prazos, falta)
	if f.c.entrou != nil {
		f.c.entrou <- struct{}{}
	}
	if f.c.trava {
		<-ctx.Done()
	}
	return ctx.Err()
}

func (f *connRemotaFalsa) ExecContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(1), f.rodar(ctx, query)
}

func (f *connRemotaFalsa) QueryContext(ctx context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	return linhasVazias{}, f.rodar(ctx, query)
}

type linhasVazias struct{}

func (linhasVazias) Columns() []string         { return []string{"n"} }
func (linhasVazias) Close() error              { return nil }
func (linhasVazias) Next([]driver.Value) error { return io.EOF }

func abrirFalso(t *testing.T, c *conectorRemotoFalso) *sql.DB {
	t.Helper()
	sqlDB := sql.OpenDB(conectorRemoto{base: c})
	sqlDB.SetMaxOpenConns(1) // uma conexão presa travaria o comando seguinte
	t.Cleanup(func() { _ = sqlDB.Close() })
	return sqlDB
}

// conferirUtilizavel roda um comando e uma transação novos depois da falha.
func conferirUtilizavel(t *testing.T, sqlDB *sql.DB, c *conectorRemotoFalso) {
	t.Helper()
	c.trava, c.entrou, c.comandos = false, nil, nil
	ctx, cancelar := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelar()
	if _, err := sqlDB.ExecContext(ctx, "UPDATE depois"); err != nil {
		t.Fatalf("comando depois da falha: %v", err)
	}
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT novo"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("transação depois da falha: %v", err)
	}
	if got := strings.Join(c.comandos, "|"); strings.Contains(got, "antigo") || !strings.Contains(got, "INSERT novo") {
		t.Errorf("comandos enviados = %q", got)
	}
	if c.abertas != 0 {
		t.Errorf("%d conexões do driver ficaram abertas", c.abertas)
	}
}

func TestCommitRemoto_CtxEncerraDuranteOEnvio(t *testing.T) {
	for _, caso := range []struct {
		nome  string
		ctx   func() (context.Context, context.CancelFunc)
		quero error
	}{
		{"cancelado", func() (context.Context, context.CancelFunc) { return context.WithCancel(context.Background()) }, context.Canceled},
		{"expirado", func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 100*time.Millisecond)
		}, context.DeadlineExceeded},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			c := &conectorRemotoFalso{trava: true, entrou: make(chan struct{}, 1)}
			sqlDB := abrirFalso(t, c)
			ctx, cancelar := caso.ctx()
			defer cancelar()
			tx, err := sqlDB.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.ExecContext(ctx, "INSERT antigo"); err != nil {
				t.Fatal(err)
			}
			fim := make(chan error, 1)
			go func() { fim <- tx.Commit() }()
			<-c.entrou
			if errors.Is(caso.quero, context.Canceled) {
				cancelar()
			}
			select {
			case err := <-fim:
				if !errors.Is(err, caso.quero) {
					t.Errorf("Commit = %v, quero %v", err, caso.quero)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Commit ignorou o ctx de BeginTx")
			}
			conferirUtilizavel(t, sqlDB, c)
		})
	}
}

// Com o ctx já encerrado, o driver não manda nada e o Rollback ainda funciona.
// Direto no driver: o database/sql faria o próprio rollback antes.
func TestTxRemota_CtxJaEncerrado(t *testing.T) {
	for nome, encerrar := range map[string]struct {
		fim   func(driver.Tx) error
		quero error
	}{
		"commit":   {driver.Tx.Commit, context.Canceled},
		"rollback": {driver.Tx.Rollback, nil},
	} {
		t.Run(nome, func(t *testing.T) {
			c := &conectorRemotoFalso{}
			conn := &connRemota{base: c}
			ctx, cancelar := context.WithCancel(context.Background())
			tx, err := conn.BeginTx(ctx, driver.TxOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := conn.ExecContext(ctx, "INSERT antigo", nil); err != nil {
				t.Fatal(err)
			}
			cancelar()
			if err := encerrar.fim(tx); !errors.Is(err, encerrar.quero) {
				t.Errorf("erro = %v, quero %v", err, encerrar.quero)
			}
			if len(c.comandos) != 0 || conn.lote != nil {
				t.Errorf("nada deveria ser enviado nem ficar na conexão: %q, lote %v", c.comandos, conn.lote)
			}
		})
	}
}

func TestTxRemota_RollbackAutomaticoAoExpirar(t *testing.T) {
	c := &conectorRemotoFalso{}
	sqlDB := abrirFalso(t, c)
	ctx, cancelar := context.WithCancel(context.Background())
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT antigo"); err != nil {
		t.Fatal(err)
	}
	cancelar()
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		t.Errorf("Rollback = %v", err)
	}
	conferirUtilizavel(t, sqlDB, c)
}

// O teto só entra quando falta prazo; um prazo menor ou maior fica como está.
func TestConnRemota_TetoDefensivo(t *testing.T) {
	exec := func(ctx context.Context, d *sql.DB) error { _, err := d.ExecContext(ctx, "UPDATE x"); return err }
	operacoes := map[string]func(context.Context, *sql.DB) error{
		"exec": exec,
		"ping": func(ctx context.Context, d *sql.DB) error { return d.PingContext(ctx) },
		"query": func(ctx context.Context, d *sql.DB) error {
			linhas, err := d.QueryContext(ctx, "SELECT x")
			if err != nil {
				return err
			}
			defer func() { _ = linhas.Close() }()
			for linhas.Next() {
			}
			return linhas.Err()
		},
		"commit": func(ctx context.Context, d *sql.DB) error {
			tx, err := d.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT x"); err != nil {
				return err
			}
			return tx.Commit()
		},
	}
	for nome, op := range operacoes {
		for _, prazo := range []time.Duration{0, 2 * time.Second, 20 * time.Second} {
			quero := prazo
			if prazo == 0 {
				quero = tempoMaxRemoto
			}
			t.Run(nome+"/"+prazo.String(), func(t *testing.T) {
				c := &conectorRemotoFalso{}
				ctx, cancelar := context.Background(), context.CancelFunc(func() {})
				if prazo > 0 {
					ctx, cancelar = context.WithTimeout(ctx, prazo)
				}
				defer cancelar()
				if err := op(ctx, abrirFalso(t, c)); err != nil {
					t.Fatal(err)
				}
				if len(c.prazos) != 1 || c.prazos[0] > quero || c.prazos[0] < quero-time.Second {
					t.Errorf("prazo no driver = %v, quero ~%v", c.prazos, quero)
				}
			})
		}
	}
}

// Um comentário "--" no fim de um comando vai até a quebra de linha: não pode
// engolir o ";" que o separa do seguinte (ou do COMMIT). Quem divide o lote é o
// driver, então o teste usa o divisor dele.
func TestCommitRemoto_ComentarioNoFimDoComando(t *testing.T) {
	c := &conectorRemotoFalso{}
	sqlDB := abrirFalso(t, c)
	ctx := context.Background()
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, comando := range []string{
		"INSERT INTO a VALUES (1) -- sem ponto e vírgula",
		"INSERT INTO b VALUES (2); -- depois do ponto e vírgula",
		"INSERT INTO c VALUES (3);",
		"INSERT INTO d VALUES (4) -- último",
	} {
		if _, err := tx.ExecContext(ctx, comando); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if len(c.comandos) != 1 {
		t.Fatalf("o lote deveria ir numa requisição só: %q", c.comandos)
	}
	comandos, _ := sqliteparserutils.SplitStatement(c.comandos[0])
	quero := []string{"BEGIN", "INSERT INTO a", "INSERT INTO b", "INSERT INTO c", "INSERT INTO d", "COMMIT"}
	if len(comandos) != len(quero) {
		t.Fatalf("o driver viu %d comandos, quero %d: %q", len(comandos), len(quero), comandos)
	}
	for i, prefixo := range quero {
		if !strings.HasPrefix(comandos[i], prefixo) {
			t.Errorf("comando %d = %q, quero %q…", i, comandos[i], prefixo)
		}
	}
}
