package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"checkin/internal/domain"
)

// criarCom cria direto no store uma atividade com a entrada dada.
func (a *app) criarCom(u domain.Usuario, e domain.EntradaAtividade) domain.Atividade {
	a.t.Helper()
	d, erros := domain.ValidarAtividade(e)
	if erros != nil {
		a.t.Fatal(erros)
	}
	at, err := a.store.CriarAtividade(context.Background(), u.ID, d, criadaEm)
	if err != nil {
		a.t.Fatal(err)
	}
	return at
}

func (a *app) diaria(u domain.Usuario, nome string) domain.Atividade {
	return a.criarCom(u, domain.EntradaAtividade{Nome: nome, Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
}

// marcar grava direto no store (atalho para preparar o cenário).
func (a *app) marcar(u domain.Usuario, at domain.Atividade, dias ...domain.Data) {
	a.t.Helper()
	for _, d := range dias {
		if _, err := a.store.DefinirCheckin(context.Background(), u.ID, at.ID, d, domain.ValorFeito); err != nil {
			a.t.Fatal(err)
		}
	}
}

func (a *app) valorEm(u domain.Usuario, at domain.Atividade, d domain.Data) domain.Centesimos {
	a.t.Helper()
	regs, err := a.store.ListarCheckinsDesde(context.Background(), u.ID, d)
	if err != nil {
		a.t.Fatal(err)
	}
	return regs[at.ID][d]
}

func formCheckin(feito string, data domain.Data) url.Values {
	return url.Values{"acao": {"definir"}, "feito": {feito}, "data": {data.String()}}
}

// No relógio dos testes é terça, 15/12, em São Paulo.
var (
	dia15 = domain.NovaData(2026, 12, 15)
	dia14 = domain.NovaData(2026, 12, 14)
)

func urlCheckin(at domain.Atividade) string { return "/atividades/" + itoa(at.ID) + "/checkin" }

// RF-07 / RN-16 / RN-22: data por extenso, "Para hoje" em ordem alfabética,
// "Fora de hoje" recolhido e o resumo sem Sem meta.
func TestHoje_SecoesEResumo(t *testing.T) {
	a, u := novoApp(t, true)
	vazia := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, vazia, "Terça, 15 de dezembro", "Você ainda não acompanha nada.")

	zumba := a.diaria(u, "Zumba")
	agua := a.diaria(u, "água") // sem diferenciar acento nem caixa
	diario := a.criarCom(u, domain.EntradaAtividade{Nome: "Diário", Tipo: "SIM_NAO", ModoMeta: "SEM_META"})
	a.criarCom(u, domain.EntradaAtividade{Nome: "Corrida", Tipo: "SIM_NAO", ModoMeta: "DIAS_FIXOS", DiasSemana: []string{"4"}}) // sex
	yoga := a.criarCom(u, domain.EntradaAtividade{Nome: "Yoga", Tipo: "SIM_NAO", ModoMeta: "SEMANAL", VezesSemana: "1"})
	a.marcar(u, yoga, dia14) // meta da semana batida antes de hoje
	a.marcar(u, agua, dia15)
	a.marcar(u, diario, dia14) // Sem meta: fora do resumo

	corpo := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Terça, 15 de dezembro", "Para hoje", "Fora de hoje (2)", "1 de 2 feitas",
		"Próxima: sex", "Meta da semana batida", "Nada hoje", "1 dia neste mês")
	naoContem(t, corpo, "Você ainda não acompanha nada.")

	detalhes := strings.Index(corpo, "<details")
	ordem := []string{`id="atividade-` + itoa(agua.ID) + `"`, "Diário", `id="atividade-` + itoa(zumba.ID) + `"`}
	for i := 1; i < len(ordem); i++ {
		if strings.Index(corpo, ordem[i-1]) > strings.Index(corpo, ordem[i]) {
			t.Errorf("Para hoje fora de ordem: %q depois de %q", ordem[i-1], ordem[i])
		}
	}
	if strings.Index(corpo, `id="atividade-`+itoa(zumba.ID)+`"`) > detalhes {
		t.Error("Zumba (diária) deveria estar em Para hoje")
	}
	if strings.Index(corpo, "Corrida") < detalhes || strings.Index(corpo, "Yoga") < detalhes {
		t.Error("Corrida e Yoga deveriam estar em Fora de hoje")
	}

	a.marcar(u, zumba, dia15)
	corpo = esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Tudo feito hoje ✓")
}

