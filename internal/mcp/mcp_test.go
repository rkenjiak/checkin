package mcp_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"checkin/internal/auth"
	"checkin/internal/domain"
	"checkin/internal/mcp"
	"checkin/internal/store"
	"checkin/internal/web"
)

var atualizar = flag.Bool("atualizar", false, "regrava os arquivos golden de testdata")

// inicio é sexta, 18/12/2026, 12h em São Paulo (15h UTC).
var inicio = time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)

var (
	hoje  = domain.NovaData(2026, 12, 18)
	ontem = hoje.SomarDias(-1)
)

const segredo = "segredo-de-teste-com-32-caracteres-ou-mais"

// ambiente é o app inteiro (web.Handler, com os middlewares globais) sobre
// um banco em memória, com relógio ajustável e contador de consultas.
type ambiente struct {
	t         *testing.T
	ctx       context.Context
	db        *sql.DB
	store     *store.Store
	consultas *atomic.Int64
	agora     *atomic.Pointer[time.Time]
	sessoes   *auth.Sessoes
	acesso    *auth.Acesso
	tokens    *auth.Tokens
	srv       *httptest.Server
	ana, bia  domain.Usuario
	emailAna  int64 // id de ana na allow list
}

type opcoes struct {
	semAuth bool      // modo sem autenticação (ALLOW_NO_AUTH): ana é o usuário local
	log     io.Writer // nil = descarta
}

