package handlers

import (
	"net/http"

	"checkin/internal/auth"
	"checkin/internal/web/views"
)

// mensagensEntrar são as mensagens de /entrar?erro=<chave> (docs/UX.md §3.10):
// só chaves conhecidas, nunca texto vindo da URL.
var mensagensEntrar = map[string]views.OpEntrar{
	auth.ErroLoginNaoPermitido: {Erro: "Esta conta não tem acesso ao CheckIn. Peça a quem administra para liberar.", OutraConta: true},
	auth.ErroLoginFalhou:       {Erro: "Não deu para entrar. Tente de novo."},
	auth.ErroSessaoExpirada:    {Info: "Sua sessão expirou. Entre de novo."},
}

// Entrar: GET /entrar — página de login. ?volta= (só caminho local) é para
// onde ir depois de entrar; ?erro= escolhe a mensagem.
func (h *Handlers) Entrar(w http.ResponseWriter, r *http.Request) {
	volta := auth.VoltaSegura(r.URL.Query().Get(auth.ParamVolta))
	if volta == "" {
		volta = "/"
	}
	if h.semAuth {
		http.Redirect(w, r, volta, http.StatusSeeOther) //nolint:gosec // G710: volta passou por auth.VoltaSegura (só caminho local)
		return
	}
	if _, err := h.sessoes.Usuario(r); err == nil {
		http.Redirect(w, r, volta, http.StatusSeeOther) //nolint:gosec // G710: volta passou por auth.VoltaSegura (só caminho local)
		return
	}
	op := mensagensEntrar[r.URL.Query().Get("erro")]
	op.HrefGoogle = auth.URLGoogle(volta)
	h.render(w, r, http.StatusOK, views.PaginaEntrar(h.pagina(r, "Entrar"), op))
}

// Sair: POST /sair — encerra a sessão.
func (h *Handlers) Sair(w http.ResponseWriter, r *http.Request) {
	h.sessoes.Encerrar(w)
	// Sair não deixa páginas do usuário no cache HTTP (nem no bfcache) do
	// navegador. O cache do service worker só tem assets e a /offline.
	w.Header().Set("Clear-Site-Data", `"cache"`)
	http.Redirect(w, r, auth.CaminhoLogin, http.StatusSeeOther)
}
