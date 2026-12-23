package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"checkin/internal/domain"
)

// avisoDe é o Location do 303 de um check-in sem JS que volta para a Hoje.
func avisoDe(at domain.Atividade, acao string, valor domain.Centesimos, data domain.Data) string {
	return fmt.Sprintf("/?aviso=checkin.%d.%s.%d.%s", at.ID, acao, int64(valor), data)
}

// fragmentoPrincipal é a resposta htmx sem os OOB (o que vai para o alvo).
func fragmentoPrincipal(corpo string) string {
	for _, fim := range []string{`<span id="resumo-hoje"`, `hx-swap-oob="beforeend:#avisos"`} {
		if i := strings.Index(corpo, fim); i >= 0 {
			corpo = corpo[:i]
		}
	}
	return corpo
}

// avisoDaResposta é o OOB do aviso (a partir de #avisos).
func avisoDaResposta(t *testing.T, corpo string) string {
	t.Helper()
	i := strings.Index(corpo, `hx-swap-oob="beforeend:#avisos"`)
	if i < 0 {
		t.Fatalf("resposta sem aviso por OOB:\n%s", corpo)
	}
	return corpo[i:]
}

// RF-08 / UX §5.2: o check-in Sim/não com htmx traz o aviso com Desfazer
// (definir feito=0, sem id de registro) e o resumo por OOB; desfazer é
// idempotente (duplo toque não muda nada) e o aviso dele não tem Desfazer.
func TestDesfazer_SimNao(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Academia")
	a.diaria(u, "Ler")
	id := itoa(at.ID)

	corpo := esperarStatus(t, a.req("POST", urlCheckin(at), formCheckin("1", dia15), opcoes{htmx: true}), http.StatusOK)
	contem(t, corpo, `<span id="resumo-hoje" hx-swap-oob="innerHTML">1 de 2 feitas</span>`)
	aviso := avisoDaResposta(t, corpo)
	contem(t, aviso, "Academia · feito hoje · Meta de hoje fechada", `data-tipo="sucesso"`,
		`<form method="post" action="/atividades/`+id+`/checkin" class="contents">`,
		`name="acao" value="definir"`, `name="feito" value="0"`, `name="data" value="2026-12-15"`,
		`data-acao-aviso`, `hx-post="/atividades/`+id+`/checkin"`, `hx-target="#atividade-`+id+`"`,
		`hx-swap="outerHTML"`, `hx-sync="this:drop"`, `hx-disabled-elt="this"`, `>Desfazer</button>`)
	naoContem(t, aviso, "registro_id", "checkin_id")

	for i := range 2 { // duplo toque no Desfazer: o estado desejado é o mesmo
		corpo = esperarStatus(t, a.req("POST", urlCheckin(at), formCheckin("0", dia15), opcoes{htmx: true}), http.StatusOK)
		if v := a.valorEm(u, at, dia15); v != 0 {
			t.Fatalf("depois do Desfazer, valor = %d", v)
		}
		contem(t, corpo, `aria-pressed="false"`)
		// O resumo só vai quando o texto muda: o 2º toque não o repete.
		if i == 0 {
			contem(t, corpo, `<span id="resumo-hoje" hx-swap-oob="innerHTML">0 de 2 feitas</span>`)
		} else {
			naoContem(t, corpo, `id="resumo-hoje"`)
		}
		aviso = avisoDaResposta(t, corpo)
		contem(t, aviso, "Academia · desmarcado hoje")
		naoContem(t, aviso, "Desfazer", "data-acao-aviso")
		naoContem(t, corpo, "data-celebrar")
	}
}

