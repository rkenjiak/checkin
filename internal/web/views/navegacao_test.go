package views

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"checkin/internal/domain"
)

var (
	reBarraInferior = regexp.MustCompile(`(?s)<nav class="barra-inferior"[^>]*>(.*?)</nav>`)
	reNavTopo       = regexp.MustCompile(`(?s)<nav class="hidden md:block"[^>]*>(.*?)</nav>`)
	reCabecalho     = regexp.MustCompile(`(?s)<header class="cabecalho">(.*?)</header>`)
	reLinkAtual     = regexp.MustCompile(`<a href="([^"]*)"[^>]*aria-current="page"`)
)

func usuarioTeste() *domain.Usuario {
	return &domain.Usuario{ID: 1, Nome: "Ana Souza", Email: "ana@exemplo.com"}
}

// As 3 abas, na ordem, com ícone + rótulo, nas duas barras; só a ativa tem
// aria-current="page" (docs/UX.md §2).
func TestNavegacao_AbasEAbaAtiva(t *testing.T) {
	casos := []struct {
		aba   Aba
		atual string // href da aba ativa; "" = nenhuma
	}{
		{AbaHoje, "/"},
		{AbaAtividades, "/atividades"},
		{AbaConta, "/conta"},
		{AbaNenhuma, ""},
	}
	for _, c := range casos {
		html := renderizar(t, PaginaConta(Pagina{Usuario: usuarioTeste(), PodeSair: true, Aba: c.aba}, OpConta{Versao: "teste"}))
		for nome, re := range map[string]*regexp.Regexp{"barra inferior": reBarraInferior, "topo": reNavTopo} {
			m := re.FindStringSubmatch(html)
			if m == nil {
				t.Fatalf("aba %d: sem navegação %s", c.aba, nome)
			}
			nav := m[1]
			hoje := strings.Index(nav, `href="/"`)
			ativ := strings.Index(nav, `href="/atividades"`)
			conta := strings.Index(nav, `href="/conta"`)
			if hoje < 0 || ativ < hoje || conta < ativ {
				t.Errorf("%s: abas fora de ordem ou faltando: %s", nome, nav)
			}
			for _, rotulo := range []string{"Hoje", "Atividades", "Conta"} {
				if !strings.Contains(nav, rotulo) {
					t.Errorf("%s: sem o rótulo %q", nome, rotulo)
				}
			}
			if n := strings.Count(nav, "<svg"); n != 3 {
				t.Errorf("%s: %d ícones, quero 3", nome, n)
			}
			atuais := reLinkAtual.FindAllStringSubmatch(nav, -1)
			switch {
			case c.atual == "" && len(atuais) != 0:
				t.Errorf("%s: sem aba ativa, mas aria-current em %v", nome, atuais)
			case c.atual != "" && (len(atuais) != 1 || atuais[0][1] != c.atual):
				t.Errorf("%s: aba ativa = %v, quero %q", nome, atuais, c.atual)
			}
		}
	}
}

// PC: [+ Nova atividade] no topo; "Sair" saiu do cabeçalho (vai para a Conta).
func TestNavegacao_Cabecalho(t *testing.T) {
	html := renderizar(t, PaginaConta(Pagina{Usuario: usuarioTeste(), PodeSair: true, Aba: AbaConta}, OpConta{Versao: "teste"}))
	cab := reCabecalho.FindStringSubmatch(html)
	if cab == nil {
		t.Fatal("sem <header class=\"cabecalho\">")
	}
	contemTodos(t, cab[1], `href="/atividades/nova"`, "Nova atividade")
	naoContemNenhum(t, cab[1], "Sair", "/sair")
	contemTodos(t, html, `action="/sair"`, "Sair", "Ana Souza", "ana@exemplo.com")
	if i, j := strings.Index(html, "Pular para o conteúdo"), strings.Index(html, "<header"); i < 0 || i > j {
		t.Error(`"Pular para o conteúdo" deve vir antes do cabeçalho`)
	}
}

