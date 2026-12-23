package handlers_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"checkin/internal/domain"
)

// No relógio dos testes, hoje é terça, 15/12: a Hoje navega de 08/12
// (hoje−7) a 15/12 (RF-12).
var (
	dia08 = domain.NovaData(2026, 12, 8)
	dia12 = domain.NovaData(2026, 12, 12)
)

// RF-12: ‹ › por /?data= de hoje−7 a hoje; › desabilitado em hoje e ‹ em
// hoje−7; fora de hoje, o título vira "Ontem"/"Há N dias", a data fica no
// subtítulo e aparece a faixa "Editando …".
func TestHoje_NavegarLimites(t *testing.T) {
	a, u := novoApp(t, true)
	a.diaria(u, "Academia")

	casos := []struct {
		nome, url string
		contem    []string
		naoContem []string
	}{
		{
			nome:      "hoje",
			url:       "/",
			contem:    []string{"<title>Hoje · CheckIn</title>", ">Hoje</h1>", ">Terça, 15 de dezembro</p>", `href="/?data=2026-12-14" aria-label="Dia anterior, Segunda, 14 de dezembro"`, `role="link" aria-disabled="true" aria-label="Dia seguinte"`},
			naoContem: []string{"Editando", "Voltar para hoje", `name="voltar"`},
		},
		{
			nome:      "hoje pela data",
			url:       "/?data=2026-12-15",
			contem:    []string{">Hoje</h1>", `aria-disabled="true" aria-label="Dia seguinte"`},
			naoContem: []string{"Editando"},
		},
		{
			nome: "ontem",
			url:  "/?data=2026-12-14",
			contem: []string{"<title>Ontem · CheckIn</title>", ">Ontem</h1>", ">Segunda, 14 de dezembro</p>", "Editando seg, 14 dez", `href="/"`, "Voltar para hoje",
				`href="/?data=2026-12-13" aria-label="Dia anterior, Domingo, 13 de dezembro"`,
				`href="/" aria-label="Dia seguinte, hoje"`,
				`name="data" value="2026-12-14"`, `name="voltar" value="/?data=2026-12-14"`, `aria-label="Academia feita em 14/12"`},
			naoContem: []string{">Hoje</h1>", `aria-disabled="true"`, `name="data" value="2026-12-15"`},
		},
		{
			nome: "hoje−7",
			url:  "/?data=2026-12-08",
			contem: []string{"<title>Há 7 dias · CheckIn</title>", ">Há 7 dias</h1>", ">Terça, 8 de dezembro</p>", "Editando ter, 8 dez",
				`role="link" aria-disabled="true" aria-label="Dia anterior"`,
				`href="/?data=2026-12-09" aria-label="Dia seguinte, Quarta, 9 de dezembro"`,
				`name="data" value="2026-12-08"`},
		},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			corpo := esperarStatus(t, a.req("GET", c.url, nil, opcoes{}), http.StatusOK)
			contem(t, corpo, c.contem...)
			naoContem(t, corpo, c.naoContem...)
			// O <body data-hoje> é sempre a data real: a virada do dia
			// (app.js) leva para / mesmo em /?data=….
			contem(t, corpo, `data-hoje="2026-12-15"`)
		})
	}
}

// #128: no HTML (e para o leitor de tela) a ordem é ‹, título, › em todos os
// dias, cada seta com a classe do seu lado, também desabilitada. Sem
// atividades, a Hoje não tem setas.
func TestHoje_SetasEmVoltaDoTitulo(t *testing.T) {
	a, u := novoApp(t, true)
	naoContem(t, esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK), "botao-nav-")

	a.diaria(u, "Academia")
	for _, url := range []string{"/", "/?data=2026-12-14", "/?data=2026-12-08"} {
		corpo := esperarStatus(t, a.req("GET", url, nil, opcoes{}), http.StatusOK)
		pos := -1
		for _, trecho := range []string{
			`class="botao botao-fantasma botao-nav-dia botao-nav-anterior"`, "</h1>",
			`class="botao botao-fantasma botao-nav-dia botao-nav-proximo"`,
		} {
			if n := strings.Count(corpo, trecho); n != 1 {
				t.Errorf("%s: %q aparece %d vezes, quero 1", url, trecho, n)
			}
			i := strings.Index(corpo, trecho)
			if i < pos {
				t.Errorf("%s: %q fora de ordem (quero ‹, título, ›)", url, trecho)
			}
			pos = i
		}
	}
}

