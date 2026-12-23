// Package handlers tem os handlers HTTP. Cada um segue o mesmo roteiro:
// parse → valida (domain) → caso de uso (app) ou store → renderiza (views).
// Requisições htmx recebem só o fragmento; as demais, a página inteira ou um
// redirect 303 (progressive enhancement).
package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"checkin"
	"checkin/internal/app"
	"checkin/internal/auth"
	"checkin/internal/domain"
	"checkin/internal/store"
	"checkin/internal/web/views"
)

// Handlers reúne as dependências dos handlers.
type Handlers struct {
	store   *store.Store
	app     *app.Servico // casos de uso de Hoje, check-in, correção e histórico
	sessoes *auth.Sessoes
	acesso  *auth.Acesso
	tokens  *auth.Tokens
	agora   func() time.Time // relógio (criação e validade das chaves)
	semAuth bool
	https   bool
	baseURL string
	log     *slog.Logger
	versao  string
	commit  string
}

// Deps são as dependências para criar os handlers.
type Deps struct {
	Store *store.Store
	// App são os casos de uso, compartilhados com o MCP; nil = criado
	// aqui sobre o Store, com o relógio Agora.
	App     *app.Servico
	Sessoes *auth.Sessoes
	Acesso  *auth.Acesso
	// Tokens gera, verifica e desconecta as chaves de conexão (MCP).
	Tokens  *auth.Tokens
	SemAuth bool
	// HTTPS liga Secure no cookie flash da chave nova.
	HTTPS bool
	// BaseURL é a origem pública do app (endereço do /mcp mostrado ao criar
	// uma chave); vazia = deduzida da requisição.
	BaseURL string
	Log     *slog.Logger
	Versao  string
	Commit  string
	// Agora é o relógio (nil = time.Now); os testes injetam um fixo.
	Agora func() time.Time
}

// Novo cria os handlers.
func Novo(d Deps) *Handlers {
	agora := d.Agora
	if agora == nil {
		agora = time.Now
	}
	svc := d.App
	if svc == nil {
		svc = app.Novo(d.Store, agora)
	}
	return &Handlers{
		store: d.Store, app: svc,
		sessoes: d.Sessoes, acesso: d.Acesso, tokens: d.Tokens, semAuth: d.SemAuth,
		https: d.HTTPS, baseURL: strings.TrimRight(d.BaseURL, "/"),
		log: d.Log, versao: d.Versao, commit: d.Commit, agora: agora,
	}
}

// hoje é a data de São Paulo no momento da requisição (RN-01), pelo relógio
// dos casos de uso. Cada handler chama uma vez e passa adiante: o domínio
// não lê o relógio.
func (h *Handlers) hoje() domain.Data { return h.app.Hoje() }

// ehHTMX informa se a requisição veio do htmx (e espera só um fragmento).
func ehHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

// usuario devolve o usuário autenticado. Só é chamado em rotas protegidas
// pelo middleware RequerUsuario, então a ausência é bug de roteamento.
func usuario(r *http.Request) domain.Usuario {
	u, ok := auth.UsuarioDe(r.Context())
	if !ok {
		panic("handlers: rota protegida sem usuário no contexto")
	}
	return u
}

// avisos são as mensagens que um redirect pode pedir com ?aviso=<chave>
// (docs/UX.md §5.1): só chaves conhecidas, nunca texto vindo da URL.
var avisos = map[string]views.OpAviso{
	avisoMetaNova:        {Tipo: views.AvisoSucesso, Mensagem: "A nova meta vale a partir de hoje."},
	avisoExcluida:        {Tipo: views.AvisoSucesso, Mensagem: "Atividade excluída."},
	avisoEmailAdicionado: {Tipo: views.AvisoSucesso, Mensagem: "E-mail adicionado."},
	avisoEmailRemovido:   {Tipo: views.AvisoSucesso, Mensagem: "E-mail removido."},
	avisoDesconectada:    {Tipo: views.AvisoSucesso, Mensagem: "Conexão desconectada."},
}

const (
	avisoMetaNova        = "meta-nova"
	avisoExcluida        = "excluida"
	avisoEmailAdicionado = "email-adicionado"
	avisoEmailRemovido   = "email-removido"
	avisoDesconectada    = "desconectada"
)

// comAviso acrescenta aviso=<chave> à query do destino de um redirect.
func comAviso(destino, chave string) string {
	u, err := url.Parse(destino)
	if err != nil {
		return destino
	}
	q := u.Query()
	q.Set("aviso", chave) // substitui um aviso anterior em vez de duplicar
	u.RawQuery = q.Encode()
	return u.String()
}

// paginaComAviso é a pagina com o aviso pedido por ?aviso=. Só para as
// páginas de destino de um redirect que deu certo: erros e /entrar nunca
// mostram o aviso.
func (h *Handlers) paginaComAviso(r *http.Request, titulo string) views.Pagina {
	p := h.pagina(r, titulo)
	p.Aviso = avisos[r.URL.Query().Get("aviso")]
	return p
}

