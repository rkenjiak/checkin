package mcp_test

// Orçamento de consultas e latência (RNF-04, CI-28): a Hoje, a página da
// atividade, o check-in e as tools do MCP medidos sobre o app inteiro
// (web.Handler, com middlewares, sessão por cookie e chave de conexão) e
// uma carga realista: 15 atividades ativas com 1 ano de checkins_dia, metas
// que mudaram, uma arquivada com histórico e outro usuário no mesmo banco.
//
// TestOrcamentoDeConsultas trava o número de consultas de cada rota e
// confere que ele não cresce com a carga (zero N+1). BenchmarkOrcamento
// mede a latência; com CHECKIN_BENCH_LIBSQL_URL roda contra um servidor
// libSQL/Turso (ver `make bench-turso` e docs/ARQUITETURA.md › Desempenho).

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"checkin/internal/auth"
	"checkin/internal/domain"
	"checkin/internal/mcp"
	"checkin/internal/store"
	"checkin/internal/web"
	"checkin/internal/web/views"
)

// carga é o tamanho do cenário: atividades ativas e dias de histórico.
type carga struct {
	atividades int
	dias       int
}

var (
	// cargaReal é a do critério de aceite do CI-28.
	cargaReal = carga{atividades: 15, dias: 365}
	// cargaMinima tem uma atividade de cada tipo e uma semana: o número
	// de consultas tem de ser o mesmo da cargaReal (zero N+1).
	cargaMinima = carga{atividades: 3, dias: 7}
)

// inicioBanca é 03h00 de sexta, 18/12/2026, em São Paulo: o benchmark
// avança o relógio (limite de uso do MCP) sem trocar de dia.
var inicioBanca = time.Date(2026, 12, 18, 6, 0, 0, 0, time.UTC)

const segredoBanca = "segredo-de-teste-com-32-caracteres-ou-mais"

// banca é o app inteiro servido por HTTP sobre um banco com a carga.
type banca struct {
	tb        testing.TB
	ctx       context.Context
	consultas *atomic.Int64
	agora     *atomic.Pointer[time.Time] // o relógio do app (hoje e limite de uso do MCP)
	srv       *httptest.Server
	cliente   *http.Client
	cookie    *http.Cookie
	chave     string
	sessao    *sdk.ClientSession

	hoje, ontem domain.Data
	simNao      domain.Atividade // ativa, Sim/não diária
	contagem    domain.Atividade // ativa, Contagem, sem registro ontem
	quantidade  domain.Atividade // ativa, Quantidade, sem registro ontem
	versionada  domain.Atividade // ativa, Contagem, com metas anteriores (sem elas na carga mínima)
	vez         int              // alterna os check-ins (idempotentes, sem crescer)
}