func novoAmbiente(t *testing.T, o opcoes) *ambiente {
	t.Helper()
	ctx := context.Background()
	sqlDB, err := store.Abrir(ctx, store.Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if _, err := store.Migrar(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	a := &ambiente{t: t, ctx: ctx, db: sqlDB, consultas: new(atomic.Int64), agora: new(atomic.Pointer[time.Time])}
	a.agora.Store(&inicio)
	relogio := func() time.Time { return *a.agora.Load() }
	a.store = store.Novo(sqlDB).ComRelogio(relogio).ComContador(a.consultas)
	if a.ana, err = a.store.SalvarUsuario(ctx, "ana@exemplo.com", "Ana"); err != nil {
		t.Fatal(err)
	}
	if a.bia, err = a.store.SalvarUsuario(ctx, "bia@exemplo.com", "Bia"); err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"ana@exemplo.com", "bia@exemplo.com"} {
		ea, err := a.store.AdicionarEmailAutorizado(ctx, e, "dono@exemplo.com")
		if err != nil {
			t.Fatal(err)
		}
		if e == "ana@exemplo.com" {
			a.emailAna = ea.ID
		}
	}
	a.sessoes = auth.NovasSessoes(segredo, false).ComRelogio(relogio)
	deps := web.Deps{
		Store: a.store, Sessoes: a.sessoes, Log: slog.New(slog.DiscardHandler),
		Versao: "teste", Agora: relogio,
	}
	if o.log != nil {
		deps.Log = slog.New(slog.NewTextHandler(o.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	if o.semAuth {
		deps.UsuarioLocal = &a.ana
		a.tokens = auth.NovosTokens(a.store, auth.AcessoLocal(a.ana.Email)).ComRelogio(relogio)
	} else {
		a.acesso = auth.NovoAcesso([]string{"dono@exemplo.com"}, nil, a.store).ComRelogio(relogio)
		deps.Acesso = a.acesso
		a.tokens = auth.NovosTokens(a.store, a.acesso).ComRelogio(relogio)
	}
	deps.Tokens = a.tokens
	a.srv = httptest.NewServer(web.Handler(deps))
	t.Cleanup(a.srv.Close)
	return a
}

func (a *ambiente) avancar(d time.Duration) {
	t := a.agora.Load().Add(d)
	a.agora.Store(&t)
}

// respirar avança o relógio o bastante para a rajada do limite de uso por
// chave (10 requisições, 1 a cada 2 s) encher de novo.
func (a *ambiente) respirar() { a.avancar(20 * time.Second) }

func (a *ambiente) chave(u domain.Usuario, escopo domain.EscopoChave, validade domain.ValidadeChave) (string, domain.ChaveConexao) {
	a.t.Helper()
	chave, c, err := a.tokens.Criar(a.ctx, u.ID, domain.NovaChave{Nome: "Muse", Escopo: escopo, Validade: validade})
	if err != nil {
		a.t.Fatal(err)
	}
	return chave, c
}

func (a *ambiente) atividade(u domain.Usuario, e domain.EntradaAtividade) domain.Atividade {
	a.t.Helper()
	d, erros := domain.ValidarAtividade(e)
	if erros != nil {
		a.t.Fatal(erros)
	}
	at, err := a.store.CriarAtividade(a.ctx, u.ID, d, hoje.SomarDias(-30))
	if err != nil {
		a.t.Fatal(err)
	}
	return at
}

func (a *ambiente) definir(u domain.Usuario, at domain.Atividade, v domain.Centesimos, dias ...domain.Data) {
	a.t.Helper()
	for _, d := range dias {
		if _, err := a.store.DefinirCheckin(a.ctx, u.ID, at.ID, d, v); err != nil {
			a.t.Fatal(err)
		}
	}
}

// comCabecalhos põe cabeçalhos fixos em toda requisição do cliente do SDK.
type comCabecalhos struct {
	h    http.Header
	base http.RoundTripper
}

func (c comCabecalhos) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for k, v := range c.h {
		r.Header[k] = v
	}
	return c.base.RoundTrip(r)
}

// conectar abre uma sessão do cliente do SDK com a chave (vazia = sem
// Authorization) e cabeçalhos extras.
func (a *ambiente) conectar(chave string, extra http.Header) (*sdk.ClientSession, error) {
	h := http.Header{}
	for k, v := range extra {
		h[k] = v
	}
	if chave != "" {
		h.Set("Authorization", "Bearer "+chave)
	}
	cliente := sdk.NewClient(&sdk.Implementation{Name: "teste", Version: "1"}, nil)
	transporte := &sdk.StreamableClientTransport{
		Endpoint:             a.srv.URL + mcp.Caminho,
		HTTPClient:           &http.Client{Transport: comCabecalhos{h: h, base: http.DefaultTransport}},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}
	return cliente.Connect(a.ctx, transporte, nil)
}

func (a *ambiente) sessao(chave string) *sdk.ClientSession {
	a.t.Helper()
	s, err := a.conectar(chave, nil)
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() { _ = s.Close() })
	return s
}

// chamar chama a tool e devolve o resultado e o structuredContent em mapa.
func chamar(t *testing.T, s *sdk.ClientSession, tool string, args map[string]any) (*sdk.CallToolResult, map[string]any) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	var m map[string]any
	bruto, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(bruto, &m); err != nil {
		t.Fatalf("%s: structuredContent %s: %v", tool, bruto, err)
	}
	return res, m
}

// postar faz um POST cru em /mcp (initialize) com os cabeçalhos dados.
func (a *ambiente) postar(h http.Header) *http.Response {
	a.t.Helper()
	corpo := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"curl","version":"1"}}}`
	req, err := http.NewRequestWithContext(a.ctx, http.MethodPost, a.srv.URL+mcp.Caminho, strings.NewReader(corpo))
	if err != nil {
		a.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range h {
		req.Header[k] = v
	}
	cliente := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cliente.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

// quer401 confere a recusa: 401 em JSON, sem redirect nem HTML e sem
// resource_metadata no desafio.
func quer401(t *testing.T, resp *http.Response, codigo string) string {
	t.Helper()
	corpo, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, quero 401 (corpo %s)", resp.StatusCode, corpo)
	}
	if loc := resp.Header.Get("Location"); loc != "" {
		t.Errorf("Location = %q, quero nenhum redirect", loc)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, quero JSON", ct)
	}
	desafio := resp.Header.Get("WWW-Authenticate")
	if !strings.HasPrefix(desafio, "Bearer") || strings.Contains(desafio, "resource_metadata") {
		t.Errorf("WWW-Authenticate = %q, quero Bearer sem resource_metadata", desafio)
	}
	var e struct{ Erro, Mensagem string }
	if err := json.Unmarshal(corpo, &e); err != nil || e.Erro != codigo || e.Mensagem == "" {
		t.Errorf("corpo = %s (%v), quero erro %s com mensagem", corpo, err, codigo)
	}
	if bytes.Contains(corpo, []byte("<")) {
		t.Errorf("corpo com HTML: %s", corpo)
	}
	return e.Mensagem
}

func TestSemBearer_CookieDeSessaoNaoVale(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	rec := httptest.NewRecorder()
	if err := a.sessoes.Iniciar(rec, a.ana); err != nil {
		t.Fatal(err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != "checkin_sessao" {
		t.Fatalf("cookie de sessão: %v", cookies)
	}
	h := http.Header{"Cookie": {cookies[0].String()}}
	quer401(t, a.postar(h), "CHAVE_AUSENTE")

	// Bearer em outro esquema ou vazio também não vale.
	quer401(t, a.postar(http.Header{"Authorization": {"Basic YW5hOnNlbmhh"}, "Cookie": {cookies[0].String()}}), "CHAVE_AUSENTE")
	quer401(t, a.postar(http.Header{"Authorization": {"Bearer checkin_lixo"}}), "CHAVE_INVALIDA")

	// O cliente do SDK também não conecta.
	if s, err := a.conectar("", h); err == nil {
		_ = s.Close()
		t.Error("cliente do SDK conectou só com o cookie de sessão")
	}
}

func TestSemAuth_AindaExigeBearer(t *testing.T) {
	a := novoAmbiente(t, opcoes{semAuth: true})
	quer401(t, a.postar(nil), "CHAVE_AUSENTE")
	// Com a chave do usuário local, funciona.
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	s := a.sessao(chave)
	if res, _ := chamar(t, s, "listar_atividades", nil); res.IsError {
		t.Errorf("listar_atividades com chave no modo sem auth: %+v", res)
	}
	// Chave de outro usuário (não o local) não entra.
	daBia, _ := a.chave(a.bia, domain.EscopoEscrita, domain.Validade1Ano)
	quer401(t, a.postar(http.Header{"Authorization": {"Bearer " + daBia}}), "CHAVE_INVALIDA")
}

func TestChaveRecusada(t *testing.T) {
	t.Run("vencida", func(t *testing.T) {
		a := novoAmbiente(t, opcoes{})
		chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade90Dias)
		a.sessao(chave) // vale agora (e fica no cache)
		a.avancar(91 * 24 * time.Hour)
		resp := a.postar(http.Header{"Authorization": {"Bearer " + chave}})
		if msg := quer401(t, resp, "CHAVE_INVALIDA"); !strings.Contains(msg, "venceu") {
			t.Errorf("mensagem da chave vencida = %q", msg)
		}
	})
	t.Run("desconectada", func(t *testing.T) {
		a := novoAmbiente(t, opcoes{})
		chave, c := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
		a.sessao(chave)
		if err := a.tokens.Revogar(a.ctx, a.ana.ID, c.ID); err != nil {
			t.Fatal(err)
		}
		quer401(t, a.postar(http.Header{"Authorization": {"Bearer " + chave}}), "CHAVE_INVALIDA")
	})
	t.Run("e-mail removido da allow list", func(t *testing.T) {
		a := novoAmbiente(t, opcoes{})
		chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
		a.sessao(chave) // chave no cache de 60 s
		if err := a.store.RemoverEmailAutorizado(a.ctx, a.emailAna); err != nil {
			t.Fatal(err)
		}
		// Como o /admin desta instância: a allow list é relida; a chave
		// ainda está no cache, mas o dono não pode mais entrar (RN-30).
		a.acesso.Invalidar()
		quer401(t, a.postar(http.Header{"Authorization": {"Bearer " + chave}}), "CHAVE_INVALIDA")
	})
	t.Run("sem vencimento vale", func(t *testing.T) {
		a := novoAmbiente(t, opcoes{})
		chave, c := a.chave(a.ana, domain.EscopoLeitura, domain.ValidadeSemVencimento)
		if !c.SemVencimento() {
			t.Fatalf("chave com vencimento: %+v", c)
		}
		a.avancar(5 * 365 * 24 * time.Hour)
		a.sessao(chave)
	})
}

func TestMetodos(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	for _, m := range []string{http.MethodGet, http.MethodDelete, http.MethodOptions, http.MethodPut} {
		req, err := http.NewRequestWithContext(a.ctx, m, a.srv.URL+mcp.Caminho, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != "POST" {
			t.Errorf("%s /mcp = %d Allow=%q, quero 405 Allow: POST", m, resp.StatusCode, resp.Header.Get("Allow"))
		}
	}
}

// O mw.CSRF continua na cadeia: cliente sem Origin/Sec-Fetch-Site passa;
// navegador de outra origem é barrado antes da chave.
func TestCSRF(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	bearer := http.Header{"Authorization": {"Bearer " + chave}}
	if resp := a.postar(bearer); resp.StatusCode != http.StatusOK {
		t.Errorf("sem Origin: %d, quero 200", resp.StatusCode)
	}
	outra := http.Header{"Authorization": bearer["Authorization"], "Sec-Fetch-Site": {"cross-site"}, "Origin": {"https://mal.exemplo"}}
	if resp := a.postar(outra); resp.StatusCode != http.StatusForbidden {
		t.Errorf("outra origem: %d, quero 403", resp.StatusCode)
	}
}

func TestInitialize(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	for _, escopo := range []domain.EscopoChave{domain.EscopoLeitura, domain.EscopoEscrita} {
		chave, _ := a.chave(a.ana, escopo, domain.Validade1Ano)
		s := a.sessao(chave)
		ini := s.InitializeResult()
		for _, trecho := range []string{"America/Sao_Paulo", "segunda a domingo", "SEM_META", "sem culpa", "sem registro"} {
			if !strings.Contains(ini.Instructions, trecho) {
				t.Errorf("%s: instructions sem %q: %s", escopo, trecho, ini.Instructions)
			}
		}
		escrita := strings.Contains(ini.Instructions, "registrar_checkin") && strings.Contains(ini.Instructions, "corrigir_dia")
		soConsulta := strings.Contains(ini.Instructions, "só consulta")
		if escrita != escopo.PodeEscrever() || soConsulta == escopo.PodeEscrever() {
			t.Errorf("%s: instructions com escrita=%v e só consulta=%v: %s", escopo, escrita, soConsulta, ini.Instructions)
		}
		if ini.ServerInfo.Name != "checkin" || ini.Capabilities.Tools == nil || ini.Capabilities.Resources != nil || ini.Capabilities.Prompts != nil {
			t.Errorf("%s: serverInfo/capabilities: %+v %+v", escopo, ini.ServerInfo, ini.Capabilities)
		}
	}
}

func TestToolsListGolden(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	for _, escopo := range []domain.EscopoChave{domain.EscopoLeitura, domain.EscopoEscrita} {
		chave, _ := a.chave(a.ana, escopo, domain.Validade1Ano)
		res, err := a.sessao(chave).ListTools(a.ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := json.MarshalIndent(res.Tools, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, '\n')
		// LEITURA: só as 3 de leitura; ESCRITA: as 5.
		arquivo := filepath.Join("testdata", "tools_list_"+strings.ToLower(string(escopo))+".golden.json")
		if *atualizar {
			if err := os.WriteFile(arquivo, got, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		quero, err := os.ReadFile(arquivo)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, quero) {
			t.Errorf("%s: tools/list mudou (rode go test ./internal/mcp -run Golden -atualizar):\n%s", escopo, got)
		}
	}
}

func TestVerDia(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	agua := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Beber água", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA", AlvoDia: "2000", ValoresRapidos: []string{"250", "500"}})
	corrida := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Corrida", Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "SEM_META"})
	ler := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Ler", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	a.atividade(a.ana, domain.EntradaAtividade{Nome: "Yoga", Tipo: "SIM_NAO", ModoMeta: "SEMANAL", VezesSemana: "3"})
	// Dias fixos só às segundas: sexta é fora de hoje.
	a.atividade(a.ana, domain.EntradaAtividade{Nome: "Piano", Tipo: "SIM_NAO", ModoMeta: "DIAS_FIXOS", DiasSemana: []string{"0"}})
	a.definir(a.ana, agua, 1250_00, hoje)
	a.definir(a.ana, agua, 2000_00, ontem, ontem.SomarDias(-1))
	a.definir(a.ana, corrida, 5_20, hoje)
	a.definir(a.ana, ler, domain.ValorFeito, ontem.SomarDias(-1))
	daBia := a.atividade(a.bia, domain.EntradaAtividade{Nome: "Da Bia", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	a.definir(a.bia, daBia, domain.ValorFeito, hoje)

	chave, _ := a.chave(a.ana, domain.EscopoLeitura, domain.Validade1Ano)
	s := a.sessao(chave)
	_, out := chamar(t, s, "ver_dia", nil)

	cal := out["calendario"].(map[string]any)
	if cal["fuso"] != "America/Sao_Paulo" || cal["hoje"] != "2026-12-18" || cal["dia_semana_hoje"] != "sexta-feira" ||
		cal["ontem"] != "2026-12-17" || cal["inicio_semana_atual"] != "2026-12-14" {
		t.Errorf("calendario = %v", cal)
	}
	if out["data_consultada"] != "2026-12-18" {
		t.Errorf("data_consultada = %v", out["data_consultada"])
	}
	itens := indexarItens(out)
	if len(itens) != 5 {
		t.Errorf("ver_dia: %d atividades, quero as 5 da Ana", len(itens))
	}
	if _, tem := itens["Da Bia"]; tem {
		t.Error("ver_dia mostrou a atividade de outro usuário")
	}
	ag := itens["Beber água"]
	if ag["total"] != 1250.0 || ag["progresso_texto"] != "1.250 de 2.000 ml" || ag["situacao"] != "parcial" {
		t.Errorf("água: %v", ag)
	}
	if mv := ag["meta_vigente"].(map[string]any); mv["modo"] != "DIARIA" || mv["alvo_dia"] != 2000.0 {
		t.Errorf("água meta_vigente = %v", mv)
	}
	if seq := ag["sequencia"].(map[string]any); seq["valor"] != 2.0 || seq["unidade"] != "dias" || seq["em_risco"] != true || seq["recorde"] != 2.0 {
		t.Errorf("água sequencia = %v", seq)
	}
	if vr := ag["valores_rapidos"].([]any); len(vr) != 2 || vr[0] != 250.0 {
		t.Errorf("água valores_rapidos = %v", vr)
	}
	co := itens["Corrida"]
	if co["total"] != 5.2 || co["sequencia"] != nil || co["dias_no_mes"] != 1.0 || co["progresso_texto"] != "5,2 km" || co["situacao"] != "feito" {
		t.Errorf("corrida (sem meta): %v", co)
	}
	if _, tem := co["sequencia"]; !tem {
		t.Error("corrida: sequencia ausente, quero null")
	}
	le := itens["Ler"]
	if le["total"] != false || le["tem_registro"] != false || le["unidade"] != nil || le["situacao"] != "pendente" {
		t.Errorf("ler: %v", le)
	}
	if _, tem := le["meta_vigente"].(map[string]any)["alvo_dia"]; tem {
		t.Errorf("ler: meta Sim/não com alvo_dia: %v", le["meta_vigente"])
	}
	if ps := itens["Yoga"]["progresso_semana"].(map[string]any); ps["vezes_semana"] != 3.0 || ps["cumprida"] != false {
		t.Errorf("yoga progresso_semana = %v", ps)
	}
	pi := itens["Piano"]
	if pi["_secao"] != "fora_de_hoje" || pi["situacao"] != "nao_programado" {
		t.Errorf("piano: %v", pi)
	}
	if ds := pi["meta_vigente"].(map[string]any)["dias_semana"].([]any); len(ds) != 1 || ds[0] != "seg" {
		t.Errorf("piano dias_semana = %v", ds)
	}
	if r := out["resumo"].(map[string]any); r["feitas"] != 0.0 || r["total_esperadas"] != 3.0 || r["tudo_feito"] != false || r["texto"] != "0 de 3 feitas." {
		t.Errorf("resumo = %v", r)
	}

	// Ontem: "não cumprido" e "sem registro" distintos; sem centésimos.
	_, out = chamar(t, s, "ver_dia", map[string]any{"data": "2026-12-17"})
	deOntem := indexarItens(out)
	for _, q := range []struct{ nome, secao, situacao string }{
		{"Ler", "para_hoje", "nao_cumprido"},
		{"Beber água", "para_hoje", "feito"},
		{"Corrida", "para_hoje", "sem_registro"}, // Sem meta: sempre para o dia
		{"Piano", "fora_de_hoje", "nao_programado"},
	} {
		m, ok := deOntem[q.nome]
		if !ok {
			t.Errorf("ontem: %s não veio em %v", q.nome, out)
			continue
		}
		if m["_secao"] != q.secao || m["situacao"] != q.situacao {
			t.Errorf("ontem: %s em %v/%v, quero %s/%s", q.nome, m["_secao"], m["situacao"], q.secao, q.situacao)
		}
	}
	if ag := deOntem["Beber água"]; ag["total"] != 2000.0 || ag["progresso_texto"] != "2.000 de 2.000 ml" {
		t.Errorf("água ontem = %v", ag)
	}

	// O texto equivale ao structuredContent.
	res, out := chamar(t, s, "ver_dia", nil)
	if len(res.Content) != 1 {
		t.Fatalf("content = %v", res.Content)
	}
	var doTexto map[string]any
	if err := json.Unmarshal([]byte(res.Content[0].(*sdk.TextContent).Text), &doTexto); err != nil {
		t.Fatal(err)
	}
	a1, _ := json.Marshal(doTexto)
	a2, _ := json.Marshal(out)
	if !bytes.Equal(a1, a2) {
		t.Errorf("texto ≠ structuredContent:\n%s\n%s", a1, a2)
	}
	if strings.Contains(string(a2), "125000") || strings.Contains(string(a2), "520") {
		t.Errorf("centésimos vazaram: %s", a2)
	}

	// Datas fora da janela: DATA_INVALIDA.
	for _, d := range []string{"2026-12-19", "1999-12-31", "18/12/2026", ""} {
		res, out := chamar(t, s, "ver_dia", map[string]any{"data": d})
		if !res.IsError || out["erro"].(map[string]any)["codigo"] != "DATA_INVALIDA" {
			t.Errorf("data %q: %v %v", d, res.IsError, out)
		}
	}
}

// indexarItens indexa por nome os itens das duas seções de ver_dia, com a
// seção em "_secao".
func indexarItens(out map[string]any) map[string]map[string]any {
	itens := map[string]map[string]any{}
	for _, secao := range []string{"para_hoje", "fora_de_hoje"} {
		for _, it := range out[secao].([]any) {
			m := it.(map[string]any)
			m["_secao"] = secao
			itens[m["nome"].(string)] = m
		}
	}
	return itens
}

// ver_dia em até 3 consultas (RNF-04) e nenhuma de autenticação com o cache
// da chave quente (o último uso já gravado nesta hora).
func TestVerDiaOrcamentoDeConsultas(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	for _, n := range []string{"Água", "Ler", "Yoga"} {
		at := a.atividade(a.ana, domain.EntradaAtividade{Nome: n, Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
		a.definir(a.ana, at, domain.ValorFeito, ontem, hoje)
	}
	chave, _ := a.chave(a.ana, domain.EscopoLeitura, domain.Validade1Ano)
	s := a.sessao(chave)
	chamar(t, s, "ver_dia", nil) // esquenta o cache e grava o último uso

	a.consultas.Store(0)
	if res, _ := chamar(t, s, "ver_dia", nil); res.IsError {
		t.Fatal(res)
	}
	if n := a.consultas.Load(); n > 3 {
		t.Errorf("ver_dia: %d consultas, quero ≤ 3", n)
	}
	// Só a autenticação (initialize e tools/list, cache quente): zero.
	a.consultas.Store(0)
	s2 := a.sessao(chave)
	if _, err := s2.ListTools(a.ctx, nil); err != nil {
		t.Fatal(err)
	}
	if n := a.consultas.Load(); n != 0 {
		t.Errorf("auth com cache quente: %d consultas, quero 0", n)
	}
}

func TestListarAtividades(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	a.atividade(a.ana, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "SEMANAL", AlvoDia: "8", VezesSemana: "5"})
	velha := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Antiga", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	if _, err := a.store.ArquivarAtividade(a.ctx, a.ana.ID, velha.ID); err != nil {
		t.Fatal(err)
	}
	a.atividade(a.bia, domain.EntradaAtividade{Nome: "Da Bia", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	chave, _ := a.chave(a.ana, domain.EscopoLeitura, domain.Validade1Ano)
	s := a.sessao(chave)

	_, out := chamar(t, s, "listar_atividades", nil)
	as := out["atividades"].([]any)
	if len(as) != 1 {
		t.Fatalf("ativas = %v", as)
	}
	c := as[0].(map[string]any)
	if c["nome"] != "Copos" || c["unidade"] != "vezes" || c["arquivada"] != false || c["arquivada_em"] != nil || c["meta_desde"] != "2026-11-18" {
		t.Errorf("copos = %v", c)
	}
	if m := c["meta_atual"].(map[string]any); m["modo"] != "SEMANAL" || m["alvo_dia"] != 8.0 || m["vezes_semana"] != 5.0 {
		t.Errorf("copos meta_atual = %v", m)
	}

	_, out = chamar(t, s, "listar_atividades", map[string]any{"incluir_arquivadas": true})
	as = out["atividades"].([]any)
	if len(as) != 2 {
		t.Fatalf("com arquivadas = %v", as)
	}
	if v := as[1].(map[string]any); v["nome"] != "Antiga" || v["arquivada"] != true || v["arquivada_em"] != "2026-12-18" {
		t.Errorf("arquivada = %v", v)
	}
}

func TestVerHistorico(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	agua := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Água", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA", AlvoDia: "2000"})
	a.definir(a.ana, agua, 2000_00, hoje.SomarDias(-2), ontem)
	a.definir(a.ana, agua, 500_00, hoje.SomarDias(-3))
	livro := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Livro", Tipo: "SIM_NAO", ModoMeta: "SEM_META"})
	a.definir(a.ana, livro, domain.ValorFeito, hoje.SomarDias(-4))
	if _, err := a.store.ArquivarAtividade(a.ctx, a.ana.ID, livro.ID); err != nil {
		t.Fatal(err)
	}
	daBia := a.atividade(a.bia, domain.EntradaAtividade{Nome: "Da Bia", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})

	chave, _ := a.chave(a.ana, domain.EscopoLeitura, domain.Validade1Ano)
	s := a.sessao(chave)

	// Padrão: os últimos 7 dias, ativas e arquivadas com registro neles.
	_, out := chamar(t, s, "ver_historico", nil)
	if out["inicio"] != "2026-12-12" || out["fim"] != "2026-12-18" {
		t.Errorf("período padrão = %v a %v", out["inicio"], out["fim"])
	}
	as := out["atividades"].([]any)
	if len(as) != 2 {
		t.Fatalf("atividades = %v", as)
	}
	ag := as[0].(map[string]any)
	if ag["sequencia"] != 2.0 || ag["recorde"] != 2.0 || ag["cumpridos_no_periodo"] != 2.0 || ag["arquivada"] != false {
		t.Errorf("água = %v", ag)
	}
	dias := ag["dias"].([]any)
	if len(dias) != 7 {
		t.Fatalf("dias = %d", len(dias))
	}
	d15 := dias[3].(map[string]any) // 15/12: 500 de 2000
	if d15["data"] != "2026-12-15" || d15["total"] != 500.0 || d15["alvo_vigente"] != 2000.0 || d15["situacao"] != "parcial" || d15["meta_modo"] != "DIARIA" || d15["tem_registro"] != true {
		t.Errorf("água 15/12 = %v", d15)
	}
	if d12 := dias[0].(map[string]any); d12["situacao"] != "sem_registro" || d12["total"] != 0.0 {
		t.Errorf("água 12/12 (antes do 1º registro) = %v", d12)
	}
	if hj := dias[6].(map[string]any); hj["situacao"] != "pendente" {
		t.Errorf("água hoje = %v", hj)
	}
	if ms := ag["metas_no_periodo"].([]any); len(ms) != 1 || ms[0].(map[string]any)["ate"] != nil {
		t.Errorf("metas_no_periodo = %v", ms)
	}
	lv := as[1].(map[string]any)
	if lv["nome"] != "Livro" || lv["arquivada"] != true || lv["sequencia"] != nil || lv["recorde"] != nil || lv["cumpridos_no_periodo"] != 1.0 {
		t.Errorf("livro arquivado = %v", lv)
	}
	if d := lv["dias"].([]any)[2].(map[string]any); d["total"] != true || d["alvo_vigente"] != nil || d["situacao"] != "feito" {
		t.Errorf("livro 14/12 = %v", d)
	}

	// Uma atividade; só o fim: 7 dias até ele.
	_, out = chamar(t, s, "ver_historico", map[string]any{"atividade_id": agua.ID, "fim": "2026-12-10"})
	if out["inicio"] != "2026-12-04" || len(out["atividades"].([]any)) != 1 {
		t.Errorf("só o fim: %v", out)
	}

	// Isolamento: atividade de outro usuário (e inexistente) = não encontrada.
	for _, id := range []int64{daBia.ID, 99999, 0} {
		res, out := chamar(t, s, "ver_historico", map[string]any{"atividade_id": id})
		if !res.IsError || out["erro"].(map[string]any)["codigo"] != "ATIVIDADE_NAO_ENCONTRADA" {
			t.Errorf("atividade %d: %v %v", id, res.IsError, out)
		}
		if strings.Contains(res.Content[0].(*sdk.TextContent).Text, "Da Bia") {
			t.Error("vazou o nome da atividade de outro usuário")
		}
	}

	// Intervalos (a rajada do limite de uso enche de novo antes).
	a.respirar()
	for _, cs := range []struct {
		args   map[string]any
		codigo string
	}{
		{map[string]any{"inicio": "2026-11-17", "fim": "2026-12-18"}, "INTERVALO_INVALIDO"}, // 32 dias
		{map[string]any{"inicio": "2026-12-18", "fim": "2026-12-17"}, "INTERVALO_INVALIDO"},
		{map[string]any{"inicio": "2026-12-01"}, ""},                      // 18 dias até hoje
		{map[string]any{"inicio": "2026-11-18", "fim": "2026-12-18"}, ""}, // 31 dias
		{map[string]any{"fim": "2026-12-19"}, "DATA_INVALIDA"},
		{map[string]any{"inicio": "1999-12-31", "fim": "2000-01-02"}, "DATA_INVALIDA"},
	} {
		res, out := chamar(t, s, "ver_historico", cs.args)
		got := ""
		if res.IsError {
			got = out["erro"].(map[string]any)["codigo"].(string)
		}
		if got != cs.codigo {
			t.Errorf("%v: erro %q, quero %q", cs.args, got, cs.codigo)
		}
	}

	// Argumento desconhecido (usuario_id nunca é aceito): erro de validação.
	if res, err := s.CallTool(a.ctx, &sdk.CallToolParams{Name: "ver_dia", Arguments: map[string]any{"usuario_id": a.bia.ID}}); err == nil && !res.IsError {
		t.Error("ver_dia aceitou usuario_id")
	}
}

// Várias chamadas em paralelo com a mesma chave (o cliente pode disparar
// tools juntas): sem corrida no cache nem no último uso.
func TestParalelo(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	s := a.sessao(chave)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if res, err := s.CallTool(a.ctx, &sdk.CallToolParams{Name: "ver_dia"}); err != nil || res.IsError {
				t.Errorf("ver_dia em paralelo: %v %v", res, err)
			}
		})
	}
	wg.Wait()
}

// Corpo acima de 64 KiB, mesmo com chave válida: 413.
func TestCorpoGrande(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	for _, cs := range []struct {
		tamanho int
		quer    int
	}{{mcp.MaxCorpo + 1, http.StatusRequestEntityTooLarge}, {mcp.MaxCorpo - 1024, http.StatusOK}} {
		prefixo := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"x":"`
		sufixo := `"}}}`
		corpo := prefixo + strings.Repeat("a", cs.tamanho-len(prefixo)-len(sufixo)) + sufixo
		req, err := http.NewRequestWithContext(a.ctx, http.MethodPost, a.srv.URL+mcp.Caminho, strings.NewReader(corpo))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+chave)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("MCP-Protocol-Version", "2025-06-18")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != cs.quer {
			t.Errorf("corpo de %d bytes: status %d, quero %d", len(corpo), resp.StatusCode, cs.quer)
		}
	}
}

