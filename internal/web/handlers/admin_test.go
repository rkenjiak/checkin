package handlers_test

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"checkin/internal/auth"
	"checkin/internal/domain"
	"checkin/internal/store"
	"checkin/internal/web"
)

// novoAppAdmin monta o servidor com autenticação ligada, um admin em
// ADMIN_EMAILS, um usuário comum na allow list e opcionalmente e-mails em
// ALLOWED_EMAILS, devolvendo também o buffer de logs e o *sql.DB (para encher
// a tabela no teste do limite de 500).
type appAdmin struct {
	*app
	db     *sql.DB
	acesso *auth.Acesso
	logs   *bytes.Buffer
	dono   domain.Usuario
	comum  domain.Usuario
}

func novoAppAdmin(t *testing.T, admins, legado []string) *appAdmin {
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
	acesso := auth.NovoAcesso(admins, legado, st).ComRelogio(agora)
	h := web.Handler(web.Deps{
		Store:   st,
		Sessoes: sessoes,
		Acesso:  acesso,
		Log:     log,
		Versao:  "0.3.0",
		Commit:  "abc1234",
		Agora:   agora,
	})
	return &appAdmin{
		app:    &app{t: t, handler: h, store: st, sessoes: sessoes},
		db:     sqlDB,
		acesso: acesso,
		logs:   &logs,
		dono:   dono,
		comum:  comum,
	}
}

// Não admin recebe 404 em todas as rotas /admin (com e sem htmx), não altera a
// lista e não vê "Administração" na Conta (RF-15).
func TestAdmin_NaoAdminRecebe404EmTodasRotas(t *testing.T) {
	a := novoAppAdmin(t, []string{"dono@exemplo.com"}, nil)
	alvo, err := a.store.AdicionarEmailAutorizado(context.Background(), "caio@exemplo.com", a.dono.Email)
	if err != nil {
		t.Fatal(err)
	}
	remover := "/admin/emails/" + itoa(alvo.ID) + "/remover"

	rotas := []struct {
		metodo  string
		caminho string
		form    url.Values
	}{
		{"GET", "/admin", nil},
		{"HEAD", "/admin", nil},
		{"POST", "/admin", url.Values{"email": {"intruso@exemplo.com"}}},
		{"OPTIONS", "/admin", nil},
		{"DELETE", "/admin", nil},
		{"GET", remover, nil},
		{"HEAD", remover, nil},
		{"POST", remover, url.Values{}},
		{"OPTIONS", remover, nil},
		{"DELETE", remover, nil},
	}
	for _, r := range rotas {
		for _, htmx := range []bool{false, true} {
			nome := fmt.Sprintf("%s %s htmx=%v", r.metodo, r.caminho, htmx)
			t.Run(nome, func(t *testing.T) {
				res := a.req(r.metodo, r.caminho, r.form, opcoes{usuario: &a.comum, htmx: htmx})
				esperarStatus(t, res, http.StatusNotFound)
				if allow := res.Header.Get("Allow"); allow != "" {
					t.Errorf("não admin recebeu Allow=%q (vaza existência da rota)", allow)
				}
			})
		}
	}

	// Nada foi adicionado nem removido.
	lista, err := a.store.ListarEmailsAutorizados(context.Background())
	if err != nil || len(lista) != 2 {
		t.Fatalf("lista alterada por não admin: %+v (%v)", lista, err)
	}

	// Conta mostra "Administração" só para admin.
	contaComum := esperarStatus(t, a.req("GET", "/conta", nil, opcoes{usuario: &a.comum}), http.StatusOK)
	naoContem(t, contaComum, `href="/admin"`, "Administração")

	contaAdmin := esperarStatus(t, a.req("GET", "/conta", nil, opcoes{usuario: &a.dono}), http.StatusOK)
	contem(t, contaAdmin, `href="/admin"`, "Administração")
}

