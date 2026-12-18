package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"checkin/internal/auth"
	"checkin/internal/domain"
	"checkin/internal/web/views"
)

// avisoCheckin é o prefixo do ?aviso= de um check-in sem JS:
// "checkin.<id>.<acao>.<valor em centésimos>.<AAAA-MM-DD>". A mensagem é
// montada da atividade do usuário e dos campos validados, nunca do texto da
// URL.
const avisoCheckin = "checkin."

// Hoje: GET / — aba Hoje (RF-07). No máximo três consultas, sem N+1
// (RNF-04): as atividades ativas já com as versões anteriores da meta de
// cada uma (coluna JSON), todos os registros delas e, só quando o que foi
// lido não basta para o estado da tela, uma 3ª barata: sem atividade ativa
// (os registros nem são lidos), quantas arquivadas (primeiro uso ou "só
// arquivadas"); com atividades ativas e nenhum registro nelas, se há algum
// check-in (dica: pode haver nas arquivadas). Seções, progresso, resumo,
// sequência e recorde em Go puro, cada dia com a meta da época (RN-14,
// RN-15, Q7).
//
// Com ?data=AAAA-MM-DD (de hoje−7 a hoje, RF-12), mostra aquele dia: seções,
// progresso, resumo e check-ins no dia escolhido, com a meta da época; a
// sequência continua a de hoje. Data inválida, futura ou além de 7 dias →
// 303 para / (hoje).
func (h *Handlers) Hoje(w http.ResponseWriter, r *http.Request) {
	hoje := h.hoje()
	dia, ok := domain.DiaDaHoje(r.URL.Query().Get("data"), hoje)
	if !ok {
		http.Redirect(w, r, views.URLHoje, http.StatusSeeOther)
		return
	}
	u := usuario(r)
	d, err := h.lerHoje(r.Context(), u.ID, domain.DataMinimaCheckin)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	v := domain.MontarHoje(d.atividades, d.registros, d.anteriores, dia, hoje)
	op := views.OpHoje{Aviso: mensagemCheckin(r.URL.Query().Get("aviso"), v, hoje)}
	switch {
	case len(d.atividades) == 0:
		if op.Arquivadas, err = h.store.ContarArquivadas(r.Context(), u.ID); err != nil {
			h.erroInterno(w, r, err)
			return
		}
		if op.Arquivadas == 0 {
			op.Modelos = atalhosModelos
		}
	case len(d.registros) == 0:
		tem, err := h.store.TemCheckin(r.Context(), u.ID)
		if err != nil {
			h.erroInterno(w, r, err)
			return
		}
		op.Dica = !tem
	}
	p := h.paginaComAviso(r, "Hoje")
	h.render(w, r, http.StatusOK, views.PaginaHoje(p, v, hoje, op))
}

// dadosHoje são as duas leituras da Hoje: atividades ativas com as versões
// anteriores da meta de cada uma (anteriores, por ID: a meta da época de
// cada dia, RN-14) e o histórico de registros delas desde desde:
// DataMinimaCheckin quando a sequência é exibida (ela começa no primeiro
// registro, RN-19; o recorde olha o histórico inteiro, RN-20), senão só a
// janela do dia (InicioJanelaHoje).
type dadosHoje struct {
	atividades []domain.Atividade
	anteriores map[int64][]domain.VersaoMeta
	registros  map[int64]domain.Registros
}

func (h *Handlers) lerHoje(ctx context.Context, usuarioID int64, desde domain.Data) (dadosHoje, error) {
	atividades, anteriores, err := h.store.ListarAtividadesComMetas(ctx, usuarioID)
	if err != nil {
		return dadosHoje{}, err
	}
	if len(atividades) == 0 {
		// Sem atividade ativa não há card: os registros não importam.
		return dadosHoje{anteriores: anteriores, registros: map[int64]domain.Registros{}}, nil
	}
	registros, err := h.store.ListarCheckinsDesde(ctx, usuarioID, desde)
	if err != nil {
		return dadosHoje{}, err
	}
	return dadosHoje{atividades: atividades, anteriores: anteriores, registros: registros}, nil
}