// Banco fora do ar: com o cache da chave frio, 503 com Retry-After (nunca
// 401, que faria o cliente descartar a chave); com o cache quente, a tool
// falha com INDISPONIVEL sem expor o erro interno.
func TestBancoForaDoAr(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	a.atividade(a.ana, domain.EntradaAtividade{Nome: "Água", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	quente, _ := a.chave(a.ana, domain.EscopoLeitura, domain.Validade1Ano)
	fria, _ := a.chave(a.ana, domain.EscopoLeitura, domain.Validade1Ano)
	s := a.sessao(quente)
	chamar(t, s, "ver_dia", nil) // cache da chave, allow list e último uso
	if err := a.db.Close(); err != nil {
		t.Fatal(err)
	}

	resp := a.postar(http.Header{"Authorization": {"Bearer " + fria}})
	corpo, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") == "" {
		t.Errorf("cache frio: %d Retry-After=%q, quero 503 com Retry-After", resp.StatusCode, resp.Header.Get("Retry-After"))
	}
	if !strings.Contains(string(corpo), `"INDISPONIVEL"`) || strings.Contains(string(corpo), "sql") {
		t.Errorf("cache frio: corpo %s", corpo)
	}

	res, out := chamar(t, s, "ver_dia", nil)
	if !res.IsError || out["erro"].(map[string]any)["codigo"] != "INDISPONIVEL" {
		t.Fatalf("cache quente: %v %v", res.IsError, out)
	}
	tudo, _ := json.Marshal(res)
	if strings.Contains(string(tudo), "sql") || strings.Contains(string(tudo), "closed") {
		t.Errorf("erro interno exposto: %s", tudo)
	}
}

// Entre 00h UTC e 00h de São Paulo, hoje ainda é o dia de São Paulo (RN-01).
func TestViradaDoDiaUTC(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	agua := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Água", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	a.definir(a.ana, agua, domain.ValorFeito, hoje)
	madrugadaUTC := time.Date(2026, 12, 19, 1, 30, 0, 0, time.UTC) // 22h30 de 18/12 em São Paulo
	a.agora.Store(&madrugadaUTC)
	chave, _ := a.chave(a.ana, domain.EscopoLeitura, domain.Validade1Ano)
	s := a.sessao(chave)

	_, out := chamar(t, s, "ver_dia", nil)
	cal := out["calendario"].(map[string]any)
	if cal["hoje"] != "2026-12-18" || cal["dia_semana_hoje"] != "sexta-feira" || cal["ontem"] != "2026-12-17" || out["data_consultada"] != "2026-12-18" {
		t.Errorf("calendario às 01h30 UTC = %v (data_consultada %v)", cal, out["data_consultada"])
	}
	if it := indexarItens(out)["Água"]; it["situacao"] != "feito" {
		t.Errorf("água = %v, quero o registro de 18/12", it)
	}
	if res, out := chamar(t, s, "ver_dia", map[string]any{"data": "2026-12-19"}); !res.IsError || out["erro"].(map[string]any)["codigo"] != "DATA_INVALIDA" {
		t.Errorf("19/12 (o dia em UTC) aceito como hoje: %v", out)
	}
	if _, out := chamar(t, s, "ver_historico", nil); out["fim"] != "2026-12-18" {
		t.Errorf("ver_historico fim = %v, quero 2026-12-18", out["fim"])
	}
}

// Um período que atravessa a troca de meta: as duas versões em
// metas_no_periodo e cada dia julgado com a meta da época (RN-14, RN-15).
func TestVerHistoricoMetaDaEpoca(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	copos := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "5"})
	troca := hoje.SomarDias(-2) // meta nova (8) desde 16/12
	d, erros := domain.ValidarAtividade(domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "8"})
	if erros != nil {
		t.Fatal(erros)
	}
	if _, err := a.store.AtualizarAtividade(a.ctx, a.ana.ID, copos.ID, d, troca); err != nil {
		t.Fatal(err)
	}
	a.definir(a.ana, copos, 6_00, hoje.SomarDias(-3), ontem) // 6 cumpre 5, não cumpre 8
	chave, _ := a.chave(a.ana, domain.EscopoLeitura, domain.Validade1Ano)
	s := a.sessao(chave)

	_, out := chamar(t, s, "ver_historico", map[string]any{"atividade_id": copos.ID})
	h := out["atividades"].([]any)[0].(map[string]any)
	ms := h["metas_no_periodo"].([]any)
	if len(ms) != 2 {
		t.Fatalf("metas_no_periodo = %v, quero 2 versões", ms)
	}
	velha, nova := ms[0].(map[string]any), ms[1].(map[string]any)
	if velha["ate"] != "2026-12-16" || velha["meta"].(map[string]any)["alvo_dia"] != 5.0 {
		t.Errorf("versão anterior = %v", velha)
	}
	if nova["desde"] != "2026-12-16" || nova["ate"] != nil || nova["meta"].(map[string]any)["alvo_dia"] != 8.0 {
		t.Errorf("versão atual = %v", nova)
	}
	dias := map[string]map[string]any{}
	for _, d := range h["dias"].([]any) {
		m := d.(map[string]any)
		dias[m["data"].(string)] = m
	}
	if d := dias["2026-12-15"]; d["situacao"] != "feito" || d["alvo_vigente"] != 5.0 || d["total"] != 6.0 {
		t.Errorf("15/12 (meta 5) = %v", d)
	}
	if d := dias["2026-12-17"]; d["situacao"] != "parcial" || d["alvo_vigente"] != 8.0 || d["total"] != 6.0 {
		t.Errorf("17/12 (meta 8) = %v", d)
	}
	if h["cumpridos_no_periodo"] != 1.0 {
		t.Errorf("cumpridos_no_periodo = %v, quero 1", h["cumpridos_no_periodo"])
	}
}

// O go-sdk só loga Warn ou acima (no stateless ele loga em Info cada sessão
// temporária); os logs do app continuam todos.
func TestLogDoSDK(t *testing.T) {
	var buf safeBuffer
	a := novoAmbiente(t, opcoes{log: &buf})
	chave, _ := a.chave(a.ana, domain.EscopoLeitura, domain.Validade1Ano)
	chamar(t, a.sessao(chave), "ver_dia", nil)
	log := buf.String()
	for _, trecho := range []string{"server connecting", "session connected", "disconnected"} {
		if strings.Contains(log, trecho) {
			t.Errorf("log do SDK em Info: %q\n%s", trecho, log)
		}
	}
	if !strings.Contains(log, "caminho=/mcp") {
		t.Errorf("a linha de requisição do app sumiu:\n%s", log)
	}
}

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