// Sem sessão: todas as rotas /admin redirecionam para o login (303 sem htmx,
// 401 + HX-Redirect com htmx).
func TestAdmin_SemSessaoVaiParaLogin(t *testing.T) {
	a := novoAppAdmin(t, []string{"dono@exemplo.com"}, nil)
	for _, c := range []struct {
		metodo, caminho string
		form            url.Values
	}{
		{"GET", "/admin", nil},
		{"POST", "/admin", url.Values{"email": {"x@exemplo.com"}}},
		{"GET", "/admin/emails/1/remover", nil},
		{"POST", "/admin/emails/1/remover", url.Values{}},
	} {
		res := a.req(c.metodo, c.caminho, c.form, opcoes{})
		esperarStatus(t, res, http.StatusSeeOther)
		if loc := res.Header.Get("Location"); !strings.HasPrefix(loc, "/entrar") {
			t.Errorf("%s %s sem sessão: Location = %q", c.metodo, c.caminho, loc)
		}
		res = a.req(c.metodo, c.caminho, c.form, opcoes{htmx: true})
		esperarStatus(t, res, http.StatusUnauthorized)
		if hx := res.Header.Get("HX-Redirect"); !strings.HasPrefix(hx, "/entrar") {
			t.Errorf("%s %s htmx sem sessão: HX-Redirect = %q", c.metodo, c.caminho, hx)
		}
	}
}

