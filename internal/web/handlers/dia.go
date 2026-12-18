package handlers

import (
	"maps"
	"net/http"
	"net/url"

	"checkin/internal/domain"
	"checkin/internal/web/views"
)

// avisoSequenciaRecuperada é o ?aviso= do 303 do editor de dia sem JS
// quando a correção religou a sequência. A mensagem é montada da sequência
// atual da atividade, nunca de texto da URL.
const avisoSequenciaRecuperada = "sequencia-recuperada"

// diaDoEditor é a atividade e o dia do editor (RF-12): outro usuário,
// data inválida, futura ou antes de 2000-01-01 → 404 (antes da criação é
// aceito, RN-19/E12); arquivada → 422. ok=false: já respondeu.
func (h *Handlers) diaDoEditor(w http.ResponseWriter, r *http.Request, hoje domain.Data) (domain.Atividade, domain.Data, bool) {
	a, ok := h.obterAtividade(w, r)
	if !ok {
		return domain.Atividade{}, domain.Data{}, false
	}
	dia, err := domain.ValidarDataCheckin(r.PathValue("data"), hoje)
	if err != nil {
		h.naoEncontrado(w, r)
		return domain.Atividade{}, domain.Data{}, false
	}
	if a.Arquivada() {
		h.checkinInvalido(w, r, domain.ErrCheckinArquivada)
		return domain.Atividade{}, domain.Data{}, false
	}
	return a, dia, true
}

// historicoDia lê as versões anteriores da meta e todo o histórico de
// registros da atividade (a meta da época do dia e a sequência).
func (h *Handlers) historicoDia(r *http.Request, a domain.Atividade) ([]domain.VersaoMeta, domain.Registros, error) {
	u := usuario(r)
	anteriores, err := h.store.ListarMetasAnteriores(r.Context(), u.ID, a.ID)
	if err != nil {
		return nil, nil, err
	}
	registros, err := h.store.ListarCheckinsAtividade(r.Context(), u.ID, a.ID)
	if err != nil {
		return nil, nil, err
	}
	if registros == nil {
		registros = domain.Registros{}
	}
	return anteriores, registros, nil
}

func opDia(a domain.Atividade, anteriores []domain.VersaoMeta, r domain.Registros, dia, hoje domain.Data) views.OpDia {
	return views.OpDia{
		Atividade: a, Dia: dia, Hoje: hoje,
		Meta:  domain.MetaDoCard(domain.MetaDaEpoca(a, anteriores), dia, hoje),
		Valor: r[dia],
	}
}

// EditorDia: GET /atividades/{id}/dias/{AAAA-MM-DD} — o editor do dia
// (RF-12, docs/UX.md §3.5): com htmx, o conteúdo da folha; sem JS, a mesma
// tela como página (voltar opcional, validado). Três consultas: a
// atividade, as metas anteriores e os registros dela.
func (h *Handlers) EditorDia(w http.ResponseWriter, r *http.Request) {
	hoje := h.hoje()
	a, dia, ok := h.diaDoEditor(w, r, hoje)
	if !ok {
		return
	}
	anteriores, registros, err := h.historicoDia(r, a)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	o := opDia(a, anteriores, registros, dia, hoje)
	if ehHTMX(r) {
		h.render(w, r, http.StatusOK, views.FolhaDia(o))
		return
	}
	o.Voltar = voltarOpcional(r.URL.Query().Get("voltar"))
	h.render(w, r, http.StatusOK, views.PaginaDia(h.pagina(r, a.Nome), o))
}

