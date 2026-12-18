package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"checkin/internal/auth"
	"checkin/internal/domain"
	"checkin/internal/web/views"
)

// Chaves de conexão para assistentes de IA (RF-16, docs/UX.md §3.9.2).

// cookieChaveNova leva a chave recém-criada do POST para o GET seguinte
// (PRG com exibição única): HttpOnly, SameSite=Strict, Path restrito à
// página, 60 s e apagado na primeira leitura. O valor é "<usuario_id>.<chave>":
// outra conta que entre no mesmo navegador dentro do minuto não a vê.
const (
	cookieChaveNova     = "checkin_chave_nova"
	validadeCookieChave = 60 // segundos
	enderecoMCP         = "/mcp"
	cacheNoStore        = "no-store"
)

// Assistentes: GET /conta/assistentes — lista as chaves (sem o segredo), o
// formulário de criar e, só logo depois de criar, a chave nova. Sempre
// Cache-Control: no-store: a página pode conter a chave.
func (h *Handlers) Assistentes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", cacheNoStore)
	u := usuario(r)
	chaveNova := h.lerChaveNova(w, r, u.ID)
	dados, err := h.dadosAssistentes(r, views.FormChave{})
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	dados.ChaveNova = chaveNova
	p := h.paginaComAviso(r, "Assistentes de IA")
	h.render(w, r, http.StatusOK, views.PaginaAssistentes(p, dados))
}

// CriarChave: POST /conta/assistentes — valida, gera a chave e grava só o
// hash; a chave vai num cookie flash e a resposta é 303 para o GET, que a
// mostra uma única vez (recarregar não reexibe nem cria outra). Inválido ou
// no limite de 5 ativas: 422 com a página e o erro no formulário.
func (h *Handlers) CriarChave(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", cacheNoStore)
	_ = r.ParseForm()
	form := views.FormChave{
		Nome:     r.PostForm.Get("nome"),
		Escopo:   r.PostForm.Get("escopo"),
		Validade: r.PostForm.Get("validade"),
	}
	nova, erros := domain.ValidarNovaChave(form.Nome, form.Escopo, form.Validade)
	if erros == nil {
		chave, _, err := h.tokens.Criar(r.Context(), usuario(r).ID, nova)
		if ev, ok := domain.ComoErrosValidacao(err); ok {
			erros = ev
		} else if err != nil {
			h.erroInterno(w, r, err)
			return
		} else {
			h.gravarChaveNova(w, usuario(r).ID, chave)
			http.Redirect(w, r, views.URLAssistentes, http.StatusSeeOther)
			return
		}
	}
	form.Erros = erros
	dados, err := h.dadosAssistentes(r, form)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	h.render(w, r, statusInvalido, views.PaginaAssistentes(h.pagina(r, "Assistentes de IA"), dados))
}

// ConfirmarDesconectar: GET /conta/assistentes/{id}/desconectar — com htmx,
// fragmento da folha; sem JS, página inteira. Chave de outro usuário: 404.
func (h *Handlers) ConfirmarDesconectar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		h.naoEncontrado(w, r)
		return
	}
	c, err := h.store.ObterChave(r.Context(), usuario(r).ID, id)
	if err != nil {
		h.tratarErro(w, r, err)
		return
	}
	if ehHTMX(r) {
		h.render(w, r, http.StatusOK, views.FolhaDesconectar(c))
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaDesconectar(h.pagina(r, "Desconectar"), c))
}

// Desconectar: POST /conta/assistentes/{id}/desconectar — apaga a chave e a
// tira do cache desta instância na hora (demais em até 60 s). Com htmx, fecha
// a folha e troca a lista; sem JS, 303. Chave de outro usuário: 404.
func (h *Handlers) Desconectar(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		h.naoEncontrado(w, r)
		return
	}
	u := usuario(r)
	// Só o htmx precisa da lista anterior (saber se estava no limite); 404
	// também não custa a consulta extra ao Turso.
	if !ehHTMX(r) {
		if err := h.tokens.Revogar(r.Context(), u.ID, id); err != nil {
			h.tratarErro(w, r, err)
			return
		}
		http.Redirect(w, r, comAviso(views.URLAssistentes, avisoDesconectada), http.StatusSeeOther)
		return
	}
	antes, err := h.store.ListarChaves(r.Context(), u.ID)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	if err := h.tokens.Revogar(r.Context(), u.ID, id); err != nil {
		h.tratarErro(w, r, err)
		return
	}
	dados, err := h.dadosAssistentes(r, views.FormChave{})
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	// O formulário só muda se a página estava no limite de 5 ativas: assim
	// um nome que a pessoa digitava não se perde.
	estavaNoLimite := domain.ContarAtivas(antes, dados.Agora) >= domain.MaxChavesAtivas
	w.Header().Set("HX-Trigger", views.EventoFecharFolha)
	h.render(w, r, http.StatusOK, views.RespostaDesconectar(dados, estavaNoLimite, views.OpAviso{
		Tipo:     views.AvisoSucesso,
		Mensagem: "Conexão desconectada.",
	}))
}

func (h *Handlers) dadosAssistentes(r *http.Request, form views.FormChave) (views.DadosAssistentes, error) {
	chaves, err := h.store.ListarChaves(r.Context(), usuario(r).ID)
	if err != nil {
		return views.DadosAssistentes{}, err
	}
	return views.DadosAssistentes{
		Chaves:      chaves,
		Agora:       h.agora(),
		Form:        form,
		EnderecoMCP: h.urlPublica(r) + enderecoMCP,
	}, nil
}

// urlPublica é BASE_URL ou, sem ela (testes), a origem da requisição.
func (h *Handlers) urlPublica(r *http.Request) string {
	if h.baseURL != "" {
		return h.baseURL
	}
	esquema := "http"
	if h.https || r.TLS != nil {
		esquema = "https"
	}
	return esquema + "://" + r.Host
}

func (h *Handlers) cookieChave(valor string, maxAge int) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // G124: Secure segue o HTTPS do app, como a sessão (sem ele, http://IP em dev não guardaria a chave)
		Name:     cookieChaveNova,
		Value:    valor,
		Path:     views.URLAssistentes,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.https,
		SameSite: http.SameSiteStrictMode,
	}
}

func (h *Handlers) gravarChaveNova(w http.ResponseWriter, usuarioID int64, chave string) {
	http.SetCookie(w, h.cookieChave(strconv.FormatInt(usuarioID, 10)+"."+chave, validadeCookieChave))
}

// lerChaveNova devolve a chave do cookie flash, se for deste usuário e tiver
// o formato de uma chave, e apaga o cookie em qualquer caso. HEAD (prefetch,
// proxy) não consome o cookie: a chave seria apagada sem nunca ser exibida.
func (h *Handlers) lerChaveNova(w http.ResponseWriter, r *http.Request, usuarioID int64) string {
	if r.Method == http.MethodHead {
		return ""
	}
	c, err := r.Cookie(cookieChaveNova)
	if errors.Is(err, http.ErrNoCookie) {
		return ""
	}
	http.SetCookie(w, h.cookieChave("", -1))
	if err != nil {
		return ""
	}
	dono, chave, ok := strings.Cut(c.Value, ".")
	if !ok || dono != strconv.FormatInt(usuarioID, 10) || !auth.PareceChave(chave) {
		return ""
	}
	return chave
}
