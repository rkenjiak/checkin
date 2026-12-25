package handlers_test

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"checkin/internal/domain"
)

// Últimas semanas (#147). No relógio dos testes, hoje = terça 15/12/2026: a
// semana atual (14 a 20/12) não entra; as 8 últimas vão de 19/10 a 13/12 e
// as 4 últimas, de 16/11 a 13/12.

func dias(ini, fim domain.Data) []domain.Data {
	var ds []domain.Data
	for d := ini; !d.Depois(fim); d = d.SomarDias(1) {
		ds = append(ds, d)
	}
	return ds
}

var (
	out01 = domain.NovaData(2026, 10, 1)
	nov09 = domain.NovaData(2026, 11, 9)
	nov23 = domain.NovaData(2026, 11, 23)
	dez13 = domain.NovaData(2026, 12, 13)
)

func urlSemanas(at domain.Atividade) string { return "/atividades/" + itoa(at.ID) + "/semanas" }

// acessoDe é o contêiner da linha de acesso na página (sempre presente).
var reAcesso = regexp.MustCompile(`(?s)<div id="acesso-semanas"[^>]*>(.*?)</div>`)

func acessoDe(t *testing.T, corpo string) string {
	t.Helper()
	m := reAcesso.FindStringSubmatch(corpo)
	if m == nil {
		t.Fatalf("sem o contêiner #acesso-semanas")
	}
	return m[1]
}

// A tabela de situações da #147, na página da atividade e em /semanas
// (200 em todas). As três consultas da página da atividade não mudam.
func TestSemanas_Situacoes(t *testing.T) {
	a, u := novoApp(t, true)
	cheia := a.diaria(u, "Cheia")
	a.marcar(u, cheia, dias(out01, dia15)...)
	cinco := a.diaria(u, "Cinco")
	a.marcar(u, cinco, dias(nov09, dez13)...)
	comecando := a.diaria(u, "Começando")
	a.marcar(u, comecando, dias(nov23, dia15)...)
	parada := a.diaria(u, "Parada")
	a.marcar(u, parada, out01, dia15)
	semMeta := a.criarCom(u, domain.EntradaAtividade{Nome: "Leitura", Tipo: "QUANTIDADE", Unidade: "páginas", ModoMeta: "SEM_META"})
	a.totalEm(u, semMeta, 20_00, out01, domain.NovaData(2026, 11, 2), domain.NovaData(2026, 12, 2))
	arquivada := a.diaria(u, "Arquivada")
	a.marcar(u, arquivada, dias(out01, dez13)...)
	a.arquivar(u, arquivada)
	arqParada := a.diaria(u, "Arquivada parada")
	a.marcar(u, arqParada, out01)
	a.arquivar(u, arqParada)

	casos := []struct {
		nome            string
		at              domain.Atividade
		linha, semLinha []string // dentro do contêiner
		pagina, semPag  []string // em /semanas
		titulo          string
	}{
		{"8 semanas ou mais", cheia,
			[]string{`href="` + urlSemanas(cheia) + `"`, "Últimas 8 semanas", "Meta cumprida em 56 de 56 dias"}, nil,
			[]string{"<h1 class=\"text-2xl font-semibold\">Últimas 8 semanas</h1>", "Dias com registro por semana",
				"19 a 25 de outubro: 7 dias com registro", "7 a 13 de dezembro: 7 dias com registro",
				"<span>19 out</span><span>13 dez</span>", "Últimas 4 semanas", "4 semanas anteriores",
				"Variar alguns dias entre períodos é normal.", "Meta: todo dia"},
			[]string{"Atividade arquivada"}, "Últimas 8 semanas · Cheia · CheckIn"},
		{"4 a 7 semanas", cinco,
			[]string{"Últimas 5 semanas", "Meta cumprida em 35 de 35 dias"}, nil,
			[]string{"Últimas 5 semanas", "9 a 15 de novembro: 7 dias com registro", "Últimas 4 semanas"},
			[]string{"4 semanas anteriores", "Variar alguns dias"}, "Últimas 5 semanas · Cinco · CheckIn"},
		{"menos de 4 semanas", comecando, nil, []string{"<"},
			[]string{"As últimas semanas aparecem aqui depois de 4 semanas completas.", "Últimas semanas</h1>"},
			[]string{"Dias com registro", "<ol"}, "Últimas semanas · Começando · CheckIn"},
		{"parada", parada, []string{"Sem registros nas últimas 4 semanas."}, []string{"href="},
			[]string{"Sem registros nas últimas 4 semanas."}, []string{"<ol", "Meta cumprida"}, ""},
		// Sem meta: sem regularidade, "1 dia" no singular.
		{"sem meta", semMeta, []string{"Últimas 8 semanas", "1 dia nas últimas 4 semanas"}, []string{"Meta cumprida"},
			[]string{"1 dia</span>", "20 páginas</span>", "4 semanas anteriores", "Sem meta"},
			[]string{"Meta cumprida", "média"}, ""},
		{"arquivada com dados", arquivada, []string{"Últimas 8 semanas", `href="` + urlSemanas(arquivada) + `"`}, nil,
			[]string{"Atividade arquivada", `name="voltar" value="semanas"`, "Últimas 8 semanas"},
			[]string{`/dias/`}, ""},
		{"arquivada parada", arqParada, nil, []string{"<"},
			[]string{"Atividade arquivada", "Sem registros nas últimas 4 semanas."}, nil, ""},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			pag := a.medir("página da atividade", 3, func() string {
				return esperarStatus(t, a.req("GET", urlPagina(c.at), nil, opcoes{}), http.StatusOK)
			})
			linha := acessoDe(t, pag)
			contem(t, linha, c.linha...)
			naoContem(t, linha, c.semLinha...)

			sem := a.medir("/semanas", 3, func() string {
				return esperarStatus(t, a.req("GET", urlSemanas(c.at), nil, opcoes{}), http.StatusOK)
			})
			contem(t, sem, c.pagina...)
			contem(t, sem, `href="`+urlPagina(c.at)+`"`, "data-voltar-atividade")
			naoContem(t, sem, c.semPag...)
			if c.titulo != "" {
				contem(t, sem, "<title>"+c.titulo+"</title>")
			}
		})
	}
}

