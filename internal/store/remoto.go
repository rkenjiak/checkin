package store

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"time"
)

// O Turso de nuvem fala o protocolo Hrana por HTTP sem guardar sessão: cada
// requisição é um stream novo, que o servidor fecha na resposta (não devolve
// "baton"). Já o libsql-client-go, depois de uma resposta sem baton, marca a
// conexão como fechada e passa a devolver driver.ErrBadConn. Uma *sql.Conn
// (como a que o goose usa) não se recupera disso, e transação interativa
// (BEGIN numa requisição, comandos nas seguintes) é impossível.
//
// conectorRemoto contorna as duas coisas:
//   - fora de transação, cada comando usa uma conexão nova do driver (só um
//     objeto, sem ida à rede), então nenhum comando herda um stream fechado;
//   - a transação é em lote: os comandos ficam guardados e vão juntos no
//     Commit, numa requisição só (BEGIN; ...; COMMIT, com ROLLBACK se um
//     falhar). Só aceita escrita: ler dentro dela devolve errLeituraEmLote.
//     O goose só escreve dentro das transações dele; o app não usa transação.

var (
	errLeituraEmLote   = errors.New("banco remoto: transação em lote não permite leitura (os comandos só rodam no commit)")
	errResultadoEmLote = errors.New("banco remoto: resultado indisponível antes do commit da transação em lote")
)

// tempoMaxRemoto limita uma ida ao servidor quando quem chamou não definiu
// prazo: o driver usa o http.DefaultClient, sem timeout, e só respeita o ctx.
const tempoMaxRemoto = 15 * time.Second

type conectorRemoto struct{ base driver.Connector }

func (c conectorRemoto) Connect(context.Context) (driver.Conn, error) {
	return &connRemota{base: c.base}, nil
}

func (c conectorRemoto) Driver() driver.Driver { return c.base.Driver() }

// connRemota é a conexão que o database/sql enxerga; não guarda conexão do
// driver entre um comando e outro.
type connRemota struct {
	base driver.Connector
	lote *lote // não nil durante uma transação
}

type lote struct {
	comandos []string
	args     []driver.NamedValue
}

var (
	_ driver.ExecerContext      = (*connRemota)(nil)
	_ driver.QueryerContext     = (*connRemota)(nil)
	_ driver.ConnBeginTx        = (*connRemota)(nil)
	_ driver.Pinger             = (*connRemota)(nil)
	_ driver.SessionResetter    = (*connRemota)(nil)
	_ driver.ConnPrepareContext = (*connRemota)(nil)
)

// comConexao roda fn numa conexão nova do driver e a fecha em seguida. Fechar
// é seguro mesmo com linhas pendentes: o driver traz o resultado inteiro na
// resposta HTTP (por isso também dá para cancelar o ctx na saída). Sem prazo em
// ctx, aplica tempoMaxRemoto; um prazo que já exista, menor ou maior, fica.
func comConexao[T any](ctx context.Context, c *connRemota, fn func(context.Context, driver.Conn) (T, error)) (T, error) {
	var zero T
	if _, temPrazo := ctx.Deadline(); !temPrazo {
		var cancelar context.CancelFunc
		ctx, cancelar = context.WithTimeout(ctx, tempoMaxRemoto)
		defer cancelar()
	}
	conn, err := c.base.Connect(ctx)
	if err != nil {
		return zero, err
	}
	defer func() { _ = conn.Close() }()
	return fn(ctx, conn)
}

func (c *connRemota) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if c.lote != nil {
		c.lote.adicionar(query, args)
		return resultadoEmLote{}, nil
	}
	return comConexao(ctx, c, func(ctx context.Context, conn driver.Conn) (driver.Result, error) {
		return conn.(driver.ExecerContext).ExecContext(ctx, query, args)
	})
}

func (c *connRemota) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.lote != nil {
		return nil, errLeituraEmLote
	}
	return comConexao(ctx, c, func(ctx context.Context, conn driver.Conn) (driver.Rows, error) {
		return conn.(driver.QueryerContext).QueryContext(ctx, query, args)
	})
}

func (c *connRemota) Ping(ctx context.Context) error {
	// A conexão do driver tem PingContext, mas não a assinatura de driver.Pinger.
	_, err := c.ExecContext(ctx, "SELECT 1", nil)
	return err
}

