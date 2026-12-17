package handlers_test

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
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
	// consultas conta os comandos enviados ao banco (RNF-04).
	consultas *atomic.Int64
}

// agoraPadrao é o relógio dos testes: 01h00 UTC de 16/12 = 22h00 de terça,
// 15/12, em São Paulo.
var agoraPadrao = time.Date(2026, 12, 16, 1, 0, 0, 0, time.UTC)

func novoApp(t *testing.T, semAuth bool) (*app, domain.Usuario) {
	t.Helper()
	return novoAppEm(t, semAuth, agoraPadrao)
}

// novoAppEm é o app com o relógio parado no instante dado.
func novoAppEm(t *testing.T, semAuth bool, instante time.Time) (*app, domain.Usuario) {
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
	agora := func() time.Time { return instante }
	consultas := new(atomic.Int64)
	st := store.Novo(sqlDB).ComRelogio(agora).ComContador(consultas)
	u, err := st.SalvarUsuario(ctx, "ana@exemplo.com", "Ana Souza")
	if err != nil {
		t.Fatal(err)
	}

	deps := web.Deps{
		Store:   st,
		Sessoes: auth.NovasSessoes("segredo-de-teste", false),
		Log:     slog.New(slog.DiscardHandler),
		Versao:  "teste",
		Commit:  "abc1234",
		Agora:   agora,
	}
	// Liberados pela lista legada, que não consulta o banco: não pesa na
	// contagem de consultas (RNF-04). O acesso pela tabela é testado em
	// acesso_test.go.
	deps.Acesso = auth.NovoAcesso(nil, []string{"ana@exemplo.com", "bia@exemplo.com"}, st)
	if semAuth {
		deps.UsuarioLocal = &u
	}
	return &app{t: t, handler: web.Handler(deps), store: st, sessoes: deps.Sessoes, consultas: consultas}, u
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

// criadaEm é o meta_desde das atividades criadas por app.criar.
var criadaEm = domain.NovaData(2026, 12, 1)

func (a *app) criar(u domain.Usuario, nome string) domain.Atividade {
	a.t.Helper()
	d, erros := domain.ValidarAtividade(domain.EntradaAtividade{
		Nome: nome, Tipo: "SIM_NAO", ModoMeta: "SEMANAL", VezesSemana: "3",
	})
	if erros != nil {
		a.t.Fatal(erros)
	}
	// Antes do relógio do teste (15/12 em São Paulo): mudar a meta versiona.
	at, err := a.store.CriarAtividade(context.Background(), u.ID, d, criadaEm)
	if err != nil {
		a.t.Fatal(err)
	}
	return at
}

func TestListar_Vazia(t *testing.T) {
	a, _ := novoApp(t, true)
	corpo := esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "<!doctype html>", "Você ainda não acompanha nada.", `href="/atividades/nova"`)
}

// RF-02: lista as ativas em ordem alfabética (sem diferenciar acento), com o
// resumo da meta e link para a página de cada uma.
func TestListar_OrdemAlfabeticaComResumo(t *testing.T) {
	a, u := novoApp(t, true)
	z := a.criar(u, "Zumba")
	b := a.criar(u, "água")
	corpo := esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Sim/não · 3x por semana", `href="/atividades/`+itoa(b.ID)+`"`, `href="/atividades/`+itoa(z.ID)+`"`)
	if strings.Index(corpo, "água") > strings.Index(corpo, "Zumba") {
		t.Error("água deveria vir antes de Zumba")
	}
}

