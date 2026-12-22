package middleware

import (
	"context"
	"crypto/tls"
	"log/slog"
	"net/http/httptrace"
	"sync"
	"time"
)

// saida soma o tempo de rede dos pedidos HTTP que o app faz para atender uma
// requisição: quase sempre as consultas ao Turso (o driver usa HTTP e respeita
// o ctx) e, no login, também o Google. Separa o custo de abrir a conexão (DNS,
// TCP e TLS) da espera pela resposta (CI-28).
//
// Supõe pedidos em série, como o app faz hoje. Com pedidos simultâneos as
// contagens continuam certas, mas os tempos se misturam.
type saida struct {
	mu sync.Mutex // os ganchos do httptrace podem rodar em outras goroutines

	pedidos      int
	conexoes     int           // abertas para um pedido, em vez de reaproveitadas
	ociosidade   time.Duration // maior tempo parada de uma conexão reaproveitada
	dns          time.Duration
	tcp          time.Duration
	tls          time.Duration
	espera       time.Duration // do pedido enviado ao 1º byte da resposta
	inicioDNS    time.Time
	inicioTCP    time.Time
	inicioTLS    time.Time
	inicioEspera time.Time
}

// medirSaida devolve um ctx que registra em s os pedidos feitos com ele.
func medirSaida(ctx context.Context, s *saida) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(i httptrace.GotConnInfo) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.pedidos++
			if !i.Reused {
				s.conexoes++
			}
			s.ociosidade = max(s.ociosidade, i.IdleTime)
		},
		DNSStart:     func(httptrace.DNSStartInfo) { s.comecar(&s.inicioDNS) },
		DNSDone:      func(httptrace.DNSDoneInfo) { s.terminar(&s.inicioDNS, &s.dns) },
		ConnectStart: func(string, string) { s.comecar(&s.inicioTCP) },
		ConnectDone: func(_, _ string, err error) {
			// Com IPv4 e IPv6 em disputa, vale o primeiro que conectar.
			if err == nil {
				s.terminar(&s.inicioTCP, &s.tcp)
			}
		},
		TLSHandshakeStart:    func() { s.comecar(&s.inicioTLS) },
		TLSHandshakeDone:     func(tls.ConnectionState, error) { s.terminar(&s.inicioTLS, &s.tls) },
		WroteRequest:         func(httptrace.WroteRequestInfo) { s.comecar(&s.inicioEspera) },
		GotFirstResponseByte: func() { s.terminar(&s.inicioEspera, &s.espera) },
	})
}

// comecar marca o início de uma etapa; se ela já começou, mantém o primeiro.
func (s *saida) comecar(inicio *time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if inicio.IsZero() {
		*inicio = time.Now()
	}
}

// terminar soma a etapa a total e a deixa pronta para o próximo pedido.
func (s *saida) terminar(inicio *time.Time, total *time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if inicio.IsZero() {
		return
	}
	*total += time.Since(*inicio)
	*inicio = time.Time{}
}

// atributo devolve o grupo "saida" do log; sem pedidos, um atributo vazio, que
// o slog ignora. Não leva host, URL nem conteúdo.
func (s *saida) atributo() slog.Attr {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pedidos == 0 {
		return slog.Attr{}
	}
	return slog.Group("saida",
		slog.Int("pedidos", s.pedidos),
		slog.Int("conexoes_novas", s.conexoes),
		slog.Duration("ociosidade", s.ociosidade),
		slog.Duration("dns", s.dns),
		slog.Duration("tcp", s.tcp),
		slog.Duration("tls", s.tls),
		slog.Duration("espera", s.espera),
	)
}
