package handlers_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"checkin/internal/domain"
)

func formValor(acao, valor string, data domain.Data) url.Values {
	return url.Values{"acao": {acao}, "valor": {valor}, "data": {data.String()}}
}

func urlRegistrar(at domain.Atividade, data domain.Data) string {
	return "/atividades/" + itoa(at.ID) + "/registrar?data=" + data.String()
}

func (a *app) agua(u domain.Usuario) domain.Atividade {
	return a.criarCom(u, domain.EntradaAtividade{
		Nome: "Beber água", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA", AlvoDia: "2000",
		ValoresRapidos: []string{"250", "500", "1000"},
	})
}

func (a *app) somar(u domain.Usuario, at domain.Atividade, d domain.Data, v domain.Centesimos) {
	a.t.Helper()
	if _, err := a.store.SomarCheckin(context.Background(), u.ID, at.ID, d, v); err != nil {
		a.t.Fatal(err)
	}
}

// RF-03 / RF-08: Contagem sem valores rápidos mostra [+1] (e o [−] só com
// total > 0); toques somam todos (fila no card) e o [−] tira 1, piso 0.
func TestCheckin_ContagemSemValoresRapidos(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criarCom(u, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "DIARIA", AlvoDia: "8"})
	id := itoa(at.ID)

	pagina := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, pagina, "0 de 8 copos", `aria-label="Adicionar 1 a Copos"`, `aria-describedby="progresso-`+id+` detalhe-`+id+`"`,
		`>+1</button>`, `name="acao" value="somar"`, `name="valor" value="1"`,
		`hx-target="#corpo-`+id+`"`, `hx-sync="closest article:queue all"`, `<span id="menos-`+id+`" class="contents"><span class="size-11"></span></span>`) // o lugar do [−] fica reservado (#127)
	naoContem(t, pagina, `name="acao" value="subtrair"`, "/registrar") // sem [−] com 0; sem [⋯] sem valores rápidos

	for range 3 {
		esperarRedirect(t, a.req("POST", urlCheckin(at), formValor("somar", "1", dia15), opcoes{}), false, avisoDe(at, "somar", 1_00, dia15))
	}
	corpo := esperarStatus(t, a.req("POST", urlCheckin(at), formValor("somar", "1", dia15), opcoes{htmx: true}), http.StatusOK)
	if !strings.HasPrefix(strings.TrimSpace(corpo), `<a id="corpo-`+id+`"`) {
		t.Errorf("a resposta deveria começar pelo corpo do card (os botões ficam no lugar):\n%s", corpo)
	}
	contem(t, corpo, "4 de 8 copos", `<span id="menos-`+id+`" class="contents" hx-swap-oob="true">`,
		`name="acao" value="subtrair"`, `aria-label="Remover 1 de Copos"`, `hx-sync="this:drop"`, `hx-disabled-elt="this"`)
	// "0 de 1 feitas" antes e depois: o resumo não vai (o aria-live não repete).
	naoContem(t, corpo, "<article", "<html", `id="resumo-hoje"`)

	esperarStatus(t, a.req("POST", urlCheckin(at), formValor("subtrair", "1", dia15), opcoes{htmx: true}), http.StatusOK)
	if v := a.valorEm(u, at, dia15); v != 3_00 {
		t.Errorf("depois do [−], valor = %d, quero 300", v)
	}
	for range 3 {
		esperarRedirect(t, a.req("POST", urlCheckin(at), formValor("subtrair", "1", dia15), opcoes{}), false, avisoDe(at, "subtrair", 1_00, dia15))
	}
	for range 2 { // já em 0: nada tirado, nenhum aviso ("−1" seria mentira)
		esperarRedirect(t, a.req("POST", urlCheckin(at), formValor("subtrair", "1", dia15), opcoes{}), false, "/")
	}
	if v := a.valorEm(u, at, dia15); v != 0 {
		t.Errorf("o [−] não pode deixar negativo: %d", v)
	}
	corpo = esperarStatus(t, a.req("POST", urlCheckin(at), formValor("subtrair", "1", dia15), opcoes{htmx: true}), http.StatusOK)
	contem(t, corpo, `<span id="menos-`+id+`" class="contents" hx-swap-oob="true"><span class="size-11"></span></span>`) // [−] some com 0; o lugar fica
	naoContem(t, corpo, `hx-swap-oob="beforeend:#avisos"`, "−1", "Desfazer", `value="subtrair"`)                         // nada tirado: nenhum aviso
}

