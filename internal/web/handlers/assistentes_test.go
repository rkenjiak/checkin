package handlers_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"checkin/internal/auth"
	"checkin/internal/domain"
	"checkin/internal/store"
	"checkin/internal/web"
)

// appAssistentes: autenticação ligada, um admin e uma pessoa comum na allow
// list, com o *auth.Tokens exposto para conferir o efeito na verificação.
type appAssistentes struct {
	*app
	tokens *auth.Tokens
	logs   *bytes.Buffer
	dono   domain.Usuario
	comum  domain.Usuario
}

func novoAppAssistentes(t *testing.T) *appAssistentes {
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
	agora := func() time.Time { return agoraPadrao }
	st := store.Novo(sqlDB).ComRelogio(agora)
	dono, err := st.SalvarUsuario(ctx, "dono@exemplo.com", "Dono")
	if err != nil {
		t.Fatal(err)
	}
	comum, err := st.SalvarUsuario(ctx, "comum@exemplo.com", "Comum")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AdicionarEmailAutorizado(ctx, comum.Email, dono.Email); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	sessoes := auth.NovasSessoes("segredo-de-teste", false).ComRelogio(agora)
	acesso := auth.NovoAcesso([]string{dono.Email}, nil, st).ComRelogio(agora)
	tokens := auth.NovosTokens(st, acesso).ComRelogio(agora)
	h := web.Handler(web.Deps{
		Store: st, Sessoes: sessoes, Acesso: acesso, Tokens: tokens,
		BaseURL: "https://checkin.exemplo.com", HTTPS: true,
		Log: log, Versao: "0.6.0", Commit: "abc1234", Agora: agora,
	})
	return &appAssistentes{
		app:    &app{t: t, handler: h, store: st, sessoes: sessoes},
		tokens: tokens, logs: &logs, dono: dono, comum: comum,
	}
}

var reChave = regexp.MustCompile(`checkin_[A-Z2-7]{26}`)

// criarChave faz o POST sem JS e devolve o cookie flash (com a chave).
func (a *appAssistentes) criarChave(u *domain.Usuario, form url.Values) *http.Cookie {
	a.t.Helper()
	res := a.req("POST", "/conta/assistentes", form, opcoes{usuario: u})
	esperarRedirect(a.t, res, false, "/conta/assistentes")
	for _, c := range res.Cookies() {
		if c.Name == "checkin_chave_nova" {
			return c
		}
	}
	a.t.Fatal("POST não enviou o cookie flash")
	return nil
}

func (a *appAssistentes) verComCookie(u *domain.Usuario, c *http.Cookie) (*http.Response, string) {
	a.t.Helper()
	res := a.req("GET", "/conta/assistentes", nil, opcoes{usuario: u, cabec: map[string]string{"Cookie": c.Name + "=" + c.Value}})
	return res, esperarStatus(a.t, res, http.StatusOK)
}

func formChave(nome, escopo, validade string) url.Values {
	return url.Values{"nome": {nome}, "escopo": {escopo}, "validade": {validade}}
}

// /conta mostra "Assistentes de IA ›" para todos, e a página fica na aba Conta.
func TestAssistentes_LinkNaConta(t *testing.T) {
	a := novoAppAssistentes(t)
	for _, u := range []*domain.Usuario{&a.comum, &a.dono} {
		corpo := esperarStatus(t, a.req("GET", "/conta", nil, opcoes{usuario: u}), http.StatusOK)
		contem(t, corpo, `href="/conta/assistentes"`, "Assistentes de IA")
	}
	corpo := esperarStatus(t, a.req("GET", "/conta/assistentes", nil, opcoes{usuario: &a.comum}), http.StatusOK)
	contem(t, corpo, `href="/conta" class="aba-inferior" aria-current="page"`, "Conexões ativas (0 de 5)", "Nenhuma conexão ainda.",
		"Criar chave de conexão", `value="ESCRITA" checked`, `value="1a" checked`, "passa pela empresa do assistente")
}

