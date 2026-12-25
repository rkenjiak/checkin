package handlers

import (
	"net/http"

	"checkin/internal/domain"
	"checkin/internal/web/views"
)

// ResumoSemana: GET /atividades/resumo?semana=AAAA-MM-DD — o resumo da
// semana (#144) que contém o dia dado (qualquer dia; sem semana, a atual).
// Dia inválido, futuro ou antes de 2000 → 404. Uma consulta (RNF-04).
func (h *Handlers) ResumoSemana(w http.ResponseWriter, r *http.Request) {
	hoje := h.hoje()
	seg := domain.InicioSemana(hoje)
	if q := r.URL.Query(); q.Has("semana") {
		s, err := domain.ParseSemana(q.Get("semana"), hoje)
		if err != nil {
			h.naoEncontrado(w, r)
			return
		}
		seg = s
	}
	res, err := h.app.ResumirSemana(r.Context(), usuario(r).ID, seg, hoje)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaResumo(h.pagina(r, "Resumo da semana"), views.OpResumo{Resumo: res, Hoje: hoje}))
}
