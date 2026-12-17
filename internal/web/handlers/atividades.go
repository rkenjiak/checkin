package handlers

import (
	"net/http"

	"checkin/internal/domain"
	"checkin/internal/web/views"
)

// statusInvalido é usado quando o formulário tem erros de validação. O htmx
// está configurado (views.htmxConfig) para trocar o conteúdo nesse status.
const statusInvalido = http.StatusUnprocessableEntity

// destinoAposCriar é para onde a criação leva: a Hoje (RF-02), que na 0.2.0
// ainda redireciona para /atividades.
const destinoAposCriar = "/"

// entradaDoForm lê o formulário de atividade. A unidade vem do chip escolhido
// (unidade_opcao) ou, com "outra", do campo livre (unidade); outra informa
// qual dos dois, para reexibir o formulário como estava.
func entradaDoForm(r *http.Request) (e domain.EntradaAtividade, outra bool) {
	_ = r.ParseForm() // erro de parse = campos vazios, que a validação recusa
	f := r.PostForm
	unidade, outra := views.LerUnidade(f.Get("unidade_opcao"), f.Get("unidade"))
	return domain.EntradaAtividade{
		Nome:           f.Get("nome"),
		Descricao:      f.Get("descricao"),
		Tipo:           f.Get("tipo"),
		Unidade:        unidade,
		ValoresRapidos: f["valor_rapido"],
		ModoMeta:       f.Get("modo_meta"),
		AlvoDia:        f.Get("alvo_dia"),
		VezesSemana:    f.Get("vezes_semana"),
		DiasSemana:     f["dias"],
	}, outra
}

// redirecionar encerra um POST que deu certo: 303 sem htmx; com htmx,
// HX-Redirect (o XHR seguiria o 303 e trocaria só o formulário).
func redirecionar(w http.ResponseWriter, r *http.Request, destino string) {
	if ehHTMX(r) {
		w.Header().Set("HX-Redirect", destino)
		w.WriteHeader(http.StatusOK)
		return
	}
	http.Redirect(w, r, destino, http.StatusSeeOther)
}

// formInvalido devolve 422: com htmx, só o formulário; sem, a página inteira
// (o autofocus no primeiro campo com erro faz o foco sem JS).
func (h *Handlers) formInvalido(w http.ResponseWriter, r *http.Request, titulo string, form views.FormAtividade) {
	if ehHTMX(r) {
		h.render(w, r, statusInvalido, views.FormularioAtividade(form))
		return
	}
	h.render(w, r, statusInvalido, views.PaginaFormAtividade(h.pagina(r, titulo), form))
}

// obterAtividade lê a atividade do caminho; de outro usuário (ou inexistente)
// já responde 404 e devolve ok=false.
func (h *Handlers) obterAtividade(w http.ResponseWriter, r *http.Request) (domain.Atividade, bool) {
	id, ok := idDoCaminho(r)
	if !ok {
		h.naoEncontrado(w, r)
		return domain.Atividade{}, false
	}
	a, err := h.store.ObterAtividade(r.Context(), usuario(r).ID, id)
	if err != nil {
		h.tratarErro(w, r, err)
		return domain.Atividade{}, false
	}
	return a, true
}

// ListarAtividades: GET /atividades — as ativas, em ordem alfabética.
func (h *Handlers) ListarAtividades(w http.ResponseWriter, r *http.Request) {
	atividades, err := h.store.ListarAtividades(r.Context(), usuario(r).ID)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaAtividades(h.paginaComAviso(r, "Atividades"), atividades))
}

// NovaAtividade: GET /atividades/nova[?modelo=<slug>] — com um modelo
// conhecido, o formulário vem pré-preenchido; slug desconhecido abre vazio.
func (h *Handlers) NovaAtividade(w http.ResponseWriter, r *http.Request) {
	form := formNova(r.URL.Query().Get("modelo"))
	h.render(w, r, http.StatusOK, views.PaginaFormAtividade(h.paginaComAviso(r, "Nova atividade"), form))
}

// CriarAtividade: POST /atividades/nova
func (h *Handlers) CriarAtividade(w http.ResponseWriter, r *http.Request) {
	u := usuario(r)
	entrada, outra := entradaDoForm(r)

	dados, erros := domain.ValidarAtividade(entrada)
	if erros == nil {
		_, err := h.store.CriarAtividade(r.Context(), u.ID, dados, h.hoje())
		if ev, ok := domain.ComoErrosValidacao(err); ok {
			erros = ev
		} else if err != nil {
			h.erroInterno(w, r, err)
			return
		}
	}
	if erros != nil {
		form := views.FormDeEntrada(0, entrada, outra, erros)
		form.Atalhos = atalhosModelos // página inteira (sem htmx) igual à do GET
		h.formInvalido(w, r, "Nova atividade", form)
		return
	}
	redirecionar(w, r, destinoAposCriar)
}

// VerAtividade: GET /atividades/{id} — página da atividade.
func (h *Handlers) VerAtividade(w http.ResponseWriter, r *http.Request) {
	a, ok := h.obterAtividade(w, r)
	if !ok {
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaAtividade(h.paginaComAviso(r, a.Nome), a))
}

// EditarAtividade: GET /atividades/{id}/editar
func (h *Handlers) EditarAtividade(w http.ResponseWriter, r *http.Request) {
	a, ok := h.obterAtividade(w, r)
	if !ok {
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaFormAtividade(h.paginaComAviso(r, "Editar "+a.Nome), views.FormDeAtividade(a)))
}

// AtualizarAtividade: POST /atividades/{id}/editar
func (h *Handlers) AtualizarAtividade(w http.ResponseWriter, r *http.Request) {
	// Lê antes de validar: atividade de outro usuário é 404 mesmo com o
	// formulário inválido.
	a, ok := h.obterAtividade(w, r)
	if !ok {
		return
	}
	entrada, outra := entradaDoForm(r)

	dados, erros := domain.ValidarAtividade(entrada)
	if erros == nil {
		_, err := h.store.AtualizarAtividade(r.Context(), usuario(r).ID, a.ID, dados, h.hoje())
		if ev, ok := domain.ComoErrosValidacao(err); ok {
			erros = ev
		} else if err != nil {
			h.tratarErro(w, r, err)
			return
		}
	}
	if erros != nil {
		form := views.FormDeEntrada(a.ID, entrada, outra, erros)
		form.MetaAtual = a.DescricaoMeta()
		form.ModoSalvo = string(a.ModoMeta)
		h.formInvalido(w, r, "Editar "+a.Nome, form)
		return
	}
	destino := views.URLAtividade(a.ID)
	if dados.Meta() != a.Meta() {
		// RN-13: a meta nova vale a partir de hoje; o passado segue com a da época.
		destino = comAviso(destino, avisoMetaNova)
	}
	redirecionar(w, r, destino)
}
