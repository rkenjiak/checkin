package store

import (
	"bytes"
	"context"
	"crypto/x509"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/tursodatabase/libsql-client-go/libsql"
)

const (
	urlTeste   = "libsql://banco-teste.turso.io"
	tokenTeste = "token-super-secreto"
)

// conectorFalso responde ao n-ésimo ping (a partir de 1) com o que ping devolver.
type conectorFalso struct {
	ping    func(ctx context.Context, n int) error
	pings   int
	fechado bool
}

func (c *conectorFalso) Connect(context.Context) (driver.Conn, error) { return connFalsa{c: c}, nil }
func (c *conectorFalso) Driver() driver.Driver                        { return nil }
func (c *conectorFalso) Close() error                                 { c.fechado = true; return nil }

type connFalsa struct {
	driver.Conn // Prepare e Begin não são usados
	c           *conectorFalso
}

func (c connFalsa) Close() error { return nil }
func (c connFalsa) Ping(ctx context.Context) error {
	c.c.pings++
	return c.c.ping(ctx, c.c.pings)
}

func erroStatus(status int) error {
	return fmt.Errorf("failed to execute SQL:\n%w", fmt.Errorf("error code %d: connect to upstream failed", status))
}

func erroHTTP(err error) error {
	return fmt.Errorf("failed to execute SQL:\n%w", &url.Error{Op: "Post", URL: "https://banco-teste.turso.io/v2/pipeline", Err: err})
}

// opcoesTeste devolve as opções reais com espera instantânea; esperas guarda o
// número de cada tentativa que esperou e logs, a saída do log.
func opcoesTeste() (opts opcoesConectar, esperas *[]int, logs *bytes.Buffer) {
	esperas, logs = new([]int), new(bytes.Buffer)
	opts = opcoesConectarPadrao()
	opts.esperar = func(_ context.Context, tentativa int) error {
		*esperas = append(*esperas, tentativa)
		return nil
	}
	opts.log = slog.New(slog.NewTextHandler(logs, nil))
	return opts, esperas, logs
}

func fechar(t *testing.T, sqlDB *sql.DB) {
	t.Helper()
	if sqlDB != nil {
		if err := sqlDB.Close(); err != nil {
			t.Error(err)
		}
	}
}

func TestConectarRepeteErroPassageiro(t *testing.T) {
	casos := map[string]error{
		"500":                  erroStatus(500),
		"502":                  erroStatus(502),
		"503":                  erroStatus(503),
		"504":                  erroStatus(504),
		"408":                  erroStatus(408),
		"429":                  erroStatus(429),
		"ErrBadConn":           fmt.Errorf("stream is closed: %w", driver.ErrBadConn),
		"EOF":                  erroHTTP(io.EOF),
		"EOF inesperado":       erroHTTP(io.ErrUnexpectedEOF),
		"ECONNRESET":           erroHTTP(&net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("read", syscall.ECONNRESET)}),
		"ECONNREFUSED":         erroHTTP(&net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}),
		"ECONNABORTED":         erroHTTP(syscall.ECONNABORTED),
		"EPIPE":                erroHTTP(syscall.EPIPE),
		"ETIMEDOUT":            erroHTTP(syscall.ETIMEDOUT),
		"ENETUNREACH":          erroHTTP(syscall.ENETUNREACH),
		"EHOSTUNREACH":         erroHTTP(syscall.EHOSTUNREACH),
		"timeout de rede":      erroHTTP(&net.OpError{Op: "dial", Net: "tcp", Err: os.ErrDeadlineExceeded}),
		"prazo da tentativa":   erroHTTP(context.DeadlineExceeded),
		"DNS temporário":       erroHTTP(&net.DNSError{Err: "server misbehaving", IsTemporary: true}),
		"DNS com timeout":      erroHTTP(&net.DNSError{Err: "i/o timeout", IsTimeout: true}),
		"500 citando um 401":   fmt.Errorf("failed to execute SQL:\nerror code 500: error code 401: x"),
		"resposta sem detalhe": fmt.Errorf("failed to execute SQL:\nerror code 502: "),
	}
	for nome, falha := range casos {
		t.Run(nome, func(t *testing.T) {
			conector := &conectorFalso{ping: func(_ context.Context, n int) error {
				if n == 1 {
					return falha
				}
				return nil
			}}
			opts, esperas, logs := opcoesTeste()
			sqlDB, err := abrirRemotoCom(t.Context(), urlTeste, conector, opts)
			if err != nil {
				t.Fatalf("a 2ª tentativa deveria conectar: %v", err)
			}
			defer fechar(t, sqlDB)
			if conector.pings != 2 || len(*esperas) != 1 || conector.fechado {
				t.Errorf("pings = %d, esperas = %v, fechado = %t; esperava 2, [1], false", conector.pings, *esperas, conector.fechado)
			}
			if n := strings.Count(logs.String(), "level=WARN"); n != 2 ||
				!strings.Contains(logs.String(), "tentando novamente") ||
				!strings.Contains(logs.String(), "conexão com o banco feita após nova tentativa") {
				t.Errorf("esperava o aviso da repetição e o do sucesso, veio:\n%s", logs)
			}
		})
	}
}

