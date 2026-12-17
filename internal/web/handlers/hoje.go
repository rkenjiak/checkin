package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"checkin/internal/domain"
	"checkin/internal/web/views"
)

// avisoRegistrado é o prefixo do ?aviso= de um check-in sem JS fora de hoje:
// "registrado-AAAA-MM-DD". A mensagem é montada da data validada, nunca do
// texto da URL.
const avisoRegistrado = "registrado-"

// Hoje: GET / — aba Hoje (RF-07). Duas consultas (atividades ativas e os
// registros da janela), sem N+1 (RNF-04); seções e resumo em Go puro.
func (h *Handlers) Hoje(w http.ResponseWriter, r *http.Request) {
	hoje := h.hoje()
	v, err := h.montarHoje(r.Context(), usuario(r).ID, hoje)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	p := h.paginaComAviso(r, "Hoje")
	if msg := mensagemRegistrado(r.URL.Query().Get("aviso"), hoje); msg != "" {
		p.Aviso = views.OpAviso{Tipo: views.AvisoSucesso, Mensagem: msg}
	}
	h.render(w, r, http.StatusOK, views.PaginaHoje(p, v, hoje))
}

// montarHoje lê o necessário para a Hoje do dia e monta as seções.
func (h *Handlers) montarHoje(ctx context.Context, usuarioID int64, dia domain.Data) (domain.Hoje, error) {
	atividades, err := h.store.ListarAtividades(ctx, usuarioID)
	if err != nil {
		return domain.Hoje{}, err
	}
	registros, err := h.store.ListarCheckinsDesde(ctx, usuarioID, domain.InicioJanelaHoje(dia))
	if err != nil {
		return domain.Hoje{}, err
	}
	return domain.MontarHoje(atividades, registros, dia), nil
}

// mensagemRegistrado traduz ?aviso=registrado-AAAA-MM-DD em "Registrado em
// 15/12 (ontem)". Data inválida ou futura: nenhum aviso.
func mensagemRegistrado(aviso string, hoje domain.Data) string {
	s, ok := strings.CutPrefix(aviso, avisoRegistrado)
	if !ok {
		return ""
	}
	d, err := domain.ValidarDataCheckin(s, hoje)
	if err != nil || d == hoje {
		return ""
	}
	return views.MensagemRegistrado(d, hoje)
}

// Checkin: POST /atividades/{id}/checkin (RF-08). Campos: acao, data (a
// data exibida) e, conforme a ação, feito ou valor:
//   - definir, feito=1|0 (Sim/não; o estado desejado: idempotente);
//   - somar/subtrair, valor (Contagem e Quantidade; piso 0, teto
//     99.999.999 centésimos).
//
// Data futura, arquivada ou dados inválidos → 422; outro usuário → 404.
// Com htmx: o card (Sim/não) ou o corpo do card (Contagem e Quantidade) +
// resumo e aviso por OOB. Sem JS: 303 para a Hoje (ou para voltar), com o
// aviso quando data ≠ hoje.
func (h *Handlers) Checkin(w http.ResponseWriter, r *http.Request) {
	hoje := h.hoje() // uma vez por requisição (RN-01, E2)
	a, ok := h.obterAtividade(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm() // erro de parse = campos vazios, que a validação recusa
	f := r.PostForm
	data, err := domain.ValidarDataCheckin(f.Get("data"), hoje)
	if err != nil {
		h.checkinInvalido(w, r, err)
		return
	}
	if a.Arquivada() {
		h.checkinInvalido(w, r, domain.ErrCheckinArquivada)
		return
	}

	u := usuario(r)
	acao := f.Get("acao")
	switch {
	case acao == views.AcaoDefinir && a.Tipo == domain.TipoSimNao:
		valor, err := domain.LerFeito(f.Get("feito"))
		if err != nil {
			h.checkinInvalido(w, r, err)
			return
		}
		_, err = h.store.DefinirCheckin(r.Context(), u.ID, a.ID, data, valor)
		if !h.gravou(w, r, err) {
			return
		}
	case (acao == views.AcaoSomar || acao == views.AcaoSubtrair) && a.Tipo != domain.TipoSimNao:
		valor, err := domain.LerValorCheckin(a.Tipo, f.Get("valor"))
		if err != nil {
			h.valorInvalido(w, r, a.ID, data, hoje, err)
			return
		}
		if acao == views.AcaoSomar {
			_, err = h.store.SomarCheckin(r.Context(), u.ID, a.ID, data, valor)
		} else {
			_, err = h.store.SubtrairCheckin(r.Context(), u.ID, a.ID, data, valor)
		}
		if !h.gravou(w, r, err) {
			return
		}
	default:
		h.checkinInvalido(w, r, domain.ErrCheckinAcao)
		return
	}

	if !ehHTMX(r) {
		destino := destinoVoltar(f.Get("voltar"))
		if data != hoje {
			destino = comAviso(destino, avisoRegistrado+data.String())
		}
		http.Redirect(w, r, destino, http.StatusSeeOther) //nolint:gosec // destinoVoltar só aceita caminho local
		return
	}
	// O card é recalculado no dia exibido: fica na mesma seção e no mesmo lugar.
	v, err := h.montarHoje(r.Context(), u.ID, data)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	var aviso views.OpAviso
	if data != hoje {
		aviso = views.OpAviso{Tipo: views.AvisoSucesso, Mensagem: views.MensagemRegistrado(data, hoje)}
	}
	h.render(w, r, http.StatusOK, views.RespostaCheckin(v, hoje, a.ID, aviso))
}

// gravou trata o erro de um comando de check-in; false = já respondeu.
func (h *Handlers) gravou(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, domain.ErrAtividadeArquivada): // arquivada entre a leitura e o comando
		h.checkinInvalido(w, r, domain.ErrCheckinArquivada)
	default:
		h.tratarErro(w, r, err)
	}
	return false
}