// RF-08: Contagem e Quantidade: o Desfazer subtrai o mesmo valor; o botão
// é desabilitado em voo e o 2º toque é descartado (hx-disabled-elt +
// this:drop). O aviso e o Desfazer usam o que de fato mudou (piso 0).
func TestDesfazer_ContagemEQuantidade(t *testing.T) {
	a, u := novoApp(t, true)
	questoes := a.criarCom(u, domain.EntradaAtividade{Nome: "Questões", Tipo: "CONTAGEM", Unidade: "questões",
		ModoMeta: "DIARIA", AlvoDia: "40", ValoresRapidos: []string{"5", "10"}})
	agua := a.agua(u)

	corpo := esperarStatus(t, a.req("POST", urlCheckin(questoes), formValor("somar", "5", dia15), opcoes{htmx: true}), http.StatusOK)
	aviso := avisoDaResposta(t, corpo)
	contem(t, aviso, "Questões +5", `name="acao" value="subtrair"`, `name="valor" value="5"`,
		`hx-target="#corpo-`+itoa(questoes.ID)+`"`, `hx-sync="this:drop"`, `hx-disabled-elt="this"`, `>Desfazer</button>`)

	corpo = esperarStatus(t, a.req("POST", urlCheckin(questoes), formValor("subtrair", "5", dia15), opcoes{htmx: true}), http.StatusOK)
	if v := a.valorEm(u, questoes, dia15); v != 0 {
		t.Errorf("depois do Desfazer, questões = %d", v)
	}
	aviso = avisoDaResposta(t, corpo)
	contem(t, aviso, "Questões −5")
	naoContem(t, aviso, "Desfazer")

	// Quantidade: "+250 ml"; desfazer subtrai 250.
	corpo = esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("somar", "250", dia15), opcoes{htmx: true}), http.StatusOK)
	contem(t, avisoDaResposta(t, corpo), "Beber água +250 ml", `name="valor" value="250"`, ">Desfazer</button>")

	// Piso 0: subtrair 1.000 de 250 tira 250, e o aviso diz isso.
	corpo = esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("subtrair", "1000", dia15), opcoes{htmx: true}), http.StatusOK)
	contem(t, avisoDaResposta(t, corpo), "Beber água −250 ml")
}

// RF-08: nenhum chip "Desfazer" ou "−N" no card de Quantidade (o Desfazer
// vive só no aviso; o [−] é só da Contagem).
func TestDesfazer_SemChipNoCardDeQuantidade(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	a.somar(u, agua, dia15, 1_000_00)

	pagina := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	naoContem(t, pagina, "Desfazer", `value="subtrair"`, "Remover ", "−250")
	corpo := esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("somar", "250", dia15), opcoes{htmx: true}), http.StatusOK)
	naoContem(t, fragmentoPrincipal(corpo), "Desfazer", `value="subtrair"`, "menos-", "−")
}