// montarHoje lê o necessário para a Hoje do dia e monta as seções, sem a
// sequência: quem usa (folha [⋯], campo com erro) não mostra o selo. O dia
// é exibido com a meta vigente nele (RN-14).
func (h *Handlers) montarHoje(ctx context.Context, usuarioID int64, dia, hoje domain.Data) (domain.Hoje, error) {
	d, err := h.lerHoje(ctx, usuarioID, domain.InicioJanelaHoje(dia))
	if err != nil {
		return domain.Hoje{}, err
	}
	return domain.MontarHojeSemSequencia(d.atividades, d.registros, d.anteriores, dia, hoje), nil
}

// chaveAvisoCheckin é o ?aviso= do 303 de um check-in sem JS.
func chaveAvisoCheckin(id int64, acao string, valor domain.Centesimos, data domain.Data) string {
	return fmt.Sprintf("%s%d.%s.%d.%s", avisoCheckin, id, acao, int64(valor), data)
}

// mensagemCheckin traduz o ?aviso= de um check-in sem JS na confirmação
// ("Beber água +250 ml", "Academia · feito em 15/12 (ontem)"). Qualquer
// parte inválida (atividade que não está na Hoje do usuário, ação que não
// é do tipo, valor fora da faixa, data inválida ou futura): nenhum aviso.
func mensagemCheckin(aviso string, v domain.Hoje, hoje domain.Data) string {
	s, ok := strings.CutPrefix(aviso, avisoCheckin)
	if !ok {
		return ""
	}
	partes := strings.Split(s, ".")
	if len(partes) != 4 {
		return ""
	}
	id, err1 := strconv.ParseInt(partes[0], 10, 64)
	valor, err2 := strconv.ParseInt(partes[2], 10, 64)
	data, err3 := domain.ValidarDataCheckin(partes[3], hoje)
	if err1 != nil || err2 != nil || err3 != nil {
		return ""
	}
	c, ok := v.Card(id)
	if !ok {
		return ""
	}
	acao, tipo := partes[1], c.Atividade.Tipo
	switch {
	case acao == views.AcaoDefinir && tipo == domain.TipoSimNao && (valor == 0 || valor == int64(domain.ValorFeito)):
	case (acao == views.AcaoSomar || acao == views.AcaoSubtrair) && valorDoTipo(tipo, domain.Centesimos(valor)):
	default:
		return ""
	}
	return views.OpRegistro{Atividade: c.Atividade, Acao: acao, Valor: domain.Centesimos(valor), Dia: data, Hoje: hoje}.Mensagem()
}

// valorDoTipo: o valor de um somar/subtrair cabe nas regras do tipo
// (RF-03): Contagem, inteiro de 1 a 999; Quantidade, de 0,01 a 99.999,99.
func valorDoTipo(t domain.TipoRegistro, v domain.Centesimos) bool {
	switch t {
	case domain.TipoContagem:
		return v >= domain.ContagemMin && v <= domain.ContagemMax && v%1_00 == 0
	case domain.TipoQuantidade:
		return v >= domain.QuantidadeMin && v <= domain.QuantidadeMax
	}
	return false
}