// RF-12: data futura, além de 7 dias ou inválida na URL → 303 para /.
func TestHoje_DataForaDaJanelaRedireciona(t *testing.T) {
	a, u := novoApp(t, true)
	a.diaria(u, "Academia")
	for _, data := range []string{"2026-12-07", "2026-12-16", "2027-01-01", "2025-12-15", "2026-02-30", "15/12/2026", "ontem", "2026-12-1"} {
		res := a.req("GET", "/?data="+url.QueryEscape(data), nil, opcoes{})
		esperarStatus(t, res, http.StatusSeeOther)
		if loc := res.Header.Get("Location"); loc != "/" {
			t.Errorf("?data=%s: Location = %q, quero /", data, loc)
		}
	}
}

// Fora de hoje, seções, progresso e resumo são do dia escolhido, com a meta
// da época (RN-14); a sequência continua a de hoje.
func TestHoje_DiaPassadoSecoesResumoEMetaDaEpoca(t *testing.T) {
	a, u := novoApp(t, true)
	academia := a.diaria(u, "Academia")
	corrida := a.criarCom(u, domain.EntradaAtividade{Nome: "Corrida", Tipo: "SIM_NAO", ModoMeta: "DIAS_FIXOS", DiasSemana: []string{"0"}}) // seg
	contagem := func(alvo string) domain.EntradaAtividade {
		return domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "DIARIA", AlvoDia: alvo}
	}
	copos := a.criarCom(u, contagem("6"))
	a.somar(u, copos, dia14, 6_00)
	a.mudarMeta(u, copos, contagem("8"), dia15)
	a.marcar(u, academia, dia14)
	a.marcar(u, corrida, dia14)

	hoje := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, hoje, "0 de 2 feitas", "0 de 8 copos", "Fora de hoje (1)")
	if strings.Index(hoje, "Corrida") < strings.Index(hoje, "<details") {
		t.Error("em 15/12 (ter), Corrida (seg) deveria estar em Fora de hoje")
	}

	ontem := esperarStatus(t, a.req("GET", "/?data=2026-12-14", nil, opcoes{}), http.StatusOK)
	contem(t, ontem, "Tudo feito ✓", "6 de 6 copos", "Feito em 14/12")
	naoContem(t, ontem, "Fora de hoje", "Fora deste dia", "de 8 copos", "Tudo feito hoje")
	if !strings.Contains(ontem, `id="atividade-`+itoa(corrida.ID)+`"`) {
		t.Error("em 14/12 (seg), Corrida deveria estar em Para este dia")
	}
	// A sequência é a de agora: hoje ainda não feito, 1 dia (em risco).
	contem(t, ontem, "1 dia")

	dia13 := esperarStatus(t, a.req("GET", "/?data=2026-12-13", nil, opcoes{}), http.StatusOK)
	contem(t, dia13, "0 de 2 feitas", "0 de 6 copos", "Fora deste dia (1)")
}