// RF-03: Contagem "Questões" com valores rápidos 5 e 10 → [−] [+5] [⋯]; o
// [−] tira sempre 1 (RN-05), não o passo do botão principal.
func TestCheckin_ContagemComValoresRapidos(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criarCom(u, domain.EntradaAtividade{
		Nome: "Questões", Tipo: "CONTAGEM", Unidade: "questões", ModoMeta: "DIARIA", AlvoDia: "40",
		ValoresRapidos: []string{"5", "10"},
	})
	a.somar(u, at, dia15, 20_00)

	pagina := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, pagina, "20 de 40 questões", `>+5</button>`, `aria-label="Adicionar 5 a Questões"`,
		`aria-label="Remover 1 de Questões"`, `href="`+urlRegistrar(at, dia15)+`"`, `hx-get="`+urlRegistrar(at, dia15)+`"`,
		`hx-target="#folha-conteudo"`, `aria-label="Mais valores para Questões"`, `<dialog id="folha"`)
	naoContem(t, pagina, `>+10</button>`) // o 2º valor rápido fica na folha
	// Rótulo longo: a área de ação desce inteira (flex-wrap), sem cortar os chips.
	contem(t, pagina, `class="cartao card-hoje card-hoje-valor"`, `class="card-hoje-acoes"`)

	folha := esperarStatus(t, a.req("GET", urlRegistrar(at, dia15), nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, folha, `>+5</button>`, `>+10</button>`, `inputmode="numeric"`, "Questões · hoje", "20 de 40 questões")
	naoContem(t, folha, "faltam") // faltam 20, mais que o maior valor rápido
	a.somar(u, at, dia15, 17_00)
	folha = esperarStatus(t, a.req("GET", urlRegistrar(at, dia15), nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, folha, ">faltam 3 questões</button>", `name="valor" value="3"`)
	if _, err := a.store.SubtrairCheckin(context.Background(), u.ID, at.ID, dia15, 17_00); err != nil { // volta aos 20
		t.Fatal(err)
	}

	ini := strings.Index(pagina, `<span id="menos-`+itoa(at.ID)+`"`)
	menos := pagina[ini : ini+strings.Index(pagina[ini:], "</span>")]
	contem(t, menos, `name="acao" value="subtrair"`, `name="valor" value="1"`)
	naoContem(t, menos, `name="valor" value="5"`)
	esperarRedirect(t, a.req("POST", urlCheckin(at), formValor("subtrair", "1", dia15), opcoes{}), false, avisoDe(at, "subtrair", 1_00, dia15))
	if v := a.valorEm(u, at, dia15); v != 19_00 {
		t.Errorf("valor = %d, quero 1900", v)
	}
}

// RF-03: Quantidade com valores rápidos → 1º valor como chip primário + [⋯];
// sem valores rápidos → campo inputmode="decimal" + [Adicionar]. Rótulos
// vêm da atividade, nunca de um mapa por unidade.
func TestCheckin_QuantidadeCard(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	cha := a.criarCom(u, domain.EntradaAtividade{
		Nome: "Chá", Tipo: "QUANTIDADE", Unidade: "xícaras", ModoMeta: "DIARIA", AlvoDia: "3", ValoresRapidos: []string{"0,5"},
	})
	corrida := a.criarCom(u, domain.EntradaAtividade{Nome: "Corrida", Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "DIARIA", AlvoDia: "5"})
	a.somar(u, agua, dia15, 1000_00)

	pagina := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, pagina, "1.000 de 2.000 ml", `class="chip-rapido chip-rapido-primario"`, `>+250 ml</button>`,
		`aria-label="Adicionar 250 ml a Beber água"`, `>+0,5 xícaras</button>`, `aria-label="Adicionar 0,5 xícaras a Chá"`,
		`id="valor-`+itoa(corrida.ID)+`"`, `inputmode="decimal"`, "Quanto adicionar a Corrida", "0 de 5 km",
		`href="`+urlRegistrar(cha, dia15)+`"`)
	naoContem(t, pagina, `>+500 ml</button>`, `href="`+urlRegistrar(corrida, dia15)+`"`,
		`name="acao" value="subtrair"`) // Quantidade não tem [−]

	// "1.250 de 2.000 ml" (E11) com a barra decorativa.
	corpo := esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("somar", "250", dia15), opcoes{htmx: true}), http.StatusOK)
	contem(t, corpo, "1.250 de 2.000 ml", `<progress class="barra-progresso" value="125000" max="200000" aria-hidden="true">`)
	naoContem(t, corpo, `id="menos-`)

	// Campo livre do card: "5,2" e "5.2" valem 5,2.
	f := formValor("somar", "5,2", dia15)
	f.Set("origem", "card")
	esperarStatus(t, a.req("POST", urlCheckin(corrida), f, opcoes{htmx: true}), http.StatusOK)
	f.Set("valor", "5.2")
	esperarRedirect(t, a.req("POST", urlCheckin(corrida), f, opcoes{}), false, avisoDe(corrida, "somar", 5_20, dia15))
	if v := a.valorEm(u, corrida, dia15); v != 10_40 {
		t.Errorf("corrida = %d, quero 1040", v)
	}
	pagina = esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, pagina, "10,4 de 5 km ✓") // acima do alvo (RF-09)
	naoContem(t, pagina, "data-limpar")
}