// PRG com exibição única: o POST grava só o hash, manda a chave num cookie
// flash restrito e responde 303; o GET mostra a chave uma vez, com no-store,
// e apaga o cookie; recarregar não mostra de novo nem cria outra.
func TestAssistentes_CriarExibeUmaVez(t *testing.T) {
	a := novoAppAssistentes(t)
	ctx := context.Background()
	c := a.criarChave(&a.comum, formChave("  Muse no celular ", "LEITURA", "90d"))

	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/conta/assistentes" || c.MaxAge != 60 {
		t.Errorf("cookie flash = %+v", c)
	}
	chave := reChave.FindString(c.Value)
	if chave == "" || c.Value != itoa(a.comum.ID)+"."+chave {
		t.Fatalf("valor do cookie = %q", c.Value)
	}

	// Gravou só o hash: a chave verifica e o escopo/validade vieram do form.
	cred, err := a.tokens.Verificar(ctx, chave)
	if err != nil || cred.Usuario.ID != a.comum.ID || cred.Escopo != domain.EscopoLeitura || !cred.ExpiraEm.Equal(agoraPadrao.Add(90*24*time.Hour)) {
		t.Fatalf("Verificar = %+v (%v)", cred, err)
	}

	res, corpo := a.verComCookie(&a.comum, c)
	if cc := res.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q", cc)
	}
	contem(t, corpo, "Conexão criada", "a chave não aparece de novo", chave, `value="https://checkin.exemplo.com/mcp"`,
		`data-copiar="conexao-chave"`, `data-copiar="conexao-endereco"`, "readonly", "…"+chave[len(chave)-4:], "Muse no celular",
		"Só consultar", "Conexões ativas (1 de 5)", "Vence em 15/03/2027", "ainda não usada")
	if strings.Count(corpo, chave) != 1 {
		t.Errorf("a chave deveria aparecer uma vez só no corpo")
	}
	// [Copiar] nasce escondido (melhoria progressiva), sem onclick.
	if !regexp.MustCompile(`<button[^>]*hidden[^>]*data-copiar=`).MatchString(corpo) {
		t.Error("botão Copiar deveria nascer hidden")
	}
	naoContem(t, corpo, "onclick", "hx-on")
	apagou := false
	for _, ck := range res.Cookies() {
		if ck.Name == "checkin_chave_nova" && ck.MaxAge < 0 && ck.Path == "/conta/assistentes" {
			apagou = true
		}
	}
	if !apagou {
		t.Error("GET deveria apagar o cookie flash")
	}

	// Recarregar (sem o cookie, já apagado pelo navegador): sem a chave e sem
	// criar outra.
	res = a.req("GET", "/conta/assistentes", nil, opcoes{usuario: &a.comum})
	corpo = esperarStatus(t, res, http.StatusOK)
	naoContem(t, corpo, chave, "Conexão criada")
	contem(t, corpo, "Conexões ativas (1 de 5)")
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Error("GET sem chave também deveria ser no-store")
	}

	// Cookie de outra pessoa (mesmo navegador) ou adulterado não exibe nada.
	_, corpo = a.verComCookie(&a.dono, c)
	naoContem(t, corpo, chave, "Conexão criada")
	_, corpo = a.verComCookie(&a.comum, &http.Cookie{Name: "checkin_chave_nova", Value: itoa(a.comum.ID) + ".<script>"})
	naoContem(t, corpo, "Conexão criada", "<script>")
}

// HEAD (prefetch, proxy) não consome o cookie flash: o GET seguinte ainda
// mostra a chave.
func TestAssistentes_HeadNaoConsomeChave(t *testing.T) {
	a := novoAppAssistentes(t)
	c := a.criarChave(&a.comum, formChave("Muse", "ESCRITA", "1a"))
	chave := reChave.FindString(c.Value)
	res := a.req("HEAD", "/conta/assistentes", nil, opcoes{usuario: &a.comum, cabec: map[string]string{"Cookie": c.Name + "=" + c.Value}})
	esperarStatus(t, res, http.StatusOK)
	for _, ck := range res.Cookies() {
		if ck.Name == "checkin_chave_nova" {
			t.Fatalf("HEAD não deveria mexer no cookie flash: %+v", ck)
		}
	}
	_, corpo := a.verComCookie(&a.comum, c)
	contem(t, corpo, "Conexão criada", chave)
}

