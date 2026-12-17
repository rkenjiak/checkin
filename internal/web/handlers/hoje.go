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

// Checkin: POST /atividades/{id}/checkin (RF-08). Campos: acao=definir,
// feito=1|0 (o estado desejado: idempotente) e data (a data exibida).
// Data futura, arquivada ou dados inválidos → 422; outro usuário → 404.
// Com htmx: o card novo + resumo e aviso por OOB. Sem JS: 303 para a Hoje
// (ou para voltar), com o aviso quando data ≠ hoje.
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
	if f.Get("acao") != views.AcaoDefinir || a.Tipo != domain.TipoSimNao {
		// Somar e subtrair (Contagem e Quantidade) entram com a CI-15.
		h.checkinInvalido(w, r, domain.ErrCheckinAcao)
		return
	}
	valor, err := domain.LerFeito(f.Get("feito"))
	if err != nil {
		h.checkinInvalido(w, r, err)
		return
	}

	u := usuario(r)
	if _, err := h.store.DefinirCheckin(r.Context(), u.ID, a.ID, data, valor); err != nil {
		if errors.Is(err, domain.ErrAtividadeArquivada) { // arquivada entre a leitura e o INSERT
			h.checkinInvalido(w, r, domain.ErrCheckinArquivada)
			return
		}
		h.tratarErro(w, r, err)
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

// checkinInvalido responde 422 com a mensagem do erro. Com htmx, o card fica
// como está (HX-Reswap: none) e o aviso de erro chega por OOB; sem JS, a
// página de erro.
func (h *Handlers) checkinInvalido(w http.ResponseWriter, r *http.Request, err error) {
	msg := err.Error()
	if ehHTMX(r) {
		w.Header().Set("HX-Reswap", "none")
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
