package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"checkin/internal/auth"
	"checkin/internal/domain"
	"checkin/internal/store"
	"checkin/internal/web"
)

// app é o servidor completo (roteador + middlewares) sobre um SQLite em memória.
type app struct {
	t       *testing.T
	handler http.Handler
	store   *store.Store
	sessoes *auth.Sessoes
}

func novoApp(t *testing.T, semAuth bool) (*app, domain.Usuario) {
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
	st := store.Novo(sqlDB)
	u, err := st.SalvarUsuario(ctx, "ana@exemplo.com", "Ana Souza")
	if err != nil {
		t.Fatal(err)
	}

	deps := web.Deps{
		Store:   st,
		Sessoes: auth.NovasSessoes("segredo-de-teste", false),
		Log:     slog.New(slog.DiscardHandler),
		Versao:  "teste",
		Agora:   func() time.Time { return time.Date(2026, 12, 16, 1, 0, 0, 0, time.UTC) },
	}
	if semAuth {
		deps.UsuarioLocal = &u
	}
	return &app{t: t, handler: web.Handler(deps), store: st, sessoes: deps.Sessoes}, u
}

type opcoes struct {
	htmx    bool
	usuario *domain.Usuario // envia cookie de sessão deste usuário
	cabec   map[string]string
}

func (a *app) req(metodo, caminho string, form url.Values, o opcoes) *http.Response {
	a.t.Helper()
	var corpo io.Reader
	if form != nil {
		corpo = strings.NewReader(form.Encode())
	}
	r := httptest.NewRequest(metodo, caminho, corpo)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if o.htmx {
		r.Header.Set("HX-Request", "true")
	}
	for k, v := range o.cabec {
		r.Header.Set(k, v)
	}
	if o.usuario != nil {
		rec := httptest.NewRecorder()
		if err := a.sessoes.Iniciar(rec, *o.usuario); err != nil {
			a.t.Fatal(err)
		}
		for _, c := range rec.Result().Cookies() {
			r.AddCookie(c)
		}
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, r)
	return rec.Result()
}

func ler(t *testing.T, res *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func esperarStatus(t *testing.T, res *http.Response, status int) string {
	t.Helper()
	corpo := ler(t, res)
	if res.StatusCode != status {
		t.Fatalf("status = %d, quero %d\ncorpo:\n%s", res.StatusCode, status, corpo)
	}
	return corpo
}

func contem(t *testing.T, corpo string, trechos ...string) {
	t.Helper()
	for _, s := range trechos {
		if !strings.Contains(corpo, s) {
			t.Errorf("corpo deveria conter %q", s)
		}
	}
}

func naoContem(t *testing.T, corpo string, trechos ...string) {
	t.Helper()
	for _, s := range trechos {
		if strings.Contains(corpo, s) {
			t.Errorf("corpo não deveria conter %q", s)
		}
	}
}

// formAtividade monta um POST de Sim/não com o modo dado; x é o "vezes por
// semana" (ignorado nos outros modos).
func formAtividade(nome, modo, x string) url.Values {
	return url.Values{
		"nome": {nome}, "descricao": {""}, "tipo": {"SIM_NAO"}, "unidade": {""},
		"valor_rapido": {"", "", ""}, "modo_meta": {modo}, "alvo_dia": {""},
		"vezes_semana": {x},
	}
}

func (a *app) criar(u domain.Usuario, nome string) domain.Atividade {
	a.t.Helper()
	d, erros := domain.ValidarAtividade(domain.EntradaAtividade{
		Nome: nome, Tipo: "SIM_NAO", ModoMeta: "SEMANAL", VezesSemana: "3",
	})
	if erros != nil {
		a.t.Fatal(erros)
	}
	at, err := a.store.CriarAtividade(context.Background(), u.ID, d, domain.NovaData(2026, 12, 16))
	if err != nil {
		a.t.Fatal(err)
	}
	return at
}

func TestListar_Vazia(t *testing.T) {
	a, _ := novoApp(t, true)
	corpo := esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "<!doctype html>", "Nenhuma atividade ainda", `id="form-nova-atividade"`)
}

