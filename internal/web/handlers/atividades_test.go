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

func formAtividade(nome, freq, meta string) url.Values {
	return url.Values{"nome": {nome}, "frequencia": {freq}, "meta": {meta}, "descricao": {""}}
}

func (a *app) criar(u domain.Usuario, nome string) domain.Atividade {
	a.t.Helper()
	at, err := a.store.CriarAtividade(context.Background(), u.ID, domain.DadosAtividade{
		Nome: nome, Frequencia: domain.FrequenciaSemanal, Meta: 3,
	})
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
	contem(t, corpo, "Academia", "4 vezes por semana")
}

func TestCriar_HTMX_DevolveFragmentoComListaOOB(t *testing.T) {
	a, _ := novoApp(t, true)

	res := a.req("POST", "/atividades", formAtividade("  Beber   água ", "diaria", "8"), opcoes{htmx: true})
	corpo := esperarStatus(t, res, http.StatusOK)

	naoContem(t, corpo, "<html", "<!doctype")
	contem(t, corpo,
		`id="form-nova-atividade"`, // formulário limpo
		`id="lista-atividades" hx-swap-oob="true"`,
		"Beber água", // nome normalizado pelo domínio
		"8 vezes por dia",
	)
	if v := res.Header.Get("Vary"); !strings.Contains(v, "HX-Request") {
		t.Errorf("Vary = %q, deveria incluir HX-Request", v)
	}
}

func TestCriar_Invalido(t *testing.T) {
	a, u := novoApp(t, true)
	invalido := formAtividade("", "MENSAL", "0")

	t.Run("htmx devolve só o formulário com erros", func(t *testing.T) {
		corpo := esperarStatus(t, a.req("POST", "/atividades", invalido, opcoes{htmx: true}), http.StatusUnprocessableEntity)
		naoContem(t, corpo, "<html", "lista-atividades")
		contem(t, corpo, "Informe o nome da atividade.", "Escolha uma frequência.", "entre 1 e 99", `aria-invalid="true"`)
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
		a.req("POST", "/atividades", formAtividade("CORRIDA", "DIARIA", "1"), opcoes{htmx: true}),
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
		a.req("POST", base, formAtividade("Estudar para o concurso", "DIARIA", "2"), opcoes{htmx: true}),
		http.StatusOK)
	contem(t, corpo, "Estudar para o concurso", "2 vezes por dia", "Editar")
	naoContem(t, corpo, "Salvar")

	salva, err := a.store.ObterAtividade(context.Background(), u.ID, at.ID)
	if err != nil {
		t.Fatal(err)
	}
	if salva.Nome != "Estudar para o concurso" || salva.Meta != 2 || salva.Frequencia != domain.FrequenciaDiaria {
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
	contem(t, corpo, "Informe um número inteiro.", `value="abc"`)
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
	res := a.req("POST", "/atividades", formAtividade("Ataque", "DIARIA", "1"), opcoes{
		cabec: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://malicioso.exemplo"},
	})
	esperarStatus(t, res, http.StatusForbidden)

	// Mesma origem passa.
	res = a.req("POST", "/atividades", formAtividade("Legítima", "DIARIA", "1"), opcoes{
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

	res = a.req("POST", "/atividades", formAtividade("X", "DIARIA", "1"), opcoes{htmx: true})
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

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
