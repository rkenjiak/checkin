package views

import (
	"regexp"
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
