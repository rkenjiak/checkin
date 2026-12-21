package handlers_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"checkin/internal/domain"
)

// Editor de dia (RF-12, CI-23). No relógio dos testes, hoje = terça 15/12/2026.

func urlDia(at domain.Atividade, d string) string {
	return "/atividades/" + itoa(at.ID) + "/dias/" + d
}

func urlPagina(at domain.Atividade) string { return "/atividades/" + itoa(at.ID) }

// daAtividade é o pedido htmx feito da página da atividade (HX-Current-URL).
func daAtividade(at domain.Atividade) opcoes {
	return opcoes{htmx: true, cabec: map[string]string{"HX-Current-URL": "http://exemplo.com" + urlPagina(at) + "?mes=2026-12"}}
}

func formTotal(total string) url.Values { return url.Values{"total": {total}, "origem": {"folha"}} }

// Datas: de 2000-01-01 a hoje, inclusive antes da criação (01/12); futuro,
// antes de 2000 e formato inválido → 404, no GET e no POST.
func TestEditorDia_LimitesDeData(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	for _, d := range []string{"2026-12-15", "2026-12-14", "2026-11-30", "2000-01-01"} {
		esperarStatus(t, a.req("GET", urlDia(at, d), nil, opcoes{}), http.StatusOK)
		esperarStatus(t, a.req("GET", urlDia(at, d), nil, opcoes{htmx: true}), http.StatusOK)
	}
	for _, d := range []string{"2026-12-16", "2027-01-01", "1999-12-31", "2026-13-01", "2026-02-30", "15-12-2026", "hoje", ""} {
		esperarStatus(t, a.req("GET", urlDia(at, d), nil, opcoes{}), http.StatusNotFound)
		esperarStatus(t, a.req("POST", urlDia(at, d), url.Values{"feito": {"1"}}, opcoes{}), http.StatusNotFound)
	}
	if v := a.valorEm(u, at, domain.NovaData(2026, 12, 16)); v != 0 {
		t.Errorf("gravou no futuro: %v", v)
	}
}

// Atividade de outro usuário (ou inexistente) → 404, sem vazar o nome, e
// nada gravado.
func TestEditorDia_OutroUsuario404(t *testing.T) {
	a, ana := novoApp(t, false)
	bia, err := a.store.SalvarUsuario(context.Background(), "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	at := a.criarCom(ana, domain.EntradaAtividade{Nome: "Diário da Ana", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	for _, htmx := range []bool{false, true} {
		o := opcoes{usuario: &bia, htmx: htmx}
		naoContem(t, esperarStatus(t, a.req("GET", urlDia(at, "2026-12-14"), nil, o), http.StatusNotFound), "Diário da Ana")
		naoContem(t, esperarStatus(t, a.req("POST", urlDia(at, "2026-12-14"), url.Values{"feito": {"1"}}, o), http.StatusNotFound), "Diário da Ana")
	}
	esperarStatus(t, a.req("GET", "/atividades/999/dias/2026-12-14", nil, opcoes{usuario: &ana}), http.StatusNotFound)
	if v := a.valorEm(ana, at, dia14); v != 0 {
		t.Errorf("outro usuário gravou: %v", v)
	}
}

// Arquivada é somente leitura: 422 no GET e no POST (com htmx, a folha não
// abre: HX-Reswap none + aviso de erro; de dentro da folha, #folha-erro).
func TestEditorDia_Arquivada422(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	a.arquivar(u, at)
	contem(t, esperarStatus(t, a.req("GET", urlDia(at, "2026-12-14"), nil, opcoes{}), http.StatusUnprocessableEntity),
		"Desarquive a atividade para registrar.")
	res := a.req("GET", urlDia(at, "2026-12-14"), nil, opcoes{htmx: true})
	contem(t, esperarStatus(t, res, http.StatusUnprocessableEntity), `hx-swap-oob="beforeend:#avisos-erro"`)
	if res.Header.Get("HX-Reswap") != "none" {
		t.Errorf("HX-Reswap = %q, quero none", res.Header.Get("HX-Reswap"))
	}
	f := url.Values{"feito": {"1"}, "origem": {"folha"}}
	contem(t, esperarStatus(t, a.req("POST", urlDia(at, "2026-12-14"), f, opcoes{htmx: true}), http.StatusUnprocessableEntity),
		`id="folha-erro" hx-swap-oob="innerHTML"`)
	esperarStatus(t, a.req("POST", urlDia(at, "2026-12-14"), f, opcoes{}), http.StatusUnprocessableEntity)
	if v := a.valorEm(u, at, dia14); v != 0 {
		t.Errorf("arquivada gravou: %v", v)
	}
}

