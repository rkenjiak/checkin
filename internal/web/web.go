// Package web monta o roteador (net/http, padrões do Go 1.22+) e a cadeia de
// middlewares.
package web

import (
	"log/slog"
	"net/http"
	"time"

	"checkin/internal/app"
	"checkin/internal/auth"
	"checkin/internal/domain"
	"checkin/internal/mcp"
	"checkin/internal/store"
	"checkin/internal/web/handlers"
	mw "checkin/internal/web/middleware"
	"checkin/internal/web/views"
	"checkin/static"
)

// Deps são as dependências do servidor web.
type Deps struct {
	Store   *store.Store
	Sessoes *auth.Sessoes
	Google  *auth.Google // nil = login com Google desligado
	// Acesso confere a cada requisição se o e-mail da sessão ainda pode
	// entrar (RN-23, RN-25). Obrigatório fora do modo sem autenticação.
	Acesso *auth.Acesso
	// Tokens verifica as chaves de conexão dos assistentes de IA (MCP).
	// nil = criado aqui sobre o Store, conferindo o acesso com Acesso (ou,
	// no modo sem autenticação, liberando só o usuário local).
	Tokens *auth.Tokens
	// UsuarioLocal != nil liga o modo sem autenticação (todas as requisições
	// usam esse usuário). Só é permitido em dev ou com ALLOW_NO_AUTH=true.
	UsuarioLocal *domain.Usuario
	HTTPS        bool
	// BaseURL é a origem pública (endereço do /mcp mostrado ao criar uma
	// chave); vazia = deduzida da requisição.
	BaseURL string
	Log     *slog.Logger
	Versao  string
	Commit  string
	Agora   func() time.Time // relógio; nil = time.Now
}