// valorInvalido responde 422 a um valor de somar/subtrair inválido, com a
// mensagem onde ele foi digitado: na folha (com htmx, troca o conteúdo da
// folha; sem JS, a página da folha) ou no campo do card (com htmx, troca só
// esse formulário). Um valor que não veio de um campo (chip forjado) vira o
// aviso de erro, como os outros 422.
func (h *Handlers) valorInvalido(w http.ResponseWriter, r *http.Request, id int64, data, hoje domain.Data, err error) {
	ev, ok := domain.ComoErrosValidacao(err)
	if !ok {
		h.checkinInvalido(w, r, err)
		return
	}
	origem := r.PostForm.Get("origem")
	if ehHTMX(r) && origem != views.OrigemFolha && origem != views.OrigemCard {
		h.checkinInvalido(w, r, err)
		return
	}
	v, errHoje := h.montarHoje(r.Context(), usuario(r).ID, data)
	if errHoje != nil {
		h.erroInterno(w, r, errHoje)
		return
	}
	op := views.OpValor{Digitado: r.PostForm.Get("valor"), Erro: ev[domain.CampoValorCheckin]}
	switch {
	case !ehHTMX(r):
		h.render(w, r, statusInvalido, views.PaginaRegistrar(h.pagina(r, "Registrar"), v, hoje, id, op))
	case origem == views.OrigemFolha:
		w.Header().Set("HX-Retarget", "#"+views.IDFolhaConteudo)
		w.Header().Set("HX-Reswap", "innerHTML")
		h.render(w, r, statusInvalido, views.FolhaRegistrar(v, hoje, id, op))
	default:
		w.Header().Set("HX-Retarget", "#"+views.IDFormValor(id))
		w.Header().Set("HX-Reswap", "outerHTML")
		h.render(w, r, statusInvalido, views.RespostaCampoValor(v, hoje, id, op))
	}
}

// Registrar: GET /atividades/{id}/registrar?data=AAAA-MM-DD — a folha [⋯]
// de Contagem e Quantidade (docs/UX.md §3.3): com htmx, só o conteúdo do
// <dialog>; sem JS, a mesma folha como página. Sim/não não tem folha (404);
// data inválida ou futura e arquivada → 422 (com htmx, a folha não abre e o
// aviso de erro chega por OOB).
func (h *Handlers) Registrar(w http.ResponseWriter, r *http.Request) {
	hoje := h.hoje()
	a, ok := h.obterAtividade(w, r)
	if !ok {
		return
	}
	if a.Tipo == domain.TipoSimNao {
		h.naoEncontrado(w, r)
		return
	}
	data := hoje
	if s := r.URL.Query().Get("data"); s != "" {
		d, err := domain.ValidarDataCheckin(s, hoje)
		if err != nil {
			h.checkinInvalido(w, r, err)
			return
		}
		data = d
	}
	if a.Arquivada() {
		h.checkinInvalido(w, r, domain.ErrCheckinArquivada)
		return
	}
	v, err := h.montarHoje(r.Context(), usuario(r).ID, data)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	if ehHTMX(r) {
		h.render(w, r, http.StatusOK, views.FolhaRegistrar(v, hoje, a.ID, views.OpValor{}))
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaRegistrar(h.pagina(r, "Registrar"), v, hoje, a.ID, views.OpValor{}))
}

// checkinInvalido responde 422 com a mensagem do erro. Com htmx, nada é
// trocado (HX-Reswap: none) e a mensagem chega por OOB: no #folha-erro se o
// pedido veio de dentro da folha (origem=folha; o resto da página fica atrás
// do <dialog>), senão no aviso de erro. Sem JS, a página de erro.
func (h *Handlers) checkinInvalido(w http.ResponseWriter, r *http.Request, err error) {
	msg := err.Error()
	if ehHTMX(r) {
		w.Header().Set("HX-Reswap", "none")
		if r.PostForm.Get("origem") == views.OrigemFolha {
			h.render(w, r, statusInvalido, views.ErroFolhaOOB(msg))
			return
		}
		h.render(w, r, statusInvalido, views.AvisoOOB(views.OpAviso{Tipo: views.AvisoErro, Mensagem: msg}))
		return
	}
	h.paginaErro(w, r, statusInvalido, msg)
}

// destinoVoltar é para onde o check-in sem JS volta: o caminho local pedido
// em voltar (ex.: a página da atividade) ou a Hoje. Nunca outro site.
func destinoVoltar(voltar string) string {
	u, err := url.Parse(voltar)
	if voltar == "" || err != nil || u.Scheme != "" || u.Host != "" || u.User != nil ||
		!strings.HasPrefix(u.Path, "/") || strings.HasPrefix(voltar, "//") || strings.HasPrefix(u.Path, "//") || strings.Contains(voltar, `\`) {
		return views.URLHoje
	}
	return u.RequestURI()
}
