package middleware

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"testing"
	"testing/synctest"
	"time"
)

// registrar atende um GET / com h, passando pelo Log, e devolve a linha do log.
func registrar(t *testing.T, h http.HandlerFunc) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	Log(slog.New(slog.NewJSONHandler(&buf, nil)))(h).
		ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	var linha map[string]any
	if err := json.Unmarshal(buf.Bytes(), &linha); err != nil {
		t.Fatalf("log %q: %v", buf.String(), err)
	}
	return linha
}

func TestLog_Saida(t *testing.T) {
	const demora = 20 * time.Millisecond
	banco := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(demora)
		_, _ = io.WriteString(w, "ok")
	}))
	defer banco.Close()
	cliente := banco.Client()

	consultar := func(vezes int) http.HandlerFunc {
		return func(_ http.ResponseWriter, r *http.Request) {
			for range vezes {
				req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, banco.URL, nil)
				if err != nil {
					t.Error(err)
					return
				}
				resp, err := cliente.Do(req)
				if err != nil {
					t.Error(err)
					return
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
			}
		}
	}
	conferir := func(linha map[string]any, pedidos, novas float64) map[string]any {
		t.Helper()
		s, ok := linha["saida"].(map[string]any)
		if !ok {
			t.Fatalf("log sem o grupo saida: %v", linha)
		}
		if s["pedidos"] != pedidos || s["conexoes_novas"] != novas {
			t.Errorf("pedidos = %v, conexoes_novas = %v; quero %v e %v", s["pedidos"], s["conexoes_novas"], pedidos, novas)
		}
		if got := s["espera"].(float64); got < pedidos*float64(demora)*0.9 {
			t.Errorf("espera = %v, quero a soma dos %v pedidos", time.Duration(got), pedidos)
		}
		return s
	}

	// O 1º pedido abre a conexão e o 2º a reaproveita.
	s := conferir(registrar(t, consultar(2)), 2, 1)
	if s["tcp"].(float64) <= 0 || s["tls"].(float64) <= 0 {
		t.Errorf("conexão nova sem tempo de tcp ou tls: %v", s)
	}

	// Outra requisição, depois de uma pausa: a mesma conexão, que ficou parada.
	const pausa = 30 * time.Millisecond
	time.Sleep(pausa)
	s = conferir(registrar(t, consultar(1)), 1, 0)
	if s["tcp"].(float64) != 0 || s["tls"].(float64) != 0 {
		t.Errorf("conexão reaproveitada com tempo de tcp ou tls: %v", s)
	}
	if got := s["ociosidade"].(float64); got < float64(pausa)*0.9 {
		t.Errorf("ociosidade = %v, quero ≥ %v", time.Duration(got), pausa)
	}

	// Sem pedidos para fora, o grupo não aparece.
	if linha := registrar(t, consultar(0)); linha["saida"] != nil {
		t.Errorf("saida = %v numa requisição sem pedidos", linha["saida"])
	}
}

// Os ganchos chamados na ordem do Transport, com o relógio falso do synctest.
func TestSaida_Falhas(t *testing.T) {
	const ms = time.Millisecond
	falha := errors.New("falhou")
	casos := []struct {
		nome    string
		passos  func(*httptrace.ClientTrace)
		pedidos int
		tcp     time.Duration
		tls     time.Duration
		espera  time.Duration
		omitido bool
	}{
		{
			nome: "nova tentativa após a conexão parada cair",
			passos: func(c *httptrace.ClientTrace) {
				c.GotConn(httptrace.GotConnInfo{Reused: true, WasIdle: true, IdleTime: 3 * time.Second})
				c.WroteRequest(httptrace.WroteRequestInfo{})
				time.Sleep(5 * ms)
				c.ConnectStart("tcp", "a")
				time.Sleep(10 * ms)
				c.ConnectDone("tcp", "a", nil)
				c.TLSHandshakeStart()
				time.Sleep(20 * ms)
				c.TLSHandshakeDone(tls.ConnectionState{}, nil)
				c.GotConn(httptrace.GotConnInfo{})
				c.WroteRequest(httptrace.WroteRequestInfo{})
				time.Sleep(7 * ms)
				c.GotFirstResponseByte()
			},
			pedidos: 2, tcp: 10 * ms, tls: 20 * ms, espera: 7 * ms,
		},
		{
			nome: "erro ao enviar não conta como espera",
			passos: func(c *httptrace.ClientTrace) {
				c.GotConn(httptrace.GotConnInfo{})
				c.WroteRequest(httptrace.WroteRequestInfo{Err: falha})
				time.Sleep(5 * ms)
				c.GotFirstResponseByte()
			},
			pedidos: 1,
		},
		{
			nome: "falha de TCP aparece e não contamina a conexão seguinte",
			passos: func(c *httptrace.ClientTrace) {
				c.ConnectStart("tcp", "a")
				time.Sleep(10 * ms)
				c.ConnectDone("tcp", "a", falha)
				time.Sleep(100 * ms)
				c.ConnectStart("tcp", "a")
				time.Sleep(3 * ms)
				c.ConnectDone("tcp", "a", nil)
			},
			tcp: 13 * ms,
		},
		{
			nome: "IPv4 e IPv6 em disputa: vale a primeira que conecta",
			passos: func(c *httptrace.ClientTrace) {
				c.ConnectStart("tcp", "v6")
				time.Sleep(4 * ms)
				c.ConnectStart("tcp", "v4")
				time.Sleep(6 * ms)
				c.ConnectDone("tcp", "v4", nil)
				time.Sleep(50 * ms)
				c.ConnectDone("tcp", "v6", falha)
			},
			tcp: 10 * ms,
		},
		{nome: "sem rede", passos: func(*httptrace.ClientTrace) {}, omitido: true},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var s saida
				c.passos(httptrace.ContextClientTrace(medirSaida(context.Background(), &s)))
				if s.pedidos != c.pedidos || s.tcp != c.tcp || s.tls != c.tls || s.espera != c.espera {
					t.Errorf("pedidos, tcp, tls, espera = %d, %v, %v, %v; quero %d, %v, %v, %v",
						s.pedidos, s.tcp, s.tls, s.espera, c.pedidos, c.tcp, c.tls, c.espera)
				}
				if omitido := s.atributo().Equal(slog.Attr{}); omitido != c.omitido {
					t.Errorf("omitido do log = %v, quero %v", omitido, c.omitido)
				}
			})
		})
	}
}