// GET /admin lista admins (sem Remover), ALLOWED_EMAILS (sem Remover) e os da
// tabela em ordem alfabética com estado de login; não mostra atividades.
func TestAdmin_Listar(t *testing.T) {
	a := novoAppAdmin(t, []string{"Dono@Exemplo.com"}, []string{"dono@exemplo.com", "velho@exemplo.com"})
	ctx := context.Background()

	// Zelia (não entrou) e Bia (entrou em 18/12, último login 02/01 em SP).
	zelia, err := a.store.AdicionarEmailAutorizado(ctx, "zelia@exemplo.com", a.dono.Email)
	if err != nil {
		t.Fatal(err)
	}
	bia, err := a.store.AdicionarEmailAutorizado(ctx, "bia@exemplo.com", a.dono.Email)
	if err != nil {
		t.Fatal(err)
	}
	// Simula 1º login em 18/12 e 2º em 02/01 (01h UTC de 03/01 = 22h de 02/01 SP).
	instante := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	stLogin := store.Novo(a.db).ComRelogio(func() time.Time { return instante })
	uBia, err := stLogin.RegistrarLogin(ctx, "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	instante = time.Date(2027, 1, 3, 1, 0, 0, 0, time.UTC)
	if _, err := stLogin.RegistrarLogin(ctx, "bia@exemplo.com", "Bia"); err != nil {
		t.Fatal(err)
	}
	// Atividade secreta da Bia nunca pode aparecer no /admin (RF-15).
	a.criar(uBia, "Atividade Secreta da Bia")

	corpo := esperarStatus(t, a.req("GET", "/admin", nil, opcoes{usuario: &a.dono}), http.StatusOK)
	contem(t, corpo,
		"Administração", "Quem pode entrar", `href="/conta"`,
		"dono@exemplo.com", "Administrador",
		"velho@exemplo.com", "Da variável", "ALLOWED_EMAILS",
		"bia@exemplo.com", "Entrou em 18/12 · último login 02/01",
		"zelia@exemplo.com", "Ainda não entrou",
		"Adicionado por dono@exemplo.com em 15/12/2026",
		`href="/admin/emails/`+itoa(bia.ID)+`/remover"`, `aria-label="Remover bia@exemplo.com"`,
		`href="/admin/emails/`+itoa(zelia.ID)+`/remover"`, `aria-label="Remover zelia@exemplo.com"`,
		`hx-target="#folha-conteudo"`, `<dialog id="folha"`,
	)
	naoContem(t, corpo,
		"Atividade Secreta da Bia",
		"Remover dono@exemplo.com",
		"Remover velho@exemplo.com",
		"autofocus",
	)
	// Admin listado também em ALLOWED_EMAILS aparece só uma vez (como Admin).
	if n := strings.Count(corpo, "dono@exemplo.com"); n != 1+3 {
		// 1 vez na própria linha de admin + 3 vezes em "Adicionado por dono@exemplo.com" (comum, bia, zelia)
		t.Errorf("dono@exemplo.com apareceu %d vezes (esperava 4: 1 linha + 3 adicionado_por)", n)
	}
	// Ordem: admin → legado → tabela em ordem alfabética (bia → comum → zelia).
	iAdmin := strings.Index(corpo, ">dono@exemplo.com<")
	iLegado := strings.Index(corpo, ">velho@exemplo.com<")
	iBia := strings.Index(corpo, ">bia@exemplo.com<")
	iComum := strings.Index(corpo, ">comum@exemplo.com<")
	iZelia := strings.Index(corpo, ">zelia@exemplo.com<")
	if iAdmin < 0 || iAdmin >= iLegado || iLegado >= iBia || iBia >= iComum || iComum >= iZelia {
		t.Errorf("ordem inesperada: admin=%d legado=%d bia=%d comum=%d zelia=%d", iAdmin, iLegado, iBia, iComum, iZelia)
	}
}

// POST /admin normaliza maiúsculas/espaços; com htmx limpa o campo e troca só
// a lista; sem JS devolve 303.
func TestAdmin_Adicionar(t *testing.T) {
	t.Run("htmx", func(t *testing.T) {
		a := novoAppAdmin(t, []string{"dono@exemplo.com"}, nil)
		res := a.req("POST", "/admin", url.Values{"email": {"  Bia@Gmail.COM  "}}, opcoes{usuario: &a.dono, htmx: true})
		corpo := esperarStatus(t, res, http.StatusOK)
		contem(t, corpo,
			`id="form-admin-email"`, `value=""`, "autofocus",
			`id="lista-emails"`, `hx-swap-oob="outerHTML"`,
			"bia@gmail.com", "Ainda não entrou",
			`hx-swap-oob="beforeend:#avisos"`, "bia@gmail.com pode entrar.",
		)
		naoContem(t, corpo, "<!doctype html>", "Bia@Gmail.COM", `tabindex="-1"`)
	})

	t.Run("sem JS", func(t *testing.T) {
		a := novoAppAdmin(t, []string{"dono@exemplo.com"}, nil)
		res := a.req("POST", "/admin", url.Values{"email": {"  Caio@Gmail.COM "}}, opcoes{usuario: &a.dono})
		esperarRedirect(t, res, false, "/admin?aviso=email-adicionado")

		corpo := esperarStatus(t, a.req("GET", "/admin?aviso=email-adicionado", nil, opcoes{usuario: &a.dono}), http.StatusOK)
		contem(t, corpo, "E-mail adicionado.", "caio@gmail.com", "Ainda não entrou")
		naoContem(t, corpo, "autofocus")
	})
}

// POST /admin com e-mail vazio, inválido, repetido (tabela, admin ou legado)
// ou no limite de 500 responde 422 com erro no campo, com e sem htmx.
func TestAdmin_AdicionarErros422(t *testing.T) {
	casos := []struct {
		nome            string
		entrada         string
		erro            string
		encher          bool
		contemExtras    []string
		naoContemExtras []string
	}{
		{nome: "vazio", entrada: "", erro: "Informe um e-mail."},
		{nome: "só espaços", entrada: "   ", erro: "Informe um e-mail."},
		{nome: "formato inválido", entrada: "nao-e-email", erro: "Informe um e-mail válido."},
		{nome: "domínio sem ponto", entrada: "ana@localhost", erro: "Informe um e-mail válido."},
		{
			nome:            "HTML escapado no valor devolvido",
			entrada:         `"><script>alert(1)</script>@exemplo.com`,
			erro:            "Informe um e-mail válido.",
			contemExtras:    []string{"&lt;script&gt;alert(1)&lt;/script&gt;@exemplo.com"},
			naoContemExtras: []string{"<script>alert(1)</script>", `value="">`},
		},
		{nome: "repetido na tabela (outras maiúsculas)", entrada: " COMUM@EXEMPLO.COM ", erro: "Esse e-mail já está na lista."},
		{nome: "repetido de ADMIN_EMAILS", entrada: "dono@exemplo.com", erro: "Esse e-mail já está na lista."},
		{nome: "repetido de ALLOWED_EMAILS", entrada: "LEGADO@exemplo.com", erro: "Esse e-mail já está na lista."},
		{nome: "limite de 500", entrada: "quingentesimo1@exemplo.com", erro: "A lista chegou ao limite de 500 e-mails.", encher: true},
	}

	for _, c := range casos {
		for _, htmx := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/htmx=%v", c.nome, htmx), func(t *testing.T) {
				a := novoAppAdmin(t, []string{"dono@exemplo.com"}, []string{"legado@exemplo.com"})
				if c.encher {
					// Já existe 1 (comum@exemplo.com); insere mais 499 = 500.
					if _, err := a.db.ExecContext(context.Background(), `
						INSERT INTO emails_autorizados (email, adicionado_por, criado_em)
						WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 499)
						SELECT 'pessoa' || i || '@exemplo.com', 'dono@exemplo.com', 0 FROM n`); err != nil {
						t.Fatal(err)
					}
				}
				res := a.req("POST", "/admin", url.Values{"email": {c.entrada}}, opcoes{usuario: &a.dono, htmx: htmx})
				corpo := esperarStatus(t, res, http.StatusUnprocessableEntity)
				contem(t, corpo, c.erro, `aria-invalid="true"`, `aria-describedby="admin-email-erro"`, `id="admin-email-erro"`, "autofocus")
				if len(c.contemExtras) > 0 {
					contem(t, corpo, c.contemExtras...)
				}
				if len(c.naoContemExtras) > 0 {
					naoContem(t, corpo, c.naoContemExtras...)
				}
				if htmx {
					naoContem(t, corpo, "<!doctype html>", `id="lista-emails"`)
				} else {
					contem(t, corpo, "<!doctype html>", `id="lista-emails"`)
				}
			})
		}
	}
}