// Sim/não: o interruptor (role="switch", 1 toque) grava o estado pedido; a
// resposta da página da atividade traz calendário, números e bloco Hoje por
// OOB, sem o resumo da Hoje (oobErrorNoTarget) e sem recarga dupla.
func TestEditorDia_SimNao(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	folha := esperarStatus(t, a.req("GET", urlDia(at, "2026-12-14"), nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, folha, `id="folha-titulo"`, "Academia · seg, 14 dez", `id="folha-descricao"`, "Meta: todo dia",
		`role="switch" aria-checked="false"`, "Feito em seg, 14 dez", `name="feito" value="1"`,
		`hx-post="/atividades/`+itoa(at.ID)+`/dias/2026-12-14"`, `hx-swap="none"`, `name="origem" value="folha"`)
	naoContem(t, folha, "<html", `name="total"`)

	a.consultas.Store(0)
	res := a.req("POST", urlDia(at, "2026-12-14"), url.Values{"feito": {"1"}, "origem": {"folha"}}, daAtividade(at))
	corpo := esperarStatus(t, res, http.StatusOK)
	if n := a.consultas.Load(); n > 4 {
		t.Errorf("salvar o dia: %d consultas (quero ≤ 4)", n)
	}
	if v := a.valorEm(u, at, dia14); v != domain.ValorFeito {
		t.Errorf("14/12 = %v, quero feito", v)
	}
	contem(t, corpo,
		`id="calendario-corpo"`, `id="numeros-atividade" aria-label="Números" hx-swap-oob="true"`,
		`id="hoje-atividade" aria-labelledby="bloco-hoje" class="space-y-2" hx-swap-oob="true"`,
		`aria-label="14 de dezembro, segunda-feira: feito"`, `id="dia-2026-12-14"`)
	if !strings.Contains(corpo, `hx-swap-oob="true"`) || strings.Contains(corpo, "resumo-hoje") || strings.Contains(corpo, "<html") {
		t.Errorf("resposta OOB inesperada:\n%s", corpo)
	}
	if res.Header.Get("HX-Trigger") != "" {
		t.Errorf("HX-Trigger = %q: o calendário já vai por OOB", res.Header.Get("HX-Trigger"))
	}

	// O interruptor reflete o estado: desligar grava 0.
	folha = esperarStatus(t, a.req("GET", urlDia(at, "2026-12-14"), nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, folha, `role="switch" aria-checked="true"`, `name="feito" value="0"`)
	esperarStatus(t, a.req("POST", urlDia(at, "2026-12-14"), url.Values{"feito": {"0"}}, daAtividade(at)), http.StatusOK)
	if v := a.valorEm(u, at, dia14); v != 0 {
		t.Errorf("14/12 = %v, quero 0", v)
	}
	esperarStatus(t, a.req("POST", urlDia(at, "2026-12-14"), url.Values{"feito": {"talvez"}}, daAtividade(at)), http.StatusUnprocessableEntity)
}

// Contagem: [−] n [+] (os botões só com JS) e o total gravado, não somado.
func TestEditorDia_Contagem(t *testing.T) {
	a, u := novoApp(t, true)
	copos := a.criarCom(u, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "DIARIA", AlvoDia: "8",
		ValoresRapidos: []string{"2"}})
	a.somar(u, copos, dia14, 3_00)
	folha := esperarStatus(t, a.req("GET", urlDia(copos, "2026-12-14"), nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, folha, "Total do dia", `data-stepper`, `data-passo="-1"`, `data-passo="1"`, `type="number"`,
		`min="0"`, `max="999999"`, `value="3"`, "Meta: 8 copos por dia", "autofocus", erroTotalOculto)
	naoContem(t, folha, "Zerar dia", "data-somar", `role="switch"`, "aria-invalid")
	contem(t, esperarStatus(t, a.req("POST", urlDia(copos, "2026-12-14"), formTotal("1,5"), daAtividade(copos)), http.StatusUnprocessableEntity),
		erroTotalVisivel("Use um número inteiro."), `aria-invalid="true"`, `aria-describedby="total-dia-erro"`)

	esperarStatus(t, a.req("POST", urlDia(copos, "2026-12-14"), formTotal("7"), daAtividade(copos)), http.StatusOK)
	if v := a.valorEm(u, copos, dia14); v != 7_00 {
		t.Errorf("14/12 = %v, quero 7", v)
	}
	esperarStatus(t, a.req("POST", urlDia(copos, "2026-12-14"), formTotal("0"), daAtividade(copos)), http.StatusOK)
	if v := a.valorEm(u, copos, dia14); v != 0 {
		t.Errorf("14/12 = %v, quero 0", v)
	}
}

// erroTotalOculto é o erro do "Total do dia" sem erro: no HTML, escondido.
const erroTotalOculto = `<p id="total-dia-erro" class="erro-campo" role="alert" hidden></p>`

// erroTotalVisivel é o mesmo elemento no 422, com a mensagem.
func erroTotalVisivel(msg string) string {
	return `<p id="total-dia-erro" class="erro-campo" role="alert">` + msg + `</p>`
}

// Quantidade: "Total do dia" + valores rápidos (somam no campo, só com JS)
// + [Zerar dia] (com registro), num formulário à parte para o Enter salvar.
func TestEditorDia_QuantidadeEZerar(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	vazio := esperarStatus(t, a.req("GET", urlDia(agua, "2026-12-13"), nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, vazio, "Total do dia", `inputmode="decimal"`, `placeholder="0"`, `value=""`, `data-somas="total-dia"`,
		`data-somar="250"`, `aria-label="Somar 250 ml ao total do dia"`, "+1.000 ml", "Meta: 2.000 ml por dia",
		// O erro já está na página, oculto, e as mensagens do domínio vão no
		// grupo dos valores rápidos (o app.js só as copia).
		erroTotalOculto, `data-maximo="99999999"`,
		`data-erro-numero="Informe um número, como 5 ou 5,2."`,
		`data-erro-casas="Use no máximo 2 casas decimais."`,
		`data-erro-intervalo="Use um valor de 0 a 999.999,99."`)
	naoContem(t, vazio, "Zerar dia", "aria-invalid", "aria-describedby=\"total-dia-erro\"")

	esperarStatus(t, a.req("POST", urlDia(agua, "2026-12-13"), formTotal("1.250,5"), daAtividade(agua)), http.StatusOK)
	if v := a.valorEm(u, agua, dia14.SomarDias(-1)); v != 1250_50 {
		t.Errorf("13/12 = %v, quero 1.250,5", v)
	}
	folha := esperarStatus(t, a.req("GET", urlDia(agua, "2026-12-13"), nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, folha, `value="1250,5"`, "Zerar dia", `form="zerar-dia"`, `id="zerar-dia"`, `name="acao" value="zerar"`)

	// Zerar ignora o campo.
	f := url.Values{"acao": {"zerar"}, "total": {"lixo"}}
	esperarStatus(t, a.req("POST", urlDia(agua, "2026-12-13"), f, daAtividade(agua)), http.StatusOK)
	if v := a.valorEm(u, agua, dia14.SomarDias(-1)); v != 0 {
		t.Errorf("13/12 = %v, quero 0 depois de Zerar dia", v)
	}
}

// Total inválido: 422 com o erro no campo, na folha (htmx: troca o conteúdo
// e ela fica aberta) ou na página sem JS (com o voltar); nada gravado.
func TestEditorDia_TotalInvalido(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	res := a.req("POST", urlDia(agua, "2026-12-14"), formTotal("1,555"), daAtividade(agua))
	corpo := esperarStatus(t, res, http.StatusUnprocessableEntity)
	contem(t, corpo, `id="folha-titulo"`, erroTotalVisivel("Use no máximo 2 casas decimais."), `aria-invalid="true"`,
		`aria-describedby="total-dia-erro"`, `value="1,555"`)
	if res.Header.Get("HX-Retarget") != "#folha-conteudo" || res.Header.Get("HX-Reswap") != "innerHTML" {
		t.Errorf("HX-Retarget/Reswap = %q/%q", res.Header.Get("HX-Retarget"), res.Header.Get("HX-Reswap"))
	}

	f := url.Values{"total": {""}, "voltar": {urlPagina(agua)}}
	corpo = esperarStatus(t, a.req("POST", urlDia(agua, "2026-12-14"), f, opcoes{}), http.StatusUnprocessableEntity)
	contem(t, corpo, "<html", erroTotalVisivel("Informe o total do dia."), `aria-invalid="true"`,
		`aria-describedby="total-dia-erro"`, `name="voltar" value="`+urlPagina(agua)+`"`)
	if v := a.valorEm(u, agua, dia14); v != 0 {
		t.Errorf("gravou com total inválido: %v", v)
	}
}

// E7 de ponta a ponta: 10–14/12 com 2.000 ml, exceto 11/12 (1.800); hoje
// pendente → sequência 3. Definir 11/12 = 2.000 religa 10–14 → 5, com o
// aviso "Sequência recuperada" (htmx: OOB; sem JS: ?aviso= na página).
func TestEditorDia_SequenciaRecuperada(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	for d := domain.NovaData(2026, 12, 10); !d.Depois(dia14); d = d.SomarDias(1) {
		a.somar(u, agua, d, 2000_00)
	}
	onze := domain.NovaData(2026, 12, 11)
	if _, err := a.store.DefinirCheckin(context.Background(), u.ID, agua.ID, onze, 1800_00); err != nil {
		t.Fatal(err)
	}
	contem(t, esperarStatus(t, a.req("GET", urlPagina(agua), nil, opcoes{}), http.StatusOK), "3 dias")

	corpo := esperarStatus(t, a.req("POST", urlDia(agua, "2026-12-11"), formTotal("2000"), daAtividade(agua)), http.StatusOK)
	contem(t, corpo, `hx-swap-oob="beforeend:#avisos"`, "Sequência recuperada: 5 dias",
		`aria-label="11 de dezembro, sexta-feira: feito, 2.000 de 2.000 ml"`, "5 dias")

	// Mexer de novo sem religar nada: sem aviso.
	corpo = esperarStatus(t, a.req("POST", urlDia(agua, "2026-12-11"), formTotal("2100"), daAtividade(agua)), http.StatusOK)
	naoContem(t, corpo, "Sequência recuperada", "#avisos")

	// Sem JS: quebrar e religar volta para o calendário com o aviso.
	esperarStatus(t, a.req("POST", urlDia(agua, "2026-12-11"), url.Values{"acao": {"zerar"}}, opcoes{}), http.StatusSeeOther)
	res := a.req("POST", urlDia(agua, "2026-12-11"), url.Values{"total": {"2000"}}, opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
	loc := res.Header.Get("Location")
	if loc != urlPagina(agua)+"?aviso=sequencia-recuperada" {
		t.Fatalf("Location = %q", loc)
	}
	contem(t, esperarStatus(t, a.req("GET", loc, nil, opcoes{}), http.StatusOK), "Sequência recuperada: 5 dias")
	// O ?aviso= sozinho, sem sequência, não inventa nada.
	outra := a.diaria(u, "Ler")
	naoContem(t, esperarStatus(t, a.req("GET", urlPagina(outra)+"?aviso=sequencia-recuperada", nil, opcoes{}), http.StatusOK),
		"Sequência recuperada")
}

// E12: atividade criada hoje (15/12), diária sim/não, sem sequencia_desde;
// registros retroativos em 12, 13 e 14/12 (antes da criação) são aceitos e
// o início da avaliação recua: sequência 3, sem "recuperada" (só estende).
func TestEditorDia_AntesDaCriacao(t *testing.T) {
	a, u := novoApp(t, true)
	d, erros := domain.ValidarAtividade(domain.EntradaAtividade{Nome: "Meditar", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	if erros != nil {
		t.Fatal(erros)
	}
	at, err := a.store.CriarAtividade(context.Background(), u.ID, d, dia15)
	if err != nil {
		t.Fatal(err)
	}
	var corpo string
	for _, dia := range []string{"2026-12-14", "2026-12-13", "2026-12-12"} {
		corpo = esperarStatus(t, a.req("POST", urlDia(at, dia), url.Values{"feito": {"1"}}, daAtividade(at)), http.StatusOK)
		naoContem(t, corpo, "Sequência recuperada")
	}
	contem(t, corpo, "3 dias", `aria-label="12 de dezembro, sábado: feito"`)
	contem(t, esperarStatus(t, a.req("GET", urlPagina(at), nil, opcoes{}), http.StatusOK), "3 dias")
}

// Sem JS: o salvar volta para o calendário no mês do dia (o mês de hoje sem
// ?mes=), ou para o voltar local; outro site é ignorado.
func TestEditorDia_SemJSVoltaParaOCalendario(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	pagina := esperarStatus(t, a.req("GET", urlDia(at, "2026-11-30"), nil, opcoes{}), http.StatusOK)
	contem(t, pagina, "<html", "<h1", "Academia · seg, 30 nov", `href="`+urlPagina(at)+`?mes=2026-11"`, `role="switch"`)
	naoContem(t, pagina, "hx-post", `name="origem"`)

	casos := []struct{ dia, voltar, quer string }{
		{"2026-11-30", "", urlPagina(at) + "?mes=2026-11"},
		{"2025-12-31", "", urlPagina(at) + "?mes=2025-12"},
		{"2026-12-14", "", urlPagina(at)},
		{"2026-12-14", "/?data=2026-12-14", "/?data=2026-12-14"},
		{"2026-12-14", "https://mal.exemplo/", urlPagina(at)},
	}
	for _, c := range casos {
		f := url.Values{"feito": {"1"}}
		if c.voltar != "" {
			f.Set("voltar", c.voltar)
		}
		res := a.req("POST", urlDia(at, c.dia), f, opcoes{})
		esperarStatus(t, res, http.StatusSeeOther)
		if loc := res.Header.Get("Location"); loc != c.quer {
			t.Errorf("%s voltar=%q: Location = %q, quero %q", c.dia, c.voltar, loc, c.quer)
		}
	}
	// Fora do ano de hoje, o título leva o ano.
	contem(t, esperarStatus(t, a.req("GET", urlDia(at, "2025-12-31"), nil, opcoes{}), http.StatusOK), "Academia · qua, 31 dez 2025")
}

// O calendário abre o dia na folha (htmx) e, sem JS, como página; o salvar
// de fora da página da atividade não manda OOB sem alvo: só checkin-gravado.
func TestEditorDia_CalendarioAbreNaFolha(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	corpo := esperarStatus(t, a.req("GET", urlPagina(at), nil, opcoes{}), http.StatusOK)
	contem(t, corpo, `href="`+urlDia(at, "2026-12-14")+`"`, `hx-get="`+urlDia(at, "2026-12-14")+`"`,
		`hx-target="#folha-conteudo"`, `id="dia-2026-12-14"`, `id="folha"`)

	res := a.req("POST", urlDia(at, "2026-12-14"), url.Values{"feito": {"1"}},
		opcoes{htmx: true, cabec: map[string]string{"HX-Current-URL": "http://exemplo.com/"}})
	if corpo := esperarStatus(t, res, http.StatusNoContent); corpo != "" {
		t.Errorf("corpo = %q, quero vazio", corpo)
	}
	if res.Header.Get("HX-Trigger") != "checkin-gravado" {
		t.Errorf("HX-Trigger = %q", res.Header.Get("HX-Trigger"))
	}
}