// Validação (422, página inteira com o erro no campo e o que foi digitado).
func TestAssistentes_CriarInvalido422(t *testing.T) {
	a := novoAppAssistentes(t)
	casos := []struct {
		nome string
		form url.Values
		erro string
	}{
		{"nome vazio", formChave("   ", "ESCRITA", "1a"), "Dê um nome para reconhecer a conexão."},
		{"nome longo", formChave(strings.Repeat("a", 41), "ESCRITA", "1a"), "Use até 40 caracteres."},
		{"escopo", formChave("Muse", "ADMIN", "1a"), "Escolha o que o assistente pode fazer."},
		{"validade", formChave("Muse", "ESCRITA", "10a"), "Escolha a validade."},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			res := a.req("POST", "/conta/assistentes", c.form, opcoes{usuario: &a.comum})
			corpo := esperarStatus(t, res, http.StatusUnprocessableEntity)
			contem(t, corpo, c.erro, `aria-invalid="true"`, "autofocus")
			for _, ck := range res.Cookies() {
				if ck.Name == "checkin_chave_nova" {
					t.Error("422 não pode mandar cookie flash")
				}
			}
		})
	}
	// 40 caracteres com acento cabem; escopo e validade vazios usam o padrão.
	ck := a.criarChave(&a.comum, formChave(strings.Repeat("ç", 40), "", ""))
	cred, err := a.tokens.Verificar(context.Background(), reChave.FindString(ck.Value))
	if err != nil || cred.Escopo != domain.EscopoEscrita || !cred.ExpiraEm.Equal(agoraPadrao.AddDate(1, 0, 0)) {
		t.Errorf("padrões = %+v (%v)", cred, err)
	}
	lista, _ := a.store.ListarChaves(context.Background(), a.comum.ID)
	if len(lista) != 1 {
		t.Errorf("os 422 criaram chaves: %d", len(lista))
	}
}

// Limite de 5 ativas (RN-28): a 6ª dá 422 com a orientação; a página no
// limite troca o formulário pelo aviso; desconectar libera a vaga.
func TestAssistentes_Limite5(t *testing.T) {
	a := novoAppAssistentes(t)
	for i := range domain.MaxChavesAtivas {
		a.criarChave(&a.comum, formChave(fmt.Sprintf("Chave %d", i+1), "ESCRITA", "sem"))
	}
	corpo := esperarStatus(t, a.req("POST", "/conta/assistentes", formChave("Sexta", "ESCRITA", "1a"), opcoes{usuario: &a.comum}), http.StatusUnprocessableEntity)
	contem(t, corpo, "Você já tem 5 conexões ativas. Desconecte uma antiga para criar outra.", "Conexões ativas (5 de 5)")
	naoContem(t, corpo, "Criar chave de conexão")

	// Outra pessoa não é afetada.
	a.criarChave(&a.dono, formChave("Do dono", "ESCRITA", "1a"))

	lista, err := a.store.ListarChaves(context.Background(), a.comum.ID)
	if err != nil || len(lista) != 5 {
		t.Fatalf("lista = %d (%v)", len(lista), err)
	}
	res := a.req("POST", "/conta/assistentes/"+itoa(lista[0].ID)+"/desconectar", url.Values{}, opcoes{usuario: &a.comum, htmx: true})
	corpo = esperarStatus(t, res, http.StatusOK)
	// Saiu do limite: a resposta também troca o formulário.
	contem(t, corpo, `id="nova-conexao"`, "Criar chave de conexão", "Conexões ativas (4 de 5)")
	a.criarChave(&a.comum, formChave("Sexta", "ESCRITA", "1a"))
}

