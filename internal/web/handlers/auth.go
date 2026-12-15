package handlers

import (
	"net/http"

	"checkin/internal/auth"
	"checkin/internal/web/views"
)

// Entrar: GET /entrar — página de login.
func (h *Handlers) Entrar(w http.ResponseWriter, r *http.Request) {
	if h.semAuth {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if _, err := h.sessoes.Usuario(r); err == nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	var msg string
	switch r.URL.Query().Get("erro") {
	case auth.ErroLoginNaoPermitido:
		msg = "Esta conta não tem acesso ao CheckIn."
	case auth.ErroLoginFalhou:
		msg = "Não foi possível entrar com o Google. Tente de novo."
	}
	h.render(w, r, http.StatusOK, views.PaginaEntrar(h.pagina(r, "Entrar"), msg))
}

// Sair: POST /sair — encerra a sessão.
func (h *Handlers) Sair(w http.ResponseWriter, r *http.Request) {
	h.sessoes.Encerrar(w)
	http.Redirect(w, r, auth.CaminhoLogin, http.StatusSeeOther)
}
