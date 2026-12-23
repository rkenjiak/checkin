package handlers_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"checkin/internal/domain"
)

// Cor por atividade (CI-30).

func TestCor_CriarEEditar(t *testing.T) {
	for _, htmx := range []bool{false, true} {
		a, u := novoApp(t, true)
		o := opcoes{htmx: htmx}
		ok := http.StatusSeeOther
		if htmx {
			ok = http.StatusOK
		}
		cores := func() map[string]domain.Cor {
			t.Helper()
			l, err := a.store.ListarAtividades(context.Background(), u.ID)
			if err != nil {
				t.Fatal(err)
			}
			m := map[string]domain.Cor{}
			for _, at := range l {
				m[at.Nome] = at.Cor
			}
			return m
		}

		if c := valoresDoForm(esperarStatus(t, a.req("GET", "/atividades/nova?modelo=agua", nil, o), http.StatusOK)).Get("cor"); c != "terracota" {
			t.Errorf("modelo: cor marcada = %q", c)
		}
		// Sem o campo (página aberta antes do deploy): a padrão.
		esperarStatus(t, a.req("POST", "/atividades/nova", formAtividade("Sem cor", "DIARIA", ""), o), ok)
		f := formAtividade("Ler", "DIARIA", "")
		f.Set("cor", "indigo")
		esperarStatus(t, a.req("POST", "/atividades/nova", f, o), ok)
		// Fora da paleta: 422 no campo, com o foco nele, e nada gravado.
		f = formAtividade("Roxa", "DIARIA", "")
		f.Set("cor", "roxo")
		corpo := esperarStatus(t, a.req("POST", "/atividades/nova", f, o), http.StatusUnprocessableEntity)
		contem(t, corpo, "Escolha uma das cores da lista.", `id="nova-cor-erro"`, `value="terracota" aria-describedby="nova-cor-erro" aria-invalid="true" autofocus`)
		if m := cores(); len(m) != 2 || m["Sem cor"] != domain.CorPadrao || m["Ler"] != "indigo" {
			t.Fatalf("htmx=%v: cores = %v", htmx, m)
		}

		l, _ := a.store.ListarAtividades(context.Background(), u.ID)
		ler := l[0]
		editar := urlPagina(ler) + "/editar"
		if c := valoresDoForm(esperarStatus(t, a.req("GET", editar, nil, o), http.StatusOK)).Get("cor"); c != "indigo" {
			t.Errorf("edição: cor marcada = %q", c)
		}
		// Sem o campo, a edição mantém a cor; inválida, nada muda.
		esperarStatus(t, a.req("POST", editar, formAtividade("Ler", "DIARIA", ""), o), ok)
		f = formAtividade("Outro nome", "DIARIA", "")
		f.Set("cor", "roxo")
		esperarStatus(t, a.req("POST", editar, f, o), http.StatusUnprocessableEntity)
		if m := cores(); m["Ler"] != "indigo" {
			t.Errorf("htmx=%v: cores depois da edição sem cor e da inválida = %v", htmx, m)
		}
		f = formAtividade("Ler", "DIARIA", "")
		f.Set("cor", "ocre")
		esperarStatus(t, a.req("POST", editar, f, o), ok)
		if m := cores(); m["Ler"] != "ocre" {
			t.Errorf("htmx=%v: cores = %v, quero ocre", htmx, m)
		}
	}
}

// O card, a página da atividade e as respostas htmx que os trocam levam a cor.
func TestCor_NasTelasENasRespostasHtmx(t *testing.T) {
	a, u := novoApp(t, true)
	hoje := domain.NovaData(2026, 12, 15)
	ler := a.criarCom(u, domain.EntradaAtividade{Nome: "Ler", Tipo: "SIM_NAO", ModoMeta: "DIARIA", Cor: "ameixa"})
	agua := a.criarCom(u, domain.EntradaAtividade{Nome: "Água", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA",
		AlvoDia: "2000", ValoresRapidos: []string{"250", "500"}, Cor: "agua"})
	padrao := a.diaria(u, "Yoga")
	card := func(at domain.Atividade) string {
		return `<article id="atividade-` + itoa(at.ID) + `" data-cor="` + string(at.Cor) + `" class="cartao card-hoje`
	}
	htmx := opcoes{htmx: true}

	contem(t, esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK), card(ler), card(agua), card(padrao))
	for _, at := range []domain.Atividade{ler, agua, padrao} {
		contem(t, esperarStatus(t, a.req("GET", urlPagina(at), nil, opcoes{}), http.StatusOK),
			`<div class="space-y-6" data-cor="`+string(at.Cor)+`">`, card(at))
	}
	a.arquivar(u, padrao)
	contem(t, esperarStatus(t, a.req("GET", urlPagina(padrao), nil, opcoes{}), http.StatusOK), `data-cor="terracota"`)

	// Sim/não: marcar e desfazer trocam o card inteiro, com a cor.
	for _, feito := range []string{"1", "0"} {
		contem(t, esperarStatus(t, a.req("POST", urlCheckin(ler), formCheckin(feito, hoje), htmx), http.StatusOK), card(ler))
	}
	// Quantidade: só o corpo é trocado; o <article>, com a cor, fica no lugar.
	corpo := esperarStatus(t, a.req("POST", urlCheckin(agua), formValor("somar", "250", hoje), htmx), http.StatusOK)
	contem(t, corpo, `id="corpo-`+itoa(agua.ID)+`"`)
	naoContem(t, corpo, "<article")

	// Folhas [⋯] e editor de dia, com htmx e como página; valor inválido também.
	folha := `<div class="space-y-4" data-cor="agua">`
	for _, o := range []opcoes{{}, htmx} {
		contem(t, esperarStatus(t, a.req("GET", urlRegistrar(agua, hoje), nil, o), http.StatusOK), folha)
		contem(t, esperarStatus(t, a.req("GET", urlDia(agua, "2026-12-14"), nil, o), http.StatusOK), folha)
	}
	f := formValor("somar", "abc", hoje)
	f.Set("origem", "folha")
	contem(t, esperarStatus(t, a.req("POST", urlCheckin(agua), f, htmx), http.StatusUnprocessableEntity), folha)

	// Salvar no editor de dia devolve o bloco Hoje da página, com a cor.
	o := daAtividade(agua)
	contem(t, esperarStatus(t, a.req("POST", urlDia(agua, "2026-12-15"), formTotal("500"), o), http.StatusOK), card(agua))

	if n := strings.Count(esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK), "style="); n != 0 {
		t.Errorf("%d atributos style na Hoje (CSP)", n)
	}
}