// Desconectar: confirmação (folha com htmx, página sem JS), efeito imediato
// na verificação, 404 para chave de outra pessoa.
func TestAssistentes_Desconectar(t *testing.T) {
	for _, htmx := range []bool{false, true} {
		t.Run(map[bool]string{false: "sem JS", true: "htmx"}[htmx], func(t *testing.T) {
			a := novoAppAssistentes(t)
			ctx := context.Background()
			chave := reChave.FindString(a.criarChave(&a.comum, formChave("Grokbot do trabalho", "ESCRITA", "1a")).Value)
			a.criarChave(&a.comum, formChave("Outra", "ESCRITA", "1a"))
			if _, err := a.tokens.Verificar(ctx, chave); err != nil {
				t.Fatal(err) // fica no cache desta instância
			}
			lista, _ := a.store.ListarChaves(ctx, a.comum.ID)
			var id int64
			for _, c := range lista {
				if c.Nome == "Grokbot do trabalho" {
					id = c.ID
				}
			}
			caminho := "/conta/assistentes/" + itoa(id) + "/desconectar"

			corpo := esperarStatus(t, a.req("GET", caminho, nil, opcoes{usuario: &a.comum, htmx: htmx}), http.StatusOK)
			contem(t, corpo, "Desconectar “Grokbot do trabalho”?", "O assistente perde o acesso em até 1 minuto. Seus check-ins não mudam.", `action="`+caminho+`"`, "botao-perigo")
			if htmx {
				contem(t, corpo, `id="folha-titulo"`, `hx-post="`+caminho+`"`, `hx-swap="none"`, "data-fechar-folha")
				naoContem(t, corpo, "<!doctype html>")
			} else {
				contem(t, corpo, `href="/conta/assistentes"`, "Cancelar")
				naoContem(t, corpo, "hx-post")
			}

			// Outra pessoa: 404 na confirmação e no POST, e nada muda.
			esperarStatus(t, a.req("GET", caminho, nil, opcoes{usuario: &a.dono, htmx: htmx}), http.StatusNotFound)
			esperarStatus(t, a.req("POST", caminho, url.Values{}, opcoes{usuario: &a.dono, htmx: htmx}), http.StatusNotFound)
			if _, err := a.tokens.Verificar(ctx, chave); err != nil {
				t.Fatalf("POST de outra pessoa desconectou: %v", err)
			}

			res := a.req("POST", caminho, url.Values{}, opcoes{usuario: &a.comum, htmx: htmx})
			if htmx {
				corpo = esperarStatus(t, res, http.StatusOK)
				if trig := res.Header.Get("HX-Trigger"); trig != "fechar-folha" {
					t.Errorf("HX-Trigger = %q", trig)
				}
				contem(t, corpo, `id="lista-conexoes"`, `hx-swap-oob="outerHTML"`, `id="conexoes-titulo"`, `tabindex="-1"`, "Conexões ativas (1 de 5)", "Conexão desconectada.")
				// Fora do limite antes: o formulário (com o que se digitava) fica.
				naoContem(t, corpo, "Grokbot do trabalho", `id="nova-conexao"`)
			} else {
				esperarRedirect(t, res, false, "/conta/assistentes?aviso=desconectada")
				corpo = esperarStatus(t, a.req("GET", "/conta/assistentes?aviso=desconectada", nil, opcoes{usuario: &a.comum}), http.StatusOK)
				contem(t, corpo, "Conexão desconectada.", "Conexões ativas (1 de 5)")
				naoContem(t, corpo, "Grokbot do trabalho")
			}
			// Efeito imediato nesta instância, sem esperar o cache de 60 s.
			if _, err := a.tokens.Verificar(ctx, chave); !errors.Is(err, auth.ErrChaveInvalida) {
				t.Errorf("depois de desconectar: %v", err)
			}
			esperarStatus(t, a.req("POST", caminho, url.Values{}, opcoes{usuario: &a.comum, htmx: htmx}), http.StatusNotFound)
			esperarStatus(t, a.req("GET", "/conta/assistentes/abc/desconectar", nil, opcoes{usuario: &a.comum, htmx: htmx}), http.StatusNotFound)
		})
	}
}

// Allow list (RN-30): remover o e-mail em /admin apaga as chaves (trigger) e
// corta a verificação na hora nesta instância; readicionar não as revive.
func TestAssistentes_RemoverEmailCortaChaves(t *testing.T) {
	a := novoAppAssistentes(t)
	ctx := context.Background()
	chave := reChave.FindString(a.criarChave(&a.comum, formChave("Muse", "ESCRITA", "1a")).Value)
	if _, err := a.tokens.Verificar(ctx, chave); err != nil {
		t.Fatal(err)
	}
	emails, err := a.store.ListarEmailsAutorizados(ctx)
	if err != nil || len(emails) != 1 {
		t.Fatalf("emails = %+v (%v)", emails, err)
	}
	esperarStatus(t, a.req("POST", "/admin/emails/"+itoa(emails[0].ID)+"/remover", url.Values{}, opcoes{usuario: &a.dono, htmx: true}), http.StatusOK)
	if _, err := a.tokens.Verificar(ctx, chave); err == nil {
		t.Fatal("chave de e-mail removido continuou valendo")
	}
	esperarStatus(t, a.req("POST", "/admin", url.Values{"email": {a.comum.Email}}, opcoes{usuario: &a.dono, htmx: true}), http.StatusOK)
	if _, err := a.tokens.Verificar(ctx, chave); !errors.Is(err, auth.ErrChaveInvalida) {
		t.Fatalf("readicionar o e-mail reviveu a chave: %v", err)
	}
	if lista, _ := a.store.ListarChaves(ctx, a.comum.ID); len(lista) != 0 {
		t.Errorf("chaves depois de remover o e-mail: %d", len(lista))
	}
}

