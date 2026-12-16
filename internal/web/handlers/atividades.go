package handlers

import (
	"net/http"

	"github.com/a-h/templ"

	"checkin/internal/domain"
	"checkin/internal/web/views"
)

// statusInvalido é usado quando o formulário tem erros de validação. O htmx
// está configurado (views.htmxConfig) para trocar o conteúdo nesse status.
const statusInvalido = http.StatusUnprocessableEntity

func entradaDoForm(r *http.Request) domain.EntradaAtividade {
	return domain.EntradaAtividade{
		Nome:       r.PostFormValue("nome"),
		Descricao:  r.PostFormValue("descricao"),
		Frequencia: r.PostFormValue("frequencia"),
		Meta:       r.PostFormValue("meta"),
	}
}

func formComErros(id int64, e domain.EntradaAtividade, erros domain.ErrosValidacao) views.FormAtividade {
	return views.FormAtividade{
		ID: id, Nome: e.Nome, Descricao: e.Descricao,
		Frequencia: e.Frequencia, Meta: e.Meta, Erros: erros,
	}
}

// ListarAtividades: GET /atividades
func (h *Handlers) ListarAtividades(w http.ResponseWriter, r *http.Request) {
	u := usuario(r)
	atividades, err := h.store.ListarAtividades(r.Context(), u.ID)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaAtividades(h.pagina(r, "Atividades"), views.FormVazio(), atividades))
}

// CriarAtividade: POST /atividades
func (h *Handlers) CriarAtividade(w http.ResponseWriter, r *http.Request) {
	u := usuario(r)
	entrada := entradaDoForm(r)

	dados, erros := domain.ValidarAtividade(entrada)
	if erros == nil {
		_, err := h.store.CriarAtividade(r.Context(), u.ID, dados)
		if ev, ok := domain.ComoErrosValidacao(err); ok {
			erros = ev
		} else if err != nil {
			h.erroInterno(w, r, err)
			return
		}
	}

	if erros != nil {
		form := formComErros(0, entrada, erros)
		if ehHTMX(r) {
			h.render(w, r, statusInvalido, views.FormNovaAtividade(form))
			return
		}
		atividades, err := h.store.ListarAtividades(r.Context(), u.ID)
		if err != nil {
			h.erroInterno(w, r, err)
			return
		}
		h.render(w, r, statusInvalido, views.PaginaAtividades(h.pagina(r, "Atividades"), form, atividades))
		return
	}

	if !ehHTMX(r) {
		http.Redirect(w, r, "/atividades", http.StatusSeeOther)
		return
	}
	// Formulário limpo no lugar do antigo + lista atualizada fora da área alvo (OOB).
	atividades, err := h.store.ListarAtividades(r.Context(), u.ID)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, templ.Join(
		views.FormNovaAtividade(views.FormVazio()),
		views.ListaAtividades(atividades, true),
	))
}

// LinhaAtividade: GET /atividades/{id} — fragmento da linha (usado no "Cancelar").
func (h *Handlers) LinhaAtividade(w http.ResponseWriter, r *http.Request) {
	if !ehHTMX(r) {
		http.Redirect(w, r, "/atividades", http.StatusSeeOther)
		return
	}
	id, ok := idDoCaminho(r)
	if !ok {
		h.naoEncontrado(w, r)
		return
	}
	a, err := h.store.ObterAtividade(r.Context(), usuario(r).ID, id)
	if err != nil {
		h.tratarErro(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, views.LinhaAtividade(a))
}

// EditarAtividade: GET /atividades/{id}/editar — formulário inline (htmx) ou página.
func (h *Handlers) EditarAtividade(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		h.naoEncontrado(w, r)
		return
	}
	a, err := h.store.ObterAtividade(r.Context(), usuario(r).ID, id)
	if err != nil {
		h.tratarErro(w, r, err)
		return
	}
	form := views.FormDeAtividade(a)
	if ehHTMX(r) {
		h.render(w, r, http.StatusOK, views.LinhaEdicao(form))
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaEditarAtividade(h.pagina(r, "Editar "+a.Nome), form))
}

// AtualizarAtividade: POST /atividades/{id}
func (h *Handlers) AtualizarAtividade(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		h.naoEncontrado(w, r)
		return
	}
	u := usuario(r)
	entrada := entradaDoForm(r)

	dados, erros := domain.ValidarAtividade(entrada)
	var atualizada domain.Atividade
	if erros == nil {
		var err error
		atualizada, err = h.store.AtualizarAtividade(r.Context(), u.ID, id, dados)
		if ev, ok := domain.ComoErrosValidacao(err); ok {
			erros = ev
		} else if err != nil {
			h.tratarErro(w, r, err)
			return
		}
	}

	if erros != nil {
		form := formComErros(id, entrada, erros)
		if ehHTMX(r) {
			h.render(w, r, statusInvalido, views.LinhaEdicao(form))
			return
		}
		h.render(w, r, statusInvalido, views.PaginaEditarAtividade(h.pagina(r, "Editar atividade"), form))
		return
	}

	if ehHTMX(r) {
		h.render(w, r, http.StatusOK, views.LinhaAtividade(atualizada))
		return
	}
	http.Redirect(w, r, "/atividades", http.StatusSeeOther)
}

// ExcluirAtividade: POST /atividades/{id}/excluir
func (h *Handlers) ExcluirAtividade(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		h.naoEncontrado(w, r)
		return
	}
	u := usuario(r)
	if err := h.store.ExcluirAtividade(r.Context(), u.ID, id); err != nil {
		h.tratarErro(w, r, err)
		return
	}
	if !ehHTMX(r) {
		http.Redirect(w, r, "/atividades", http.StatusSeeOther)
		return
	}
	// Resposta vazia remove a linha (hx-target="closest li"). Se a lista
	// ficou vazia, enviamos a lista inteira via OOB para mostrar o estado vazio.
	atividades, err := h.store.ListarAtividades(r.Context(), u.ID)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	if len(atividades) > 0 {
		w.WriteHeader(http.StatusOK)
		return
	}
	h.render(w, r, http.StatusOK, views.ListaAtividades(nil, true))
}