// Nenhum texto afirma tendência; sem porcentagem (P4, #146).
func TestSemanas_SemVeredito(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.agua(u)
	for i, d := range dias(out01, dez13) {
		a.somar(u, at, d, domain.Centesimos(1000_00+100_00*(i%5)))
	}
	for _, url := range []string{urlSemanas(at), urlPagina(at)} {
		corpo := strings.ToLower(esperarStatus(t, a.req("GET", url, nil, opcoes{}), http.StatusOK))
		for _, proibido := range []string{"melhor", "pior", "estável", "tendência", "%</", "% ", "perigo"} {
			if i := strings.Index(acessoOuTudo(corpo, url == urlPagina(at)), proibido); i >= 0 {
				t.Errorf("%s: %q em %q", url, proibido, corpo[max(0, i-40):i+20])
			}
		}
	}
	corpo := esperarStatus(t, a.req("GET", urlSemanas(at), nil, opcoes{}), http.StatusOK)
	// Quantidade: dias, total na unidade e média.
	contem(t, corpo, "28 dias</span>", " ml</span>", "média 1.", "Meta cumprida em 0 de 56 dias")
}

func acessoOuTudo(corpo string, soAcesso bool) string {
	if !soAcesso {
		i := strings.Index(corpo, "<main")
		return corpo[i:]
	}
	m := reAcesso.FindStringSubmatch(corpo)
	if m == nil {
		return ""
	}
	return m[1]
}

