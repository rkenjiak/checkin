package handlers_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"checkin/internal/auth"
	"checkin/internal/domain"
	"checkin/internal/store"
	"checkin/internal/web"
	"checkin/static"
)

// appDados é o app inteiro com acesso direto ao banco (para estragá-lo) e ao
// log (para conferir que nada exportado passa por ele).
type appDados struct {
	*app
	db  *sql.DB
	log *bytes.Buffer
	ana domain.Usuario
	bia domain.Usuario
}

func novoAppDados(t *testing.T) *appDados {
	t.Helper()
	sqlDB, err := store.Abrir(t.Context(), store.Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return novoAppDadosEm(t, sqlDB)
}

func novoAppDadosEm(t testing.TB, sqlDB *sql.DB) *appDados {
	t.Helper()
	ctx := context.Background()
	if _, err := store.Migrar(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	// 02h30 UTC de 16/12 = 23h30 de 15/12 em São Paulo.
	agora := func() time.Time { return time.Date(2026, 12, 16, 2, 30, 0, 0, time.UTC) }
	st := store.Novo(sqlDB).ComRelogio(agora)
	d := &appDados{db: sqlDB, log: new(bytes.Buffer)}
	for _, u := range []struct {
		destino     *domain.Usuario
		email, nome string
	}{{&d.ana, "ana@exemplo.com", "Ana Sigilosa"}, {&d.bia, "bia@exemplo.com", "Bia Sigilosa"}} {
		var err error
		if *u.destino, err = st.SalvarUsuario(ctx, u.email, u.nome); err != nil {
			t.Fatal(err)
		}
	}
	deps := web.Deps{
		Store: st, Sessoes: auth.NovasSessoes("segredo-de-teste", false),
		Acesso: auth.NovoAcesso(nil, []string{"ana@exemplo.com", "bia@exemplo.com"}, st),
		Log:    slog.New(slog.NewJSONHandler(d.log, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Versao: "teste", Agora: agora,
	}
	d.app = &app{handler: web.Handler(deps), store: st, sessoes: deps.Sessoes}
	d.t, _ = t.(*testing.T)
	return d
}

func (a *appDados) exec(t testing.TB, q string, args ...any) {
	t.Helper()
	if _, err := a.db.ExecContext(context.Background(), q, args...); err != nil {
		t.Fatalf("%v\n%s", err, q)
	}
}

// historico cria n atividades com dias check-ins cada.
func (a *appDados) historico(t testing.TB, u domain.Usuario, n, dias int) {
	t.Helper()
	a.exec(t, `WITH RECURSIVE k(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM k WHERE i < ?)
		INSERT INTO atividades (usuario_id, nome, nome_chave, descricao, tipo, unidade, modo_meta, alvo_dia, meta_desde, criado_em, atualizado_em)
		SELECT ?, printf('Sigilosa %03d', i), printf('sigilosa %03d', i), 'descrição sigilosa', 'QUANTIDADE', 'ml', 'DIARIA', 200000, '2016-01-01', 0, 0 FROM k`, n, u.ID)
	a.exec(t, `WITH RECURSIVE k(i) AS (SELECT 0 UNION ALL SELECT i + 1 FROM k WHERE i < ? - 1)
		INSERT INTO checkins_dia (atividade_id, data, valor, atualizado_em)
		SELECT a.id, date('2026-12-15', '-' || k.i || ' days'), (k.i * 7919 + a.id) % 300000, 1797720011000 - k.i * 86400000 - (k.i * 104729) % 50000000
		FROM atividades AS a, k WHERE a.usuario_id = ?`, dias, u.ID)
}

func (a *appDados) cookie(t testing.TB, u domain.Usuario) *http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	if err := a.sessoes.Iniciar(rec, u); err != nil {
		t.Fatal(err)
	}
	return rec.Result().Cookies()[0]
}

func descomprimir(t testing.TB, b string) string {
	t.Helper()
	gz, err := gzip.NewReader(strings.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestBaixarDados_Cabecalhos(t *testing.T) {
	a := novoAppDados(t)
	a.historico(t, a.ana, 2, 5)
	res := a.req("POST", "/conta/dados", nil, opcoes{usuario: &a.ana})
	puro := esperarStatus(t, res, http.StatusOK)
	for k, v := range map[string]string{
		"Content-Type":        "application/json; charset=utf-8",
		"Content-Disposition": `attachment; filename="checkin-dados-2026-12-15.json"`,
		"Cache-Control":       "no-store",
		"Vary":                "Accept-Encoding",
		"Content-Encoding":    "",
		"Content-Length":      "",
	} {
		if got := res.Header.Get(k); got != v {
			t.Errorf("%s = %q, quero %q", k, got, v)
		}
	}
	contem(t, puro, `"exportado_em": "2026-12-15T23:30:00-03:00"`, `"email": "ana@exemplo.com"`)

	for aceita, comprime := range map[string]bool{
		"gzip": true, "br, GZIP;q=0.5": true, "*": true, "x-gzip": true, "deflate, gzip;q=1.0, *;q=0": true,
		"gzip;q=0": false, "gzip; q=0.000, *": false, "br": false, "*;q=0": false, "identity": false, "gzip;q=x": false, "": false,
	} {
		res := a.req("POST", "/conta/dados", nil, opcoes{usuario: &a.ana, cabec: map[string]string{"Accept-Encoding": aceita}})
		corpo := esperarStatus(t, res, http.StatusOK)
		if got := res.Header.Get("Content-Encoding") == "gzip"; got != comprime {
			t.Errorf("Accept-Encoding %q: gzip = %v", aceita, got)
			continue
		}
		if comprime {
			corpo = descomprimir(t, corpo)
		}
		if corpo != puro {
			t.Errorf("Accept-Encoding %q: conteúdo diferente", aceita)
		}
		if res.Header.Get("Vary") != "Accept-Encoding" {
			t.Errorf("Accept-Encoding %q: Vary = %q", aceita, res.Header.Get("Vary"))
		}
	}
}

// O usuário vem só da sessão: nada na query, no corpo ou nos cabeçalhos troca
// de pessoa.
func TestBaixarDados_IsolamentoEntreUsuarios(t *testing.T) {
	a := novoAppDados(t)
	a.exec(t, `INSERT INTO atividades (usuario_id, nome, nome_chave, tipo, modo_meta, alvo_dia, meta_desde, criado_em, atualizado_em)
		VALUES (?, 'só da Ana', 'a', 'SIM_NAO', 'DIARIA', 100, '2026-01-01', 0, 0), (?, 'só da Bia', 'b', 'SIM_NAO', 'DIARIA', 100, '2026-01-01', 0, 0)`, a.ana.ID, a.bia.ID)
	a.exec(t, `INSERT INTO tokens_api (usuario_id, nome, hash, sufixo, escopo, criado_em) VALUES (?, 'chave da Bia', ?, 'SUFB', 'LEITURA', 0), (?, 'chave da Ana', ?, 'SUFA', 'LEITURA', 0)`,
		a.bia.ID, strings.Repeat("b", 64), a.ana.ID, strings.Repeat("a", 64))
	a.exec(t, `INSERT INTO emails_autorizados (email, adicionado_por, criado_em) VALUES ('convidado@exemplo.com', 'dono@exemplo.com', 0)`)

	normal := esperarStatus(t, a.req("POST", "/conta/dados", nil, opcoes{usuario: &a.ana}), http.StatusOK)
	contem(t, normal, "só da Ana", "chave da Ana")
	naoContem(t, normal, "Bia", "bia@", "SUF", strings.Repeat("a", 64), "hash", "sufixo", "convidado@", "dono@", "usuario_id")

	id := itoa(a.bia.ID)
	forjado := esperarStatus(t, a.req("POST", "/conta/dados?usuario_id="+id+"&id="+id+"&email=bia@exemplo.com",
		url.Values{"usuario_id": {id}, "id": {id}, "email": {"bia@exemplo.com"}},
		opcoes{usuario: &a.ana, cabec: map[string]string{"X-User-Id": id, "X-Usuario-Id": id, "Authorization": "Bearer checkin_x"}}), http.StatusOK)
	if forjado != normal {
		t.Error("parâmetros forjados mudaram o arquivo")
	}
	daBia := esperarStatus(t, a.req("POST", "/conta/dados", nil, opcoes{usuario: &a.bia}), http.StatusOK)
	contem(t, daBia, "só da Bia")
	naoContem(t, daBia, "Ana", "ana@")
}

func esperarSemArquivo(t *testing.T, res *http.Response, corpo string) {
	t.Helper()
	if cd := res.Header.Get("Content-Disposition"); cd != "" {
		t.Errorf("Content-Disposition = %q", cd)
	}
	if strings.Contains(corpo, "checkin-dados") || strings.Contains(corpo, "versao_formato") || strings.Contains(corpo, "Sigilosa 0") {
		t.Errorf("a resposta tem pedaço do arquivo:\n%s", corpo)
	}
}

func TestBaixarDados_SemAcesso(t *testing.T) {
	a := novoAppDados(t)
	referer := map[string]string{"Referer": "http://example.com/conta"}
	recusa := func(nome string, r *http.Request, status int, destino string) {
		t.Helper()
		rec := httptest.NewRecorder()
		a.handler.ServeHTTP(rec, r)
		res := rec.Result()
		corpo := ler(t, res)
		if res.StatusCode != status || res.Header.Get("Location") != destino {
			t.Errorf("%s: %d para %q, quero %d para %q", nome, res.StatusCode, res.Header.Get("Location"), status, destino)
		}
		esperarSemArquivo(t, res, corpo)
	}
	pedido := func(metodo string, cabec map[string]string) *http.Request {
		r := httptest.NewRequest(metodo, "/conta/dados", nil)
		for k, v := range cabec {
			r.Header.Set(k, v)
		}
		return r
	}
	recusa("sem sessão", pedido("POST", referer), http.StatusSeeOther, "/entrar?volta=%2Fconta")

	vencido := pedido("POST", referer)
	rec := httptest.NewRecorder()
	velhas := auth.NovasSessoes("segredo-de-teste", false).ComRelogio(func() time.Time { return time.Now().AddDate(0, -3, 0) })
	if err := velhas.Iniciar(rec, a.ana); err != nil {
		t.Fatal(err)
	}
	vencido.AddCookie(rec.Result().Cookies()[0])
	recusa("sessão expirada", vencido, http.StatusSeeOther, "/entrar?erro=expirou&volta=%2Fconta")

	// Uma chave de assistente válida não abre a rota.
	tokens := auth.NovosTokens(a.store, auth.NovoAcesso(nil, []string{"ana@exemplo.com"}, a.store))
	chave, _, err := tokens.Criar(t.Context(), a.ana.ID, domain.NovaChave{Nome: "Muse", Escopo: domain.EscopoEscrita, Validade: domain.ValidadeSemVencimento})
	if err != nil {
		t.Fatal(err)
	}
	recusa("chave MCP sem cookie", pedido("POST", map[string]string{"Authorization": "Bearer " + chave}), http.StatusSeeOther, "/entrar")

	outra := pedido("POST", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://outro.example"})
	outra.AddCookie(a.cookie(t, a.ana))
	recusa("outra origem", outra, http.StatusForbidden, "")

	get := pedido("GET", nil)
	get.AddCookie(a.cookie(t, a.ana))
	recusa("GET", get, http.StatusNotFound, "")
}

// Falha em qualquer consulta ou conversão vira uma página de erro inteira, com
// a volta para a Conta, e o log não cita o dado.
func TestBaixarDados_Erros(t *testing.T) {
	casos := map[string]string{
		"consulta da conta":      `ALTER TABLE usuarios RENAME TO u2`,
		"consulta de atividades": `ALTER TABLE checkins_dia RENAME TO c2`,
		"consulta de chaves":     `ALTER TABLE tokens_api RENAME TO t2`,
		"conta apagada":          `DELETE FROM usuarios`,
		"data do check-in":       `UPDATE checkins_dia SET data = 'SIGILO' WHERE atividade_id = (SELECT max(id) FROM atividades) AND data = '2026-12-15'`,
		"valor do check-in":      `UPDATE checkins_dia SET valor = 1234.5678 WHERE atividade_id = (SELECT max(id) FROM atividades) AND data = '2026-12-15'`,
		"meta anterior":          `INSERT INTO metas_anteriores (atividade_id, desde, ate, modo_meta) SELECT max(id), 'SIGILO', 'SIGILO', 'SEM_META' FROM atividades`,
		"valores rápidos":        `UPDATE atividades SET valores_rapidos = 'SIGILO' WHERE id = (SELECT max(id) FROM atividades)`,
		"coluna de outro tipo":   `UPDATE atividades SET criado_em = 'SIGILO' WHERE id = (SELECT max(id) FROM atividades)`,
	}
	for nome, estrago := range casos {
		t.Run(nome, func(t *testing.T) {
			a := novoAppDados(t)
			a.historico(t, a.ana, 3, 500) // o erro vem depois de muito já escrito
			a.exec(t, estrago)
			for _, aceita := range []string{"", "gzip"} {
				res := a.req("POST", "/conta/dados", nil, opcoes{usuario: &a.ana, cabec: map[string]string{"Accept-Encoding": aceita}})
				corpo := esperarStatus(t, res, http.StatusInternalServerError)
				esperarSemArquivo(t, res, corpo)
				if ct := res.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" || res.Header.Get("Content-Encoding") != "" {
					t.Errorf("Content-Type = %q, Content-Encoding = %q", ct, res.Header.Get("Content-Encoding"))
				}
				contem(t, corpo, "Não deu para gerar o arquivo.", `href="/conta" class="botao`, "Voltar à Conta", "</html>")
			}
			contem(t, a.log.String(), `"erro":"exportar dados: `)
			semConteudoNoLog(t, a.log.String())
		})
	}
}

func semConteudoNoLog(t *testing.T, log string) {
	t.Helper()
	for _, s := range []string{"SIGILO", "igilos", "ana@", "2026-12-15\"", "1234.5678"} {
		if strings.Contains(log, s) {
			t.Errorf("o log tem %q:\n%s", s, log)
		}
	}
}

func TestBaixarDados_LogSemConteudo(t *testing.T) {
	a := novoAppDados(t)
	a.historico(t, a.ana, 2, 5)
	esperarStatus(t, a.req("POST", "/conta/dados", nil, opcoes{usuario: &a.ana}), http.StatusOK)
	contem(t, a.log.String(), `"caminho":"/conta/dados","status":200`)
	semConteudoNoLog(t, a.log.String())
}

// gravadorBlocos anota o tamanho de cada Write e quantos Flush vieram.
type gravadorBlocos struct {
	*httptest.ResponseRecorder
	escritas []int
	flushes  int
}

func (g *gravadorBlocos) Write(b []byte) (int, error) {
	g.escritas = append(g.escritas, len(b))
	return g.ResponseRecorder.Write(b)
}
func (g *gravadorBlocos) Flush() { g.flushes++ }

// Acima dos 4,5 MB da Vercel: em blocos com Flush, sem Content-Length.
func TestBaixarDados_GrandeEmBlocos(t *testing.T) {
	a := novoAppDados(t)
	a.historico(t, a.ana, 14, 3653)
	g := &gravadorBlocos{ResponseRecorder: httptest.NewRecorder()}
	r := httptest.NewRequest(http.MethodPost, "/conta/dados", nil)
	r.AddCookie(a.cookie(t, a.ana))
	a.handler.ServeHTTP(g, r)
	if n := g.Body.Len(); n <= 4_500_000 || !json.Valid(g.Body.Bytes()) {
		t.Fatalf("%d bytes, quero mais de 4,5 MB de JSON válido", n)
	}
	if g.flushes != len(g.escritas) {
		t.Errorf("%d flushes para %d blocos", g.flushes, len(g.escritas))
	}
	for i, n := range g.escritas {
		if n > 64<<10 || (n < 32<<10 && i < len(g.escritas)-1) {
			t.Fatalf("bloco %d tem %d bytes", i, n)
		}
	}

	srv := httptest.NewServer(a.handler)
	defer srv.Close()
	res := a.baixar(t, srv, &http.Client{Transport: &http.Transport{DisableCompression: true}})
	defer func() { _ = res.Body.Close() }()
	corpo, err := io.ReadAll(res.Body)
	if err != nil || res.ContentLength != -1 || len(res.TransferEncoding) != 1 || res.TransferEncoding[0] != "chunked" {
		t.Errorf("Content-Length = %d, Transfer-Encoding = %v, erro = %v", res.ContentLength, res.TransferEncoding, err)
	}
	if !bytes.Equal(corpo, g.Body.Bytes()) {
		t.Error("o arquivo mudou no caminho")
	}
}

func (a *appDados) baixar(t testing.TB, srv *httptest.Server, c *http.Client) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL+"/conta/dados", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(a.cookie(t, a.ana))
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	return res
}

// clienteLento tem um buffer de recepção pequeno: o servidor fica preso no
// envio até o cliente ler.
func clienteLento() *http.Client {
	return &http.Client{Transport: &http.Transport{
		DisableCompression: true, DisableKeepAlives: true,
		DialContext: func(ctx context.Context, rede, end string) (net.Conn, error) {
			c, err := (&net.Dialer{}).DialContext(ctx, rede, end)
			if tcp, ok := c.(*net.TCPConn); ok {
				_ = tcp.SetReadBuffer(256 << 10)
			}
			return c, err
		},
	}}
}

// O WriteTimeout do servidor vale para a resposta inteira; esta rota renova o
// prazo a cada bloco, então um download lento chega ao fim.
func TestBaixarDados_DownloadLentoNaoECortado(t *testing.T) {
	a := novoAppDados(t)
	a.historico(t, a.ana, 20, 3653)
	srv := httptest.NewUnstartedServer(a.handler)
	srv.Config.WriteTimeout = 200 * time.Millisecond // a montagem já passa disso
	srv.Start()
	defer srv.Close()
	res := a.baixar(t, srv, clienteLento())
	defer func() { _ = res.Body.Close() }()
	time.Sleep(600 * time.Millisecond)
	corpo, err := io.ReadAll(res.Body)
	if err != nil || !json.Valid(corpo) {
		t.Errorf("download cortado em %d bytes: %v", len(corpo), err)
	}
}

// quebraNoMeio falha depois de n bytes, como uma conexão que cai.
type quebraNoMeio struct {
	http.ResponseWriter
	n int
}

func (q *quebraNoMeio) Unwrap() http.ResponseWriter { return q.ResponseWriter }
func (q *quebraNoMeio) Write(b []byte) (int, error) {
	if q.n -= len(b); q.n < 0 {
		return 0, errors.New("caiu")
	}
	return q.ResponseWriter.Write(b)
}

func TestBaixarDados_EnvioInterrompidoEErroNoCliente(t *testing.T) {
	a := novoAppDados(t)
	a.historico(t, a.ana, 5, 3653)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.handler.ServeHTTP(&quebraNoMeio{w, 1 << 20}, r)
	}))
	res := a.baixar(t, srv, &http.Client{Transport: &http.Transport{DisableCompression: true}})
	corpo, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	srv.Close() // espera o handler antes de ler o log
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("o cliente leu %d bytes com erro %v, quero io.ErrUnexpectedEOF", len(corpo), err)
	}
	contem(t, a.log.String(), "envio dos dados interrompido")
	naoContem(t, a.log.String(), "panic")
	semConteudoNoLog(t, a.log.String())
}

