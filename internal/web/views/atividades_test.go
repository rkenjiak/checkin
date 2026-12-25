package views

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"checkin/internal/domain"
)

func contemTodos(t *testing.T, html string, trechos ...string) {
	t.Helper()
	for _, s := range trechos {
		if !strings.Contains(html, s) {
			t.Errorf("falta %q", s)
		}
	}
}

func naoContemNenhum(t *testing.T, html string, trechos ...string) {
	t.Helper()
	for _, s := range trechos {
		if strings.Contains(html, s) {
			t.Errorf("não deveria ter %q", s)
		}
	}
}

var reAutofocus = regexp.MustCompile(`<(?:input|textarea|select)\b[^>]*\sautofocus[^>]*>`)

// Foco no primeiro campo inválido, na ordem da tela (RF-02): sem JS pelo
// autofocus do navegador; com htmx, que foca [autofocus] após a troca.
func TestFormulario_AutofocusNoPrimeiroErro(t *testing.T) {
	casos := []struct {
		nome  string
		erros domain.ErrosValidacao
		quero string // trecho do único controle com autofocus
	}{
		{"nome antes de alvo", domain.ErrosValidacao{"alvo_dia": "x", "nome": "x"}, `name="nome"`},
		{"tipo: primeiro cartão", domain.ErrosValidacao{"tipo": "x", "descricao": "x"}, `id="tipo-simnao"`},
		{"unidade: primeiro chip", domain.ErrosValidacao{"unidade": "x", "alvo_dia": "x"}, `value="km"`},
		{"valores rápidos: primeiro campo", domain.ErrosValidacao{"valores_rapidos": "x"}, `id="nova-valor-rapido-1"`},
		{"meta: primeiro segmento", domain.ErrosValidacao{"modo_meta": "x", "vezes_semana": "x"}, `id="meta-diaria"`},
		{"vezes por semana", domain.ErrosValidacao{"vezes_semana": "x"}, `name="vezes_semana"`},
		{"dias: primeiro dia", domain.ErrosValidacao{"dias_semana": "x"}, `value="0"`},
		{"descrição", domain.ErrosValidacao{"descricao": "x"}, `name="descricao"`},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			f := FormVazio()
			f.Erros = c.erros
			html := renderizar(t, FormularioAtividade(f))
			focos := reAutofocus.FindAllString(html, -1)
			if len(focos) != 1 || !strings.Contains(focos[0], c.quero) {
				t.Errorf("autofocus em %q, quero 1 controle com %q", focos, c.quero)
			}
		})
	}

	// Erro na unidade com "outra" marcada: o foco vai para o campo livre.
	f0 := FormDeEntrada(0, domain.EntradaAtividade{Tipo: "QUANTIDADE", ModoMeta: "DIARIA"}, true,
		domain.ErrosValidacao{"unidade": "Informe a unidade.", "alvo_dia": "x"})
	focos := reAutofocus.FindAllString(renderizar(t, FormularioAtividade(f0)), -1)
	if len(focos) != 1 || !strings.Contains(focos[0], `name="unidade"`) || strings.Contains(focos[0], "unidade_opcao") {
		t.Errorf("outra marcada: autofocus em %q, quero só o campo livre", focos)
	}

	html := renderizar(t, FormularioAtividade(FormVazio()))
	if reAutofocus.MatchString(html) {
		t.Error("sem erro, nada de autofocus")
	}
	// Só erro geral: nenhum campo recebe foco, a mensagem tem role=alert.
	f := FormVazio()
	f.Erros = domain.ErrosValidacao{domain.CampoGeral: "Limite."}
	html = renderizar(t, FormularioAtividade(f))
	if reAutofocus.MatchString(html) || !strings.Contains(html, `role="alert"`) {
		t.Error("erro geral: sem autofocus e com role=alert")
	}
}