func (h *Handlers) pagina(r *http.Request, titulo string) views.Pagina {
	p := views.Pagina{Titulo: titulo, PodeSair: !h.semAuth, Aba: abaDoCaminho(r.URL.Path)}
	if u, ok := auth.UsuarioDe(r.Context()); ok {
		p.Usuario = &u
	}
	return p
}

// abaDoCaminho é a aba da navegação a que o caminho pertence (aria-current).
func abaDoCaminho(caminho string) views.Aba {
	switch {
	case caminho == views.URLHoje:
		return views.AbaHoje
	case caminho == views.URLAtividades || strings.HasPrefix(caminho, views.URLAtividades+"/"):
		return views.AbaAtividades
	case caminho == views.URLConta || strings.HasPrefix(caminho, views.URLConta+"/") || caminho == views.URLNovidades ||
		caminho == views.URLAdmin || strings.HasPrefix(caminho, views.URLAdmin+"/"):
		return views.AbaConta
	}
	return views.AbaNenhuma
}

// render renderiza num buffer antes de escrever, para que um erro no meio do
// template vire um 500 limpo em vez de uma página cortada.
func (h *Handlers) render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	var buf bytes.Buffer
	if err := c.Render(r.Context(), &buf); err != nil {
		h.erroInterno(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Add("Vary", "HX-Request")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

func (h *Handlers) erroInterno(w http.ResponseWriter, r *http.Request, err error) {
	h.log.ErrorContext(r.Context(), "erro interno", "erro", err, "caminho", r.URL.Path)
	h.paginaErro(w, r, http.StatusInternalServerError, "Algo deu errado. Tente de novo em instantes.")
}

func (h *Handlers) naoEncontrado(w http.ResponseWriter, r *http.Request) {
	h.paginaErro(w, r, http.StatusNotFound, "Página não encontrada.")
}

func (h *Handlers) paginaErro(w http.ResponseWriter, r *http.Request, status int, msg string) {
	h.paginaErroCom(w, r, status, msg, views.URLHoje, "Voltar ao início")
}

// paginaErroCom é a paginaErro com outro caminho de volta.
func (h *Handlers) paginaErroCom(w http.ResponseWriter, r *http.Request, status int, msg, destino, rotulo string) {
	if ehHTMX(r) {
		// O htmx não troca o conteúdo em erros; o app.js mostra um aviso.
		http.Error(w, msg, status)
		return
	}
	p := h.pagina(r, "Erro")
	p.Aba = views.AbaNenhuma // erro não é nenhuma das abas
	var buf bytes.Buffer
	if err := views.PaginaErroCom(p, status, msg, destino, rotulo).Render(r.Context(), &buf); err != nil {
		http.Error(w, msg, status)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// tratarErro decide a resposta para erros vindos do store.
func (h *Handlers) tratarErro(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrNaoEncontrado) {
		h.naoEncontrado(w, r)
		return
	}
	h.erroInterno(w, r, err)
}

func idDoCaminho(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// NaoEncontrado é o handler de fallback do roteador.
func (h *Handlers) NaoEncontrado(w http.ResponseWriter, r *http.Request) {
	h.naoEncontrado(w, r)
}

// Offline: GET /offline — a página que o service worker guarda e mostra
// quando a navegação falha sem rede (docs/UX.md §3.11). Pública e sem dados
// do usuário: nem a sessão é lida, para nada pessoal entrar no cache.
func (h *Handlers) Offline(w http.ResponseWriter, r *http.Request) {
	p := views.Pagina{Titulo: "Sem internet", Offline: true}
	w.Header().Set("Cache-Control", "no-cache")
	h.render(w, r, http.StatusOK, views.PaginaOffline(p))
}

// Conta: GET /conta — aba Conta: quem está logado, versão (a mesma do
// /health), Novidades, como instalar e [Sair].
func (h *Handlers) Conta(w http.ResponseWriter, r *http.Request) {
	o := views.OpConta{Versao: h.versao, Commit: h.commit}
	h.render(w, r, http.StatusOK, views.PaginaConta(h.pagina(r, "Conta"), o))
}

// novidades é o CHANGELOG já interpretado: o arquivo vem embutido, não muda
// durante a execução.
var novidades = views.LerChangelog(checkin.Changelog)

// Novidades: GET /novidades — o CHANGELOG (link "Novidades" da Conta).
func (h *Handlers) Novidades(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusOK, views.PaginaNovidades(h.pagina(r, "Novidades"), novidades))
}

// Health responde JSON com o estado do app e do banco (para Docker/Fly/monitoramento).
func (h *Handlers) Health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	status, banco := http.StatusOK, "ok"
	if err := h.store.Ping(ctx); err != nil {
		h.log.ErrorContext(ctx, "health: banco indisponível", "erro", err)
		status, banco = http.StatusServiceUnavailable, "erro"
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status": http.StatusText(status),
		"banco":  banco,
		"versao": h.versao,
		"commit": h.commit,
	})
}