// Checkin: POST /atividades/{id}/checkin (RF-08). Campos: acao, data (a
// data exibida) e, conforme a ação, feito ou valor:
//   - definir, feito=1|0 (Sim/não; o estado desejado: idempotente);
//   - somar/subtrair, valor (Contagem e Quantidade; piso 0, teto do tipo,
//     domain.TetoDia).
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
	// Lê a Hoje ANTES de gravar (com htmx, sempre; sem JS, só para somar e
	// subtrair). O total gravado é aplicado nela para montar o depois; o
	// total lido diz quanto somar ou subtrair de fato mudou quando bate no
	// teto ou no piso (o aviso e o Desfazer). Com htmx, mesmo número de
	// consultas que ler depois: atividade, ativas com as versões da meta,
	// registros e a gravação (4, RNF-04).
	var antes dadosHoje
	lerAntes := func() bool {
		if !ehHTMX(r) && acao == views.AcaoDefinir {
			return true
		}
		// Sem JS, só o total do dia importa: basta a janela. Com htmx, o
		// card devolvido mostra a sequência: todo o histórico.
		desde := domain.InicioJanelaHoje(data)
		if ehHTMX(r) {
			desde = domain.DataMinimaCheckin
		}
		var err error
		antes, err = h.lerHoje(r.Context(), u.ID, desde)
		if err != nil {
			h.erroInterno(w, r, err)
			return false
		}
		return true
	}
	var valor, total domain.Centesimos
	switch {
	case acao == views.AcaoDefinir && a.Tipo == domain.TipoSimNao:
		valor, err = domain.LerFeito(f.Get("feito"))
		if err != nil {
			h.checkinInvalido(w, r, err)
			return
		}
		if !lerAntes() {
			return
		}
		total, err = h.store.DefinirCheckin(r.Context(), u.ID, a.ID, data, valor)
		if !h.gravou(w, r, err) {
			return
		}
	case (acao == views.AcaoSomar || acao == views.AcaoSubtrair) && a.Tipo != domain.TipoSimNao:
		valor, err = domain.LerValorCheckin(a.Tipo, f.Get("valor"))
		if err != nil {
			h.valorInvalido(w, r, a.ID, data, hoje, err)
			return
		}
		if !lerAntes() {
			return
		}
		if acao == views.AcaoSomar {
			total, err = h.store.SomarCheckin(r.Context(), u.ID, a.ID, data, valor)
		} else {
			total, err = h.store.SubtrairCheckin(r.Context(), u.ID, a.ID, data, valor)
		}
		if !h.gravou(w, r, err) {
			return
		}
	default:
		h.checkinInvalido(w, r, domain.ErrCheckinAcao)
		return
	}

	// O que este comando de fato mudou: valor, exceto no teto ou no piso,
	// onde só o que cabia (somar) ou o que havia (subtrair). O total lido
	// antes é o desta data; registros de outra requisição no meio só
	// importam no teto/piso, e aí o delta nunca passa de valor nem fica
	// negativo.
	lido := antes.registros[a.ID][data]
	switch acao {
	case views.AcaoSomar:
		valor = domain.DeltaSomado(a.Tipo, valor, lido, total)
		lido = total - valor // o total logo antes deste comando
	case views.AcaoSubtrair:
		valor = domain.DeltaSubtraido(a.Tipo, valor, lido, total)
		lido = total + valor
	}
	mudou := acao == views.AcaoDefinir || valor > 0

	if !ehHTMX(r) {
		// A confirmação só aparece na Hoje (fixa no topo); outra página de
		// volta não a mostra, então não leva o ?aviso=. Nada mudou (já no
		// teto ou no piso): nenhum aviso.
		destino := destinoVoltar(f.Get("voltar"))
		if u, err := url.Parse(destino); err == nil && u.Path == views.URLHoje && mudou {
			destino = comAviso(destino, chaveAvisoCheckin(a.ID, acao, valor, data))
		}
		http.Redirect(w, r, destino, http.StatusSeeOther) //nolint:gosec // destinoVoltar só aceita caminho local
		return
	}
	// A dica inline (RF-07) só está na Hoje enquanto o usuário não tem
	// check-in nenhum, e então os registros lidos antes também estavam vazios: um
	// registro aqui pode ser o 1º, e a resposta manda HX-Trigger:
	// limpar-dica, sem consulta a mais. O app.js remove a dica se ela
	// estiver na página; se não estava (check-ins só em arquivadas),
	// o evento não faz nada.
	// checkin-gravado: a página da atividade recarrega calendário e números.
	gatilhos := views.EventoCheckinGravado
	if len(antes.registros) == 0 && total > 0 {
		gatilhos = views.EventoLimparDica + ", " + gatilhos
	}
	w.Header().Set("HX-Trigger", gatilhos)
	// O card é recalculado no dia exibido: fica na mesma seção e no mesmo
	// lugar. O antes do card é o total logo antes DESTE comando (o devolvido
	// menos o que ele mudou), não o lido: com outro registro no meio, só o
	// comando que de fato cruzou a meta celebra. O depois é o total
	// devolvido. Só o card devolvido mostra o selo: a sequência (que olha
	// todo o histórico) é avaliada uma vez, só para ele, no depois. Card,
	// celebração e resumo usam a meta da época de TODAS as atividades
	// (antes.anteriores), como a Hoje.
	if antes.registros[a.ID] == nil {
		antes.registros[a.ID] = domain.Registros{}
	}
	montar := func() domain.Hoje {
		return domain.MontarHojeSemSequencia(antes.atividades, antes.registros, antes.anteriores, data, hoje)
	}
	resumoAntes := montar().Resumo
	if acao != views.AcaoDefinir {
		antes.registros[a.ID][data] = lido
	}
	vAntes := montar()
	antes.registros[a.ID][data] = total
	v := montar()
	v.AvaliarSequenciaDe(a.ID, antes.registros[a.ID], antes.anteriores[a.ID], hoje)
	reg := views.OpRegistro{Atividade: a, Acao: acao, Valor: valor, Dia: data, Hoje: hoje}
	cAntes, ok1 := vAntes.Card(a.ID)
	cDepois, ok2 := v.Card(a.ID)
	if ok1 && ok2 {
		reg.Fechou = domain.Fechou(cAntes, cDepois)
	}
	// O resumo "X de Y feitas" só existe na Hoje: de outra página (a da
	// atividade), o OOB não teria alvo (htmx:oobErrorNoTarget).
	resumo := resumoAntes != v.Resumo && pedidoDaHoje(r)
	h.render(w, r, http.StatusOK, views.RespostaCheckin(v, hoje, a.ID, reg, resumo))
}