func TestCriar_SemHTMX_RedirecionaEListaMostra(t *testing.T) {
	a, _ := novoApp(t, true)

	res := a.req("POST", "/atividades", formAtividade("Academia", "SEMANAL", "4"), opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
	if loc := res.Header.Get("Location"); loc != "/atividades" {
		t.Errorf("Location = %q", loc)
	}

	corpo := esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Academia", "Sim/não · 4x por semana")
}

func TestCriar_HTMX_DevolveFragmentoComListaOOB(t *testing.T) {
	a, _ := novoApp(t, true)

	res := a.req("POST", "/atividades", formAtividade("  Beber   água ", "diaria", ""), opcoes{htmx: true})
	corpo := esperarStatus(t, res, http.StatusOK)

	naoContem(t, corpo, "<html", "<!doctype")
	contem(t, corpo,
		`id="form-nova-atividade"`, // formulário limpo
		`id="lista-atividades" hx-swap-oob="true"`,
		"Beber água", // nome normalizado pelo domínio
		"Sim/não · todo dia",
	)
	if v := res.Header.Get("Vary"); !strings.Contains(v, "HX-Request") {
		t.Errorf("Vary = %q, deveria incluir HX-Request", v)
	}
}

func TestCriar_Invalido(t *testing.T) {
	a, u := novoApp(t, true)
	invalido := formAtividade("", "MENSAL", "0")
	invalido.Set("tipo", "NUMERO")

	t.Run("htmx devolve só o formulário com erros", func(t *testing.T) {
		corpo := esperarStatus(t, a.req("POST", "/atividades", invalido, opcoes{htmx: true}), http.StatusUnprocessableEntity)
		naoContem(t, corpo, "<html", "lista-atividades")
		contem(t, corpo, "Informe o nome da atividade.", "Escolha um tipo.", "Escolha uma meta.", `aria-invalid="true"`)
	})
	t.Run("sem htmx devolve a página inteira", func(t *testing.T) {
		corpo := esperarStatus(t, a.req("POST", "/atividades", invalido, opcoes{}), http.StatusUnprocessableEntity)
		contem(t, corpo, "<!doctype html>", "Informe o nome da atividade.", `id="lista-atividades"`)
	})

	atividades, _ := a.store.ListarAtividades(context.Background(), u.ID)
	if len(atividades) != 0 {
		t.Errorf("nada deveria ter sido gravado, veio %d", len(atividades))
	}
}

func TestCriar_NomeDuplicadoIgnoraCaixa(t *testing.T) {
	a, u := novoApp(t, true)
	a.criar(u, "Corrida")

	corpo := esperarStatus(t,
		a.req("POST", "/atividades", formAtividade("CORRIDA", "DIARIA", ""), opcoes{htmx: true}),
		http.StatusUnprocessableEntity)
	contem(t, corpo, "Você já tem uma atividade com esse nome.", `value="CORRIDA"`)
}

func TestEditarEAtualizar_HTMX(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criar(u, "Estudar")
	base := "/atividades/" + itoa(at.ID)

	corpo := esperarStatus(t, a.req("GET", base+"/editar", nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, corpo, `<li id="atividade-`+itoa(at.ID)+`"`, `value="Estudar"`, "Salvar")
	naoContem(t, corpo, "<html")

	corpo = esperarStatus(t,
		a.req("POST", base, formAtividade("Estudar para o concurso", "DIARIA", ""), opcoes{htmx: true}),
		http.StatusOK)
	contem(t, corpo, "Estudar para o concurso", "Sim/não · todo dia", "Editar")
	naoContem(t, corpo, "Salvar")

	salva, err := a.store.ObterAtividade(context.Background(), u.ID, at.ID)
	if err != nil {
		t.Fatal(err)
	}
	if salva.Nome != "Estudar para o concurso" || salva.ModoMeta != domain.MetaDiaria || salva.VezesSemana != 0 {
		t.Errorf("não gravou a atualização: %+v", salva)
	}
}

func TestEditar_SemHTMX_PaginaInteira(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criar(u, "Yoga")
	corpo := esperarStatus(t, a.req("GET", "/atividades/"+itoa(at.ID)+"/editar", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "<!doctype html>", "Editar atividade", `value="Yoga"`)
}

func TestAtualizar_Invalido(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criar(u, "Yoga")
	corpo := esperarStatus(t,
		a.req("POST", "/atividades/"+itoa(at.ID), formAtividade("Yoga", "SEMANAL", "abc"), opcoes{htmx: true}),
		http.StatusUnprocessableEntity)
	contem(t, corpo, "Escolha de 1 a 7 vezes por semana.", `value="abc"`)
}

func TestExcluir(t *testing.T) {
	a, u := novoApp(t, true)
	at1 := a.criar(u, "Academia")
	at2 := a.criar(u, "Corrida")

	// Ainda resta uma: resposta vazia (o htmx remove a linha).
	corpo := esperarStatus(t, a.req("POST", "/atividades/"+itoa(at1.ID)+"/excluir", url.Values{}, opcoes{htmx: true}), http.StatusOK)
	if strings.TrimSpace(corpo) != "" {
		t.Errorf("esperava corpo vazio, veio %q", corpo)
	}

	// Era a última: devolve a lista vazia via OOB.
	corpo = esperarStatus(t, a.req("POST", "/atividades/"+itoa(at2.ID)+"/excluir", url.Values{}, opcoes{htmx: true}), http.StatusOK)
	contem(t, corpo, `hx-swap-oob="true"`, "Nenhuma atividade ainda")

	// Já excluída: 404.
	esperarStatus(t, a.req("POST", "/atividades/"+itoa(at2.ID)+"/excluir", url.Values{}, opcoes{htmx: true}), http.StatusNotFound)
}

func TestExcluir_SemHTMX_Redireciona(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criar(u, "Academia")
	res := a.req("POST", "/atividades/"+itoa(at.ID)+"/excluir", url.Values{}, opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
}

func TestCSRF_BloqueiaPostDeOutraOrigem(t *testing.T) {
	a, _ := novoApp(t, true)
	res := a.req("POST", "/atividades", formAtividade("Ataque", "DIARIA", ""), opcoes{
		cabec: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://malicioso.exemplo"},
	})
	esperarStatus(t, res, http.StatusForbidden)

	// Mesma origem passa.
	res = a.req("POST", "/atividades", formAtividade("Legítima", "DIARIA", ""), opcoes{
		cabec: map[string]string{"Sec-Fetch-Site": "same-origin"},
	})
	esperarStatus(t, res, http.StatusSeeOther)
}

func TestAuth_SemSessaoVaiParaLogin(t *testing.T) {
	a, _ := novoApp(t, false)

	res := a.req("GET", "/atividades", nil, opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
	if loc := res.Header.Get("Location"); loc != "/entrar" {
		t.Errorf("Location = %q", loc)
	}

	res = a.req("POST", "/atividades", formAtividade("X", "DIARIA", ""), opcoes{htmx: true})
	esperarStatus(t, res, http.StatusUnauthorized)
	if h := res.Header.Get("HX-Redirect"); h != "/entrar" {
		t.Errorf("HX-Redirect = %q", h)
	}
}

func TestAuth_UsuarioNaoVeAtividadeDeOutro(t *testing.T) {
	a, ana := novoApp(t, false)
	bia, err := a.store.SalvarUsuario(context.Background(), "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	at := a.criar(ana, "Diário da Ana")

	corpo := esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{usuario: &bia}), http.StatusOK)
	naoContem(t, corpo, "Diário da Ana")
	contem(t, corpo, "Olá, Bia")

	esperarStatus(t, a.req("GET", "/atividades/"+itoa(at.ID)+"/editar", nil, opcoes{usuario: &bia}), http.StatusNotFound)
	esperarStatus(t, a.req("POST", "/atividades/"+itoa(at.ID)+"/excluir", url.Values{}, opcoes{usuario: &bia}), http.StatusNotFound)

	corpo = esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{usuario: &ana}), http.StatusOK)
	contem(t, corpo, "Diário da Ana", "Sair")
}

func TestHealth(t *testing.T) {
	a, _ := novoApp(t, true)
	res := a.req("GET", "/health", nil, opcoes{})
	corpo := esperarStatus(t, res, http.StatusOK)
	var got map[string]string
	if err := json.Unmarshal([]byte(corpo), &got); err != nil {
		t.Fatalf("JSON inválido: %v\n%s", err, corpo)
	}
	if got["banco"] != "ok" || got["versao"] != "teste" {
		t.Errorf("health = %v", got)
	}
}

func TestCabecalhosDeSeguranca(t *testing.T) {
	a, _ := novoApp(t, true)
	res := a.req("GET", "/atividades", nil, opcoes{})
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("CSP = %q", csp)
	}
	if res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("faltou X-Content-Type-Options")
	}
}

