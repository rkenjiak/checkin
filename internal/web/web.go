// Package web monta o roteador (net/http, padrões do Go 1.22+) e a cadeia de
// middlewares.
package web

import (
	"log/slog"
	"net/http"
	"time"

	"checkin/internal/auth"
	"checkin/internal/domain"
	"checkin/internal/store"
	"checkin/internal/web/handlers"
	mw "checkin/internal/web/middleware"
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
	// UsuarioLocal != nil liga o modo sem autenticação (todas as requisições
	// usam esse usuário). Só é permitido em dev ou com ALLOW_NO_AUTH=true.
	UsuarioLocal *domain.Usuario
	HTTPS        bool
	Log          *slog.Logger
	Versao       string
	Commit       string
	Agora        func() time.Time // relógio; nil = time.Now
}

// Handler devolve o http.Handler completo do app.
func Handler(d Deps) http.Handler {
	h := handlers.Novo(handlers.Deps{
		Store: d.Store, Sessoes: d.Sessoes, Acesso: d.Acesso, SemAuth: d.UsuarioLocal != nil,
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
	mux.Handle("GET /apple-touch-icon.png", static.AppleTouchIconHandler())
	mux.Handle("GET /apple-touch-icon-precomposed.png", static.AppleTouchIconHandler())
	mux.HandleFunc("GET "+auth.CaminhoLogin, h.Entrar)
	mux.HandleFunc("POST /sair", h.Sair)
	if d.Google != nil {
		mux.HandleFunc("GET "+auth.CaminhoGoogle, d.Google.Entrar)
		mux.HandleFunc("GET "+auth.CaminhoCallback, d.Google.Callback)
	}

	// Protegidas
	mux.Handle("GET /{$}", p(h.Hoje))
	mux.Handle("GET /conta", p(h.Conta))
	mux.Handle("GET /novidades", p(h.Novidades))
	mux.Handle("GET /atividades", p(h.ListarAtividades))
	mux.Handle("GET /atividades/nova", p(h.NovaAtividade))
	mux.Handle("POST /atividades/nova", p(h.CriarAtividade))
	mux.Handle("GET /atividades/arquivadas", p(h.ListarArquivadas))
	mux.Handle("GET /atividades/{id}", p(h.VerAtividade))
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
