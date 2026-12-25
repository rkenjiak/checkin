package handlers

import (
	"errors"
	"net/http"

	"checkin/internal/domain"
	"checkin/internal/web/views"
)

// statusInvalido é usado quando o formulário tem erros de validação. O htmx
// está configurado (views.htmxConfig) para trocar o conteúdo nesse status.
const statusInvalido = http.StatusUnprocessableEntity

// destinoAposCriar é para onde a criação leva: a Hoje (RF-02).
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
		Cor:            f.Get("cor"),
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
	a, err := h.app.ObterAtividade(r.Context(), usuario(r).ID, id)
	if err != nil {
		h.tratarErro(w, r, err)
		return domain.Atividade{}, false
	}
	return a, true
}

// ListarAtividades: GET /atividades — as ativas, em ordem alfabética, e o
// link "Arquivadas (n)" quando há alguma.
func (h *Handlers) ListarAtividades(w http.ResponseWriter, r *http.Request) {
	u := usuario(r)
	atividades, err := h.app.ListarAtividades(r.Context(), u.ID, false)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	arquivadas, err := h.store.ContarArquivadas(r.Context(), u.ID)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaAtividades(h.paginaComAviso(r, "Atividades"), atividades, arquivadas))
}

// ListarArquivadas: GET /atividades/arquivadas
func (h *Handlers) ListarArquivadas(w http.ResponseWriter, r *http.Request) {
	arquivadas, err := h.store.ListarArquivadas(r.Context(), usuario(r).ID)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	h.render(w, r, http.StatusOK, views.PaginaArquivadas(h.pagina(r, "Arquivadas"), arquivadas))
}

// ArquivarAtividade: POST /atividades/{id}/arquivar (zona de perigo de
// Editar). Leva à página da atividade, que mostra a faixa com [Desarquivar].
func (h *Handlers) ArquivarAtividade(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		h.naoEncontrado(w, r)
		return
	}
	a, err := h.store.ArquivarAtividade(r.Context(), usuario(r).ID, id)
	if err != nil {
		h.tratarErro(w, r, err)
		return
	}
	redirecionar(w, r, views.URLAtividade(a.ID))
}

// DesarquivarAtividade: POST /atividades/{id}/desarquivar (faixa da página
// da atividade e Arquivadas). Com voltar=arquivadas, volta para a lista de
// arquivadas; com voltar=semanas, para Últimas semanas; senão, para a
// página da atividade.
func (h *Handlers) DesarquivarAtividade(w http.ResponseWriter, r *http.Request) {
	id, ok := idDoCaminho(r)
	if !ok {
		h.naoEncontrado(w, r)
		return
	}
	a, err := h.store.DesarquivarAtividade(r.Context(), usuario(r).ID, id)
	if err != nil {
		h.tratarErro(w, r, err)
		return
	}
	destino := views.URLAtividade(a.ID)
	switch r.PostFormValue("voltar") {
	case views.VoltarArquivadas:
		destino = views.URLArquivadas
	case views.VoltarSemanas:
		// Da página Últimas semanas (#147): continua nela, sem a faixa.
		destino = views.URLSemanas(a.ID)
	}
	redirecionar(w, r, destino)
}