// Login: sem navegação nenhuma.
func TestNavegacao_LoginSemAbas(t *testing.T) {
	html := renderizar(t, PaginaEntrar(Pagina{Titulo: "Entrar"}, OpEntrar{}))
	naoContemNenhum(t, html, "barra-inferior", "Navegação principal", `href="/atividades/nova"`, "data-barra-inferior")
}

// Formulários escondem a barra inferior e mostram "✕ Cancelar" (UX §2.2).
func TestNavegacao_FormularioSemBarraInferior(t *testing.T) {
	p := Pagina{Usuario: usuarioTeste(), Aba: AbaAtividades}
	for nome, form := range map[string]FormAtividade{"nova": FormVazio(), "editar": {ID: 3, Nome: "X"}} {
		html := renderizar(t, PaginaFormAtividade(p, form))
		naoContemNenhum(t, html, `class="barra-inferior"`, "data-barra-inferior")
		contemTodos(t, html, "Cancelar")
		if reNavTopo.FindString(html) == "" {
			t.Errorf("%s: o PC continua com a navegação do topo", nome)
		}
	}
	lista := renderizar(t, PaginaAtividades(p, nil, 0))
	contemTodos(t, lista, `class="barra-inferior"`, "data-barra-inferior")
}

var (
	reFormPagina = regexp.MustCompile(`<div\b[^>]*\sdata-form-pagina[\s>]`)
	reSubstituir = regexp.MustCompile(`<a href="([^"]*)"[^>]*\sdata-substituir[\s>]`)
	reCancelar   = regexp.MustCompile(`<a href="([^"]*)"[^>]*\sdata-cancelar[\s>]`)
	reModelo     = regexp.MustCompile(`<a href="/atividades/nova\?modelo=`)
	reFormAcao   = regexp.MustCompile(`<form\b[^>]*\saction="([^"]*)"[^>]*>`)
)

// O formulário de atividade não deixa rastro no histórico (UX §5.8): o app.js
// lê data-form-pagina na página e data-substituir nos links que saem dela ou
// trocam o modelo, que continuam com href para funcionar sem JS. Só o Cancelar
// leva data-cancelar: volta para a tela anterior, e os modelos não.
func TestHistorico_MarcacoesDoFormulario(t *testing.T) {
	p := Pagina{Usuario: usuarioTeste(), Aba: AbaAtividades}
	modelos := []AtalhoModelo{{Slug: "a", Nome: "Água"}, {Slug: "b", Nome: "Ler"}}
	nova, comModelo := FormVazio(), FormVazio()
	nova.Atalhos, comModelo.Atalhos = modelos, modelos
	comModelo.Modelo = "a"
	casos := []struct {
		nome  string
		form  FormAtividade
		links []string // hrefs com data-substituir, na ordem da tela
	}{
		{"nova", nova, []string{"/atividades", "/atividades/nova?modelo=a", "/atividades/nova?modelo=b"}},
		{"nova com modelo", comModelo, []string{"/atividades", "/atividades/nova?modelo=a", "/atividades/nova?modelo=b", "/atividades/nova"}},
		{"editar", FormAtividade{ID: 3, Nome: "X"}, []string{"/atividades/3"}},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			html := renderizar(t, PaginaFormAtividade(p, c.form))
			if n := len(reFormPagina.FindAllString(html, -1)); n != 1 {
				t.Errorf("%d elementos com data-form-pagina, quero 1", n)
			}
			var links []string
			for _, m := range reSubstituir.FindAllStringSubmatch(html, -1) {
				links = append(links, m[1])
			}
			if !slices.Equal(links, c.links) {
				t.Errorf("data-substituir em %q, quero %q", links, c.links)
			}
			// O Cancelar é o primeiro link do formulário.
			if m := reCancelar.FindAllStringSubmatch(html, -1); len(m) != 1 || m[0][1] != c.links[0] {
				t.Errorf("data-cancelar em %q, quero só %q", m, c.links[0])
			}
		})
	}
}