func TestConectarNaoRepeteErroDefinitivo(t *testing.T) {
	casos := map[string]error{
		"400":                    erroStatus(400),
		"401":                    erroStatus(401),
		"403":                    erroStatus(403),
		"404":                    erroStatus(404),
		"401 citando um 502":     fmt.Errorf("failed to execute SQL:\nerror code 401: error code 502: x"),
		"erro SQL citando 502":   fmt.Errorf("failed to execute SQL:\nfalhou: error code 502: x"),
		"host inexistente":       erroHTTP(&net.DNSError{Err: "no such host", IsNotFound: true}),
		"host inexistente (tmp)": erroHTTP(&net.DNSError{Err: "no such host", IsNotFound: true, IsTemporary: true}),
		"DNS definitivo":         erroHTTP(&net.DNSError{Err: "falha"}),
		"certificado":            erroHTTP(x509.UnknownAuthorityError{}),
		"cancelamento":           erroHTTP(context.Canceled),
		"desconhecido":           errors.New("erro qualquer"),
	}
	for nome, falha := range casos {
		t.Run(nome, func(t *testing.T) {
			conector := &conectorFalso{ping: func(context.Context, int) error { return falha }}
			opts, esperas, logs := opcoesTeste()
			sqlDB, err := abrirRemotoCom(t.Context(), urlTeste, conector, opts)
			if sqlDB != nil || !errors.Is(err, falha) {
				t.Fatalf("esperava o erro original, veio %v", err)
			}
			if conector.pings != 1 || len(*esperas) != 0 || logs.Len() != 0 || !conector.fechado {
				t.Errorf("pings = %d, esperas = %v, fechado = %t, log = %q; esperava falhar na 1ª tentativa", conector.pings, *esperas, conector.fechado, logs)
			}
		})
	}
}

func TestConectarEsgotaTentativas(t *testing.T) {
	falha := erroStatus(502)
	conector := &conectorFalso{ping: func(context.Context, int) error { return falha }}
	opts, esperas, logs := opcoesTeste()
	sqlDB, err := abrirRemotoCom(t.Context(), urlTeste, conector, opts)
	if sqlDB != nil || !errors.Is(err, falha) || !strings.HasPrefix(err.Error(), "conectar ao banco "+urlTeste+": ") {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !conector.fechado {
		t.Error("o *sql.DB deveria ter sido fechado")
	}
	if conector.pings != 4 || fmt.Sprint(*esperas) != "[1 2 3]" {
		t.Errorf("pings = %d, esperas = %v; esperava 4 pings e nenhuma espera após o último", conector.pings, *esperas)
	}
	if n := strings.Count(logs.String(), "tentando novamente"); n != 3 {
		t.Errorf("avisos = %d; esperava um por repetição (3):\n%s", n, logs)
	}
}

// Os testes de tempo rodam no relógio falso do synctest, com a espera e os
// limites de produção.

func travar(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestConectarTentativaTravadaExpiraERepete(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conector := &conectorFalso{ping: func(ctx context.Context, n int) error {
			if n == 1 {
				return travar(ctx)
			}
			return nil
		}}
		opts, _, _ := opcoesTeste()
		opts.esperar = esperarConexao
		inicio := time.Now()
		sqlDB, err := abrirRemotoCom(t.Context(), urlTeste, conector, opts)
		if err != nil {
			t.Fatal(err)
		}
		defer fechar(t, sqlDB)
		minimo := conectarLimiteTentativa + conectarEsperaBase
		if d := time.Since(inicio); conector.pings != 2 || d < minimo || d > minimo+conectarJitterMax {
			t.Errorf("pings = %d em %v; esperava 2 em cerca de %v", conector.pings, d, minimo)
		}
	})
}

func TestConectarRespeitaLimiteTotal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conector := &conectorFalso{ping: func(ctx context.Context, _ int) error { return travar(ctx) }}
		opts, _, _ := opcoesTeste()
		opts.esperar = esperarConexao
		inicio := time.Now()
		_, err := abrirRemotoCom(t.Context(), urlTeste, conector, opts)
		if !errors.Is(err, context.DeadlineExceeded) || !conector.fechado {
			t.Fatalf("erro = %v, fechado = %t", err, conector.fechado)
		}
		if d := time.Since(inicio); d != conectarLimiteTotal {
			t.Errorf("durou %v; esperava parar em %v", d, conectarLimiteTotal)
		}
	})
}

func TestConectarEsperaCrescente(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for i, base := range []time.Duration{200, 400, 800} {
			base *= time.Millisecond
			inicio := time.Now()
			if err := esperarConexao(t.Context(), i+1); err != nil {
				t.Fatal(err)
			}
			if d := time.Since(inicio); d < base || d > base+conectarJitterMax {
				t.Errorf("espera %d = %v; esperava %v mais até %v", i+1, d, base, conectarJitterMax)
			}
		}
	})
}

