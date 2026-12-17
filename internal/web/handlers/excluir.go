package handlers

import (
	"net/http"

	"checkin/internal/web/views"
)

// ConfirmarExclusao: GET /atividades/{id}/excluir[?voltar=arquivadas] — a
// confirmação com o que se perde (RF-06, docs/UX.md §3.8). Com htmx, o
// fragmento da folha; sem JS, a página. De outro usuário: 404.
func (h *Handlers) ConfirmarExclusao(w http.ResponseWriter, r *http.Request) {
	a, ok := h.obterAtividade(w, r)
	if !ok {
		return
	}
	dias, err := h.store.ContarDiasComRegistro(r.Context(), usuario(r).ID, a.ID)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	c := views.ConfirmarExclusao{Atividade: a, Dias: dias}
	if r.URL.Query().Get("voltar") == views.VoltarArquivadas {
		c.Voltar = views.VoltarArquivadas
	}
	if ehHTMX(r) {
		h.render(w, r, http.StatusOK, views.FolhaExclusao(c))
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaExclusao(h.pagina(r, "Excluir "+a.Nome), c))
}

// ExcluirAtividade: POST /atividades/{id}/excluir — apaga a atividade e, em
// cascata, os registros e as metas anteriores; volta para Atividades com o
// aviso "Atividade excluída.". De outro usuário (ou já excluída): 404.
func (h *Handlers) ExcluirAtividade(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		h.naoEncontrado(w, r)
		return
	}
	if err := h.store.ExcluirAtividade(r.Context(), usuario(r).ID, id); err != nil {
		h.tratarErro(w, r, err)
		return
	}
	redirecionar(w, r, comAviso(views.URLAtividades, avisoExcluida))
}