// GET /admin/emails/{id}/remover devolve a confirmação: página sem JS (sem
// barra inferior) e fragmento da folha com htmx.
func TestAdmin_ConfirmarRemover(t *testing.T) {
	a := novoAppAdmin(t, []string{"dono@exemplo.com"}, nil)
	bia, err := a.store.AdicionarEmailAutorizado(context.Background(), "bia@exemplo.com", a.dono.Email)
	if err != nil {
		t.Fatal(err)
	}
	caminho := "/admin/emails/" + itoa(bia.ID) + "/remover"

	// Sem JS (ou aberta em nova aba): página inteira, sem barra inferior, Cancelar → /admin, sem hx-post.
	corpo := esperarStatus(t, a.req("GET", caminho, nil, opcoes{usuario: &a.dono}), http.StatusOK)
	contem(t, corpo, "<!doctype html>", "Remover e-mail", "Remover “bia@exemplo.com”?",
		"bia@exemplo.com perde o acesso em até 1 minuto; os dados não são apagados.",
		`href="/admin"`, `action="`+caminho+`"`, `method="post"`, "Remover acesso", "botao-perigo")
	naoContem(t, corpo, "barra-inferior", "data-fechar-folha", "hx-post", "hx-swap", "hx-sync", "hx-disabled-elt", "hx-confirm", "confirm(")

	// Com htmx: só o fragmento da folha.
	corpo = esperarStatus(t, a.req("GET", caminho, nil, opcoes{usuario: &a.dono, htmx: true}), http.StatusOK)
	contem(t, corpo, `id="folha-titulo"`, `id="folha-descricao"`,
		"Remover “bia@exemplo.com”?",
		"bia@exemplo.com perde o acesso em até 1 minuto; os dados não são apagados.",
		"data-fechar-folha", "autofocus",
		`hx-post="`+caminho+`"`, `hx-swap="none"`, `hx-sync="this:drop"`, `hx-disabled-elt="find button"`,
		`aria-describedby="folha-descricao"`, "Remover acesso")
	naoContem(t, corpo, "<!doctype html>", "<dialog", "hx-confirm", "confirm(")

	// ID inexistente ou inválido → 404.
	esperarStatus(t, a.req("GET", "/admin/emails/999999/remover", nil, opcoes{usuario: &a.dono}), http.StatusNotFound)
	esperarStatus(t, a.req("GET", "/admin/emails/abc/remover", nil, opcoes{usuario: &a.dono, htmx: true}), http.StatusNotFound)
}