// Campo livre do card: 422 deixa o valor e o erro no formulário; o 200
// seguinte devolve o formulário limpo por OOB (sem o valor inválido, o
// aria-invalid e a mensagem), não só o corpo do card.
func TestCheckin_CampoCardLimpaDepoisDoErro(t *testing.T) {
	a, u := novoApp(t, true)
	corrida := a.criarCom(u, domain.EntradaAtividade{Nome: "Corrida", Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "DIARIA", AlvoDia: "5"})
	id := itoa(corrida.ID)

	f := formValor("somar", "abc", dia15)
	f.Set("origem", "card")
	corpo := esperarStatus(t, a.req("POST", urlCheckin(corrida), f, opcoes{htmx: true}), http.StatusUnprocessableEntity)
	contem(t, corpo, `value="abc"`, `aria-invalid="true"`, `id="valor-`+id+`-campo-erro"`)

	f.Set("valor", "2")
	corpo = esperarStatus(t, a.req("POST", urlCheckin(corrida), f, opcoes{htmx: true}), http.StatusOK)
	if !strings.HasPrefix(strings.TrimSpace(corpo), `<a id="corpo-`+id+`"`) {
		t.Errorf("a resposta deveria começar pelo corpo do card:\n%s", corpo)
	}
	ini := strings.Index(corpo, `<form id="valor-`+id+`"`)
	if ini < 0 {
		t.Fatalf("o campo do card deveria voltar por OOB:\n%s", corpo)
	}
	form := corpo[ini : ini+strings.Index(corpo[ini:], "</form>")]
	contem(t, form, `hx-swap-oob="outerHTML"`, `value=""`, `name="origem" value="card"`)
	naoContem(t, form, "abc", "aria-invalid", "erro-campo")
	contem(t, corpo, "2 de 5 km")

	// Com valores rápidos não há campo no card: nada de OOB dele.
	agua := a.agua(u)
	corpo = esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("somar", "250", dia15), opcoes{htmx: true}), http.StatusOK)
	naoContem(t, corpo, `<form id="valor-`)
}