// Salvar e Arquivar ignoram o segundo toque: o botão fica desabilitado com o
// pedido em voo e, no redirecionamento, até a página trocar.
func TestHistorico_EnvioUnico(t *testing.T) {
	p := Pagina{Usuario: usuarioTeste(), Aba: AbaAtividades}
	html := renderizar(t, PaginaFormAtividade(p, FormVazio())) +
		renderizar(t, PaginaFormAtividade(p, FormAtividade{ID: 3, Nome: "X"}))
	vistos := map[string]bool{}
	for _, m := range reFormAcao.FindAllStringSubmatch(html, -1) {
		vistos[m[1]] = true
		contemTodos(t, m[0], `hx-sync="this:drop"`, `hx-disabled-elt="find button`)
	}
	for _, acao := range []string{"/atividades/nova", "/atividades/3/editar", "/atividades/3/arquivar"} {
		if !vistos[acao] {
			t.Errorf("falta o formulário de %s", acao)
		}
	}
}

// Ao voltar para uma tela que já está no histórico, o app.js mostra o aviso
// que o destino mostraria com ?aviso=, e só pula a página da atividade depois
// de excluir: Salvar e Arquivar não levam data-exclui.
func TestHistorico_AvisoEExclusao(t *testing.T) {
	p := Pagina{Usuario: usuarioTeste(), Aba: AbaAtividades}
	nova := renderizar(t, PaginaFormAtividade(p, FormVazio()))
	naoContemNenhum(t, nova, "data-aviso-destino", "data-exclui")

	editar := renderizar(t, PaginaFormAtividade(p, FormAtividade{ID: 3, Nome: "X"}))
	naoContemNenhum(t, editar, "data-exclui")
	for _, m := range reFormAcao.FindAllStringSubmatch(editar, -1) {
		switch m[1] {
		case "/atividades/3/editar":
			contemTodos(t, m[0], `data-aviso-destino="`+MensagemMetaNova+`"`)
		case "/atividades/3/arquivar":
			naoContemNenhum(t, m[0], "data-aviso-destino")
		default:
			t.Errorf("formulário inesperado em Editar: %s", m[1])
		}
	}

	folha := renderizar(t, FolhaExclusao(ConfirmarExclusao{Atividade: domain.Atividade{ID: 3, Nome: "X"}}))
	m := reFormAcao.FindStringSubmatch(folha)
	if m == nil {
		t.Fatal("folha de exclusão sem formulário")
	}
	contemTodos(t, m[0], `action="/atividades/3/excluir"`, `data-exclui="/atividades/3"`,
		`data-aviso-destino="`+MensagemExcluida+`"`)
}

// Fora do formulário, os links empilham no histórico como qualquer outro: no
// primeiro uso da Hoje, o voltar a partir do modelo retorna à Hoje.
func TestHistorico_SemMarcacoesForaDoFormulario(t *testing.T) {
	p := Pagina{Usuario: usuarioTeste(), Aba: AbaHoje}
	dia := domain.NovaData(2026, 12, 16)
	modelos := []AtalhoModelo{{Slug: "a", Nome: "Água"}, {Slug: "b", Nome: "Ler"}}
	hoje := renderizar(t, PaginaHoje(p, domain.MontarHoje(nil, nil, nil, dia, dia), dia, OpHoje{Modelos: modelos}))
	if n := len(reModelo.FindAllString(hoje, -1)); n != len(modelos) {
		t.Errorf("primeiro uso com %d modelos, quero %d", n, len(modelos))
	}
	contemTodos(t, hoje, "Criar do zero")
	for nome, html := range map[string]string{
		"primeiro uso": hoje,
		"atividades":   renderizar(t, PaginaAtividades(p, []domain.Atividade{{ID: 3, Nome: "X"}}, 1)),
		"arquivadas":   renderizar(t, PaginaArquivadas(p, []domain.Atividade{{ID: 3, Nome: "X"}})),
	} {
		t.Run(nome, func(t *testing.T) {
			naoContemNenhum(t, html, "data-substituir", "data-cancelar", "data-form-pagina")
		})
	}
}