func TestConectarCancelamentoInterrompe(t *testing.T) {
	falha := erroStatus(502)
	casos := map[string]struct {
		cancelarEm time.Duration
		ping       func(ctx context.Context, n int) error
	}{
		"durante o ping":   {time.Second, func(ctx context.Context, _ int) error { return travar(ctx) }},
		"durante a espera": {100 * time.Millisecond, func(context.Context, int) error { return falha }},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancelar := context.WithCancel(t.Context())
				defer cancelar()
				time.AfterFunc(c.cancelarEm, cancelar)

				conector := &conectorFalso{ping: c.ping}
				opts, _, logs := opcoesTeste()
				opts.esperar = esperarConexao
				inicio := time.Now()
				_, err := abrirRemotoCom(ctx, urlTeste, conector, opts)
				if !errors.Is(err, context.Canceled) || !conector.fechado {
					t.Fatalf("erro = %v, fechado = %t", err, conector.fechado)
				}
				if d := time.Since(inicio); d != c.cancelarEm || conector.pings != 1 || logs.Len() != 0 {
					t.Errorf("durou %v com %d pings, log %q; esperava parar em %v com 1", d, conector.pings, logs, c.cancelarEm)
				}
			})
		})
	}
}

type transporteFalso func(*http.Request) (*http.Response, error)

func (f transporteFalso) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Usa o driver de verdade sobre um transporte falso (sem rede) para fixar o
// texto do erro do qual statusHTTP depende e conferir que o token não vaza.
// Troca o http.DefaultClient, que o driver usa: não pode rodar em paralelo.
func TestConectarFormatoDoErroDoDriver(t *testing.T) {
	const sucesso = `{"baton":null,"base_url":null,"results":[{"type":"ok","response":{"type":"execute","result":{"cols":[],"rows":[],"affected_row_count":0,"last_insert_rowid":null}}}]}`
	casos := map[string]struct {
		status   int
		corpo    string
		erroRede error
		texto    string
		repete   bool
	}{
		"502 em JSON":      {status: 502, corpo: `{"error":"connect to upstream failed"}`, texto: "failed to execute SQL:\nerror code 502: connect to upstream failed", repete: true},
		"503 em HTML":      {status: 503, corpo: "<html>fora do ar</html>", texto: "failed to execute SQL:\nerror code 503: <html>fora do ar</html>", repete: true},
		"504 sem corpo":    {status: 504, texto: "failed to execute SQL:\nerror code 504: ", repete: true},
		"429 em JSON":      {status: 429, corpo: `{"error":"devagar"}`, texto: "failed to execute SQL:\nerror code 429: devagar", repete: true},
		"401 em JSON":      {status: 401, corpo: `{"error":"Unauthorized"}`, texto: "failed to execute SQL:\nerror code 401: Unauthorized"},
		"conexão cortada":  {erroRede: syscall.ECONNRESET, texto: "connection reset by peer", repete: true},
		"host inexistente": {erroRede: &net.DNSError{Err: "no such host", IsNotFound: true}, texto: "no such host"},
		"certificado":      {erroRede: x509.UnknownAuthorityError{}, texto: "certificate signed by unknown authority"},
	}
	original := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = original })
	base, err := libsql.NewConnector(urlTeste, libsql.WithAuthToken(tokenTeste))
	if err != nil {
		t.Fatal(err)
	}
	resposta := func(status int, corpo string) *http.Response {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(corpo))}
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			// As primeiras chamadas falham; depois disso, o servidor se recupera.
			chamadas, falhas := 0, 0
			http.DefaultClient = &http.Client{Transport: transporteFalso(func(r *http.Request) (*http.Response, error) {
				chamadas++
				if r.Header.Get("Authorization") != "Bearer "+tokenTeste {
					t.Error("requisição sem o token")
				}
				switch {
				case chamadas > falhas:
					return resposta(http.StatusOK, sucesso), nil
				case c.erroRede != nil:
					return nil, c.erroRede
				default:
					return resposta(c.status, c.corpo), nil
				}
			})}

			falhas = conectarTentativas
			opts, _, logs := opcoesTeste()
			_, err := abrirRemotoCom(t.Context(), urlTeste, conectorRemoto{base: base}, opts)
			if err == nil || !strings.HasSuffix(err.Error(), c.texto) {
				t.Fatalf("erro = %v; esperava terminar em %q", err, c.texto)
			}
			esperadas := 1
			if c.repete {
				esperadas = conectarTentativas
			}
			if chamadas != esperadas {
				t.Errorf("chamadas = %d; esperava %d", chamadas, esperadas)
			}
			if strings.Contains(err.Error(), tokenTeste) || strings.Contains(logs.String(), tokenTeste) {
				t.Errorf("o token vazou: erro %v, log:\n%s", err, logs)
			}
			if !c.repete {
				return
			}

			chamadas, falhas = 0, 1
			sqlDB, err := abrirRemotoCom(t.Context(), urlTeste, conectorRemoto{base: base}, opts)
			if err != nil || chamadas != 2 {
				t.Fatalf("a 2ª tentativa deveria conectar: %v (%d chamadas)", err, chamadas)
			}
			fechar(t, sqlDB)
		})
	}
}