// RF-09: progresso de Contagem/Quantidade nos modos de meta.
func TestHoje_ProgressoPorModo(t *testing.T) {
	a, u := novoApp(t, true)
	sexta := a.criarCom(u, domain.EntradaAtividade{
		Nome: "Corrida", Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "DIAS_FIXOS", AlvoDia: "5", DiasSemana: []string{"4"},
		ValoresRapidos: []string{"5"},
	})
	extra := a.criarCom(u, domain.EntradaAtividade{
		Nome: "Natação", Tipo: "QUANTIDADE", Unidade: "m", ModoMeta: "DIAS_FIXOS", AlvoDia: "1000", DiasSemana: []string{"4"},
	})
	terca := a.criarCom(u, domain.EntradaAtividade{
		Nome: "Ler", Tipo: "CONTAGEM", Unidade: "páginas", ModoMeta: "DIAS_FIXOS", AlvoDia: "10", DiasSemana: []string{"1"},
	})
	semana := a.criarCom(u, domain.EntradaAtividade{
		Nome: "Questões", Tipo: "CONTAGEM", ModoMeta: "SEMANAL", AlvoDia: "10", VezesSemana: "3",
	})
	batida := a.criarCom(u, domain.EntradaAtividade{
		Nome: "Violão", Tipo: "QUANTIDADE", Unidade: "min", ModoMeta: "SEMANAL", AlvoDia: "30", VezesSemana: "1",
	})
	agua := a.agua(u)
	a.somar(u, extra, dia15, 300_00)
	a.somar(u, terca, dia15, 4_00)
	a.somar(u, semana, dia14, 10_00)
	a.somar(u, semana, dia15, 3_00)
	a.somar(u, batida, dia14, 30_00)
	a.somar(u, agua, dia15, 2300_00)

	pagina := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	card := func(at domain.Atividade) string {
		t.Helper()
		ini := strings.Index(pagina, `<article id="atividade-`+itoa(at.ID)+`"`)
		if ini < 0 {
			t.Fatalf("card de %s ausente", at.Nome)
		}
		fim := strings.Index(pagina[ini:], "</article>")
		return pagina[ini : ini+fim]
	}
	contem(t, card(sexta), "Próxima: sex")
	naoContem(t, card(sexta), "<progress", ">0 de 5 km")  // o maior texto (data-maior) é "50 de 5 km ✓"
	contem(t, card(extra), "300 de 1.000 m", "<progress") // registrou fora do dia: mostra o total
	contem(t, card(terca), "4 de 10 páginas", "<progress")
	contem(t, card(semana), "1 de 3 nesta semana", "Hoje: 3 de 10 vezes")
	contem(t, card(batida), "Meta da semana batida", "Hoje: 0 de 30 min")
	contem(t, card(agua), "2.300 de 2.000 ml ✓")

	// Sem meta: total do dia e os dias no mês, sem barra.
	copos := a.criarCom(u, domain.EntradaAtividade{Nome: "Café", Tipo: "CONTAGEM", Unidade: "xícaras", ModoMeta: "SEM_META"})
	km := a.criarCom(u, domain.EntradaAtividade{Nome: "Pedal", Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "SEM_META", ValoresRapidos: []string{"10"}})
	nada := a.criarCom(u, domain.EntradaAtividade{Nome: "Remo", Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "SEM_META"})
	a.somar(u, copos, dia15, 3_00)
	a.somar(u, km, dia14, 5_00)
	a.somar(u, km, dia15, 12_50)
	pagina = esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, card(copos), "Hoje: 3 xícaras", "1 dia neste mês")
	contem(t, card(km), "Hoje: 12,5 km", "2 dias neste mês")
	contem(t, card(nada), "Nada hoje", "0 dias neste mês")
	for _, at := range []domain.Atividade{copos, km, nada} {
		naoContem(t, card(at), "<progress")
	}
}