// Campos condicionais (UX §3.6): as classes .so-* que o CSS esconde por
// :has(), os ids que os seletores usam e as notas para quem não tem :has().
func TestFormulario_CamposCondicionais(t *testing.T) {
	html := renderizar(t, FormularioAtividade(FormVazio()))
	contemTodos(t, html,
		`class="form-atividade`,
		`id="tipo-simnao"`, `id="tipo-contagem"`, `id="tipo-quantidade"`,
		`id="meta-diaria"`, `id="meta-semanal"`, `id="meta-dias"`, `id="meta-sem"`, `id="unidade-outra"`,
		`class="so-medida`, `class="so-alvo`, `class="so-xsemana`, `class="so-dias`, `class="so-outra`,
		`<span class="nota-condicional">(só para Contagem e Quantidade)</span>`,
		`(só para X por semana)`, `(só para Dias fixos)`,
		`method="post" action="/atividades/nova" hx-post="/atividades/nova"`,
		"Criar atividade", `placeholder="Ex.: Beber água"`,
	)
	// Novo: Sim/não + Todo dia marcados.
	contemTodos(t, html, `id="tipo-simnao" name="tipo" value="SIM_NAO" checked`, `id="meta-diaria" name="modo_meta" value="DIARIA" checked`)
	naoContemNenhum(t, html, "Trocar a unidade", "Meta atual", "Academia, corrida")
}