func TestNova_Formulario(t *testing.T) {
	a, _ := novoApp(t, true)
	corpo := esperarStatus(t, a.req("GET", "/atividades/nova", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "<!doctype html>", "Nova atividade", `action="/atividades/nova"`, "Criar atividade",
		`id="tipo-quantidade"`, `name="unidade_opcao"`, `data-sugestoes="250 500 1000"`)
	// Sem JS os valores rápidos ficam vazios: a sugestão é só do app.js.
	reValor := regexp.MustCompile(`<input[^>]*name="valor_rapido"[^>]*>`)
	for _, in := range reValor.FindAllString(corpo, -1) {
		if !strings.Contains(in, `value=""`) {
			t.Errorf("valor rápido deveria vir vazio: %s", in)
		}
	}
}

func TestCriar_SemHTMX_303ParaHoje(t *testing.T) {
	a, u := novoApp(t, true)

	res := a.req("POST", "/atividades/nova", formAtividade("  Beber   água ", "SEMANAL", "4"), opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
	if loc := res.Header.Get("Location"); loc != "/" {
		t.Errorf("Location = %q, quero / (a Hoje)", loc)
	}
	lista, _ := a.store.ListarAtividades(context.Background(), u.ID)
	if len(lista) != 1 || lista[0].Nome != "Beber água" {
		t.Fatalf("lista = %+v", lista)
	}
	corpo := esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Beber água", "Sim/não · 4x por semana")
}

func TestCriar_HTMX_HXRedirect(t *testing.T) {
	a, u := novoApp(t, true)
	res := a.req("POST", "/atividades/nova", formAtividade("Leitura", "DIARIA", ""), opcoes{htmx: true})
	corpo := esperarStatus(t, res, http.StatusOK)
	if h := res.Header.Get("HX-Redirect"); h != "/" {
		t.Errorf("HX-Redirect = %q", h)
	}
	if strings.TrimSpace(corpo) != "" {
		t.Errorf("corpo deveria vir vazio, veio %q", corpo)
	}
	if lista, _ := a.store.ListarAtividades(context.Background(), u.ID); len(lista) != 1 {
		t.Errorf("deveria ter gravado 1, veio %d", len(lista))
	}
}

func TestCriar_Invalido(t *testing.T) {
	a, u := novoApp(t, true)
	invalido := formAtividade("", "MENSAL", "0")
	invalido.Set("tipo", "NUMERO")

	t.Run("htmx devolve só o formulário com erros", func(t *testing.T) {
		corpo := esperarStatus(t, a.req("POST", "/atividades/nova", invalido, opcoes{htmx: true}), http.StatusUnprocessableEntity)
		naoContem(t, corpo, "<html", "<!doctype")
		contem(t, corpo, `id="form-atividade"`, "Informe o nome da atividade.", "Escolha um tipo.", "Escolha uma meta.",
			`aria-invalid="true"`, `aria-describedby="nova-nome-erro"`)
		// Foco no primeiro campo inválido (o htmx foca [autofocus] após a troca).
		if in := regexp.MustCompile(`<input[^>]*name="nome"[^>]*>`).FindString(corpo); !strings.Contains(in, "autofocus") {
			t.Error("nome deveria ter autofocus")
		}
		if strings.Count(corpo, "autofocus") != 1 {
			t.Errorf("autofocus aparece %d vezes", strings.Count(corpo, "autofocus"))
		}
	})
	t.Run("sem htmx devolve a página inteira com autofocus", func(t *testing.T) {
		corpo := esperarStatus(t, a.req("POST", "/atividades/nova", invalido, opcoes{}), http.StatusUnprocessableEntity)
		contem(t, corpo, "<!doctype html>", "Nova atividade", "Informe o nome da atividade.", "autofocus")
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
		a.req("POST", "/atividades/nova", formAtividade("CORRIDA", "DIARIA", ""), opcoes{htmx: true}),
		http.StatusUnprocessableEntity)
	contem(t, corpo, "Você já tem uma atividade com esse nome.", `value="CORRIDA"`)
}

// Campos que não se aplicam (sem JS todos aparecem) são ignorados.
func TestCriar_IgnoraCamposQueNaoSeAplicam(t *testing.T) {
	a, u := novoApp(t, true)
	form := url.Values{
		"nome": {"Meditar"}, "tipo": {"SIM_NAO"}, "unidade_opcao": {"ml"}, "unidade": {"xícaras"},
		"valor_rapido": {"abc", "", ""}, "modo_meta": {"DIARIA"}, "alvo_dia": {"zzz"},
		"vezes_semana": {"99"}, "dias": {"9"},
	}
	esperarStatus(t, a.req("POST", "/atividades/nova", form, opcoes{}), http.StatusSeeOther)
	lista, _ := a.store.ListarAtividades(context.Background(), u.ID)
	if len(lista) != 1 || lista[0].Unidade != "" || len(lista[0].ValoresRapidos) != 0 || lista[0].VezesSemana != 0 {
		t.Errorf("gravou %+v", lista)
	}
}

func TestCriar_UnidadeDoChipOuOutra(t *testing.T) {
	a, u := novoApp(t, true)
	base := func(nome string) url.Values {
		return url.Values{"nome": {nome}, "tipo": {"QUANTIDADE"}, "modo_meta": {"SEM_META"}}
	}

	chip := base("Água")
	chip.Set("unidade_opcao", "ml")
	chip.Set("unidade", "ignorada")
	esperarStatus(t, a.req("POST", "/atividades/nova", chip, opcoes{}), http.StatusSeeOther)

	outra := base("Questões")
	outra.Set("unidade_opcao", "outra")
	outra.Set("unidade", "questões")
	esperarStatus(t, a.req("POST", "/atividades/nova", outra, opcoes{}), http.StatusSeeOther)

	lista, _ := a.store.ListarAtividades(context.Background(), u.ID)
	if len(lista) != 2 || lista[0].Unidade != "ml" || lista[1].Unidade != "questões" {
		t.Errorf("unidades = %+v", lista)
	}

	// "outra" sem texto: 422 no grupo da unidade, com "outra" ainda marcada.
	vazia := base("Peso")
	vazia.Set("unidade_opcao", "outra")
	corpo := esperarStatus(t, a.req("POST", "/atividades/nova", vazia, opcoes{htmx: true}), http.StatusUnprocessableEntity)
	contem(t, corpo, "Informe a unidade.", `value="outra" checked`)
}

func TestPaginaDaAtividade(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criar(u, "Yoga")
	corpo := esperarStatus(t, a.req("GET", "/atividades/"+itoa(at.ID), nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "<!doctype html>", "<title>Yoga · CheckIn</title>", "Sim/não · 3x por semana",
		`href="/atividades/`+itoa(at.ID)+`/editar"`)

	// Com htmx também (o link não é hx-*, mas a rota não pode depender disso).
	esperarStatus(t, a.req("GET", "/atividades/"+itoa(at.ID), nil, opcoes{htmx: true}), http.StatusOK)

	esperarStatus(t, a.req("GET", "/atividades/999", nil, opcoes{}), http.StatusNotFound)
	esperarStatus(t, a.req("GET", "/atividades/abc", nil, opcoes{}), http.StatusNotFound)
}

func TestEditar_Formulario(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criar(u, "Yoga")
	corpo := esperarStatus(t, a.req("GET", "/atividades/"+itoa(at.ID)+"/editar", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "<!doctype html>", "Editar atividade", `value="Yoga"`, "Salvar",
		`action="/atividades/`+itoa(at.ID)+`/editar"`,
		"Trocar a unidade não converte os valores já registrados.",
		"Meta atual: 3x por semana", `name="vezes_semana" type="number" inputmode="numeric" min="1" max="7" value="3"`)
}

func TestAtualizar(t *testing.T) {
	for _, htmx := range []bool{false, true} {
		a, u := novoApp(t, true)
		at := a.criar(u, "Estudar")
		caminho := "/atividades/" + itoa(at.ID) + "/editar"

		res := a.req("POST", caminho, formAtividade("Estudar para o concurso", "DIARIA", ""), opcoes{htmx: htmx})
		destino := "/atividades/" + itoa(at.ID) + "?aviso=meta-nova" // a meta mudou
		if htmx {
			esperarStatus(t, res, http.StatusOK)
			if h := res.Header.Get("HX-Redirect"); h != destino {
				t.Errorf("HX-Redirect = %q", h)
			}
		} else {
			esperarStatus(t, res, http.StatusSeeOther)
			if loc := res.Header.Get("Location"); loc != destino {
				t.Errorf("Location = %q", loc)
			}
		}

		salva, err := a.store.ObterAtividade(context.Background(), u.ID, at.ID)
		if err != nil {
			t.Fatal(err)
		}
		if salva.Nome != "Estudar para o concurso" || salva.ModoMeta != domain.MetaDiaria || salva.VezesSemana != 0 {
			t.Errorf("htmx=%v: não gravou a atualização: %+v", htmx, salva)
		}
	}
}

func TestAtualizar_Invalido(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criar(u, "Yoga")
	caminho := "/atividades/" + itoa(at.ID) + "/editar"

	corpo := esperarStatus(t,
		a.req("POST", caminho, formAtividade("Yoga", "SEMANAL", "abc"), opcoes{htmx: true}),
		http.StatusUnprocessableEntity)
	naoContem(t, corpo, "<!doctype")
	contem(t, corpo, "Escolha de 1 a 7 vezes por semana.", `value="abc"`, "autofocus", "Meta atual: 3x por semana")

	corpo = esperarStatus(t,
		a.req("POST", caminho, formAtividade("", "SEMANAL", "3"), opcoes{}),
		http.StatusUnprocessableEntity)
	contem(t, corpo, "<!doctype html>", "Editar atividade", "Informe o nome da atividade.")

	salva, _ := a.store.ObterAtividade(context.Background(), u.ID, at.ID)
	if salva.Nome != "Yoga" {
		t.Errorf("nada deveria mudar: %+v", salva)
	}
}

// RN-13: salvar uma meta nova leva à página com o aviso; mudar só o nome, não.
func TestAtualizar_AvisoDeMetaNova(t *testing.T) {
	for _, htmx := range []bool{false, true} {
		a, u := novoApp(t, true)
		at := a.criar(u, "Estudar") // 3x por semana
		caminho := "/atividades/" + itoa(at.ID) + "/editar"
		destino := "/atividades/" + itoa(at.ID)
		local := func(res *http.Response) string {
			t.Helper()
			if htmx {
				esperarStatus(t, res, http.StatusOK)
				return res.Header.Get("HX-Redirect")
			}
			esperarStatus(t, res, http.StatusSeeOther)
			return res.Header.Get("Location")
		}

		if d := local(a.req("POST", caminho, formAtividade("Estudar mais", "SEMANAL", "3"), opcoes{htmx: htmx})); d != destino {
			t.Errorf("htmx=%v: só o nome mudou, destino = %q, quero %q", htmx, d, destino)
		}
		if d := local(a.req("POST", caminho, formAtividade("Estudar mais", "SEMANAL", "4"), opcoes{htmx: htmx})); d != destino+"?aviso=meta-nova" {
			t.Errorf("htmx=%v: meta mudou, destino = %q", htmx, d)
		}
	}

	a, u := novoApp(t, true)
	at := a.criar(u, "Estudar")
	corpo := esperarStatus(t, a.req("GET", "/atividades/"+itoa(at.ID)+"?aviso=meta-nova", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `data-tipo="sucesso"`, "A nova meta vale a partir de hoje.")
	// Só chaves conhecidas: texto da URL nunca vira aviso.
	corpo = esperarStatus(t, a.req("GET", "/atividades/"+itoa(at.ID)+"?aviso=Pague+agora", nil, opcoes{}), http.StatusOK)
	naoContem(t, corpo, "Pague agora")
	if n := strings.Count(corpo, "data-aviso "); n != 1 { // só o molde do <template>
		t.Errorf("chave desconhecida não deveria renderizar aviso (data-aviso × %d)", n)
	}
	// Páginas de erro e /entrar nunca mostram o aviso.
	for _, c := range []struct {
		caminho string
		status  int
	}{
		{"/atividades/999?aviso=meta-nova", http.StatusNotFound},
		{"/atividades/abc?aviso=meta-nova", http.StatusNotFound},
	} {
		corpo = esperarStatus(t, a.req("GET", c.caminho, nil, opcoes{}), c.status)
		naoContem(t, corpo, "A nova meta vale a partir de hoje.")
	}
	semSessao, _ := novoApp(t, false)
	corpo = esperarStatus(t, semSessao.req("GET", "/entrar?aviso=meta-nova", nil, opcoes{}), http.StatusOK)
	naoContem(t, corpo, "A nova meta vale a partir de hoje.")
}

// RN-18: trocar o modo recomeça a sequência; a edição avisa (por CSS :has(),
// escondido enquanto o modo salvo estiver marcado) e o store grava sequencia_desde.
func TestAtualizar_TrocaDeModo(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criar(u, "Yoga") // 3x por semana
	caminho := "/atividades/" + itoa(at.ID) + "/editar"

	corpo := esperarStatus(t, a.req("GET", caminho, nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `class="so-troca-modo`, "Trocar o tipo de meta recomeça a sequência e o recorde. Os registros continuam.")
	if n := strings.Count(corpo, "data-modo-salvo"); n != 1 {
		t.Errorf("data-modo-salvo aparece %d vezes, quero 1", n)
	}
	if !regexp.MustCompile(`id="meta-semanal"[^>]*data-modo-salvo`).MatchString(corpo) {
		t.Error("data-modo-salvo deveria estar no segmento X por semana")
	}
	// Com erro de validação, o modo salvo continua sendo o do banco.
	corpo = esperarStatus(t, a.req("POST", caminho, formAtividade("", "DIARIA", ""), opcoes{htmx: true}), http.StatusUnprocessableEntity)
	if !regexp.MustCompile(`id="meta-semanal"[^>]*data-modo-salvo`).MatchString(corpo) {
		t.Error("422: data-modo-salvo deveria continuar no X por semana")
	}
	// Na criação não há modo salvo nem aviso.
	corpo = esperarStatus(t, a.req("GET", "/atividades/nova", nil, opcoes{}), http.StatusOK)
	naoContem(t, corpo, "so-troca-modo", "data-modo-salvo")

	esperarStatus(t, a.req("POST", caminho, formAtividade("Yoga", "DIARIA", ""), opcoes{}), http.StatusSeeOther)
	salva, err := a.store.ObterAtividade(context.Background(), u.ID, at.ID)
	if err != nil {
		t.Fatal(err)
	}
	hoje := domain.NovaData(2026, 12, 15) // relógio do teste, em São Paulo
	if salva.SequenciaDesde != hoje || salva.MetaDesde != hoje {
		t.Errorf("sequencia_desde = %s, meta_desde = %s; quero %s (São Paulo)", salva.SequenciaDesde, salva.MetaDesde, hoje)
	}
	// O trigger guardou a meta de antes (3x por semana, de criadaEm até hoje).
	versoes, err := a.store.ListarMetasAnteriores(context.Background(), u.ID, at.ID)
	if err != nil {
		t.Fatal(err)
	}
	quero := []domain.VersaoMeta{{
		Meta:  domain.Meta{Modo: domain.MetaSemanal, AlvoDia: 100, VezesSemana: 3},
		Desde: criadaEm, Ate: hoje,
	}}
	if !reflect.DeepEqual(versoes, quero) {
		t.Errorf("metas anteriores = %+v, quero %+v", versoes, quero)
	}
}

// A edição inline e as rotas antigas saíram com a 0.2.0 (ARQUITETURA, Rotas).
func TestRotasAntigasRemovidas(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criar(u, "Yoga")
	id := itoa(at.ID)
	for _, c := range []struct{ metodo, caminho string }{
		{"POST", "/atividades"},
		{"POST", "/atividades/" + id},
	} {
		res := a.req(c.metodo, c.caminho, formAtividade("X", "DIARIA", ""), opcoes{htmx: true})
		ler(t, res)
		if res.StatusCode != http.StatusNotFound && res.StatusCode != http.StatusMethodNotAllowed {
			t.Errorf("%s %s = %d, quero 404/405", c.metodo, c.caminho, res.StatusCode)
		}
	}
	if _, err := a.store.ObterAtividade(context.Background(), u.ID, at.ID); err != nil {
		t.Errorf("a atividade não deveria ter mudado: %v", err)
	}
}

func TestCSRF_BloqueiaPostDeOutraOrigem(t *testing.T) {
	a, _ := novoApp(t, true)
	res := a.req("POST", "/atividades/nova", formAtividade("Ataque", "DIARIA", ""), opcoes{
		cabec: map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://malicioso.exemplo"},
	})
	esperarStatus(t, res, http.StatusForbidden)

	// Mesma origem passa.
	res = a.req("POST", "/atividades/nova", formAtividade("Legítima", "DIARIA", ""), opcoes{
		cabec: map[string]string{"Sec-Fetch-Site": "same-origin"},
	})
	esperarStatus(t, res, http.StatusSeeOther)
}

func TestAuth_SemSessaoVaiParaLogin(t *testing.T) {
	a, _ := novoApp(t, false)

	res := a.req("GET", "/atividades/nova", nil, opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
	if loc := res.Header.Get("Location"); loc != "/entrar?volta=%2Fatividades%2Fnova" {
		t.Errorf("Location = %q", loc)
	}

	res = a.req("POST", "/atividades/nova", formAtividade("X", "DIARIA", ""), opcoes{htmx: true})
	esperarStatus(t, res, http.StatusUnauthorized)
	if h := res.Header.Get("HX-Redirect"); h != "/entrar?erro=expirou" {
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
	base := "/atividades/" + itoa(at.ID)

	corpo := esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{usuario: &bia}), http.StatusOK)
	naoContem(t, corpo, "Diário da Ana")
	contem(t, esperarStatus(t, a.req("GET", "/conta", nil, opcoes{usuario: &bia}), http.StatusOK), "Bia", "bia@exemplo.com")

	esperarStatus(t, a.req("GET", base, nil, opcoes{usuario: &bia}), http.StatusNotFound)
	esperarStatus(t, a.req("GET", base+"/editar", nil, opcoes{usuario: &bia}), http.StatusNotFound)
	for _, htmx := range []bool{false, true} {
		// Válido ou inválido, POST na atividade de outro usuário é 404.
		esperarStatus(t, a.req("POST", base+"/editar", formAtividade("Roubada", "DIARIA", ""), opcoes{usuario: &bia, htmx: htmx}), http.StatusNotFound)
		esperarStatus(t, a.req("POST", base+"/editar", formAtividade("", "X", ""), opcoes{usuario: &bia, htmx: htmx}), http.StatusNotFound)
	}
	if salva, _ := a.store.ObterAtividade(context.Background(), ana.ID, at.ID); salva.Nome != "Diário da Ana" {
		t.Errorf("atividade da Ana mudou: %+v", salva)
	}

	corpo = esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{usuario: &ana}), http.StatusOK)
	contem(t, corpo, "Diário da Ana")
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
			a.req("POST", "/atividades/nova", formAtividade("ÁGUA", "DIARIA", ""), opcoes{htmx: htmx}),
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
	res := a.req("POST", "/atividades/nova", form, opcoes{usuario: &u})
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
	contem(t, corpo, `value="2000"`, `value="250"`, `value="1000"`, `value="QUANTIDADE" checked`, `value="ml" checked`)
	naoContem(t, corpo, `value="2.000"`, `value="1.000"`)
	esperarStatus(t, a.req("POST", "/atividades/"+itoa(at.ID)+"/editar", form, opcoes{usuario: &u}), http.StatusSeeOther)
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
			corpo := esperarStatus(t, a.req("POST", "/atividades/nova", form, opcoes{htmx: true}), http.StatusUnprocessableEntity)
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
	esperarStatus(t, a.req("POST", "/atividades/nova", form, opcoes{htmx: true}), http.StatusOK)

	lista, _ := a.store.ListarAtividades(context.Background(), u.ID)
	corpo := esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Sim/não · seg, qua, sex")
	corpo = esperarStatus(t, a.req("GET", "/atividades/"+itoa(lista[0].ID)+"/editar", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `value="0" checked`, `value="2" checked`, `value="4" checked`)
	naoContem(t, corpo, `value="1" checked`)
}

// Sem JavaScript: Dias fixos sem dia volta 422 com a mensagem; com os dias
// úteis, 303 e o resumo "dias úteis" na lista e na página da atividade.
func TestCriar_DiasFixosSemJS(t *testing.T) {
	a, u := novoApp(t, true)
	form := url.Values{"nome": {"Corrida"}, "tipo": {"QUANTIDADE"}, "unidade": {"km"}, "modo_meta": {"DIAS_FIXOS"}, "alvo_dia": {"5"}}
	corpo := esperarStatus(t, a.req("POST", "/atividades/nova", form, opcoes{}), http.StatusUnprocessableEntity)
	contem(t, corpo, "Escolha pelo menos um dia.", `aria-describedby="nova-dias_semana-erro"`)

	form["dias"] = []string{"0", "1", "2", "3", "4"}
	esperarStatus(t, a.req("POST", "/atividades/nova", form, opcoes{}), http.StatusSeeOther)
	lista, _ := a.store.ListarAtividades(context.Background(), u.ID)
	if len(lista) != 1 || lista[0].DiasSemana != domain.DiasUteis {
		t.Fatalf("gravou %+v, quero dias úteis", lista)
	}
	contem(t, esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK), "Quantidade · 5 km nos dias úteis")
	contem(t, esperarStatus(t, a.req("GET", "/atividades/"+itoa(lista[0].ID), nil, opcoes{}), http.StatusOK), "Quantidade · 5 km nos dias úteis")
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

var slugsModelos = []string{"agua", "academia", "corrida", "estudar", "ler", "meditar"}

var (
	reInputForm = regexp.MustCompile(`(?s)<input\b[^>]*>`)
	reAttrNome  = regexp.MustCompile(`\sname="([^"]*)"`)
	reAttrValor = regexp.MustCompile(`\svalue="([^"]*)"`)
	reAttrTipo  = regexp.MustCompile(`\stype="([^"]*)"`)
	reMarcado   = regexp.MustCompile(`\schecked[\s>/]`)
)

// valoresDoForm é o que o navegador enviaria do formulário renderizado, sem
// mexer em nada: campos de texto com o value, radios/checkboxes marcados.
func valoresDoForm(corpo string) url.Values {
	v := url.Values{}
	for _, in := range reInputForm.FindAllString(corpo, -1) {
		nome := reAttrNome.FindStringSubmatch(in)
		if nome == nil {
			continue
		}
		valor := ""
		if m := reAttrValor.FindStringSubmatch(in); m != nil {
			valor = html.UnescapeString(m[1])
		}
		if t := reAttrTipo.FindStringSubmatch(in); t != nil && (t[1] == "radio" || t[1] == "checkbox") && !reMarcado.MatchString(in) {
			continue
		}
		v.Add(nome[1], valor)
	}
	return v
}

func TestNova_AtalhosDeModelos(t *testing.T) {
	a, _ := novoApp(t, true)
	corpo := esperarStatus(t, a.req("GET", "/atividades/nova", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Comece de um modelo", "Beber água", "2.000 ml por dia", "5 km em seg, qua, sex")
	for _, s := range slugsModelos {
		contem(t, corpo, `href="/atividades/nova?modelo=`+s+`"`)
	}
	naoContem(t, corpo, `aria-current="true"`, "Criar do zero")
}

func TestNova_ModeloPreenche(t *testing.T) {
	for _, htmx := range []bool{false, true} {
		a, u := novoApp(t, true)
		corpo := esperarStatus(t, a.req("GET", "/atividades/nova?modelo=agua", nil, opcoes{htmx: htmx}), http.StatusOK)
		contem(t, corpo, `value="Beber água"`, `href="/atividades/nova?modelo=agua" class=`, `aria-current="true"`, "Criar do zero")
		v := valoresDoForm(corpo)
		if v.Get("tipo") != "QUANTIDADE" || v.Get("unidade_opcao") != "ml" || v.Get("modo_meta") != "DIARIA" ||
			v.Get("alvo_dia") != "2000" || strings.Join(v["valor_rapido"], " ") != "250 500 1000" {
			t.Errorf("htmx=%v: formulário = %v", htmx, v)
		}
		// Nada é gravado até salvar.
		if lista, err := a.store.ListarAtividades(context.Background(), u.ID); err != nil || len(lista) != 0 {
			t.Errorf("htmx=%v: abrir o modelo gravou algo: %v %v", htmx, lista, err)
		}
	}
}

func TestNova_ModeloDesconhecidoAbreVazio(t *testing.T) {
	a, _ := novoApp(t, true)
	corpo := esperarStatus(t, a.req("GET", "/atividades/nova?modelo=nao-existe", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Comece de um modelo", `placeholder="Ex.: Beber água"`)
	naoContem(t, corpo, `aria-current="true"`, `value="Beber água"`, "erro-campo")
	if v := valoresDoForm(corpo); v.Get("nome") != "" || v.Get("tipo") != "SIM_NAO" {
		t.Errorf("formulário = %v", v)
	}
}

// Cada modelo, salvo sem mexer, cria a atividade com o nome, a meta do
// cartão e os valores rápidos de RF-05 (em centésimos).
func TestNova_ModeloSalvoSemMexer(t *testing.T) {
	type esperado struct{ nome, resumo, valores string }
	quero := map[string]esperado{
		"agua":     {"Beber água", "Quantidade · 2.000 ml por dia", "25000,50000,100000"},
		"academia": {"Academia", "Sim/não · 3x por semana", ""},
		"corrida":  {"Corrida", "Quantidade · 5 km em seg, qua, sex", "300,500,1000"},
		"estudar":  {"Estudar", "Quantidade · 60 min por dia", "1500,3000,6000"},
		"ler":      {"Ler", "Quantidade · 10 páginas por dia", "500,1000,2000"},
		"meditar":  {"Meditar", "Sim/não · todo dia", ""},
	}
	a, u := novoApp(t, true)
	for _, s := range slugsModelos {
		corpo := esperarStatus(t, a.req("GET", "/atividades/nova?modelo="+s, nil, opcoes{}), http.StatusOK)
		res := a.req("POST", "/atividades/nova", valoresDoForm(corpo), opcoes{})
		esperarStatus(t, res, http.StatusSeeOther)
	}
	lista, err := a.store.ListarAtividades(context.Background(), u.ID)
	if err != nil || len(lista) != len(slugsModelos) {
		t.Fatalf("lista = %v, %v", lista, err)
	}
	porNome := map[string]esperado{}
	for _, at := range lista {
		porNome[at.Nome] = esperado{at.Nome, at.ResumoMeta(), at.ValoresRapidos.Serializar()}
	}
	for s, e := range quero {
		if got, ok := porNome[e.nome]; !ok || got != e {
			t.Errorf("%s: gravado %+v; quero %+v", s, got, e)
		}
	}
}

func TestNova_ModeloComNomeExistente(t *testing.T) {
	a, u := novoApp(t, true)
	a.criar(u, "beber agua")
	corpo := esperarStatus(t, a.req("GET", "/atividades/nova?modelo=agua", nil, opcoes{}), http.StatusOK)
	naoContem(t, corpo, "erro-campo")
	form := valoresDoForm(corpo)

	corpo = esperarStatus(t, a.req("POST", "/atividades/nova", form, opcoes{htmx: true}), http.StatusUnprocessableEntity)
	contem(t, corpo, "Você já tem uma atividade com esse nome.", `value="Beber água"`)
	naoContem(t, corpo, "Comece de um modelo") // htmx troca só o formulário

	corpo = esperarStatus(t, a.req("POST", "/atividades/nova", form, opcoes{}), http.StatusUnprocessableEntity)
	contem(t, corpo, "Você já tem uma atividade com esse nome.", "Comece de um modelo")
}