// A Conta tem a linha entre Assistentes e Administração, num form comum.
func TestConta_BaixarMeusDados(t *testing.T) {
	a, _ := novoApp(t, true) // o usuário local é admin
	corpo := esperarStatus(t, a.req("GET", "/conta", nil, opcoes{}), http.StatusOK)
	form := regexp.MustCompile(`(?s)<form method="post" action="/conta/dados">.*?</form>`).FindString(corpo)
	contem(t, form, `<button type="submit"`, "Baixar meus dados", "Uma cópia da sua conta, atividades e check-ins (arquivo JSON).", "<svg")
	naoContem(t, form, "hx-")
	i, j, k := strings.Index(corpo, "Assistentes de IA"), strings.Index(corpo, "Baixar meus dados"), strings.Index(corpo, "Administração")
	if i < 0 || i >= j || j >= k {
		t.Errorf("ordem: Assistentes %d, Baixar %d, Administração %d", i, j, k)
	}
}

// O service worker desiste de todo pedido que não é GET antes de qualquer
// respondWith, e a rota não está no pré-cache.
func TestBaixarDados_ForaDoServiceWorker(t *testing.T) {
	script := string(static.ServiceWorker("teste"))
	naoContem(t, strings.Join(static.PrecacheServiceWorker(), " "), "/conta")
	_, fetch, ok := strings.Cut(script, `self.addEventListener("fetch"`)
	sai := strings.Index(fetch, `if (pedido.method !== "GET") return;`)
	if !ok || sai < 0 || sai > strings.Index(fetch, "respondWith") {
		t.Error("o service worker precisa sair em pedidos que não são GET antes de responder")
	}
}