// UX §3.3: a folha [⋯] com htmx (só o conteúdo do <dialog>) e sem JS (página):
// cada valor rápido é um submit, "faltam X" quando faltar menos que o maior
// valor rápido, e o campo livre.
func TestRegistrar_Folha(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)

	folha := esperarStatus(t, a.req("GET", urlRegistrar(agua, dia15), nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, folha, `id="folha-titulo"`, "Beber água · hoje", "0 de 2.000 ml",
		`name="valor" value="250"`, `name="valor" value="500"`, `name="valor" value="1000"`,
		`>+250 ml</button>`, `>+1.000 ml</button>`, `aria-label="Adicionar 500 ml a Beber água"`,
		`name="origem" value="folha"`, "ou outro valor", `inputmode="decimal"`, "Adicionar",
		`hx-target="#corpo-`+itoa(agua.ID)+`"`, "data-fechar-folha", `hx-sync="#folha-conteudo:drop"`)
	naoContem(t, folha, `hx-sync="this:drop"`) // chips e campo livre nunca em paralelo
	naoContem(t, folha, "<html", "faltam")

	a.somar(u, agua, dia15, 1250_00)
	folha = esperarStatus(t, a.req("GET", urlRegistrar(agua, dia15), nil, opcoes{htmx: true}), http.StatusOK)
	contem(t, folha, "1.250 de 2.000 ml", ">faltam 750 ml</button>", `name="valor" value="750"`)

	// Um chip da folha registra e devolve o corpo do card.
	f := formValor("somar", "750", dia15)
	f.Set("origem", "folha")
	corpo := esperarStatus(t, a.req("POST", urlCheckin(agua), f, opcoes{htmx: true}), http.StatusOK)
	contem(t, corpo, "2.000 de 2.000 ml", "Tudo feito hoje ✓")

	// Sem JS: página com o mesmo formulário; ontem também.
	pagina := esperarStatus(t, a.req("GET", urlRegistrar(agua, dia14), nil, opcoes{}), http.StatusOK)
	contem(t, pagina, "<html", "Beber água · em 14/12", `name="data" value="2026-12-14"`, `>+250 ml</button>`)
	esperarRedirect(t, a.req("POST", urlCheckin(agua), formValor("somar", "500", dia14), opcoes{}), false, avisoDe(agua, "somar", 500_00, dia14))

	// Recusas. Com htmx, a folha não abre (HX-Reswap: none) e o erro chega
	// como aviso por OOB, nunca text/plain no conteúdo da folha; sem JS, a
	// página de erro.
	esperarStatus(t, a.req("GET", urlRegistrar(a.diaria(u, "Academia"), dia15), nil, opcoes{}), http.StatusNotFound)
	recusas := []struct {
		url, msg string
		antes    func()
	}{
		{urlRegistrar(agua, dia15.SomarDias(1)), "Não dá para registrar no futuro.", func() {}},
		{"/atividades/" + itoa(agua.ID) + "/registrar?data=ontem", "", func() {}},
		{urlRegistrar(agua, dia15), "Desarquive a atividade para registrar.", func() { a.arquivar(u, agua) }},
	}
	for _, c := range recusas {
		c.antes()
		res := a.req("GET", c.url, nil, opcoes{htmx: true})
		corpo := esperarStatus(t, res, http.StatusUnprocessableEntity)
		if res.Header.Get("HX-Reswap") != "none" || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
			t.Errorf("%s (htmx): HX-Reswap=%q Content-Type=%q", c.url, res.Header.Get("HX-Reswap"), res.Header.Get("Content-Type"))
		}
		contem(t, corpo, `hx-swap-oob="beforeend:#avisos-erro"`, c.msg)
		naoContem(t, corpo, "<html", `id="folha-titulo"`)

		corpo = esperarStatus(t, a.req("GET", c.url, nil, opcoes{}), http.StatusUnprocessableEntity)
		contem(t, corpo, "<html", c.msg)
	}
}

// 422 que não é do campo, num pedido feito de dentro da folha (ex.: a
// atividade foi arquivada em outra aba): a mensagem vai para #folha-erro, que
// fica no top layer com a folha aberta, e nada é trocado.
func TestCheckin_ErroNaFolha(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	a.arquivar(u, agua)

	f := formValor("somar", "250", dia15)
	f.Set("origem", "folha")
	res := a.req("POST", urlCheckin(agua), f, opcoes{htmx: true})
	corpo := esperarStatus(t, res, http.StatusUnprocessableEntity)
	if res.Header.Get("HX-Reswap") != "none" || res.Header.Get("HX-Retarget") != "" {
		t.Errorf("HX-Reswap=%q HX-Retarget=%q", res.Header.Get("HX-Reswap"), res.Header.Get("HX-Retarget"))
	}
	contem(t, corpo, `<div id="folha-erro" hx-swap-oob="innerHTML">Desarquive a atividade para registrar.</div>`)
	naoContem(t, corpo, "#avisos-erro")

	// Do card (sem origem=folha), continua no aviso de erro.
	corpo = esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("somar", "250", dia15), opcoes{htmx: true}), http.StatusUnprocessableEntity)
	contem(t, corpo, `hx-swap-oob="beforeend:#avisos-erro"`)
	naoContem(t, corpo, `id="folha-erro"`)
}