func TestPaginaHoje(t *testing.T) {
	p := Pagina{Usuario: usuarioTeste(), Aba: AbaHoje, PodeSair: true}
	dia := domain.NovaData(2026, 12, 16)
	modelos := []AtalhoModelo{{Slug: "a", Nome: "Água", Meta: "2.000 ml por dia"}, {Slug: "b", Nome: "Ler", Meta: "todo dia"}}
	vazia := renderizar(t, PaginaHoje(p, domain.MontarHoje(nil, nil, nil, dia, dia), dia, OpHoje{Modelos: modelos}))
	contemTodos(t, vazia, "Hoje", "Quarta, 16 de dezembro", `data-hoje="2026-12-16"`, "Olá, Ana!", "O que você quer acompanhar?",
		`href="/atividades/nova?modelo=a"`, "2.000 ml por dia", `href="/atividades/nova?modelo=b"`, "Criar do zero", `href="/atividades/nova"`)
	naoContemNenhum(t, vazia, "Nenhuma atividade ativa", "dica-hoje")

	arquivadas := renderizar(t, PaginaHoje(p, domain.MontarHoje(nil, nil, nil, dia, dia), dia, OpHoje{Arquivadas: 3}))
	contemTodos(t, arquivadas, "Nenhuma atividade ativa.", "Suas 3 atividades estão arquivadas.", `href="/atividades/arquivadas"`)
	naoContemNenhum(t, arquivadas, "O que você quer acompanhar?", "Criar do zero")

	atividades := []domain.Atividade{
		{ID: 9, Nome: "Ler", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria, AlvoDia: 100},
		{ID: 10, Nome: "Nadar", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiasFixos, AlvoDia: 100, DiasSemana: domain.BitDia(time.Friday)},
	}
	html := renderizar(t, PaginaHoje(p, domain.MontarHoje(atividades, map[int64]domain.Registros{9: {dia: 100}}, nil, dia, dia), dia, OpHoje{}))
	contemTodos(t, html, `href="/atividades/9"`, "Ler", "Para hoje", "<details", "Fora de hoje (1)", "Próxima: sex",
		"Tudo feito hoje ✓", `id="atividade-9"`, `id="checkin-9"`, `aria-pressed="true"`, `aria-label="Ler feita hoje"`,
		`action="/atividades/9/checkin"`, `hx-sync="this:drop"`, `name="feito" value="0"`, `name="data" value="2026-12-16"`)
	naoContemNenhum(t, html, "O que você quer acompanhar?")
	if strings.Index(html, "Nadar") < strings.Index(html, "<details") {
		t.Error("Nadar (não programada hoje) deveria estar dentro de Fora de hoje")
	}
	naoContemNenhum(t, html, "Dia livre por aqui.", "<details class=\"group space-y-3\" open", "dica-hoje")

	// Nada programado hoje: "Dia livre", "Fora de hoje" aberto e a dica junto.
	livre := renderizar(t, PaginaHoje(p, domain.MontarHoje(atividades[1:], nil, nil, dia, dia), dia, OpHoje{Dica: true}))
	contemTodos(t, livre, "Dia livre por aqui.", "<details class=\"group space-y-3\" open", `id="dica-hoje"`,
		"Toque no círculo para marcar. Tocou sem querer? Toque de novo.")
	if strings.Index(livre, "dica-hoje") < strings.Index(livre, "<details") {
		t.Error("a dica fica junto dos cards (dentro de Fora de hoje)")
	}

	// Com algo para hoje, a dica fica depois dos cards de Para hoje.
	comDica := renderizar(t, PaginaHoje(p, domain.MontarHoje(atividades, nil, nil, dia, dia), dia, OpHoje{Dica: true}))
	if i := strings.Index(comDica, "dica-hoje"); i < strings.Index(comDica, `id="atividade-9"`) || i > strings.Index(comDica, "<details") {
		t.Error("a dica deveria ficar entre os cards de Para hoje e Fora de hoje")
	}
}