// Handler devolve o http.Handler completo do app.
func Handler(d Deps) http.Handler {
	tokens := d.Tokens
	if tokens == nil {
		tokens = novosTokens(d)
	}
	// Uma instância dos casos de uso para a web e o MCP: o mesmo relógio e
	// as mesmas regras dos dois lados.
	svc := app.Novo(d.Store, d.Agora)
	h := handlers.Novo(handlers.Deps{
		Store: d.Store, App: svc, Sessoes: d.Sessoes, Acesso: d.Acesso, Tokens: tokens, SemAuth: d.UsuarioLocal != nil,
		HTTPS: d.HTTPS, BaseURL: d.BaseURL,
		Log: d.Log, Versao: d.Versao, Commit: d.Commit, Agora: d.Agora,
	})
	protegido := mw.RequerUsuario(d.Sessoes, d.Acesso, d.UsuarioLocal, d.Log)
	p := func(f http.HandlerFunc) http.Handler { return protegido(f) }
	admin := func(f http.HandlerFunc) http.Handler {
		return protegido(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, ok := auth.UsuarioDe(r.Context())
			if !ok || !u.Admin {
				h.NaoEncontrado(w, r)
				return
			}
			f(w, r)
		}))
	}

	mux := http.NewServeMux()

	// Públicas
	mux.HandleFunc("GET /health", h.Health)
	mux.Handle("GET /static/", static.Handler())
	mux.Handle("GET "+static.CaminhoManifest, static.ManifestHandler())
	mux.Handle("GET "+static.CaminhoServiceWorker, static.ServiceWorkerHandler(d.Versao))
	mux.HandleFunc("GET "+static.CaminhoOffline, h.Offline)
	mux.Handle("GET /apple-touch-icon.png", static.AppleTouchIconHandler())
	mux.Handle("GET /apple-touch-icon-precomposed.png", static.AppleTouchIconHandler())
	mux.HandleFunc("GET "+auth.CaminhoLogin, h.Entrar)
	mux.HandleFunc("POST /sair", h.Sair)
	if d.Google != nil {
		mux.HandleFunc("GET "+auth.CaminhoGoogle, d.Google.Entrar)
		mux.HandleFunc("GET "+auth.CaminhoCallback, d.Google.Callback)
	}

	// Servidor MCP (docs/MCP.md): fora de RequerUsuario (nunca 303 nem cookie
	// de sessão, nem no modo sem autenticação), sempre com chave de conexão.
	// Todos os métodos vão ao handler, que responde 405 com Allow: POST.
	mux.Handle(mcp.Caminho, mcp.Novo(mcp.Deps{App: svc, Tokens: tokens, Log: d.Log, Versao: d.Versao, Agora: d.Agora}))

	// Protegidas
	mux.Handle("GET /{$}", p(h.Hoje))
	mux.Handle("GET /conta", p(h.Conta))
	mux.Handle("POST "+views.URLDados, p(h.BaixarDados))
	mux.Handle("GET /novidades", p(h.Novidades))
	mux.Handle("GET /atividades", p(h.ListarAtividades))
	mux.Handle("GET /atividades/nova", p(h.NovaAtividade))
	mux.Handle("POST /atividades/nova", p(h.CriarAtividade))
	mux.Handle("GET /atividades/arquivadas", p(h.ListarArquivadas))
	mux.Handle("GET "+views.URLResumo, p(h.ResumoSemana))
	mux.Handle("GET /atividades/{id}", p(h.VerAtividade))
	mux.Handle("GET /atividades/{id}/semanas", p(h.VerSemanas))
	mux.Handle("GET /atividades/{id}/editar", p(h.EditarAtividade))
	mux.Handle("POST /atividades/{id}/editar", p(h.AtualizarAtividade))
	mux.Handle("POST /atividades/{id}/arquivar", p(h.ArquivarAtividade))
	mux.Handle("POST /atividades/{id}/desarquivar", p(h.DesarquivarAtividade))
	mux.Handle("GET /atividades/{id}/excluir", p(h.ConfirmarExclusao))
	mux.Handle("POST /atividades/{id}/excluir", p(h.ExcluirAtividade))
	mux.Handle("POST /atividades/{id}/checkin", p(h.Checkin))
	mux.Handle("GET /atividades/{id}/registrar", p(h.Registrar))
	mux.Handle("GET /atividades/{id}/dias/{data}", p(h.EditorDia))
	mux.Handle("POST /atividades/{id}/dias/{data}", p(h.SalvarDia))
	mux.Handle("GET /conta/assistentes", p(h.Assistentes))
	mux.Handle("POST /conta/assistentes", p(h.CriarChave))
	mux.Handle("GET /conta/assistentes/{id}/desconectar", p(h.ConfirmarDesconectar))
	mux.Handle("POST /conta/assistentes/{id}/desconectar", p(h.Desconectar))

	// Administração (só admin; não admin recebe 404 em qualquer método, sem
	// vazar 405/Allow sobre a existência das rotas)
	mux.Handle("/admin", admin(metodosAdmin(h.Admin, h.AdicionarEmailAutorizado)))
	mux.Handle("/admin/emails/{id}/remover", admin(metodosAdmin(h.ConfirmarRemoverEmail, h.RemoverEmailAutorizado)))

	mux.HandleFunc("/", h.NaoEncontrado)

	return mw.Encadear(mux,
		mw.Recuperar(d.Log),
		mw.Log(d.Log),
		mw.CabecalhosSeguranca(d.HTTPS),
		mw.CSRF(d.Log),
	)
}

// novosTokens monta o verificador de chaves quando Deps não traz um: confere
// o acesso com a allow list (RN-30) ou, no modo sem autenticação, libera só
// o usuário local (RN-31: a chave continua obrigatória no /mcp).
func novosTokens(d Deps) *auth.Tokens {
	// Mesma precedência de mw.RequerUsuario: o usuário local vence.
	var acesso auth.ConferenciaAcesso
	switch {
	case d.UsuarioLocal != nil:
		acesso = auth.AcessoLocal(d.UsuarioLocal.Email)
	case d.Acesso != nil:
		acesso = d.Acesso
	default:
		panic("web.Handler: sem usuário local, o controle de acesso é obrigatório")
	}
	t := auth.NovosTokens(d.Store, acesso)
	if d.Agora != nil {
		t.ComRelogio(d.Agora)
	}
	return t
}

func metodosAdmin(get, post http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			get(w, r)
		case http.MethodPost:
			post(w, r)
		default:
			w.Header().Set("Allow", "GET, HEAD, POST")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		}
	}
}