func TestStatic_ServeComCacheLongo(t *testing.T) {
	a, _ := novoApp(t, true)
	res := a.req("GET", "/static/js/htmx.min.js?v=abc", nil, opcoes{})
	esperarStatus(t, res, http.StatusOK)
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("Cache-Control = %q", cc)
	}
}

// RF-02/RN-09: "ÁGUA" colide com "água" (sem diferenciar caixa nem acento).
func TestCriar_NomeDuplicadoIgnoraAcento(t *testing.T) {
	a, u := novoApp(t, true)
	a.criar(u, "água")

	for _, htmx := range []bool{true, false} {
		corpo := esperarStatus(t,
			a.req("POST", "/atividades", formAtividade("ÁGUA", "DIARIA", ""), opcoes{htmx: htmx}),
			http.StatusUnprocessableEntity)
		contem(t, corpo, "Você já tem uma atividade com esse nome.", `value="ÁGUA"`)
	}
}

func TestCriar_QuantidadeComValoresRapidos(t *testing.T) {
	a, u := novoApp(t, false)
	form := url.Values{
		"nome": {"Beber água"}, "tipo": {"QUANTIDADE"}, "unidade": {"ml"},
		"valor_rapido": {"250", "500", "1000"}, "modo_meta": {"DIARIA"}, "alvo_dia": {"2000"},
		"vezes_semana": {""},
	}
	res := a.req("POST", "/atividades", form, opcoes{usuario: &u})
	esperarStatus(t, res, http.StatusSeeOther)

	lista, err := a.store.ListarAtividades(context.Background(), u.ID)
	if err != nil || len(lista) != 1 {
		t.Fatalf("lista = %v, %v", lista, err)
	}
	at := lista[0]
	if at.Tipo != domain.TipoQuantidade || at.AlvoDia != 200000 || at.ValoresRapidos.Serializar() != "25000,50000,100000" {
		t.Errorf("gravou %+v", at)
	}
	// A meta passa a valer no dia da criação, em São Paulo (relógio injetado).
	if at.MetaDesde != domain.NovaData(2026, 12, 15) {
		t.Errorf("MetaDesde = %v, quero 2026-12-15 (22h de 15/12 em SP)", at.MetaDesde)
	}

	corpo := esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{usuario: &u}), http.StatusOK)
	contem(t, corpo, "Quantidade · 2.000 ml por dia")

	// O formulário de edição mostra os números sem milhar, e salvar de novo não muda nada.
	corpo = esperarStatus(t, a.req("GET", "/atividades/"+itoa(at.ID)+"/editar", nil, opcoes{usuario: &u}), http.StatusOK)
	contem(t, corpo, `value="2000"`, `value="250"`, `value="1000"`, `value="QUANTIDADE" selected`)
	naoContem(t, corpo, `value="2.000"`, `value="1.000"`)
	esperarStatus(t, a.req("POST", "/atividades/"+itoa(at.ID), form, opcoes{usuario: &u}), http.StatusSeeOther)
	salva, err := a.store.ObterAtividade(context.Background(), u.ID, at.ID)
	if err != nil || salva.AlvoDia != 200000 || salva.ValoresRapidos.Serializar() != "25000,50000,100000" {
		t.Errorf("depois de salvar de novo: %+v, %v", salva, err)
	}
}