// atividadeArquivada responde 409 a quem tenta alterar uma arquivada, que é
// somente leitura (RF-06). Sem JS, página de erro; com htmx (que não troca o
// conteúdo em 4xx), HX-Redirect para a página da atividade, onde a faixa
// "Atividade arquivada · Desarquivar" explica o porquê.
func (h *Handlers) atividadeArquivada(w http.ResponseWriter, r *http.Request, a domain.Atividade) {
	if ehHTMX(r) {
		w.Header().Set("HX-Redirect", views.URLAtividade(a.ID))
		w.WriteHeader(http.StatusConflict)
		return
	}
	h.paginaErro(w, r, http.StatusConflict, "Esta atividade está arquivada. Desarquive para editar.")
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

// VerAtividade: GET /atividades/{id}?mes=AAAA-MM — página da atividade com
// o calendário do mês (RF-11; sem mes, o mês de hoje). Mês inválido, futuro
// ou antes de 2000 → 404; antes da criação é permitido. Três consultas: a
// atividade (ativa ou arquivada), as versões anteriores da meta (a meta da
// época de cada dia, RN-14) e todo o histórico de registros dela (sequência
// e recorde, RN-19, RN-20). Com htmx e HX-Target: calendario-corpo (‹ mês ›), só
// o calendário; na recarga depois de um check-in na página (o próprio
// calendário dispara: HX-Trigger: calendario-corpo), os números também (OOB).
// ?seletor=AAAA (2000 ao ano de hoje; fora disso → 404) abre o seletor de
// mês nesse ano; com HX-Target: seletor-mes-painel, só o painel (#142).
func (h *Handlers) VerAtividade(w http.ResponseWriter, r *http.Request) {
	hoje := h.hoje()
	a, ok := h.obterAtividade(w, r)
	if !ok {
		return
	}
	mes := domain.InicioMes(hoje)
	if q := r.URL.Query(); q.Has("mes") {
		m, err := domain.ParseMes(q.Get("mes"), hoje)
		if err != nil {
			h.naoEncontrado(w, r)
			return
		}
		mes = m
	}
	anoSeletor := 0
	if q := r.URL.Query(); q.Has("seletor") {
		// O ‹ ano › do seletor de mês (#142): sem JS, a página com o seletor
		// aberto no ano; com htmx, só o painel.
		ano, err := domain.ParseAnoSeletor(q.Get("seletor"), hoje)
		if err != nil {
			h.naoEncontrado(w, r)
			return
		}
		anoSeletor = ano
	}
	w.Header().Add("Vary", "HX-Target")
	w.Header().Add("Vary", "HX-Trigger")
	if ehHTMX(r) && r.Header.Get("HX-Target") == views.IDPainelMes && anoSeletor != 0 {
		// O painel só precisa do mês exibido e de hoje: sem ler o histórico.
		h.render(w, r, http.StatusOK, views.PainelMes(views.OpAtividade{Atividade: a, Hoje: hoje, AnoSeletor: anoSeletor,
			Historico: domain.Historico{Calendario: domain.Calendario{Mes: mes}}}))
		return
	}
	hist, err := h.app.LerHistoricoAtividade(r.Context(), usuario(r).ID, a)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	op := views.OpAtividade{
		Atividade:  a,
		Anteriores: hist.Anteriores,
		Historico:  domain.MontarHistorico(a, hist.Anteriores, hist.Registros, mes, hoje),
		Hoje:       hoje,
		AnoSeletor: anoSeletor,
	}
	if ehHTMX(r) && r.Header.Get("HX-Target") == views.IDCalendario {
		h.render(w, r, http.StatusOK, views.RespostaCalendario(op, r.Header.Get("HX-Trigger") == views.IDCalendario))
		return
	}
	p := h.paginaComAviso(r, a.Nome)
	if s := op.Historico.Hoje.Sequencia; r.URL.Query().Get("aviso") == avisoSequenciaRecuperada && s.Atual >= 2 {
		// O editor de dia sem JS religou a sequência: o número é o de agora.
		p.Aviso = views.OpAviso{Tipo: views.AvisoSucesso, Mensagem: views.MensagemSequenciaRecuperada(s)}
	}
	h.render(w, r, http.StatusOK, views.PaginaAtividade(p, op))
}

// VerSemanas: GET /atividades/{id}/semanas — Últimas semanas da atividade
// (#147), ativa ou arquivada (somente leitura). As mesmas três consultas da
// página da atividade; 200 em todas as situações (começando e parada com a
// frase), 404 para atividade inexistente ou de outro usuário.
func (h *Handlers) VerSemanas(w http.ResponseWriter, r *http.Request) {
	hoje := h.hoje()
	a, ok := h.obterAtividade(w, r)
	if !ok {
		return
	}
	hist, err := h.app.LerHistoricoAtividade(r.Context(), usuario(r).ID, a)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	metaEm := domain.MetaDaEpoca(a, hist.Anteriores)
	op := views.OpAtividade{
		Atividade:  a,
		Anteriores: hist.Anteriores,
		Historico:  domain.Historico{Semanas: domain.MontarUltimasSemanas(a, metaEm, hist.Registros, hoje)},
		Hoje:       hoje,
	}
	h.render(w, r, http.StatusOK, views.PaginaSemanas(h.pagina(r, views.TituloPaginaSemanas(op)), op))
}

// EditarAtividade: GET /atividades/{id}/editar
func (h *Handlers) EditarAtividade(w http.ResponseWriter, r *http.Request) {
	a, ok := h.obterAtividade(w, r)
	if !ok {
		return
	}
	if a.Arquivada() {
		// Arquivada é somente leitura: a página dela tem a faixa [Desarquivar].
		http.Redirect(w, r, views.URLAtividade(a.ID), http.StatusSeeOther)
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
	if a.Arquivada() {
		h.atividadeArquivada(w, r, a)
		return
	}
	entrada, outra := entradaDoForm(r)
	if entrada.Cor == "" {
		// Formulário aberto antes de a cor existir: não apaga a escolhida.
		entrada.Cor = string(a.Cor)
	}

	dados, erros := domain.ValidarAtividade(entrada)
	if erros == nil {
		_, err := h.store.AtualizarAtividade(r.Context(), usuario(r).ID, a.ID, dados, h.hoje())
		if ev, ok := domain.ComoErrosValidacao(err); ok {
			erros = ev
		} else if errors.Is(err, domain.ErrAtividadeArquivada) {
			h.atividadeArquivada(w, r, a) // arquivada entre a leitura e o UPDATE
			return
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