// Sem sessão: login (303 / 401 + HX-Redirect). CSRF: POST cross-site → 403
// sem criar nem desconectar nada.
func TestAssistentes_SemSessaoECSRF(t *testing.T) {
	a := novoAppAssistentes(t)
	for _, c := range []struct{ metodo, caminho string }{
		{"GET", "/conta/assistentes"},
		{"POST", "/conta/assistentes"},
		{"GET", "/conta/assistentes/1/desconectar"},
		{"POST", "/conta/assistentes/1/desconectar"},
	} {
		res := a.req(c.metodo, c.caminho, formChave("x", "ESCRITA", "1a"), opcoes{})
		esperarStatus(t, res, http.StatusSeeOther)
		if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/entrar") {
			t.Errorf("%s %s sem sessão: Location = %q", c.metodo, c.caminho, loc)
		}
		res = a.req(c.metodo, c.caminho, formChave("x", "ESCRITA", "1a"), opcoes{htmx: true})
		esperarStatus(t, res, http.StatusUnauthorized)
	}

	chave := reChave.FindString(a.criarChave(&a.comum, formChave("Muse", "ESCRITA", "1a")).Value)
	lista, _ := a.store.ListarChaves(context.Background(), a.comum.ID)
	cabec := map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://malicioso.exemplo"}
	res := a.req("POST", "/conta/assistentes", formChave("Intrusa", "ESCRITA", "sem"), opcoes{usuario: &a.comum, cabec: cabec})
	esperarStatus(t, res, http.StatusForbidden)
	if len(res.Cookies()) != 0 {
		t.Errorf("403 mandou cookies: %+v", res.Cookies())
	}
	esperarStatus(t, a.req("POST", "/conta/assistentes/"+itoa(lista[0].ID)+"/desconectar", url.Values{}, opcoes{usuario: &a.comum, cabec: cabec}), http.StatusForbidden)
	if depois, _ := a.store.ListarChaves(context.Background(), a.comum.ID); len(depois) != 1 || depois[0].Nome != "Muse" {
		t.Errorf("lista mudou após CSRF: %+v", depois)
	}
	if _, err := a.tokens.Verificar(context.Background(), chave); err != nil {
		t.Errorf("chave deveria continuar valendo: %v", err)
	}
}

// A chave nunca aparece em log, na listagem, na confirmação nem numa URL; o
// hash também não vai para a tela.
func TestAssistentes_SegredoNuncaVaza(t *testing.T) {
	a := novoAppAssistentes(t)
	ctx := context.Background()
	res := a.req("POST", "/conta/assistentes", formChave("Muse", "ESCRITA", "1a"), opcoes{usuario: &a.comum})
	esperarStatus(t, res, http.StatusSeeOther)
	if loc := res.Header.Get("Location"); loc != "/conta/assistentes" {
		t.Fatalf("Location = %q (a chave nunca vai na URL)", loc)
	}
	var ck *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "checkin_chave_nova" {
			ck = c
		}
	}
	if ck == nil {
		t.Fatal("sem cookie flash")
	}
	chave := reChave.FindString(ck.Value)
	hash := auth.HashChave(chave)

	a.verComCookie(&a.comum, ck)
	lista, _ := a.store.ListarChaves(ctx, a.comum.ID)
	paginas := []string{
		esperarStatus(t, a.req("GET", "/conta/assistentes", nil, opcoes{usuario: &a.comum}), http.StatusOK),
		esperarStatus(t, a.req("GET", "/conta/assistentes/"+itoa(lista[0].ID)+"/desconectar", nil, opcoes{usuario: &a.comum}), http.StatusOK),
		esperarStatus(t, a.req("GET", "/conta/assistentes/"+itoa(lista[0].ID)+"/desconectar", nil, opcoes{usuario: &a.comum, htmx: true}), http.StatusOK),
		esperarStatus(t, a.req("POST", "/conta/assistentes", formChave("", "", ""), opcoes{usuario: &a.comum}), http.StatusUnprocessableEntity),
		esperarStatus(t, a.req("GET", "/conta", nil, opcoes{usuario: &a.comum}), http.StatusOK),
	}
	for i, p := range paginas {
		if strings.Contains(p, chave) || strings.Contains(p, hash) || strings.Contains(p, chave[:len(chave)-4]) {
			t.Errorf("página %d mostra a chave ou o hash", i)
		}
	}
	// Uma verificação com a chave e uma tentativa com lixo também não logam nada.
	_, _ = a.tokens.Verificar(ctx, chave)
	_, _ = a.tokens.Verificar(ctx, "checkin_"+strings.Repeat("Z", 26))
	esperarStatus(t, a.req("POST", "/conta/assistentes/"+itoa(lista[0].ID)+"/desconectar", url.Values{}, opcoes{usuario: &a.comum}), http.StatusSeeOther)

	saida := a.logs.String()
	if saida == "" {
		t.Fatal("esperava alguma linha de log (requisições)")
	}
	for _, segredo := range []string{chave, chave[8:], hash} {
		if strings.Contains(saida, segredo) {
			t.Errorf("segredo vazou no log:\n%s", saida)
		}
	}
}