// SalvarDia: POST /atividades/{id}/dias/{AAAA-MM-DD} — define o total do
// dia com DefinirCheckin (RF-12). Campos: Sim/não, feito=1|0; Contagem e
// Quantidade, total (o "Total do dia") ou acao=zerar. Total inválido → 422
// com o erro no campo (na folha com htmx; a página sem JS). Mesmas regras de
// data e arquivada do GET.
//
// Com htmx, vindo da página da atividade: nada trocado no lugar (a folha
// fecha) e, por OOB, calendário do mês do dia, números, bloco Hoje e o
// aviso "Sequência recuperada" quando a correção religou a sequência (E7).
// De outra página, só HX-Trigger: checkin-gravado. Sem JS: 303 para o voltar
// ou o calendário no mês do dia (com ?aviso= se recuperou). Quatro
// consultas: atividade, metas anteriores, registros e a gravação.
func (h *Handlers) SalvarDia(w http.ResponseWriter, r *http.Request) {
	hoje := h.hoje()
	_ = r.ParseForm() // erro de parse = campos vazios, que a validação recusa
	a, dia, ok := h.diaDoEditor(w, r, hoje)
	if !ok {
		return
	}
	f := r.PostForm
	var total domain.Centesimos
	var err error
	switch {
	case a.Tipo == domain.TipoSimNao:
		total, err = domain.LerFeito(f.Get("feito"))
	case f.Get("acao") == views.AcaoZerar:
		total = 0
	default:
		total, err = domain.LerTotalDia(a.Tipo, f.Get(domain.CampoTotalDia))
	}
	if err != nil {
		if ev, ok := domain.ComoErrosValidacao(err); ok && ev[domain.CampoTotalDia] != "" {
			h.totalInvalido(w, r, a, dia, hoje, ev[domain.CampoTotalDia])
			return
		}
		h.checkinInvalido(w, r, err)
		return
	}

	anteriores, registros, err := h.historicoDia(r, a)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	u := usuario(r)
	total, err = h.store.DefinirCheckin(r.Context(), u.ID, a.ID, dia, total)
	if !h.gravou(w, r, err) {
		return
	}
	metaEm := domain.MetaDaEpoca(a, anteriores)
	antes := domain.AvaliarSequencia(a, metaEm, registros, hoje)
	depois := maps.Clone(registros)
	depois[dia] = total
	hist := domain.MontarHistorico(a, anteriores, depois, domain.InicioMes(dia), hoje)
	recuperada := domain.SequenciaRecuperada(antes, hist.Hoje.Sequencia)

	if !ehHTMX(r) {
		destino := views.URLCalendarioDia(a.ID, dia, hoje)
		if v := voltarOpcional(f.Get("voltar")); v != "" {
			destino = v
		}
		if recuperada && caminhoDe(destino) == views.URLAtividade(a.ID) {
			destino = comAviso(destino, avisoSequenciaRecuperada)
		}
		http.Redirect(w, r, destino, http.StatusSeeOther) //nolint:gosec // voltarOpcional só aceita caminho local
		return
	}
	if !pedidoDaAtividade(r, a.ID) {
		// Sem os alvos da página da atividade: quem estiver ouvindo recarrega.
		w.Header().Set("HX-Trigger", views.EventoCheckinGravado)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var aviso views.OpAviso
	if recuperada {
		aviso = views.OpAviso{Tipo: views.AvisoSucesso, Mensagem: views.MensagemSequenciaRecuperada(hist.Hoje.Sequencia)}
	}
	op := views.OpAtividade{Atividade: a, Anteriores: anteriores, Historico: hist, Hoje: hoje}
	h.render(w, r, http.StatusOK, views.RespostaDia(op, aviso))
}

// totalInvalido responde 422 com o erro no "Total do dia": na folha (htmx,
// troca o conteúdo dela e a mantém aberta) ou a página sem JS.
func (h *Handlers) totalInvalido(w http.ResponseWriter, r *http.Request, a domain.Atividade, dia, hoje domain.Data, msg string) {
	anteriores, registros, err := h.historicoDia(r, a)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	o := opDia(a, anteriores, registros, dia, hoje)
	o.Digitado, o.Erro = r.PostForm.Get(domain.CampoTotalDia), msg
	if ehHTMX(r) {
		w.Header().Set("HX-Retarget", "#"+views.IDFolhaConteudo)
		w.Header().Set("HX-Reswap", "innerHTML")
		h.render(w, r, statusInvalido, views.FolhaDia(o))
		return
	}
	o.Voltar = voltarOpcional(r.PostForm.Get("voltar"))
	h.render(w, r, statusInvalido, views.PaginaDia(h.pagina(r, a.Nome), o))
}

// pedidoDaAtividade: o pedido htmx veio da página da atividade id
// (HX-Current-URL), onde estão o calendário, os números e o bloco Hoje.
func pedidoDaAtividade(r *http.Request, id int64) bool {
	return caminhoDe(r.Header.Get("HX-Current-URL")) == views.URLAtividade(id)
}

// caminhoDe é o caminho de uma URL (vazio se inválida).
func caminhoDe(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return u.Path
}