// BenchmarkBaixarDados mede tamanho, tempo e memória do arquivo (inclusive o
// pior caso, 100 atividades e 10 anos), em SQLite em memória ou, com
// CHECKIN_BENCH_LIBSQL_URL, num servidor libSQL descartável:
//
//	go test -run '^$' -bench BaixarDados -benchtime 5x ./internal/web/handlers/
func BenchmarkBaixarDados(b *testing.B) {
	for _, c := range []struct {
		nome    string
		n, dias int
	}{{"15x1ano", 15, 365}, {"15x10anos", 15, 3653}, {"100x10anos", 100, 3653}} {
		for _, codificacao := range []string{"identity", "gzip"} {
			b.Run(c.nome+"/"+codificacao, func(b *testing.B) {
				destino, token := store.Memoria, ""
				if u := os.Getenv("CHECKIN_BENCH_LIBSQL_URL"); u != "" {
					destino, token = u, os.Getenv("CHECKIN_BENCH_LIBSQL_TOKEN")
				}
				sqlDB, err := store.Abrir(context.Background(), destino, token)
				if err != nil {
					b.Fatal(err)
				}
				defer func() { _ = sqlDB.Close() }()
				a := novoAppDadosEm(b, sqlDB)
				defer a.exec(b, `DELETE FROM usuarios WHERE id IN (?, ?)`, a.ana.ID, a.bia.ID)
				a.historico(b, a.ana, c.n, c.dias)
				cookie := a.cookie(b, a.ana)

				var bytesEnviados int
				var pico uint64
				b.ReportAllocs()
				for b.Loop() {
					b.StopTimer()
					medidor := medirPico()
					r := httptest.NewRequest(http.MethodPost, "/conta/dados", nil)
					r.Header.Set("Accept-Encoding", codificacao)
					r.AddCookie(cookie)
					w := &descarta{h: http.Header{}}
					b.StartTimer()
					a.handler.ServeHTTP(w, r)
					b.StopTimer()
					pico = max(pico, medidor())
					if w.status != http.StatusOK {
						b.Fatalf("status %d\n%s", w.status, a.log)
					}
					bytesEnviados = w.n
					b.StartTimer()
				}
				b.ReportMetric(float64(bytesEnviados), "bytes-arquivo")
				b.ReportMetric(float64(pico)/1e6, "pico-MB")
			})
		}
	}
}

// descarta é um cliente que não guarda a resposta.
type descarta struct {
	h      http.Header
	status int
	n      int
}

func (d *descarta) Header() http.Header         { return d.h }
func (d *descarta) WriteHeader(s int)           { d.status = s }
func (d *descarta) Flush()                      {}
func (d *descarta) Write(b []byte) (int, error) { d.n += len(b); return len(b), nil }

// medirPico amostra o heap a cada milissegundo; a função devolvida para e diz
// o maior aumento visto (inclui lixo ainda não coletado).
func medirPico() func() uint64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	base, pico := m.HeapAlloc, m.HeapAlloc
	parar, fim := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(fim)
		for {
			runtime.ReadMemStats(&m)
			pico = max(pico, m.HeapAlloc)
			select {
			case <-parar:
				return
			case <-time.After(time.Millisecond):
			}
		}
	}()
	return func() uint64 {
		close(parar)
		<-fim
		return pico - base
	}
}
