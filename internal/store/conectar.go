package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"regexp"
	"strconv"
	"syscall"
	"time"
)

// Na partida a frio, uma falha passageira do Turso não pode derrubar o
// processo. O driver usa http.DefaultClient, que não tem timeout, então os
// limites de tempo também ficam aqui.
const (
	conectarTentativas      = 4
	conectarEsperaBase      = 200 * time.Millisecond // dobra a cada tentativa
	conectarJitterMax       = 150 * time.Millisecond
	conectarLimiteTentativa = 1500 * time.Millisecond
	conectarLimiteTotal     = 5 * time.Second
)

// Status HTTP passageiros fora da faixa 5xx. Ficam aqui, e não em net/http,
// porque o store não conhece HTTP (docs/ARQUITETURA.md#camadas).
const (
	statusRequestTimeout  = 408
	statusTooManyRequests = 429
)

type opcoesConectar struct {
	tentativas      int
	limiteTentativa time.Duration
	limiteTotal     time.Duration
	// esperar pausa depois da falha da tentativa indicada (a 1ª é 1).
	esperar func(ctx context.Context, tentativa int) error
	log     *slog.Logger
}

func opcoesConectarPadrao() opcoesConectar {
	return opcoesConectar{
		tentativas:      conectarTentativas,
		limiteTentativa: conectarLimiteTentativa,
		limiteTotal:     conectarLimiteTotal,
		esperar:         esperarConexao,
		log:             slog.Default(),
	}
}

// abrirRemotoCom abre o banco pelo conector e confere a conexão, repetindo só
// esse ping e só para erros passageiros. Vale apenas para a partida: o
// (*Store).Ping do /health mostra a saúde do banco na hora, sem repetir.
//
// A url entra no erro e no log porque não tem segredo: o token vai à parte, no
// conector, e o driver recusa token na URL.
func abrirRemotoCom(ctx context.Context, url string, conector driver.Connector, opts opcoesConectar) (*sql.DB, error) {
	sqlDB := sql.OpenDB(conector)
	if err := pingComRepeticao(ctx, sqlDB, url, opts); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("conectar ao banco %s: %w", url, err)
	}
	return sqlDB, nil
}

func pingComRepeticao(ctx context.Context, sqlDB *sql.DB, url string, opts opcoesConectar) error {
	ctx, cancelar := context.WithTimeout(ctx, opts.limiteTotal)
	defer cancelar()

	for tentativa := 1; ; tentativa++ {
		err := pingComLimite(ctx, sqlDB, opts.limiteTentativa)
		if err == nil {
			if tentativa > 1 {
				opts.log.WarnContext(ctx, "conexão com o banco feita após nova tentativa",
					"banco", url,
					"tentativa", tentativa,
				)
			}
			return nil
		}
		// ctx encerrado (cancelamento de quem chamou ou limite total) interrompe;
		// só o limite da própria tentativa pode ser repetido.
		if ctxErr := ctx.Err(); ctxErr != nil {
			return juntarErro(err, ctxErr)
		}
		if tentativa >= opts.tentativas || !erroPassageiro(err) {
			return err
		}
		if errEspera := opts.esperar(ctx, tentativa); errEspera != nil {
			return juntarErro(err, errEspera)
		}
		opts.log.WarnContext(ctx, "conexão com o banco falhou; tentando novamente",
			"banco", url,
			"tentativa", tentativa,
			"erro", err,
		)
	}
}

func pingComLimite(ctx context.Context, sqlDB *sql.DB, limite time.Duration) error {
	ctx, cancelar := context.WithTimeout(ctx, limite)
	defer cancelar()
	return sqlDB.PingContext(ctx)
}

// juntarErro acrescenta a err o motivo da interrupção, se ele ainda não estiver lá.
func juntarErro(err, motivo error) error {
	if errors.Is(err, motivo) {
		return err
	}
	return errors.Join(err, motivo)
}

func esperarConexao(ctx context.Context, tentativa int) error {
	return dormir(ctx, conectarEsperaBase<<(tentativa-1)+jitterAleatorio(conectarJitterMax))
}

// errosDeRedePassageiros são as falhas de rede que valem uma nova tentativa.
var errosDeRedePassageiros = []error{
	context.DeadlineExceeded,
	driver.ErrBadConn,
	io.EOF,
	io.ErrUnexpectedEOF,
	syscall.ECONNRESET,
	syscall.ECONNREFUSED,
	syscall.ECONNABORTED,
	syscall.EPIPE,
	syscall.ETIMEDOUT,
	syscall.ENETUNREACH,
	syscall.EHOSTUNREACH,
}

// erroPassageiro informa se vale repetir a conexão depois de err. É uma lista
// fechada: o que não for reconhecido (token recusado, certificado inválido,
// URL errada…) falha logo.
func erroPassageiro(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if dns, ok := errors.AsType[*net.DNSError](err); ok {
		return !dns.IsNotFound && (dns.IsTemporary || dns.IsTimeout)
	}
	if status, ok := statusHTTP(err); ok {
		return status >= 500 && status <= 599 ||
			status == statusRequestTimeout ||
			status == statusTooManyRequests
	}
	for _, alvo := range errosDeRedePassageiros {
		if errors.Is(err, alvo) {
			return true
		}
	}
	rede, ok := errors.AsType[net.Error](err)
	return ok && rede.Timeout()
}

// O libsql-client-go não expõe o status HTTP como tipo de erro, só no texto
// (sendPipelineRequest e executeStmt em libsql/internal/http/hranaV2). A
// expressão é ancorada no início para não ler um "error code" que venha dentro
// da mensagem do servidor. TestConectarFormatoDoErroDoDriver fixa o formato: se
// falhar ao atualizar o driver, ajuste aqui.
var reStatusHTTP = regexp.MustCompile(`^failed to execute SQL:\s*error code (\d{3}): `)

// statusHTTP extrai o status da resposta do erro devolvido pelo driver remoto.
func statusHTTP(err error) (int, bool) {
	m := reStatusHTTP.FindStringSubmatch(err.Error())
	if m == nil {
		return 0, false
	}
	status, errConv := strconv.Atoi(m[1])
	return status, errConv == nil
}