// novaBanca abre o banco (em memória, ou o servidor libSQL de
// CHECKIN_BENCH_LIBSQL_URL quando remoto), migra, semeia a carga e sobe o app.
func novaBanca(tb testing.TB, c carga, remoto bool) *banca {
	tb.Helper()
	ctx := context.Background()
	destino, token := store.Memoria, ""
	if remoto {
		destino, token = os.Getenv("CHECKIN_BENCH_LIBSQL_URL"), os.Getenv("CHECKIN_BENCH_LIBSQL_TOKEN")
	}
	sqlDB, err := store.Abrir(ctx, destino, token)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = sqlDB.Close() })
	if _, err := store.Migrar(ctx, sqlDB); err != nil {
		tb.Fatal(err)
	}

	b := &banca{tb: tb, ctx: ctx, consultas: new(atomic.Int64), agora: new(atomic.Pointer[time.Time])}
	b.agora.Store(&inicioBanca)
	// Dois relógios: o do app (web.Deps.Agora: hoje e o limite de uso do
	// MCP) anda 2 s por requisição ao MCP (andar), para o benchmark não
	// esbarrar no 429; o dos caches de autenticação (60 s), da sessão, do
	// último uso da chave e dos timestamps do store fica parado, como numa
	// instância quente: os caches não vencem no meio da medição.
	relogio := func() time.Time { return *b.agora.Load() }
	fixo := func() time.Time { return inicioBanca }
	b.hoje = domain.DataDe(inicioBanca)
	b.ontem = b.hoje.SomarDias(-1)
	st := store.Novo(sqlDB).ComRelogio(fixo).ComContador(b.consultas)

	// E-mails únicos: num banco remoto compartilhado, cada execução tem os
	// seus usuários, apagados no fim (o CASCADE leva atividades, registros
	// e chaves).
	sufixo := fmt.Sprintf("%d", time.Now().UnixNano())
	var usuarios []int64
	var emails []int64
	tb.Cleanup(func() {
		for _, id := range emails {
			if err := st.RemoverEmailAutorizado(context.Background(), id); err != nil {
				tb.Logf("limpeza: remover e-mail autorizado %d: %v", id, err)
			}
		}
		for _, id := range usuarios {
			if _, err := sqlDB.ExecContext(context.Background(), "DELETE FROM usuarios WHERE id = ?", id); err != nil {
				tb.Logf("limpeza: apagar usuário %d: %v", id, err)
			}
		}
	})
	novoUsuario := func(nome string) domain.Usuario {
		email := strings.ToLower(nome) + "-" + sufixo + "@exemplo.com"
		u, err := st.SalvarUsuario(ctx, email, nome)
		if err != nil {
			tb.Fatal(err)
		}
		usuarios = append(usuarios, u.ID)
		e, err := st.AdicionarEmailAutorizado(ctx, email, "dono@exemplo.com")
		if err != nil {
			tb.Fatal(err)
		}
		emails = append(emails, e.ID)
		return u
	}
	ana, bia := novoUsuario("Ana"), novoUsuario("Bia")

	ativas := semear(tb, ctx, sqlDB, st, ana, c, b.hoje)
	semear(tb, ctx, sqlDB, st, bia, carga{atividades: 3, dias: c.dias}, b.hoje)
	b.simNao, b.contagem, b.quantidade, b.versionada = ativas[0], ativas[1], ativas[2], ativas[1]
	if len(ativas) > 4 {
		b.versionada = ativas[4] // Contagem com metas anteriores (semear)
	}

	sessoes := auth.NovasSessoes(segredoBanca, false).ComRelogio(fixo)
	acesso := auth.NovoAcesso(nil, nil, st).ComRelogio(fixo)
	tokens := auth.NovosTokens(st, acesso).ComRelogio(fixo)
	b.srv = httptest.NewServer(web.Handler(web.Deps{
		Store: st, Sessoes: sessoes, Acesso: acesso, Tokens: tokens,
		Log: slog.New(slog.DiscardHandler), Versao: "teste", Agora: relogio,
	}))
	tb.Cleanup(b.srv.Close)
	b.cliente = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	rec := httptest.NewRecorder()
	if err := sessoes.Iniciar(rec, ana); err != nil {
		tb.Fatal(err)
	}
	b.cookie = rec.Result().Cookies()[0]

	b.chave, _, err = tokens.Criar(ctx, ana.ID, domain.NovaChave{Nome: "Muse", Escopo: domain.EscopoEscrita, Validade: domain.Validade1Ano})
	if err != nil {
		tb.Fatal(err)
	}
	b.sessao = b.conectar()
	tb.Cleanup(func() { _ = b.sessao.Close() })

	// Esquenta: o cache do acesso (web) e o da chave, com o último uso já
	// gravado nesta hora (MCP). Daí em diante, autenticar não consulta o banco.
	b.get("/", nil)
	b.tool("ver_dia", nil)
	return b
}