// Sim/não: os blocos só com os dias, sem total nem média.
func TestSemanas_SimNaoSoDias(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	a.marcar(u, at, dias(out01, dez13)...)
	corpo := esperarStatus(t, a.req("GET", urlSemanas(at), nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `<span class="blocos-parte">28 dias</span>`)
	naoContem(t, corpo, "média", "blocos-sep")
}

// 404 para atividade inexistente ou de outro usuário.
func TestSemanas_NaoEncontrada(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	outro, err := a.store.SalvarUsuario(t.Context(), "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	daBia := a.diaria(outro, "Da Bia")
	for _, url := range []string{"/atividades/999999/semanas", urlSemanas(daBia), "/atividades/abc/semanas"} {
		esperarStatus(t, a.req("GET", url, nil, opcoes{}), http.StatusNotFound)
	}
	esperarStatus(t, a.req("GET", urlSemanas(at), nil, opcoes{}), http.StatusOK)
}

// Corrigir um dia passado atualiza a linha por OOB, inclusive quando ela
// passa a existir e quando some (o contêiner vem sempre).
func TestSemanas_OOBAoCorrigirDia(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	a.marcar(u, at, dias(nov23, dez13)...) // 3 semanas: começando
	oob := `<div id="acesso-semanas" class="acesso-semanas" hx-swap-oob="true">`

	// 09/11 vira o primeiro registro: 5 semanas, a linha passa a existir.
	corpo := esperarStatus(t, a.req("POST", urlDia(at, "2026-11-09"), url.Values{"feito": {"1"}, "origem": {"folha"}}, daAtividade(at)), http.StatusOK)
	contem(t, corpo, oob)
	contem(t, acessoDe(t, corpo), "Últimas 5 semanas", "Meta cumprida em 22 de 35 dias")

	// Desfeito: volta a começando, a linha some (o contêiner fica, vazio).
	corpo = esperarStatus(t, a.req("POST", urlDia(at, "2026-11-09"), url.Values{"feito": {"0"}, "origem": {"folha"}}, daAtividade(at)), http.StatusOK)
	contem(t, corpo, oob+"</div>")
}

// Desarquivar a partir de /semanas continua em /semanas, sem a faixa.
func TestSemanas_Desarquivar(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	a.arquivar(u, at)
	form := url.Values{"voltar": {"semanas"}}
	esperarRedirect(t, a.req("POST", "/atividades/"+itoa(at.ID)+"/desarquivar", form, opcoes{}), false, urlSemanas(at))
	a.arquivar(u, at)
	esperarRedirect(t, a.req("POST", "/atividades/"+itoa(at.ID)+"/desarquivar", form, opcoes{htmx: true}), true, urlSemanas(at))
	naoContem(t, esperarStatus(t, a.req("GET", urlSemanas(at), nil, opcoes{}), http.StatusOK), "Atividade arquivada")
}

// Contagem: dias, total e média na unidade cadastrada.
func TestSemanas_Contagem(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criarCom(u, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "DIARIA", AlvoDia: "8"})
	a.totalEm(u, at, 8_00, dias(out01, dez13)...)
	corpo := esperarStatus(t, a.req("GET", urlSemanas(at), nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "28 dias</span>", "224 copos</span>", "média 8 copos</span>", "Meta cumprida em 56 de 56 dias")
}

// A recarga do calendário (depois de um check-in) leva a linha por OOB; a
// troca de mês, não: a linha não depende do mês exibido.
func TestSemanas_OOBNaRecargaDoCalendario(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	a.marcar(u, at, dias(out01, dez13)...)
	pedir := func(gatilho string) string {
		return esperarStatus(t, a.req("GET", urlPagina(at), nil, opcoes{htmx: true,
			cabec: map[string]string{"HX-Target": "calendario-corpo", "HX-Trigger": gatilho}}), http.StatusOK)
	}
	corpo := pedir("calendario-corpo")
	contem(t, corpo, `<div id="acesso-semanas" class="acesso-semanas" hx-swap-oob="true">`)
	contem(t, acessoDe(t, corpo), "Meta cumprida em 56 de 56 dias")
	naoContem(t, pedir("mes-anterior"), "acesso-semanas")
}