// Entrada inválida → 422 com a mensagem onde foi digitada (folha ou card) e
// nada gravado.
func TestCheckin_ValorInvalido(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	corrida := a.criarCom(u, domain.EntradaAtividade{Nome: "Corrida", Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "DIARIA", AlvoDia: "5"})
	copos := a.criarCom(u, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "8"})

	// Na folha, com htmx: troca o conteúdo da folha, com o erro no campo.
	f := formValor("somar", "5,255", dia15)
	f.Set("origem", "folha")
	res := a.req("POST", urlCheckin(agua), f, opcoes{htmx: true})
	corpo := esperarStatus(t, res, http.StatusUnprocessableEntity)
	if res.Header.Get("HX-Retarget") != "#folha-conteudo" || res.Header.Get("HX-Reswap") != "innerHTML" {
		t.Errorf("folha: HX-Retarget=%q HX-Reswap=%q", res.Header.Get("HX-Retarget"), res.Header.Get("HX-Reswap"))
	}
	contem(t, corpo, "Use no máximo 2 casas decimais.", `aria-invalid="true"`, `value="5,255"`, "Beber água · hoje")
	naoContem(t, corpo, "<html")

	// No campo do card, com htmx: troca só aquele formulário.
	f = formValor("somar", "0", dia15)
	f.Set("origem", "card")
	res = a.req("POST", urlCheckin(corrida), f, opcoes{htmx: true})
	corpo = esperarStatus(t, res, http.StatusUnprocessableEntity)
	if res.Header.Get("HX-Retarget") != "#valor-"+itoa(corrida.ID) || res.Header.Get("HX-Reswap") != "outerHTML" {
		t.Errorf("card: HX-Retarget=%q HX-Reswap=%q", res.Header.Get("HX-Retarget"), res.Header.Get("HX-Reswap"))
	}
	if !strings.HasPrefix(strings.TrimSpace(corpo), `<form id="valor-`+itoa(corrida.ID)+`"`) {
		t.Errorf("deveria voltar só o formulário do card:\n%s", corpo)
	}
	contem(t, corpo, "Use um valor de 0,01 a 99.999,99.", `aria-invalid="true"`)

	// Sem JS: a página da folha com a mensagem.
	corpo = esperarStatus(t, a.req("POST", urlCheckin(copos), formValor("somar", "2,5", dia15), opcoes{}), http.StatusUnprocessableEntity)
	contem(t, corpo, "<html", "Use um número inteiro.", "Copos · hoje", `value="2,5"`)

	// Valor forjado num chip (sem campo de origem), com htmx: aviso de erro.
	res = a.req("POST", urlCheckin(copos), formValor("subtrair", "abc", dia15), opcoes{htmx: true})
	corpo = esperarStatus(t, res, http.StatusUnprocessableEntity)
	contem(t, corpo, `hx-swap-oob="beforeend:#avisos-erro"`, "Use um número inteiro.")
	if res.Header.Get("HX-Reswap") != "none" {
		t.Errorf("chip forjado: HX-Reswap = %q", res.Header.Get("HX-Reswap"))
	}

	// Outras recusas: ação de outro tipo, futuro, arquivada.
	casos := []struct {
		alvo domain.Atividade
		form url.Values
		msg  string
	}{
		{agua, formValor("definir", "1", dia15), "Registro inválido."},
		{a.diaria(u, "Academia"), formValor("somar", "1", dia15), "Registro inválido."},
		{agua, formValor("somar", "250", dia15.SomarDias(1)), "Não dá para registrar no futuro."},
		{agua, url.Values{"acao": {"multiplicar"}, "valor": {"2"}, "data": {"2026-12-15"}}, "Registro inválido."},
	}
	for _, c := range casos {
		contem(t, esperarStatus(t, a.req("POST", urlCheckin(c.alvo), c.form, opcoes{}), http.StatusUnprocessableEntity), c.msg)
	}
	a.arquivar(u, copos)
	contem(t, esperarStatus(t, a.req("POST", urlCheckin(copos), formValor("subtrair", "1", dia15), opcoes{}), http.StatusUnprocessableEntity),
		"Desarquive a atividade para registrar.")

	regs, _ := a.store.ListarCheckinsDesde(context.Background(), u.ID, domain.DataMinimaCheckin)
	if len(regs) != 0 {
		t.Errorf("nenhum POST recusado deveria gravar: %v", regs)
	}
}

// Outro usuário: a folha e o somar/subtrair dão 404, e nada muda.
func TestRegistrar_OutroUsuario(t *testing.T) {
	a, u := novoApp(t, false)
	agua := a.agua(u)
	bia, err := a.store.SalvarUsuario(context.Background(), "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	esperarStatus(t, a.req("GET", urlRegistrar(agua, dia15), nil, opcoes{usuario: &bia}), http.StatusNotFound)
	esperarStatus(t, a.req("GET", urlRegistrar(agua, dia15), nil, opcoes{usuario: &u}), http.StatusOK)
	for _, acao := range []string{"somar", "subtrair"} {
		esperarStatus(t, a.req("POST", urlCheckin(agua), formValor(acao, "250", dia15), opcoes{usuario: &bia}), http.StatusNotFound)
	}
	if v := a.valorEm(u, agua, dia15); v != 0 {
		t.Errorf("POST de outro usuário gravou %d", v)
	}
}