// Sem JS, o check-in de um dia passado grava naquela data e volta para a
// Hoje daquele dia, com a confirmação "feito em 14/12 (ontem)".
func TestCheckin_DiaPassadoSemJS(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")

	form := formCheckin("1", dia14)
	form.Set("voltar", "/?data=2026-12-14")
	res := a.req("POST", urlCheckin(at), form, opcoes{})
	esperarStatus(t, res, http.StatusSeeOther)
	loc := res.Header.Get("Location")
	if loc != "/?aviso=checkin."+itoa(at.ID)+".definir.100.2026-12-14&data=2026-12-14" {
		t.Fatalf("Location = %q", loc)
	}
	if v := a.valorEm(u, at, dia14); v != domain.ValorFeito {
		t.Errorf("valor em 14/12 = %d, quero 100", v)
	}
	if v := a.valorEm(u, at, dia15); v != 0 {
		t.Errorf("hoje não deveria mudar: %d", v)
	}
	corpo := esperarStatus(t, a.req("GET", loc, nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Academia · feito em 14/12 (ontem)", "Editando seg, 14 dez", "Tudo feito ✓")
}

// Com htmx, o check-in num dos últimos dias grava na data enviada e o card
// devolvido é o daquele dia; data futura ou anterior a 2000-01-01 (RN-07)
// → 422 sem gravar.
func TestCheckin_DiaPassadoHTMXEJanela(t *testing.T) {
	a, u := novoApp(t, true)
	copos := a.criarCom(u, domain.EntradaAtividade{
		Nome: "Copos", Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "DIARIA", AlvoDia: "8",
	})

	for _, d := range []domain.Data{dia08, dia12, dia14} {
		corpo := esperarStatus(t, a.req("POST", urlCheckin(copos), formValor("somar", "2", d), opcoes{htmx: true}), http.StatusOK)
		contem(t, corpo, "2 de 8 copos", `name="data" value="`+d.String()+`"`)
		if v := a.valorEm(u, copos, d); v != 2_00 {
			t.Errorf("valor em %s = %d, quero 200", d, v)
		}
	}
	if v := a.valorEm(u, copos, dia15); v != 0 {
		t.Errorf("hoje não deveria mudar: %d", v)
	}

	for _, data := range []string{"2026-12-16", "1999-12-31", "2026-02-30", ""} {
		form := url.Values{"acao": {"somar"}, "valor": {"1"}, "data": {data}}
		corpo := esperarStatus(t, a.req("POST", urlCheckin(copos), form, opcoes{htmx: true}), http.StatusUnprocessableEntity)
		contem(t, corpo, `hx-swap-oob="beforeend:#avisos-erro"`)
	}
	if v := a.valorEm(u, copos, domain.NovaData(2026, 12, 16)); v != 0 {
		t.Errorf("data futura gravou %d", v)
	}
	if v := a.valorEm(u, copos, dia15); v != 0 {
		t.Errorf("POST recusado gravou hoje: %d", v)
	}
}

// RNF-04: a Hoje de um dia passado lê o mesmo que a de hoje (≤ 3 consultas).
func TestHoje_DiaPassadoMesmasConsultas(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	a.marcar(u, at, dia12, dia14)
	medir := func(caminho string) int64 {
		a.consultas.Store(0)
		esperarStatus(t, a.req("GET", caminho, nil, opcoes{}), http.StatusOK)
		return a.consultas.Load()
	}
	if hoje, ontem := medir("/"), medir("/?data=2026-12-14"); ontem > 3 || ontem != hoje {
		t.Errorf("consultas: %d em /, %d em /?data= (quero ≤ 3 e iguais)", hoje, ontem)
	}
}

// O resumo conta só "Para hoje" (RN-22) e fica na linha do título dela, fora
// do <h2>; há um só #resumo-hoje por página.
func TestHoje_ResumoNaLinhaDaSecao(t *testing.T) {
	a, u := novoApp(t, true)
	a.diaria(u, "Academia")
	for url, titulo := range map[string]string{"/": "Para hoje", "/?data=2026-12-14": "Para este dia"} {
		corpo := esperarStatus(t, a.req("GET", url, nil, opcoes{}), http.StatusOK)
		contem(t, corpo, titulo+`</h2><p class="text-sm font-medium tabular-nums text-texto-secundario" aria-live="polite" aria-atomic="true"><span id="resumo-hoje">0 de 1 feitas</span></p></div>`)
		if n := strings.Count(corpo, `id="resumo-hoje"`); n != 1 {
			t.Errorf("%s: %d #resumo-hoje, quero 1", url, n)
		}
	}
}

// Dia livre: sem a seção, o resumo do dia é 0 de 0, e registrar ou desfazer
// em "Fora de hoje" (hoje ou num dia que a página já mostrava ontem) não o
// muda. Mas se a meta mudou em outra aba, a atividade pode ter passado para
// "Para hoje" e o check-in da página velha manda o OOB: o alvo existe, vazio.
func TestHoje_DiaLivreResumo(t *testing.T) {
	a, u := novoApp(t, true)
	fixa := func(dia string) domain.EntradaAtividade {
		return domain.EntradaAtividade{Nome: "Corrida", Tipo: "SIM_NAO", ModoMeta: "DIAS_FIXOS", DiasSemana: []string{dia}}
	}
	at := a.criarCom(u, fixa("4")) // sex: fora de seg 14 e ter 15

	for url, data := range map[string]domain.Data{"/": dia15, "/?data=2026-12-14": dia14} {
		corpo := esperarStatus(t, a.req("GET", url, nil, opcoes{}), http.StatusOK)
		contem(t, corpo, "Dia livre por aqui.", `<p class="sr-only" aria-live="polite" aria-atomic="true"><span id="resumo-hoje"></span></p>`)
		if n := strings.Count(corpo, `id="resumo-hoje"`); n != 1 {
			t.Errorf("%s: %d #resumo-hoje, quero 1", url, n)
		}
		for _, feito := range []string{"1", "0"} {
			corpo = esperarStatus(t, a.req("POST", urlCheckin(at), formCheckin(feito, data), opcoes{htmx: true}), http.StatusOK)
			naoContem(t, corpo, `id="resumo-hoje"`)
		}
	}

	a.mudarMeta(u, at, fixa("1"), dia15) // ter, em outra aba
	corpo := esperarStatus(t, a.req("POST", urlCheckin(at), formCheckin("1", dia15), opcoes{htmx: true}), http.StatusOK)
	contem(t, corpo, `<span id="resumo-hoje" hx-swap-oob="innerHTML">Tudo feito hoje ✓</span>`)
}