func TestCriar_ValoresInvalidos422(t *testing.T) {
	a, u := novoApp(t, true)
	casos := []struct {
		nome   string
		mudar  func(url.Values)
		contem string
	}{
		{"quantidade com 3 casas", func(f url.Values) { f.Set("alvo_dia", "5,255") }, "Use no máximo 2 casas decimais."},
		{"quantidade 1.000", func(f url.Values) { f.Set("alvo_dia", "1.000") }, "Use no máximo 2 casas decimais."},
		{"quantidade zero", func(f url.Values) { f.Set("alvo_dia", "0") }, "0,01 a 99.999,99"},
		{"quantidade sem unidade", func(f url.Values) { f.Set("unidade", "") }, "Informe a unidade."},
		{"valores repetidos", func(f url.Values) { f["valor_rapido"] = []string{"5", "5", ""} }, "Valores repetidos."},
		{"4 valores forjados", func(f url.Values) { f["valor_rapido"] = []string{"1", "2", "3", "4"} }, "no máximo 3"},
		{"contagem decimal", func(f url.Values) { f.Set("tipo", "CONTAGEM"); f["valor_rapido"] = []string{"2,5"} }, "Use um número inteiro."},
		{"dias fixos sem dia", func(f url.Values) { f.Set("modo_meta", "DIAS_FIXOS") }, "Escolha pelo menos um dia."},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			form := url.Values{
				"nome": {"Corrida"}, "tipo": {"QUANTIDADE"}, "unidade": {"km"},
				"valor_rapido": {"", "", ""}, "modo_meta": {"DIARIA"}, "alvo_dia": {"5"},
			}
			c.mudar(form)
			corpo := esperarStatus(t, a.req("POST", "/atividades", form, opcoes{htmx: true}), http.StatusUnprocessableEntity)
			contem(t, corpo, c.contem, `aria-invalid="true"`)
		})
	}
	if lista, _ := a.store.ListarAtividades(context.Background(), u.ID); len(lista) != 0 {
		t.Errorf("nada deveria ter sido gravado, veio %d", len(lista))
	}
}

func TestCriar_DiasFixos(t *testing.T) {
	a, u := novoApp(t, true)
	form := url.Values{"nome": {"Academia"}, "tipo": {"SIM_NAO"}, "modo_meta": {"DIAS_FIXOS"}, "dias": {"0", "2", "4"}}
	corpo := esperarStatus(t, a.req("POST", "/atividades", form, opcoes{htmx: true}), http.StatusOK)
	contem(t, corpo, "Sim/não · seg, qua, sex")

	lista, _ := a.store.ListarAtividades(context.Background(), u.ID)
	corpo = esperarStatus(t, a.req("GET", "/atividades/"+itoa(lista[0].ID)+"/editar", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `value="0" checked`, `value="2" checked`, `value="4" checked`)
	naoContem(t, corpo, `value="1" checked`)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