// UX §5.3: data-celebrar só no fragmento do registro que fechou o dia ou a
// semana; nunca nos OOB, nunca ao carregar a página, nunca de novo.
func TestCelebrar_SoNoFragmentoQueFechou(t *testing.T) {
	a, u := novoApp(t, true)
	copos := a.criarCom(u, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "DIARIA", AlvoDia: "2"})
	yoga := a.criarCom(u, domain.EntradaAtividade{Nome: "Yoga", Tipo: "SIM_NAO", ModoMeta: "SEMANAL", VezesSemana: "2"})
	diario := a.criarCom(u, domain.EntradaAtividade{Nome: "Diário", Tipo: "SIM_NAO", ModoMeta: "SEM_META"})
	a.marcar(u, yoga, dia14)

	// 1 de 2: não fecha.
	corpo := esperarStatus(t, a.req("POST", urlCheckin(copos), formValor("somar", "1", dia15), opcoes{htmx: true}), http.StatusOK)
	naoContem(t, corpo, "data-celebrar")
	// 2 de 2: fecha o dia; só o corpo do card celebra.
	corpo = esperarStatus(t, a.req("POST", urlCheckin(copos), formValor("somar", "1", dia15), opcoes{htmx: true}), http.StatusOK)
	if !strings.HasPrefix(strings.TrimSpace(corpo), `<a id="corpo-`+itoa(copos.ID)+`"`) {
		t.Fatalf("resposta deveria começar pelo corpo:\n%s", corpo)
	}
	if n := strings.Count(corpo, "data-celebrar"); n != 1 || !strings.Contains(fragmentoPrincipal(corpo), "data-celebrar") {
		t.Errorf("data-celebrar: %d (quero 1, no corpo do card):\n%s", n, corpo)
	}
	contem(t, avisoDaResposta(t, corpo), "Copos +1 · Meta de hoje fechada")
	// 3 de 2: já estava fechado.
	corpo = esperarStatus(t, a.req("POST", urlCheckin(copos), formValor("somar", "1", dia15), opcoes{htmx: true}), http.StatusOK)
	naoContem(t, corpo, "data-celebrar", "Meta de hoje fechada")

	// X por semana: 2 de 2 fecha a semana; o card inteiro (Sim/não) celebra.
	corpo = esperarStatus(t, a.req("POST", urlCheckin(yoga), formCheckin("1", dia15), opcoes{htmx: true}), http.StatusOK)
	if !strings.HasPrefix(strings.TrimSpace(corpo), `<article id="atividade-`+itoa(yoga.ID)+`" data-cor="terracota" class="cartao card-hoje" data-celebrar>`) {
		t.Errorf("o card que fechou a semana deveria ter data-celebrar:\n%s", corpo)
	}
	contem(t, avisoDaResposta(t, corpo), "Yoga · feito hoje · Semana cumprida")
	// Tudo de "Para hoje" feito (Sem meta não conta): o resumo vira "Tudo feito hoje ✓".
	contem(t, corpo, `<span id="resumo-hoje" hx-swap-oob="innerHTML">Tudo feito hoje ✓</span>`)
	// Duplo toque (reenvio do mesmo estado): não celebra de novo.
	corpo = esperarStatus(t, a.req("POST", urlCheckin(yoga), formCheckin("1", dia15), opcoes{htmx: true}), http.StatusOK)
	naoContem(t, corpo, "data-celebrar", "Semana cumprida")

	// Sem meta não tem período: nunca celebra.
	corpo = esperarStatus(t, a.req("POST", urlCheckin(diario), formCheckin("1", dia15), opcoes{htmx: true}), http.StatusOK)
	naoContem(t, corpo, "data-celebrar", "Meta de hoje fechada")

	pagina := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	naoContem(t, pagina, "data-celebrar")
}

// Folha [⋯]: o registro feito nela também traz o aviso com Desfazer (a
// folha fecha depois do 2xx, e o aviso aparece em #avisos).
func TestDesfazer_RegistroPelaFolha(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	f := formValor("somar", "500", dia15)
	f.Set("origem", "folha")
	corpo := esperarStatus(t, a.req("POST", urlCheckin(agua), f, opcoes{htmx: true}), http.StatusOK)
	contem(t, avisoDaResposta(t, corpo), "Beber água +500 ml", `name="valor" value="500"`, ">Desfazer</button>")
}