// POST /admin/emails/{id}/remover tira da lista sem apagar o usuário nem suas
// atividades (RN-27); com htmx fecha a folha e troca só a lista; sem JS, 303.
func TestAdmin_Remover(t *testing.T) {
	for _, htmx := range []bool{false, true} {
		t.Run(map[bool]string{false: "sem JS", true: "htmx"}[htmx], func(t *testing.T) {
			a := novoAppAdmin(t, []string{"dono@exemplo.com"}, nil)
			ctx := context.Background()
			at := a.criar(a.comum, "Leitura do Comum")
			lista, err := a.store.ListarEmailsAutorizados(ctx)
			if err != nil || len(lista) != 1 {
				t.Fatalf("lista = %+v (%v)", lista, err)
			}
			caminho := "/admin/emails/" + itoa(lista[0].ID) + "/remover"

			res := a.req("POST", caminho, url.Values{}, opcoes{usuario: &a.dono, htmx: htmx})
			if htmx {
				corpo := esperarStatus(t, res, http.StatusOK)
				if trig := res.Header.Get("HX-Trigger"); trig != "fechar-folha" {
					t.Errorf("HX-Trigger = %q, quero fechar-folha", trig)
				}
				contem(t, corpo, `id="lista-emails"`, `hx-swap-oob="outerHTML"`, `id="admin-lista-titulo"`, `tabindex="-1"`, "autofocus", `hx-swap-oob="beforeend:#avisos"`, "E-mail removido.")
				naoContem(t, corpo, "<!doctype html>", "comum@exemplo.com")
			} else {
				esperarRedirect(t, res, false, "/admin?aviso=email-removido")
				corpo := esperarStatus(t, a.req("GET", "/admin?aviso=email-removido", nil, opcoes{usuario: &a.dono}), http.StatusOK)
				contem(t, corpo, "E-mail removido.")
				naoContem(t, corpo, "comum@exemplo.com", "autofocus")
			}

			// Usuário e atividades continuam intactos (RN-27).
			if _, err := a.store.ObterAtividade(ctx, a.comum.ID, at.ID); err != nil {
				t.Errorf("atividade deveria continuar após remover e-mail: %v", err)
			}
			// Remover de novo → 404.
			esperarStatus(t, a.req("POST", caminho, url.Values{}, opcoes{usuario: &a.dono, htmx: htmx}), http.StatusNotFound)
			esperarStatus(t, a.req("POST", "/admin/emails/0/remover", url.Values{}, opcoes{usuario: &a.dono, htmx: htmx}), http.StatusNotFound)
		})
	}
}