func TestFormulario_ChipsDeUnidade(t *testing.T) {
	t.Run("chip com sugestões", func(t *testing.T) {
		f := FormVazio()
		f.Tipo, f.Unidade = "QUANTIDADE", "ml"
		html := renderizar(t, FormularioAtividade(f))
		contemTodos(t, html,
			`name="unidade_opcao" value="ml" checked data-sugestoes="250 500 1000"`,
			`name="unidade_opcao" value="km" data-sugestoes="1 5 10"`,
		)
		// "outra" desmarcada e o campo livre vazio.
		naoContemNenhum(t, html, `value="outra" checked`, `name="unidade" type="text" class="campo" value="ml"`)
	})
	t.Run("unidade fora dos chips vai para outra", func(t *testing.T) {
		f := FormDeAtividade(domain.Atividade{ID: 7, Nome: "Questões", Tipo: domain.TipoContagem, Unidade: "questões", ModoMeta: domain.MetaSemMeta})
		html := renderizar(t, FormularioAtividade(f))
		contemTodos(t, html, `id="unidade-outra" name="unidade_opcao" value="outra" checked`, `value="questões"`)
	})
	t.Run("outra escolhida com chip igual", func(t *testing.T) {
		f := FormDeEntrada(0, domain.EntradaAtividade{Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA"}, true, nil)
		html := renderizar(t, FormularioAtividade(f))
		contemTodos(t, html, `value="outra" checked`)
		naoContemNenhum(t, html, `value="ml" checked`)
	})
}

func TestLerUnidade(t *testing.T) {
	casos := []struct {
		opcao, livre, unidade string
		outra                 bool
	}{
		{"ml", "ignorado", "ml", false},
		{UnidadeOutra, "questões", "questões", true},
		{"", "km", "km", false}, // sem chip (cliente antigo): vale o campo livre
		{UnidadeOutra, "", "", true},
	}
	for _, c := range casos {
		if u, o := LerUnidade(c.opcao, c.livre); u != c.unidade || o != c.outra {
			t.Errorf("LerUnidade(%q, %q) = %q, %v; quero %q, %v", c.opcao, c.livre, u, o, c.unidade, c.outra)
		}
	}
}

func TestFormulario_InputmodePorTipo(t *testing.T) {
	reNumero := regexp.MustCompile(`<input[^>]*data-numero[^>]*>`)
	for tipo, modo := range map[string]string{"CONTAGEM": "numeric", "QUANTIDADE": "decimal", "SIM_NAO": "decimal"} {
		f := FormVazio()
		f.Tipo = tipo
		html := renderizar(t, FormularioAtividade(f))
		campos := reNumero.FindAllString(html, -1)
		if len(campos) != domain.MaxValoresRapidos+1 { // valores rápidos + alvo
			t.Fatalf("%s: %d campos numéricos", tipo, len(campos))
		}
		for _, c := range campos {
			if !strings.Contains(c, `inputmode="`+modo+`"`) {
				t.Errorf("%s: quero inputmode=%s em %s", tipo, modo, c)
			}
		}
		contemTodos(t, html, `name="vezes_semana" type="number" inputmode="numeric"`, `data-modo-numero="numeric"`)
	}
}

func TestFormulario_Edicao(t *testing.T) {
	a := domain.Atividade{
		ID: 3, Nome: "Beber água", Tipo: domain.TipoQuantidade, Unidade: "ml",
		ModoMeta: domain.MetaDiaria, AlvoDia: 200000, ValoresRapidos: domain.ValoresRapidos{25000},
	}
	html := renderizar(t, FormularioAtividade(FormDeAtividade(a)))
	contemTodos(t, html,
		`action="/atividades/3/editar"`, `hx-post="/atividades/3/editar"`,
		"Trocar a unidade não converte os valores já registrados.",
		"Meta atual: 2.000 ml por dia", ">Salvar", `value="2000"`, `value="250"`,
		`id="tipo-quantidade" name="tipo" value="QUANTIDADE" checked`,
	)
	naoContemNenhum(t, html, "Criar atividade")

	// Sem X por semana salvo, o stepper começa em 3, como no formulário novo.
	if f := FormDeAtividade(a); f.VezesSemana != FormVazio().VezesSemana || f.VezesSemana != "3" {
		t.Errorf("VezesSemana = %q, quero 3", f.VezesSemana)
	}
	a.ModoMeta, a.VezesSemana = domain.MetaSemanal, 5
	if f := FormDeAtividade(a); f.VezesSemana != "5" {
		t.Errorf("VezesSemana = %q, quero 5", f.VezesSemana)
	}
}

// O app.js filtra as sugestões de valores rápidos pelo teto do tipo marcado.
func TestFormulario_TetoDeContagemParaSugestoes(t *testing.T) {
	html := renderizar(t, FormularioAtividade(FormVazio()))
	contemTodos(t, html, `id="tipo-contagem" name="tipo" value="CONTAGEM"`, `data-maximo="999"`)
	if n := strings.Count(html, "data-maximo="); n != 1 {
		t.Errorf("data-maximo aparece %d vezes, quero só em Contagem", n)
	}
}

func TestPaginaAtividades(t *testing.T) {
	p := Pagina{Titulo: "Atividades"}
	vazia := renderizar(t, PaginaAtividades(p, nil, 0))
	contemTodos(t, vazia, "Você ainda não acompanha nada.", `href="/atividades/nova"`)
	naoContemNenhum(t, vazia, "Arquivadas")

	soArquivadas := renderizar(t, PaginaAtividades(p, nil, 2))
	contemTodos(t, soArquivadas, "Nenhuma atividade ativa.", `href="/atividades/arquivadas"`, "Arquivadas (2)")

	ativas := []domain.Atividade{
		{ID: 4, Nome: "Beber água", Tipo: domain.TipoQuantidade, Unidade: "ml", ModoMeta: domain.MetaDiaria, AlvoDia: 200000},
	}
	lista := renderizar(t, PaginaAtividades(p, ativas, 0))
	contemTodos(t, lista, `href="/atividades/4"`, "Beber água", "Quantidade · 2.000 ml por dia", `href="/atividades/nova"`)
	// Arquivar e excluir nunca na lista principal (RF-06).
	naoContemNenhum(t, lista, "Excluir", "hx-confirm", "Arquivar", "/arquivar", "Arquivadas")

	comArquivadas := renderizar(t, PaginaAtividades(p, ativas, 3))
	contemTodos(t, comArquivadas, `href="/atividades/arquivadas"`, "Arquivadas (3)")
	naoContemNenhum(t, comArquivadas, "/arquivar", "/desarquivar")
}

func TestPaginaArquivadas(t *testing.T) {
	p := Pagina{Titulo: "Arquivadas"}
	vazia := renderizar(t, PaginaArquivadas(p, nil))
	contemTodos(t, vazia, "Nada arquivado.")

	html := renderizar(t, PaginaArquivadas(p, []domain.Atividade{{
		ID: 7, Nome: "Corrida", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria, AlvoDia: 100,
		// 02/12 01:30 UTC ainda é 01/12 em São Paulo.
		ArquivadaEm: time.Date(2026, 12, 2, 1, 30, 0, 0, time.UTC),
	}}))
	contemTodos(t, html, "Corrida", "arquivada em 01/12/2026", `href="/atividades/7"`,
		`action="/atividades/7/desarquivar"`, `hx-post="/atividades/7/desarquivar"`,
		`name="voltar" value="arquivadas"`, "Desarquivar", `aria-label="Desarquivar Corrida"`)
	naoContemNenhum(t, html, "Nada arquivado.")
}

func TestFormulario_ZonaDePerigoSoNaEdicao(t *testing.T) {
	p := Pagina{Titulo: "Editar"}
	nova := renderizar(t, PaginaFormAtividade(p, FormVazio()))
	naoContemNenhum(t, nova, "Zona de perigo", "/arquivar")

	edicao := renderizar(t, PaginaFormAtividade(p, FormDeAtividade(domain.Atividade{
		ID: 5, Nome: "Ler", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria, AlvoDia: 100,
	})))
	contemTodos(t, edicao, "Zona de perigo", `action="/atividades/5/arquivar"`, `hx-post="/atividades/5/arquivar"`, "Arquivar")
	// A zona de perigo fica fora do formulário (que o htmx troca no 422).
	if strings.Index(edicao, "Zona de perigo") < strings.Index(edicao, "</form>") {
		t.Error("zona de perigo deveria vir depois do formulário de edição")
	}
}

func TestFormulario_NomeDeArquivadaLevaParaArquivadas(t *testing.T) {
	form := FormVazio()
	form.Erros = domain.ErrosValidacao{"nome": domain.ErrNomeArquivado.Mensagem}
	html := renderizar(t, FormularioAtividade(form))
	contemTodos(t, html, "ela está arquivada", `href="/atividades/arquivadas"`, "Ver arquivadas")
	// Texto e link separados (na tela e no que o aria-describedby lê): nada
	// de "arquivada.Ver arquivadas".
	if !strings.Contains(html, "ela está arquivada. <a ") {
		t.Errorf("mensagem colada no link: %s", html[strings.Index(html, "ela está arquivada"):][:80])
	}

	form.Erros = domain.ErrosValidacao{"nome": domain.ErrNomeDuplicado.Mensagem}
	naoContemNenhum(t, renderizar(t, FormularioAtividade(form)), `href="/atividades/arquivadas"`)
}

func TestPaginaAtividade(t *testing.T) {
	a := domain.Atividade{
		ID: 9, Nome: "Leitura", Descricao: "Antes de dormir", Tipo: domain.TipoContagem,
		ModoMeta: domain.MetaSemanal, AlvoDia: 1000, VezesSemana: 3, ValoresRapidos: domain.ValoresRapidos{500},
	}
	dia16 := domain.NovaData(2026, 12, 16)
	html := renderizar(t, PaginaAtividade(Pagina{Titulo: a.Nome}, opAtividade(a, dia16)))
	contemTodos(t, html, "<h1", "Leitura", "Contagem · 10 vezes por dia, 3x por semana", "Antes de dormir",
		`href="/atividades/9/editar"`, "Editar", `id="calendario"`, "dezembro 2026", "<table",
		`lg:grid-cols-[2fr_1fr]`, `conteudo-largo`, "Meta: 10 vezes por dia, 3x por semana desde 26/11",
		"até 25/11: 10 vezes por dia, 3x por semana", `name="voltar" value="/atividades/9"`)
	naoContemNenhum(t, html, "Atividade arquivada", "/desarquivar")

	// Arquivada: faixa com [Desarquivar] e somente leitura (sem [Editar], sem
	// controle de check-in, dias sem link).
	a.ArquivadaEm = time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	html = renderizar(t, PaginaAtividade(Pagina{Titulo: a.Nome}, opAtividade(a, dia16)))
	contemTodos(t, html, `role="status"`, "Atividade arquivada", `action="/atividades/9/desarquivar"`, "Desarquivar", "Leitura")
	naoContemNenhum(t, html, "/editar", `name="voltar"`, "/checkin", `<a href="/atividades/9/dias/`)
}

// Calendário (RF-11, IDENTIDADE_VISUAL §8): cada dia até hoje é um <a
// class="dia"> com o rótulo completo; hoje tem aria-current="date"; o futuro
// não tem link nem opacidade; ‹ mês › com htmx e sem JS; sem "próximo" no
// mês de hoje.
func TestCalendario(t *testing.T) {
	a := domain.Atividade{ID: 2, Nome: "Beber água", Tipo: domain.TipoQuantidade, Unidade: "ml",
		ModoMeta: domain.MetaDiaria, AlvoDia: 2000_00}
	dia16 := domain.NovaData(2026, 12, 16)
	r := domain.Registros{domain.NovaData(2026, 12, 10): 1250_00, domain.NovaData(2026, 12, 9): 2000_00, dia16: 500_00}
	op := OpAtividade{Atividade: a, Hoje: dia16, Historico: domain.MontarHistorico(a, nil, r, dia16, dia16)}
	html := renderizar(t, Calendario(op))
	contemTodos(t, html,
		`<a href="/atividades/2/dias/2026-12-10" class="dia" aria-label="10 de dezembro, quinta-feira: parcial, 1.250 de 2.000 ml" data-estado="parcial" hx-get="/atividades/2/dias/2026-12-10" hx-swap="innerHTML" hx-sync="#folha-conteudo:replace" hx-target="#folha-conteudo" id="dia-2026-12-10">`,
		`aria-label="9 de dezembro, quarta-feira: feito, 2.000 de 2.000 ml" data-estado="feito"`,
		`aria-label="11 de dezembro, sexta-feira: não cumprido, 0 de 2.000 ml" data-estado="nao-cumprido"`,
		`aria-current="date" aria-label="Hoje, 16 de dezembro, quarta-feira: parcial, 500 de 2.000 ml"`,
		`<span class="dia" data-estado="futuro"><span class="dia-numero">17</span></span>`,
		`href="/atividades/2?mes=2026-11"`, `hx-get="/atividades/2?mes=2026-11"`, `hx-push-url="true"`,
		`hx-target="#calendario-corpo"`, `hx-trigger="checkin-gravado from:body"`,
		`<h2 id="calendario-mes" class="titulo-mes" aria-live="polite" aria-atomic="true">dezembro 2026</h2>`,
		"<table",
		// Cabeçalho: o leitor de tela ouve o nome do dia, não a letra (CI-27).
		`<th scope="col"><abbr title="segunda-feira" aria-hidden="true">S</abbr><span class="sr-only">segunda-feira</span></th>`,
		"não cumprido", "parcial",
	)
	naoContemNenhum(t, html, "mes=2027-01", "Próximo mês", "opacity", "Semana cumprida", "extra")

	// Mês passado: tem "próximo".
	op.Historico = domain.MontarHistorico(a, nil, r, domain.NovaData(2026, 11, 1), dia16)
	contemTodos(t, renderizar(t, Calendario(op)), `href="/atividades/2?mes=2026-12"`, "Próximo mês, dezembro 2026")
}

// Seletor de mês e "Ir para" (#142). Hoje = 16/12/2026.
func TestCalendario_SeletorDeMes(t *testing.T) {
	a := domain.Atividade{ID: 2, Nome: "Academia", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria}
	dia16 := domain.NovaData(2026, 12, 16)
	op := func(mes domain.Data, anoSeletor int) OpAtividade {
		return OpAtividade{Atividade: a, Hoje: dia16, AnoSeletor: anoSeletor,
			Historico: domain.MontarHistorico(a, nil, nil, mes, dia16)}
	}

	// Mês atual: o seletor fechado no ano exibido, sem "Ir para"; dezembro
	// é o exibido e o atual; sem "Próximo ano" (2027 é futuro).
	html := renderizar(t, Calendario(op(domain.NovaData(2026, 12, 1), 0)))
	contemTodos(t, html, `<details id="seletor-mes" class="seletor-mes">`,
		`<summary id="abrir-seletor-mes" class="seletor-mes-titulo">`, ", escolher mês e ano",
		`href="/atividades/2?mes=2026-12&amp;seletor=2025"`, `aria-label="Ano anterior, 2025"`,
		// O mês exibido: link comum (sem JS) que, com JS, só fecha o seletor;
		// sem hx-get/hx-push-url, não empilha a mesma URL no histórico.
		`<a href="/atividades/2?mes=2026-12" class="seletor-mes-item" aria-label="dezembro 2026, mês exibido, mês atual" aria-current="true" data-atual="" data-fechar-seletor="">dez</a>`,
		`<span id="seletor-ano-aviso" class="sr-only" aria-live="polite"></span>`,
		`href="/atividades/2?mes=2026-01"`, `<div id="ir-mes-atual" class="ir-mes-atual"></div>`)
	naoContemNenhum(t, html, "Ir para", "Próximo ano", "<details id=\"seletor-mes\" class=\"seletor-mes\" open")

	// Mês passado do mesmo ano: "Ir para dezembro" (sem o ano), que leva ao mês
	// atual com htmx e entra no histórico.
	html = renderizar(t, Calendario(op(domain.NovaData(2026, 3, 1), 0)))
	contemTodos(t, html, `<a href="/atividades/2?mes=2026-03" class="seletor-mes-item" aria-label="março 2026, mês exibido" aria-current="true" data-fechar-seletor="">mar</a>`,
		`<a href="/atividades/2?mes=2026-02" class="seletor-mes-item" aria-label="fevereiro 2026" data-nav-mes="" hx-get="/atividades/2?mes=2026-02" hx-push-url="true"`,
		`aria-label="dezembro 2026, mês atual" data-atual`,
		`<a href="/atividades/2?mes=2026-12" class="botao botao-fantasma" data-nav-mes="" hx-get="/atividades/2?mes=2026-12" hx-push-url="true"`,
		">Ir para dezembro</a>")

	// Outro ano: "Ir para dezembro de 2026". Seletor aberto em 2025 (sem JS):
	// os 12 meses com link, nenhum exibido, os dois ‹ ano ›.
	html = renderizar(t, Calendario(op(domain.NovaData(2024, 12, 1), 2025)))
	contemTodos(t, html, ">Ir para dezembro de 2026</a>", `<details id="seletor-mes" class="seletor-mes" open>`,
		`href="/atividades/2?mes=2024-12&amp;seletor=2024"`, `href="/atividades/2?mes=2024-12&amp;seletor=2026"`,
		`href="/atividades/2?mes=2025-01"`, `href="/atividades/2?mes=2025-12"`, `aria-label="Meses de 2025"`)
	naoContemNenhum(t, html, `aria-current="true"`)

	// Limites: 2000 sem "Ano anterior"; meses futuros sem link.
	html = renderizar(t, PainelMes(op(domain.NovaData(2000, 1, 1), 0)))
	contemTodos(t, html, `href="/atividades/2?mes=2000-01"`, "Próximo ano, 2001")
	naoContemNenhum(t, html, "Ano anterior", "mes=1999")
	futuro := renderizar(t, PainelMes(op(domain.NovaData(2026, 12, 1), 0)))
	if n := strings.Count(futuro, "data-futuro"); n != 0 {
		t.Errorf("dezembro de 2026 é o mês de hoje: %d meses futuros no painel, quero 0", n)
	}
	hojeNov := OpAtividade{Atividade: a, Hoje: domain.NovaData(2026, 11, 5),
		Historico: domain.MontarHistorico(a, nil, nil, domain.NovaData(2026, 11, 1), domain.NovaData(2026, 11, 5))}
	html = renderizar(t, PainelMes(hojeNov))
	contemTodos(t, html, `<span class="seletor-mes-item" data-futuro><span aria-hidden="true">dez</span> <span class="sr-only">dezembro 2026, indisponível</span>`)
	naoContemNenhum(t, html, "mes=2026-12")
}

func TestCalendario_SemanaCumpridaEExtra(t *testing.T) {
	dia16 := domain.NovaData(2026, 12, 16)
	semanal := domain.Atividade{ID: 4, Nome: "Yoga", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaSemanal, AlvoDia: 100, VezesSemana: 2}
	r := domain.Registros{domain.NovaData(2026, 12, 7): 100, domain.NovaData(2026, 12, 9): 100}
	html := renderizar(t, Calendario(OpAtividade{Atividade: semanal, Hoje: dia16,
		Historico: domain.MontarHistorico(semanal, nil, r, dia16, dia16)}))
	contemTodos(t, html, `class="semana-cumprida"`, "Semana cumprida", "semana cumprida")
	naoContemNenhum(t, html, "não cumprido", "parcial")

	fixos := domain.Atividade{ID: 1, Nome: "Academia", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiasFixos,
		AlvoDia: 100, DiasSemana: domain.BitDia(time.Monday)}
	r = domain.Registros{domain.NovaData(2026, 12, 15): 100}
	html = renderizar(t, Calendario(OpAtividade{Atividade: fixos, Hoje: dia16,
		Historico: domain.MontarHistorico(fixos, nil, r, dia16, dia16)}))
	contemTodos(t, html, `aria-label="15 de dezembro, terça-feira: extra" data-estado="extra"`,
		`aria-label="10 de dezembro, quinta-feira: não programado" data-estado="nao-programado"`)

	// Rótulos: neutro sem registro não diz "0 de …"; extra diz só o valor.
	cont := domain.Atividade{ID: 8, Nome: "Questões", Tipo: domain.TipoContagem, Unidade: "questões",
		ModoMeta: domain.MetaDiasFixos, AlvoDia: 10_00, DiasSemana: domain.BitDia(time.Monday)}
	r = domain.Registros{domain.NovaData(2026, 12, 15): 3_00, domain.NovaData(2026, 12, 14): 10_00}
	html = renderizar(t, Calendario(OpAtividade{Atividade: cont, Hoje: dia16,
		Historico: domain.MontarHistorico(cont, nil, r, dia16, dia16)}))
	contemTodos(t, html, `aria-label="15 de dezembro, terça-feira: extra, 3 questões"`,
		`aria-label="10 de dezembro, quinta-feira: não programado"`,
		`aria-label="14 de dezembro, segunda-feira: feito, 10 de 10 questões"`)
	naoContemNenhum(t, html, "não programado, 0 de")
	naoContemNenhum(t, html, "Semana cumprida")
}

func TestNumerosAtividade(t *testing.T) {
	dia16 := domain.NovaData(2026, 12, 16)
	semMeta := domain.Atividade{ID: 6, Nome: "Corrida", Tipo: domain.TipoQuantidade, Unidade: "km", ModoMeta: domain.MetaSemMeta}
	r := domain.Registros{domain.NovaData(2026, 12, 2): 5_00, domain.NovaData(2026, 12, 3): 3_00}
	html := renderizar(t, numerosAtividade(OpAtividade{Atividade: semMeta, Hoje: dia16,
		Historico: domain.MontarHistorico(semMeta, nil, r, dia16, dia16)}, false))
	contemTodos(t, html, "dias neste mês", `numero-valor">2`)
	naoContemNenhum(t, html, "recorde", "Sequência")

	diaria := domain.Atividade{ID: 3, Nome: "Meditar", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria, AlvoDia: 100}
	r = domain.Registros{dia16: 100, domain.NovaData(2026, 12, 15): 100}
	html = renderizar(t, numerosAtividade(OpAtividade{Atividade: diaria, Hoje: dia16,
		Historico: domain.MontarHistorico(diaria, nil, r, dia16, dia16)}, true))
	contemTodos(t, html, `hx-swap-oob="true"`, "Sequência em", "dias</dt>", "recorde", "cumpridos neste mês", ", recorde")
}

// Cor (CI-30): um radio por cor, com o nome visível, e só um marcado.
func TestFormulario_Cor(t *testing.T) {
	for _, marcada := range domain.Cores {
		f := FormVazio()
		f.Cor = string(marcada)
		html := renderizar(t, FormularioAtividade(f))
		contemTodos(t, html, `<legend class="rotulo">Cor `)
		for _, c := range domain.Cores {
			entrada := `<label class="opcao opcao-cor"><input type="radio" class="opcao-entrada" name="cor" value="` + string(c) + `"`
			if c == marcada {
				entrada += " checked"
			}
			contemTodos(t, html, entrada+`> <span class="opcao-corpo" data-cor="`+string(c)+`">`, `<span class="opcao-rotulo">`+c.Rotulo()+`</span>`)
		}
	}
	if f := FormVazio(); f.Cor != string(domain.CorPadrao) {
		t.Errorf("formulário novo com cor %q", f.Cor)
	}
}
