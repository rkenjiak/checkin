package handlers

import (
	"net/http"
	"slices"

	"checkin/internal/domain"
	"checkin/internal/web/views"
)

// Admin: GET /admin — lista admins (ADMIN_EMAILS), e-mails legados
// (ALLOWED_EMAILS) e e-mails da tabela emails_autorizados (RF-15).
func (h *Handlers) Admin(w http.ResponseWriter, r *http.Request) {
	dados, err := h.dadosAdmin(r, views.FormAdminEmail{})
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaAdmin(h.paginaComAviso(r, "Administração"), dados))
}

// AdicionarEmailAutorizado: POST /admin — valida, normaliza e grava na allow
// list; invalida o cache de acesso desta instância (RN-25). Inválido, repetido
// ou limite de 500: 422 no campo. Com htmx, limpa o campo e troca só a lista;
// sem JS, 303.
func (h *Handlers) AdicionarEmailAutorizado(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	bruto := r.PostForm.Get("email")

	email, erros := domain.ValidarEmailAutorizado(bruto)
	if erros == nil {
		if h.jaEstaNoAmbiente(r, email) {
			erros = domain.ErrosValidacao{"email": domain.ErrEmailJaAutorizado.Mensagem}
		} else {
			_, err := h.store.AdicionarEmailAutorizado(r.Context(), email, usuario(r).Email)
			if ev, ok := domain.ComoErrosValidacao(err); ok {
				erros = ev
			} else if err != nil {
				h.erroInterno(w, r, err)
				return
			} else {
				h.invalidarAcesso()
			}
		}
	}
	if erros != nil {
		form := views.FormAdminEmail{Email: bruto, Erro: erros["email"]}
		if ehHTMX(r) {
			h.render(w, r, statusInvalido, views.FormularioAdminEmail(form))
			return
		}
		dados, err := h.dadosAdmin(r, form)
		if err != nil {
			h.erroInterno(w, r, err)
			return
		}
		h.render(w, r, statusInvalido, views.PaginaAdmin(h.pagina(r, "Administração"), dados))
		return
	}
	if !ehHTMX(r) {
		http.Redirect(w, r, comAviso(views.URLAdmin, avisoEmailAdicionado), http.StatusSeeOther)
		return
	}
	dados, err := h.dadosAdmin(r, views.FormAdminEmail{})
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	aviso := views.OpAviso{Tipo: views.AvisoSucesso, Mensagem: email + " pode entrar."}
	h.render(w, r, http.StatusOK, views.RespostaAdminAdicionar(dados, aviso))
}

// ConfirmarRemoverEmail: GET /admin/emails/{id}/remover — confirmação de
// remover (RF-15, docs/UX.md §3.9.1). Com htmx, fragmento da folha; sem JS,
// página inteira.
func (h *Handlers) ConfirmarRemoverEmail(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		h.naoEncontrado(w, r)
		return
	}
	e, err := h.store.ObterEmailAutorizado(r.Context(), id)
	if err != nil {
		h.tratarErro(w, r, err)
		return
	}
	if ehHTMX(r) {
		h.render(w, r, http.StatusOK, views.FolhaRemoverEmail(e))
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaRemoverEmail(h.pagina(r, "Remover e-mail"), e))
}

// RemoverEmailAutorizado: POST /admin/emails/{id}/remover — tira o e-mail da
// allow list (sem apagar o usuário nem seus dados, RN-27) e invalida o cache
// desta instância (RN-25). Com htmx, fecha a folha e troca só a lista; sem JS,
// 303.
func (h *Handlers) RemoverEmailAutorizado(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		h.naoEncontrado(w, r)
		return
	}
	if err := h.store.RemoverEmailAutorizado(r.Context(), id); err != nil {
		h.tratarErro(w, r, err)
		return
	}
	h.invalidarAcesso()
	if !ehHTMX(r) {
		http.Redirect(w, r, comAviso(views.URLAdmin, avisoEmailRemovido), http.StatusSeeOther)
		return
	}
	dados, err := h.dadosAdmin(r, views.FormAdminEmail{})
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	w.Header().Set("HX-Trigger", views.EventoFecharFolha)
	h.render(w, r, http.StatusOK, views.RespostaAdminLista(dados, views.OpAviso{
		Tipo:     views.AvisoSucesso,
		Mensagem: "E-mail removido.",
	}))
}

// invalidarAcesso descarta o cache da allow list e o das chaves de conexão
// (o trigger apaga as chaves de quem sai da lista: uma chave em cache não pode
// voltar a valer se o e-mail for readicionado logo depois).
func (h *Handlers) invalidarAcesso() {
	if h.acesso != nil {
		h.acesso.Invalidar()
	}
	if h.tokens != nil {
		h.tokens.Invalidar()
	}
}

func (h *Handlers) dadosAdmin(r *http.Request, form views.FormAdminEmail) (views.DadosAdmin, error) {
	autorizados, err := h.store.ListarEmailsAutorizados(r.Context())
	if err != nil {
		return views.DadosAdmin{}, err
	}
	admins, legado := h.listasAmbiente(r)
	return views.DadosAdmin{
		Admins:      admins,
		Legado:      legado,
		Autorizados: autorizados,
		Form:        form,
		SemAuth:     h.semAuth && (h.acesso == nil || len(h.acesso.Admins()) == 0),
	}, nil
}

func (h *Handlers) jaEstaNoAmbiente(r *http.Request, email string) bool {
	admins, legado := h.listasAmbiente(r)
	return domain.PodeEntrar(email, admins, nil, legado)
}

func (h *Handlers) listasAmbiente(r *http.Request) (admins, legado []string) {
	if h.acesso != nil {
		admins = h.acesso.Admins()
		legado = h.acesso.Legado()
	}
	if h.semAuth {
		if u := usuario(r); !domain.EhAdmin(u.Email, admins) {
			admins = append(admins, domain.NormalizarEmail(u.Email))
		}
	}
	admins = ordenarEmailsUnicos(admins, nil)
	legado = ordenarEmailsUnicos(legado, admins)
	return admins, legado
}

// ordenarEmailsUnicos devolve os e-mails normalizados, sem vazios, sem
// repetidos e sem os itens de excluir, em ordem alfabética.
func ordenarEmailsUnicos(lista, excluir []string) []string {
	vistos := make(map[string]bool, len(lista)+len(excluir))
	for _, e := range excluir {
		if n := domain.NormalizarEmail(e); n != "" {
			vistos[n] = true
		}
	}
	var res []string
	for _, e := range lista {
		n := domain.NormalizarEmail(e)
		if n == "" || vistos[n] {
			continue
		}
		vistos[n] = true
		res = append(res, n)
	}
	slices.Sort(res)
	return res
}