// Adicionar e remover invalidam o cache de acesso desta instância na hora
// (RN-25), sem esperar os 60 s.
func TestAdmin_InvalidacaoImediataDoCache(t *testing.T) {
	a := novoAppAdmin(t, []string{"dono@exemplo.com"}, nil)
	ctx := context.Background()
	bia, err := a.store.SalvarUsuario(ctx, "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}

	// Bia tenta entrar: popula o cache sem ela → 303 nao-permitido.
	res := a.req("GET", "/", nil, opcoes{usuario: &bia})
	esperarRedirect(t, res, false, "/entrar?erro=nao-permitido")

	// Admin adiciona Bia: cache invalidado na hora → Bia entra sem avançar o relógio.
	esperarStatus(t, a.req("POST", "/admin", url.Values{"email": {"bia@exemplo.com"}}, opcoes{usuario: &a.dono, htmx: true}), http.StatusOK)
	esperarStatus(t, a.req("GET", "/", nil, opcoes{usuario: &bia}), http.StatusOK)

	// Admin remove Bia: cache invalidado na hora → Bia perde o acesso imediatamente.
	lista, err := a.store.ListarEmailsAutorizados(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var idBia int64
	for _, e := range lista {
		if e.Email == "bia@exemplo.com" {
			idBia = e.ID
		}
	}
	if idBia == 0 {
		t.Fatal("bia não encontrada na lista")
	}
	esperarStatus(t, a.req("POST", "/admin/emails/"+itoa(idBia)+"/remover", url.Values{}, opcoes{usuario: &a.dono, htmx: true}), http.StatusOK)
	res = a.req("GET", "/", nil, opcoes{usuario: &bia})
	esperarRedirect(t, res, false, "/entrar?erro=nao-permitido")
}

// CSRF: POST cross-site para /admin e /admin/emails/{id}/remover dá 403 e não
// altera nada.
func TestAdmin_CrossSite403(t *testing.T) {
	a := novoAppAdmin(t, []string{"dono@exemplo.com"}, nil)
	lista, err := a.store.ListarEmailsAutorizados(context.Background())
	if err != nil || len(lista) != 1 {
		t.Fatalf("lista = %+v (%v)", lista, err)
	}
	cabec := map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://malicioso.exemplo"}

	esperarStatus(t, a.req("POST", "/admin", url.Values{"email": {"evil@exemplo.com"}}, opcoes{usuario: &a.dono, cabec: cabec}), http.StatusForbidden)
	esperarStatus(t, a.req("POST", "/admin/emails/"+itoa(lista[0].ID)+"/remover", url.Values{}, opcoes{usuario: &a.dono, cabec: cabec}), http.StatusForbidden)

	depois, err := a.store.ListarEmailsAutorizados(context.Background())
	if err != nil || len(depois) != 1 || depois[0].Email != "comum@exemplo.com" {
		t.Errorf("lista mudou após CSRF: %+v (%v)", depois, err)
	}
}

// Nenhum e-mail aparece nos logs do servidor (privacidade).
func TestAdmin_NenhumEmailEmLog(t *testing.T) {
	a := novoAppAdmin(t, []string{"dono@exemplo.com"}, []string{"legado@exemplo.com"})
	esperarStatus(t, a.req("GET", "/admin", nil, opcoes{usuario: &a.dono}), http.StatusOK)
	esperarStatus(t, a.req("POST", "/admin", url.Values{"email": {"sigilo@exemplo.com"}}, opcoes{usuario: &a.dono, htmx: true}), http.StatusOK)
	esperarStatus(t, a.req("POST", "/admin", url.Values{"email": {"sigilo@exemplo.com"}}, opcoes{usuario: &a.dono, htmx: true}), http.StatusUnprocessableEntity)
	esperarStatus(t, a.req("POST", "/admin", url.Values{"email": {"errado@semponto"}}, opcoes{usuario: &a.dono, htmx: true}), http.StatusUnprocessableEntity)
	esperarStatus(t, a.req("GET", "/admin", nil, opcoes{usuario: &a.comum}), http.StatusNotFound)

	lista, err := a.store.ListarEmailsAutorizados(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range lista {
		if e.Email == "sigilo@exemplo.com" {
			esperarStatus(t, a.req("POST", "/admin/emails/"+itoa(e.ID)+"/remover", url.Values{}, opcoes{usuario: &a.dono, htmx: true}), http.StatusOK)
		}
	}

	saida := a.logs.String()
	for _, segredo := range []string{"dono@exemplo.com", "legado@exemplo.com", "comum@exemplo.com", "sigilo@exemplo.com", "errado@semponto"} {
		if strings.Contains(saida, segredo) {
			t.Errorf("e-mail %q vazou no log:\n%s", segredo, saida)
		}
	}
}