// Sem JS: 303 com ?aviso= e, na Hoje, a confirmação fixa no topo, sem
// Desfazer e sem celebração. A mensagem é montada da atividade do usuário e
// de campos validados; qualquer parte inválida não mostra nada.
func TestCheckin_SemJS_Aviso(t *testing.T) {
	a, u := novoApp(t, false)
	agua := a.agua(u)
	academia := a.diaria(u, "Academia")
	bia, err := a.store.SalvarUsuario(context.Background(), "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	daBia := a.diaria(bia, "Segredo")
	questoes := a.criarCom(u, domain.EntradaAtividade{Nome: "Questões", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "40"})

	res := a.req("POST", urlCheckin(agua), formValor("somar", "2000", dia15), opcoes{usuario: &u})
	esperarRedirect(t, res, false, avisoDe(agua, "somar", 2_000_00, dia15))
	pagina := esperarStatus(t, a.req("GET", res.Header.Get("Location"), nil, opcoes{usuario: &u}), http.StatusOK)
	contem(t, pagina, `<p role="status" class="faixa-registro">Beber água +2.000 ml</p>`)
	naoContem(t, pagina, "Desfazer", "data-celebrar", "Meta de hoje fechada")

	invalidos := []string{
		fmt.Sprintf("checkin.%d.definir.100.2026-12-15", daBia.ID),   // de outro usuário
		fmt.Sprintf("checkin.%d.somar.100.2026-12-15", academia.ID),  // ação de outro tipo
		fmt.Sprintf("checkin.%d.definir.50.2026-12-15", academia.ID), // feito inválido
		fmt.Sprintf("checkin.%d.somar.0.2026-12-15", agua.ID),
		fmt.Sprintf("checkin.%d.somar.-5.2026-12-15", agua.ID),
		fmt.Sprintf("checkin.%d.somar.100.2026-12-16", agua.ID), // futuro
		fmt.Sprintf("checkin.%d.somar.100.xpto", agua.ID),
		fmt.Sprintf("checkin.%d.apagar.100.2026-12-15", agua.ID),
		fmt.Sprintf("checkin.%d.somar.10000000.2026-12-15", agua.ID),   // acima de 99.999,99
		fmt.Sprintf("checkin.%d.somar.99999999.2026-12-15", agua.ID),   // o teto do dia, não de um valor
		fmt.Sprintf("checkin.%d.somar.150.2026-12-15", questoes.ID),    // fração na Contagem
		fmt.Sprintf("checkin.%d.subtrair.1.2026-12-15", questoes.ID),   // fração na Contagem
		fmt.Sprintf("checkin.%d.somar.100000.2026-12-15", questoes.ID), // acima de 999
		"checkin.<b>.somar.1.2026-12-15",
		"checkin.1",
	}
	// Nos limites do tipo, vale.
	for aviso, quero := range map[string]string{
		fmt.Sprintf("checkin.%d.somar.9999999.2026-12-15", agua.ID):   "Beber água +99.999,99 ml",
		fmt.Sprintf("checkin.%d.subtrair.1.2026-12-15", agua.ID):      "Beber água −0,01 ml",
		fmt.Sprintf("checkin.%d.somar.99900.2026-12-15", questoes.ID): "Questões +999",
	} {
		pagina = esperarStatus(t, a.req("GET", "/?aviso="+aviso, nil, opcoes{usuario: &u}), http.StatusOK)
		contem(t, pagina, `<p role="status" class="faixa-registro">`+quero+`</p>`)
	}
	for _, aviso := range invalidos {
		pagina = esperarStatus(t, a.req("GET", "/?aviso="+aviso, nil, opcoes{usuario: &u}), http.StatusOK)
		naoContem(t, pagina, "faixa-registro", "Segredo")
	}
}

// RF-08 / RN-06: no teto do dia, o aviso e o Desfazer usam só o que de fato
// foi somado; já no teto, nenhum Desfazer (nem "+0"), só o aviso de que o
// total está no máximo. Na Contagem, o teto é inteiro (999.999): nunca um
// Desfazer fracionário.
func TestDesfazer_NoTeto(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	questoes := a.criarCom(u, domain.EntradaAtividade{Nome: "Questões", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "40"})

	// Quantidade: faltam 0,01 ml para o teto; somar 250 soma só 0,01.
	a.somar(u, agua, dia15, domain.ValorMaximoDia-1)
	corpo := esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("somar", "250", dia15), opcoes{htmx: true}), http.StatusOK)
	if v := a.valorEm(u, agua, dia15); v != domain.ValorMaximoDia {
		t.Fatalf("valor = %d, quero o teto", v)
	}
	aviso := avisoDaResposta(t, corpo)
	contem(t, aviso, "Beber água +0,01 ml", `name="valor" value="0,01"`, ">Desfazer</button>")
	naoContem(t, aviso, "+250")

	// Já no teto: nada somado.
	corpo = esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("somar", "250", dia15), opcoes{htmx: true}), http.StatusOK)
	aviso = avisoDaResposta(t, corpo)
	contem(t, aviso, "Beber água · o total do dia já está no máximo", `data-tipo="info"`)
	naoContem(t, aviso, "Desfazer", "+0", `value="subtrair"`)
	// Sem JS, já no teto: nenhuma confirmação.
	esperarRedirect(t, a.req("POST", urlCheckin(agua), formValor("somar", "250", dia15), opcoes{}), false, "/")

	// Contagem: teto inteiro; faltam 2 e somar 5 soma 2.
	a.somar(u, questoes, dia15, domain.TetoDia(domain.TipoContagem)-2_00)
	corpo = esperarStatus(t, a.req("POST", urlCheckin(questoes), formValor("somar", "5", dia15), opcoes{htmx: true}), http.StatusOK)
	if v := a.valorEm(u, questoes, dia15); v != 999_999_00 {
		t.Fatalf("contagem = %d, quero 99999900", v)
	}
	contem(t, avisoDaResposta(t, corpo), "Questões +2", `name="valor" value="2"`, ">Desfazer</button>")
	corpo = esperarStatus(t, a.req("POST", urlCheckin(questoes), formValor("somar", "1", dia15), opcoes{htmx: true}), http.StatusOK)
	naoContem(t, avisoDaResposta(t, corpo), "Desfazer", "+0")
	// O Desfazer tira os 2 somados, não 5.
	esperarStatus(t, a.req("POST", urlCheckin(questoes), formValor("subtrair", "2", dia15), opcoes{htmx: true}), http.StatusOK)
	if v := a.valorEm(u, questoes, dia15); v != 999_997_00 {
		t.Errorf("depois do Desfazer, contagem = %d, quero 99999700", v)
	}
}