// RNF-04: a Hoje faz no máximo 3 consultas, qualquer que seja o número de
// atividades (zero N+1).
func TestHoje_NoMaximoTresConsultas(t *testing.T) {
	a, u := novoApp(t, true)
	medir := func() int64 {
		a.consultas.Store(0)
		esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
		return a.consultas.Load()
	}
	a.marcar(u, a.diaria(u, "Uma"), dia15)
	uma := medir()
	for i := range 20 {
		at := a.diaria(u, fmt.Sprintf("Atividade %02d", i))
		a.marcar(u, at, dia14, dia15)
	}
	vinte := medir()
	if uma > 3 || vinte != uma {
		t.Errorf("consultas da Hoje: %d com 1 atividade, %d com 21 (quero ≤ 3 e iguais)", uma, vinte)
	}
}

// Sem JS: o formulário do card funciona (POST + 303 para a Hoje) e é
// idempotente: reenviar não inverte o resultado.
func TestCheckin_SemJS(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")

	corpo := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `<form method="post" action="`+urlCheckin(at)+`"`, `name="acao" value="definir"`,
		`name="feito" value="1"`, `name="data" value="2026-12-15"`, `aria-label="Academia feita hoje"`,
		`aria-pressed="false"`, "Pendente", "0 de 1 feitas")

	for range 2 {
		esperarRedirect(t, a.req("POST", urlCheckin(at), formCheckin("1", dia15), opcoes{}), false, avisoDe(at, "definir", 1_00, dia15))
		if v := a.valorEm(u, at, dia15); v != domain.ValorFeito {
			t.Fatalf("valor = %d, quero 100", v)
		}
	}
	corpo = esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `aria-pressed="true"`, `name="feito" value="0"`, "Feito hoje", "Tudo feito hoje ✓",
		`aria-label="Academia feita hoje"`) // rótulo estável

	for range 2 {
		esperarRedirect(t, a.req("POST", urlCheckin(at), formCheckin("0", dia15), opcoes{}), false, avisoDe(at, "definir", 0, dia15))
	}
	if v := a.valorEm(u, at, dia15); v != 0 {
		t.Errorf("depois de desmarcar, valor = %d", v)
	}
}

// Com htmx: só o card (mesmo id, botão com id estável para o foco voltar) e o
// resumo por OOB; nada da página.
func TestCheckin_HTMX_TrocaSoOCard(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criarCom(u, domain.EntradaAtividade{Nome: "Academia", Tipo: "SIM_NAO", ModoMeta: "SEMANAL", VezesSemana: "1"})
	a.diaria(u, "Ler")

	pagina := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, pagina, `hx-post="`+urlCheckin(at)+`"`, `hx-target="#atividade-`+itoa(at.ID)+`"`,
		`hx-swap="outerHTML"`, `hx-sync="this:drop"`, `id="resumo-hoje"`, "0 de 1 nesta semana")

	corpo := esperarStatus(t, a.req("POST", urlCheckin(at), formCheckin("1", dia15), opcoes{htmx: true}), http.StatusOK)
	if !strings.HasPrefix(strings.TrimSpace(corpo), `<article id="atividade-`+itoa(at.ID)+`"`) {
		t.Errorf("a resposta deveria começar pelo card:\n%s", corpo)
	}
	contem(t, corpo, `id="checkin-`+itoa(at.ID)+`"`, `aria-pressed="true"`, "1 de 1 nesta semana", "Feito hoje",
		`<span id="resumo-hoje" hx-swap-oob="innerHTML">1 de 2 feitas</span>`)
	naoContem(t, corpo, "<!doctype", "<html", "Ler")

	// A semana ficou cumprida hoje: o card continua em "Para hoje" (RN-16).
	pagina = esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	naoContem(t, pagina, "<details")
}