// semear cria c.atividades ativas (Sim/não diária, Contagem semanal e
// Quantidade em dias fixos, alternadas), as de Contagem com o alvo mudado
// duas vezes (metas_anteriores) quando há 30 dias ou mais, uma arquivada com histórico, e registros em
// 7 de cada 10 dias dos últimos c.dias. Devolve as ativas.
func semear(tb testing.TB, ctx context.Context, sqlDB *sql.DB, st *store.Store, u domain.Usuario, c carga, hoje domain.Data) []domain.Atividade {
	tb.Helper()
	criada := hoje.SomarDias(-c.dias - 1)
	entrada := func(i int, alvo string) domain.EntradaAtividade {
		nome := fmt.Sprintf("Atividade %02d", i)
		switch i % 3 {
		case 0:
			return domain.EntradaAtividade{Nome: nome, Tipo: "SIM_NAO", ModoMeta: "DIARIA"}
		case 1:
			return domain.EntradaAtividade{Nome: nome, Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "SEMANAL", AlvoDia: alvo, VezesSemana: "5"}
		default:
			return domain.EntradaAtividade{Nome: nome, Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIAS_FIXOS", AlvoDia: alvo + "00", DiasSemana: []string{"0", "2", "4"}}
		}
	}
	validar := func(e domain.EntradaAtividade) domain.DadosAtividade {
		d, erros := domain.ValidarAtividade(e)
		if erros != nil {
			tb.Fatalf("entrada inválida %+v: %v", e, erros)
		}
		return d
	}

	var ativas []domain.Atividade
	var versionadas int
	var linhas []string
	var args []any
	for i := range c.atividades + 1 {
		a, err := st.CriarAtividade(ctx, u.ID, validar(entrada(i, "6")), criada)
		if err != nil {
			tb.Fatal(err)
		}
		if i%3 == 1 && c.dias >= 30 {
			versionadas++
			for _, v := range []struct {
				alvo  string
				desde domain.Data
			}{{"8", hoje.SomarDias(-c.dias * 2 / 3)}, {"10", hoje.SomarDias(-c.dias / 6)}} {
				if a, err = st.AtualizarAtividade(ctx, u.ID, a.ID, validar(entrada(i, v.alvo)), v.desde); err != nil {
					tb.Fatal(err)
				}
			}
		}
		for d := range c.dias {
			if (d*7+i)%10 >= 7 {
				continue
			}
			valor := int64(domain.ValorFeito)
			switch a.Tipo {
			case domain.TipoContagem:
				valor = int64(d%9+1) * 1_00
			case domain.TipoQuantidade:
				valor = int64(d%5+1) * 250_00
			}
			linhas = append(linhas, "(?, ?, ?, 0)")
			args = append(args, a.ID, hoje.SomarDias(-d).String(), valor)
		}
		if i == c.atividades { // a última fica arquivada, com o histórico
			if _, err := st.ArquivarAtividade(ctx, u.ID, a.ID); err != nil {
				tb.Fatal(err)
			}
			continue
		}
		ativas = append(ativas, a)
	}
	// A carga precisa de metas da época: cada versionada guardou duas.
	if versionadas > 0 {
		var n int
		if err := sqlDB.QueryRowContext(ctx, `SELECT count(*) FROM metas_anteriores AS m
			JOIN atividades AS a ON a.id = m.atividade_id WHERE a.usuario_id = ?`, u.ID).Scan(&n); err != nil {
			tb.Fatal(err)
		}
		if n != 2*versionadas {
			tb.Fatalf("metas_anteriores: %d linhas, quero %d (2 por atividade versionada)", n, 2*versionadas)
		}
	}
	// Em lotes: um INSERT por 200 linhas (poucas idas e voltas no remoto).
	const lote = 200
	for i := 0; i < len(linhas); i += lote {
		fim := min(i+lote, len(linhas))
		q := "INSERT INTO checkins_dia (atividade_id, data, valor, atualizado_em) VALUES " + strings.Join(linhas[i:fim], ", ")
		if _, err := sqlDB.ExecContext(ctx, q, args[i*3:fim*3]...); err != nil {
			tb.Fatal(err)
		}
	}
	return ativas
}

func (b *banca) conectar() *sdk.ClientSession {
	b.tb.Helper()
	h := http.Header{"Authorization": {"Bearer " + b.chave}}
	cliente := sdk.NewClient(&sdk.Implementation{Name: "banca", Version: "1"}, nil)
	s, err := cliente.Connect(b.ctx, &sdk.StreamableClientTransport{
		Endpoint:             b.srv.URL + mcp.Caminho,
		HTTPClient:           &http.Client{Transport: comCabecalhos{h: h, base: http.DefaultTransport}},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		b.tb.Fatal(err)
	}
	return s
}

// pedir faz a requisição com o cookie da sessão e confere o status.
func (b *banca) pedir(metodo, caminho string, form url.Values, cabec map[string]string, status int) {
	b.tb.Helper()
	var corpo io.Reader
	if form != nil {
		corpo = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(b.ctx, metodo, b.srv.URL+caminho, corpo)
	if err != nil {
		b.tb.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range cabec {
		req.Header.Set(k, v)
	}
	req.AddCookie(b.cookie)
	res, err := b.cliente.Do(req)
	if err != nil {
		b.tb.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	pagina, _ := io.ReadAll(res.Body)
	if res.StatusCode != status {
		b.tb.Fatalf("%s %s: status %d, quero %d\n%s", metodo, caminho, res.StatusCode, status, pagina)
	}
}

func (b *banca) get(caminho string, cabec map[string]string) {
	b.tb.Helper()
	b.pedir(http.MethodGet, caminho, nil, cabec, http.StatusOK)
}

// tool chama a tool do MCP e falha se ela devolver erro. O relógio anda
// (andar): o benchmark não esbarra no 429 do limite de uso (30/min, RN-34).
func (b *banca) tool(nome string, args map[string]any) {
	b.tb.Helper()
	res, err := b.sessao.CallTool(b.ctx, &sdk.CallToolParams{Name: nome, Arguments: args})
	if err != nil {
		b.tb.Fatalf("%s: %v", nome, err)
	}
	if res.IsError {
		b.tb.Fatalf("%s %v: erro %+v", nome, args, res.Content)
	}
	b.andar(1)
}

// andar avança o relógio 2 s por requisição ao MCP (o ritmo sustentado do
// limite de uso), sem trocar de dia.
func (b *banca) andar(requisicoes int) {
	b.tb.Helper()
	t := b.agora.Load().Add(time.Duration(requisicoes) * 2 * time.Second)
	if domain.DataDe(t) != b.hoje {
		b.tb.Fatal("o relógio da banca trocou de dia: use menos iterações (-benchtime=Nx)")
	}
	b.agora.Store(&t)
}

// alternar devolve true e false, um de cada vez: os check-ins medidos
// marcam e desmarcam o mesmo dia, sem que o total cresça entre as iterações.
func (b *banca) alternar() bool {
	b.vez++
	return b.vez%2 == 1
}

func id(a domain.Atividade) string { return fmt.Sprint(a.ID) }

// rota é uma operação medida, com o orçamento de consultas dela.
type rota struct {
	nome  string
	max   int64
	fazer func(b *banca)
}

// rotas são as operações do RNF-04. Os máximos são o orçamento: baixar é
// bem-vindo (ajuste aqui); subir exige rever o RNF-04 e o docs/MCP.md.
var rotas = []rota{
	{"GET /", 3, func(b *banca) { b.get("/", nil) }},
	{"GET /?data=ontem", 3, func(b *banca) { b.get("/?data="+b.ontem.String(), nil) }},
	{"GET /atividades/{id}", 3, func(b *banca) { b.get("/atividades/"+id(b.versionada), nil) }},
	{"GET /atividades/{id}?mes (calendário htmx)", 3, func(b *banca) {
		b.get("/atividades/"+id(b.versionada)+"?mes="+b.hoje.SomarDias(-40).String()[:7],
			map[string]string{"HX-Request": "true", "HX-Target": views.IDCalendario})
	}},
	{"POST /atividades/{id}/checkin (htmx)", 4, func(b *banca) {
		feito := map[bool]string{true: "1", false: "0"}[b.alternar()]
		b.pedir(http.MethodPost, "/atividades/"+id(b.simNao)+"/checkin",
			url.Values{"acao": {"definir"}, "feito": {feito}, "data": {b.hoje.String()}},
			map[string]string{"HX-Request": "true"}, http.StatusOK)
	}},
	{"POST /atividades/{id}/checkin (sem JS)", 4, func(b *banca) {
		feito := map[bool]string{true: "1", false: "0"}[b.alternar()]
		b.pedir(http.MethodPost, "/atividades/"+id(b.simNao)+"/checkin",
			url.Values{"acao": {"definir"}, "feito": {feito}, "data": {b.hoje.String()}}, nil, http.StatusSeeOther)
	}},
	// O "−" num dia sem registro (o 1º pedido não acha linha) não pode
	// custar uma consulta a mais para saber se a atividade aceita registro.
	{"POST /atividades/{id}/checkin (subtrair em dia vazio, htmx)", 4, func(b *banca) {
		b.pedir(http.MethodPost, "/atividades/"+id(b.quantidade)+"/checkin",
			url.Values{"acao": {"subtrair"}, "valor": {"250"}, "data": {b.ontem.String()}},
			map[string]string{"HX-Request": "true"}, http.StatusOK)
	}},
	{"POST /atividades/{id}/checkin (somar, htmx)", 4, func(b *banca) {
		b.pedir(http.MethodPost, "/atividades/"+id(b.quantidade)+"/checkin",
			url.Values{"acao": {"somar"}, "valor": {"250"}, "data": {b.hoje.String()}},
			map[string]string{"HX-Request": "true"}, http.StatusOK)
	}},
	{"POST /atividades/{id}/checkin (somar, sem JS)", 4, func(b *banca) {
		b.pedir(http.MethodPost, "/atividades/"+id(b.quantidade)+"/checkin",
			url.Values{"acao": {"somar"}, "valor": {"250"}, "data": {b.hoje.String()}}, nil, http.StatusSeeOther)
	}},
	{"POST /atividades/{id}/checkin (subtrair, sem JS)", 4, func(b *banca) {
		b.pedir(http.MethodPost, "/atividades/"+id(b.quantidade)+"/checkin",
			url.Values{"acao": {"subtrair"}, "valor": {"250"}, "data": {b.hoje.String()}}, nil, http.StatusSeeOther)
	}},
	{"POST /conta/dados (baixar meus dados)", 3, func(b *banca) {
		b.pedir(http.MethodPost, "/conta/dados", nil, nil, http.StatusOK)
	}},
	{"MCP ver_dia", 3, func(b *banca) { b.tool("ver_dia", nil) }},
	{"MCP ver_dia (ontem)", 3, func(b *banca) { b.tool("ver_dia", map[string]any{"data": b.ontem.String()}) }},
	{"MCP listar_atividades", 3, func(b *banca) {
		b.tool("listar_atividades", map[string]any{"incluir_arquivadas": true})
	}},
	{"MCP ver_historico (todas, 31 dias)", 3, func(b *banca) {
		b.tool("ver_historico", map[string]any{"inicio": b.hoje.SomarDias(-30).String(), "fim": b.hoje.String()})
	}},
	{"MCP ver_historico (uma atividade)", 3, func(b *banca) {
		b.tool("ver_historico", map[string]any{"inicio": b.hoje.SomarDias(-6).String(), "fim": b.hoje.String(), "atividade_id": b.versionada.ID})
	}},
	{"MCP registrar_checkin", 4, func(b *banca) {
		b.tool("registrar_checkin", map[string]any{"atividade_id": b.simNao.ID, "acao": "definir", "feito": b.alternar()})
	}},
	{"MCP registrar_checkin (subtrair em dia vazio)", 4, func(b *banca) {
		b.tool("registrar_checkin", map[string]any{"atividade_id": b.contagem.ID, "acao": "subtrair", "valor": 1, "data": b.ontem.String()})
	}},
	{"MCP registrar_checkin (somar)", 4, func(b *banca) {
		b.tool("registrar_checkin", map[string]any{"atividade_id": b.quantidade.ID, "acao": "somar", "valor": 250, "data": b.ontem.String()})
	}},
	{"MCP registrar_checkin (subtrair)", 4, func(b *banca) {
		b.tool("registrar_checkin", map[string]any{"atividade_id": b.quantidade.ID, "acao": "subtrair", "valor": 250, "data": b.ontem.String()})
	}},
	{"MCP corrigir_dia", 4, func(b *banca) {
		total := map[bool]int{true: 1500, false: 750}[b.alternar()]
		b.tool("corrigir_dia", map[string]any{"atividade_id": b.quantidade.ID, "data": b.ontem.String(), "total": total})
	}},
	{"MCP autenticação (nova sessão, cache quente)", 0, func(b *banca) {
		s := b.conectar()
		if _, err := s.ListTools(b.ctx, nil); err != nil {
			b.tb.Fatal(err)
		}
		_ = s.Close()
		b.andar(3) // initialize, initialized e tools/list
	}},
}

// medir roda a operação e devolve quantas consultas ela fez.
func (b *banca) medir(r rota) int64 {
	b.tb.Helper()
	b.consultas.Store(0)
	r.fazer(b)
	return b.consultas.Load()
}

// RNF-04 / CI-28: cada rota fica no orçamento com 15 atividades e 1 ano de
// registros, e faz o mesmo número de consultas que com 3 atividades e uma
// semana (zero N+1: nada por atividade nem por dia).
func TestOrcamentoDeConsultas(t *testing.T) {
	real := novaBanca(t, cargaReal, false)
	minima := novaBanca(t, cargaMinima, false)
	for _, r := range rotas {
		t.Run(r.nome, func(t *testing.T) {
			real.tb, minima.tb = t, t
			n := real.medir(r)
			t.Logf("%d consultas (orçamento %d)", n, r.max)
			if n > r.max {
				t.Errorf("%d consultas com %d atividades × %d dias, quero ≤ %d", n, cargaReal.atividades, cargaReal.dias, r.max)
			}
			if m := minima.medir(r); m != n {
				t.Errorf("N+1: %d consultas com %d atividades × %d dias, %d com %d × %d",
					n, cargaReal.atividades, cargaReal.dias, m, cargaMinima.atividades, cargaMinima.dias)
			}
		})
	}
}

// BenchmarkOrcamento mede cada rota com a carga real e informa as
// consultas por operação. Por padrão em SQLite em memória (o tempo do
// servidor: render, domínio e SQL, sem rede). Com CHECKIN_BENCH_LIBSQL_URL
// (e CHECKIN_BENCH_LIBSQL_TOKEN), contra aquele servidor libSQL/Turso: use um
// banco descartável (o benchmark migra o schema e cria e apaga os próprios
// usuários). Ex.: `make bench` e `make bench-turso`.
func BenchmarkOrcamento(b *testing.B) {
	remoto := os.Getenv("CHECKIN_BENCH_LIBSQL_URL") != ""
	bc := novaBanca(b, cargaReal, remoto)
	for _, r := range rotas {
		b.Run(r.nome, func(b *testing.B) {
			bc.tb = b
			r.fazer(bc) // instância quente
			bc.consultas.Store(0)
			var tempos []time.Duration
			b.ResetTimer()
			for b.Loop() {
				inicio := time.Now()
				r.fazer(bc)
				tempos = append(tempos, time.Since(inicio))
			}
			b.StopTimer()
			b.ReportMetric(float64(bc.consultas.Load())/float64(len(tempos)), "consultas/op")
			sort.Slice(tempos, func(i, j int) bool { return tempos[i] < tempos[j] })
			b.ReportMetric(float64(tempos[len(tempos)/2].Microseconds())/1000, "p50-ms")
			b.ReportMetric(float64(tempos[(len(tempos)*95)/100].Microseconds())/1000, "p95-ms")
		})
	}
}