// RF-08: subtrair num dia já zerado não tira nada: nenhum aviso "−N".
func TestDesfazer_PisoJaZerado(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	a.somar(u, agua, dia15, 100_00)
	corpo := esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("subtrair", "250", dia15), opcoes{htmx: true}), http.StatusOK)
	contem(t, avisoDaResposta(t, corpo), "Beber água −100 ml") // piso: tira só o que havia
	corpo = esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("subtrair", "250", dia15), opcoes{htmx: true}), http.StatusOK)
	naoContem(t, corpo, `hx-swap-oob="beforeend:#avisos"`, "−250", "−0")
	esperarRedirect(t, a.req("POST", urlCheckin(agua), formValor("subtrair", "250", dia15), opcoes{}), false, "/")
}

// RNF-04: o POST de check-in com htmx lê a Hoje uma vez (duas consultas) e
// grava com um comando, sem N+1: o número de consultas não cresce com as
// atividades.
func TestCheckin_ConsultasFixas(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	academia := a.diaria(u, "Academia")
	medir := func() (int64, int64) {
		a.consultas.Store(0)
		esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("somar", "250", dia15), opcoes{htmx: true}), http.StatusOK)
		soma := a.consultas.Load()
		a.consultas.Store(0)
		esperarStatus(t, a.req("POST", urlCheckin(academia), formCheckin("1", dia15), opcoes{htmx: true}), http.StatusOK)
		return soma, a.consultas.Load()
	}
	soma1, simNao1 := medir()
	for i := range 20 {
		at := a.diaria(u, fmt.Sprintf("Atividade %02d", i))
		a.marcar(u, at, dia14, dia15)
	}
	soma20, simNao20 := medir()
	if soma1 > 4 || simNao1 > 4 || soma20 != soma1 || simNao20 != simNao1 {
		t.Errorf("consultas do check-in: somar %d→%d, sim/não %d→%d (quero ≤ 4 e iguais)", soma1, soma20, simNao1, simNao20)
	}
}