func (c *connRemota) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if c.lote != nil {
		return nil, errors.New("banco remoto: transação já aberta nesta conexão")
	}
	if opts.ReadOnly {
		return nil, errors.New("banco remoto: transação somente leitura não é suportada")
	}
	c.lote = &lote{}
	return txRemota{ctx: ctx, c: c}, nil
}

func (c *connRemota) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

// ResetSession descarta uma transação esquecida antes de a conexão voltar ao pool.
func (c *connRemota) ResetSession(context.Context) error {
	c.lote = nil
	return nil
}

// Prepare só existe porque driver.Conn exige: o database/sql usa ExecContext e
// QueryContext direto, e as instruções preparadas também passam por eles.
func (c *connRemota) PrepareContext(_ context.Context, query string) (driver.Stmt, error) {
	return stmtRemota{c, query}, nil
}

func (c *connRemota) Prepare(query string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), query)
}

func (c *connRemota) Close() error { return nil }

func (l *lote) adicionar(query string, args []driver.NamedValue) {
	l.comandos = append(l.comandos, strings.TrimRight(strings.TrimSpace(query), ";"))
	// O driver distribui os argumentos posicionais entre os comandos na ordem
	// em que aparecem; os ordinais precisam seguir a sequência do lote inteiro.
	for _, a := range args {
		a.Ordinal = len(l.args) + 1
		l.args = append(l.args, a)
	}
}

// txRemota guarda o ctx do BeginTx porque driver.Tx.Commit não recebe um, e é
// só no Commit que a transação em lote vai à rede.
type txRemota struct {
	ctx context.Context
	c   *connRemota
}

// Commit envia o lote respeitando o prazo e o cancelamento do ctx de BeginTx.
// Com o ctx já encerrado, nada é enviado. Se ele encerrar com a requisição no
// ar, o erro não diz se o servidor chegou a gravar, mas o lote é atômico: foi
// inteiro ou nada. A conexão continua utilizável nos dois casos.
func (t txRemota) Commit() error {
	l := t.c.lote
	t.c.lote = nil
	if l == nil || len(l.comandos) == 0 {
		return nil
	}
	if err := t.ctx.Err(); err != nil {
		return err
	}
	// Vários comandos num ExecContext viram um lote do Hrana numa requisição
	// só; cada passo só roda se o anterior deu certo, e o driver acrescenta um
	// ROLLBACK caso o último (o COMMIT) não rode. Com o BEGIN explícito, o
	// conjunto é atômico.
	//
	// O ";" fica na própria linha: colado no comando, um comentário "--" no fim
	// dele engoliria o separador e juntaria o comando ao seguinte.
	sql := "BEGIN;\n" + strings.Join(l.comandos, "\n;\n") + "\n;\nCOMMIT"
	_, err := comConexao(t.ctx, t.c, func(ctx context.Context, conn driver.Conn) (driver.Result, error) {
		return conn.(driver.ExecerContext).ExecContext(ctx, sql, l.args)
	})
	return err
}

// Rollback só descarta o lote, sem rede: funciona mesmo com o ctx encerrado.
func (t txRemota) Rollback() error {
	t.c.lote = nil
	return nil
}

type resultadoEmLote struct{}

func (resultadoEmLote) LastInsertId() (int64, error) { return 0, errResultadoEmLote }
func (resultadoEmLote) RowsAffected() (int64, error) { return 0, errResultadoEmLote }

type stmtRemota struct {
	c     *connRemota
	query string
}

func (s stmtRemota) Close() error  { return nil }
func (s stmtRemota) NumInput() int { return -1 }

func (s stmtRemota) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	return s.c.ExecContext(ctx, s.query, args)
}

func (s stmtRemota) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	return s.c.QueryContext(ctx, s.query, args)
}

func (s stmtRemota) Exec(args []driver.Value) (driver.Result, error) {
	return s.ExecContext(context.Background(), comoNamed(args))
}

func (s stmtRemota) Query(args []driver.Value) (driver.Rows, error) {
	return s.QueryContext(context.Background(), comoNamed(args))
}

func comoNamed(args []driver.Value) []driver.NamedValue {
	nv := make([]driver.NamedValue, len(args))
	for i, v := range args {
		nv[i] = driver.NamedValue{Ordinal: i + 1, Value: v}
	}
	return nv
}