// pedidoDaHoje: o pedido htmx veio da Hoje (HX-Current-URL com o caminho
// /). Sem o cabeçalho, como antes: da Hoje.
func pedidoDaHoje(r *http.Request) bool {
	atual := r.Header.Get("HX-Current-URL")
	if atual == "" {
		return true
	}
	u, err := url.Parse(atual)
	return err == nil && u.Path == views.URLHoje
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
	v, errHoje := h.montarHoje(r.Context(), usuario(r).ID, data, hoje)
	if errHoje != nil {
		h.erroInterno(w, r, errHoje)
		return
	}
	op := views.OpValor{
		Digitado: r.PostForm.Get("valor"),
		Erro:     ev[domain.CampoValorCheckin],
		Voltar:   voltarOpcional(r.PostForm.Get("voltar")),
	}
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
	v, err := h.montarHoje(r.Context(), usuario(r).ID, data, hoje)
	if err != nil {
		h.erroInterno(w, r, err)
		return
	}
	if ehHTMX(r) {
		h.render(w, r, http.StatusOK, views.FolhaRegistrar(v, hoje, a.ID, views.OpValor{}))
		return
	}
	op := views.OpValor{Voltar: voltarOpcional(r.URL.Query().Get("voltar"))}
	h.render(w, r, http.StatusOK, views.PaginaRegistrar(h.pagina(r, "Registrar"), v, hoje, a.ID, op))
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

// voltarOpcional é o voltar validado (auth.VoltaSegura) para levar adiante
// numa folha sem JS; vazio ou inválido fica vazio e cai no destino natural
// da data exibida.
func voltarOpcional(voltar string) string {
	return auth.VoltaSegura(voltar)
}

// destinoVoltar é para onde o check-in sem JS volta: o caminho local pedido
// em voltar (ex.: a página da atividade) ou a Hoje. Nunca outro site.
func destinoVoltar(voltar string) string {
	if v := auth.VoltaSegura(voltar); v != "" {
		return v
	}
	return views.URLHoje
}