// RF-08: data ≠ hoje confirma "… em 14/12 (ontem)" (htmx por OOB; sem JS no
// topo da Hoje, depois do 303).
func TestCheckin_OutroDia(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")

	corpo := esperarStatus(t, a.req("POST", urlCheckin(at), formCheckin("1", dia14), opcoes{htmx: true}), http.StatusOK)
	contem(t, corpo, `hx-swap-oob="beforeend:#avisos"`, "Academia · feito em 14/12 (ontem) · Meta do dia fechada",
		`aria-label="Academia feita em 14/12"`, `name="data" value="2026-12-14"`)
	if v := a.valorEm(u, at, dia14); v != domain.ValorFeito {
		t.Errorf("valor em 14/12 = %d", v)
	}

	res := a.req("POST", urlCheckin(at), formCheckin("1", domain.NovaData(2026, 12, 12)), opcoes{})
	esperarRedirect(t, res, false, avisoDe(at, "definir", 1_00, domain.NovaData(2026, 12, 12)))
	corpo = esperarStatus(t, a.req("GET", res.Header.Get("Location"), nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `<p role="status" class="faixa-registro">Academia · feito em 12/12 (sáb)</p>`)
}

// E2: às 23h59 de 16/12 em São Paulo (02h59 de 17/12 em UTC), hoje é 16/12:
// registrar em 16/12 vale e 17/12 ainda é futuro.
func TestCheckin_ViradaDoDiaEmSaoPaulo(t *testing.T) {
	a, u := novoAppEm(t, true, time.Date(2026, 12, 17, 2, 59, 0, 0, time.UTC))
	at := a.diaria(u, "Academia")
	dia16 := domain.NovaData(2026, 12, 16)

	corpo := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Quarta, 16 de dezembro", `name="data" value="2026-12-16"`)
	esperarRedirect(t, a.req("POST", urlCheckin(at), formCheckin("1", dia16), opcoes{}), false, avisoDe(at, "definir", 1_00, dia16))
	if v := a.valorEm(u, at, dia16); v != domain.ValorFeito {
		t.Errorf("valor em 16/12 = %d", v)
	}
	corpo = esperarStatus(t, a.req("POST", urlCheckin(at), formCheckin("1", dia16.SomarDias(1)), opcoes{}), http.StatusUnprocessableEntity)
	contem(t, corpo, "Não dá para registrar no futuro.")
}

// POSTs forjados: 422 sem mudar nada; de outro usuário, 404.
func TestCheckin_Recusas(t *testing.T) {
	a, u := novoApp(t, false)
	at := a.diaria(u, "Academia")
	quant := a.criarCom(u, domain.EntradaAtividade{Nome: "Água", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA", AlvoDia: "2000"})
	arquivada := a.diaria(u, "Antiga")
	a.arquivar(u, arquivada)

	casos := []struct {
		nome   string
		alvo   domain.Atividade
		form   url.Values
		status int
		msg    string
	}{
		{"futuro", at, formCheckin("1", domain.NovaData(2026, 12, 16)), 422, "Não dá para registrar no futuro."},
		{"antes de 2000", at, formCheckin("1", domain.NovaData(1999, 12, 31)), 422, "Data muito antiga."},
		{"data inválida", at, url.Values{"acao": {"definir"}, "feito": {"1"}, "data": {"15/12/2026"}}, 422, "Data inválida."},
		{"sem data", at, url.Values{"acao": {"definir"}, "feito": {"1"}}, 422, "Data inválida."},
		{"feito inválido", at, formCheckin("2", dia15), 422, "Registro inválido."},
		{"ação desconhecida", at, url.Values{"acao": {"somar"}, "feito": {"1"}, "data": {"2026-12-15"}}, 422, "Registro inválido."},
		{"quantidade com feito", quant, formCheckin("1", dia15), 422, "Registro inválido."},
		{"arquivada", arquivada, formCheckin("1", dia15), 422, "Desarquive a atividade para registrar."},
	}
	for _, c := range casos {
		for _, htmx := range []bool{false, true} {
			res := a.req("POST", urlCheckin(c.alvo), c.form, opcoes{usuario: &u, htmx: htmx})
			corpo := esperarStatus(t, res, c.status)
			contem(t, corpo, c.msg)
			if htmx {
				// O card fica como está; o erro chega na região de avisos.
				if res.Header.Get("HX-Reswap") != "none" {
					t.Errorf("%s: HX-Reswap = %q", c.nome, res.Header.Get("HX-Reswap"))
				}
				contem(t, corpo, `hx-swap-oob="beforeend:#avisos-erro"`)
			}
		}
	}
	// Desarquiva para a leitura (que ignora arquivadas) enxergar a "Antiga".
	if _, err := a.store.DesarquivarAtividade(context.Background(), u.ID, arquivada.ID); err != nil {
		t.Fatal(err)
	}
	regs, _ := a.store.ListarCheckinsDesde(context.Background(), u.ID, domain.DataMinimaCheckin)
	if len(regs) != 0 {
		t.Errorf("nenhum POST recusado deveria gravar: %v", regs)
	}

	// Outro usuário: 404, e nada muda.
	bia, err := a.store.SalvarUsuario(context.Background(), "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	esperarStatus(t, a.req("POST", urlCheckin(at), formCheckin("1", dia15), opcoes{usuario: &bia}), http.StatusNotFound)
	esperarStatus(t, a.req("POST", "/atividades/999999/checkin", formCheckin("1", dia15), opcoes{usuario: &u}), http.StatusNotFound)
	if v := a.valorEm(u, at, dia15); v != 0 {
		t.Errorf("POST de outro usuário gravou %d", v)
	}
}

// Sem JS, voltar leva de volta à página que fez o check-in, só se for deste site.
func TestCheckin_Voltar(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	casos := map[string]string{
		"/atividades/" + itoa(at.ID): "/atividades/" + itoa(at.ID), // só a Hoje mostra a confirmação
		"/?data=2026-12-14":          "/?aviso=checkin." + itoa(at.ID) + ".definir.100.2026-12-15&data=2026-12-14",
		"//evil.example/x":           avisoDe(at, "definir", 1_00, dia15),
		"https://evil.example/":      avisoDe(at, "definir", 1_00, dia15),
		`/\evil.example`:             avisoDe(at, "definir", 1_00, dia15),
		"atividades":                 avisoDe(at, "definir", 1_00, dia15),
	}
	for voltar, quero := range casos {
		form := formCheckin("1", dia15)
		form.Set("voltar", voltar)
		esperarRedirect(t, a.req("POST", urlCheckin(at), form, opcoes{}), false, quero)
	}
}

var reTipoDesabilitado = regexp.MustCompile(`Para mudar o tipo, crie outra atividade\.`)

// RN-11: com algum dia registrado, um POST forjado que muda o tipo recebe 422
// e nada muda (nem o nome, que veio junto).
func TestAtualizar_TipoComRegistros422(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	a.marcar(u, at, dia14)
	form := url.Values{
		"nome": {"Academia nova"}, "tipo": {"CONTAGEM"}, "unidade": {"vezes"}, "valor_rapido": {"", "", ""},
		"modo_meta": {"DIARIA"}, "alvo_dia": {"3"},
	}
	for _, htmx := range []bool{false, true} {
		corpo := esperarStatus(t, a.req("POST", "/atividades/"+itoa(at.ID)+"/editar", form, opcoes{htmx: htmx}), http.StatusUnprocessableEntity)
		if !reTipoDesabilitado.MatchString(corpo) {
			t.Errorf("htmx=%v: falta a mensagem do tipo", htmx)
		}
	}
	if salva := a.obter(u, at.ID); salva.Nome != "Academia" || salva.Tipo != domain.TipoSimNao {
		t.Errorf("alteração parcial: %+v", salva)
	}
}
