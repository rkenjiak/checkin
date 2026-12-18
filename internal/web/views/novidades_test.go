package views

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"checkin"
	"checkin/internal/domain"
)

const changelogTeste = `# Changelog

Instruções para quem contribui: cada PR acrescenta uma linha.

## [Não lançado]

### Adicionado

- Página **Conta** com a [versão](docs/UX.md) e ` + "`/novidades`" + `.

### Corrigido

## [0.2.0] - 2026-12-16

### Adicionado

- Arquivar atividades,
  com confirmação.

### Removido

## [0.1.0] - 2026-12-10

[0.2.0]: https://exemplo.com/compare
`

func TestLerChangelog(t *testing.T) {
	got := LerChangelog(changelogTeste)
	quero := []VersaoNovidades{
		{Titulo: "Ainda não lançado", Secoes: []SecaoNovidades{
			{Titulo: "Adicionado", Itens: []string{"Página Conta com a versão e /novidades."}},
		}},
		{Titulo: "0.2.0 · 16/12/2026", Secoes: []SecaoNovidades{
			{Titulo: "Adicionado", Itens: []string{"Arquivar atividades, com confirmação."}},
		}},
	}
	if !reflect.DeepEqual(got, quero) {
		t.Errorf("LerChangelog =\n%#v\nquero\n%#v", got, quero)
	}
}

// O CHANGELOG.md de verdade (embutido no binário) rende versões com itens e
// nenhum resto de marcação.
func TestLerChangelog_ArquivoDoProjeto(t *testing.T) {
	versoes := LerChangelog(checkin.Changelog)
	if len(versoes) == 0 {
		t.Fatal("CHANGELOG.md sem versões")
	}
	for _, v := range versoes {
		for _, s := range v.Secoes {
			for _, item := range s.Itens {
				if strings.Contains(item, "**") || strings.Contains(item, "](") || strings.Contains(item, "`") {
					t.Errorf("%s/%s: marcação sobrou em %q", v.Titulo, s.Titulo, item)
				}
			}
		}
	}
}

func TestOpConta_TextoVersao(t *testing.T) {
	casos := map[OpConta]string{
		{Versao: "0.3.0", Commit: "abc1234"}:    "Versão 0.3.0 (abc1234)",
		{Versao: "dev", Commit: "desconhecido"}: "Versão dev",
		{Versao: "0.3.0-preview", Commit: ""}:   "Versão 0.3.0-preview",
	}
	for o, quero := range casos {
		if got := o.textoVersao(); got != quero {
			t.Errorf("%+v = %q, quero %q", o, got, quero)
		}
	}
}

func TestPaginaNovidades_SoUltimaVersaoAberta(t *testing.T) {
	p := Pagina{Titulo: "Novidades", Usuario: &domain.Usuario{ID: 1, Nome: "Ana"}, Aba: AbaConta}
	versoes := []VersaoNovidades{
		{Titulo: "0.3.0 · 17/12/2026", Secoes: []SecaoNovidades{{Titulo: "Adicionado", Itens: []string{"Novidade recente"}}}},
		{Titulo: "0.2.0 · 16/12/2026", Secoes: []SecaoNovidades{{Titulo: "Adicionado", Itens: []string{"Novidade antiga"}}}},
		{Titulo: "0.1.0 · 10/12/2026", Secoes: []SecaoNovidades{{Titulo: "Corrigido", Itens: []string{"Novidade mais antiga"}}}},
	}

	html := renderizar(t, PaginaNovidades(p, versoes))
	iDetails := strings.Index(html, "<details")
	if iDetails < 0 {
		t.Fatalf("sem <details> para as versões anteriores:\n%s", html)
	}
	if strings.Count(html, "<details") != 1 {
		t.Errorf("quero um único <details>:\n%s", html)
	}
	if aberto := regexp.MustCompile(`<details[^>]*\bopen\b`); aberto.MatchString(html) {
		t.Errorf("versões anteriores devem vir recolhidas:\n%s", html)
	}
	if i := strings.Index(html, "Novidade recente"); i < 0 || i > iDetails {
		t.Errorf("a versão mais recente deve vir fora (antes) do <details>:\n%s", html)
	}
	if i := strings.Index(html, "0.3.0 · 17/12/2026"); i < 0 || i > iDetails {
		t.Errorf("o título da versão mais recente deve vir antes do <details>:\n%s", html)
	}
	iFim := strings.Index(html[iDetails:], "</details>")
	if iFim < 0 {
		t.Fatalf("<details> sem </details>:\n%s", html)
	}
	resumo := html[iDetails : iDetails+iFim]
	for _, quero := range []string{"<summary", "Ver versões anteriores (2)", "0.2.0 · 16/12/2026", "Novidade antiga", "0.1.0 · 10/12/2026", "Novidade mais antiga"} {
		if !strings.Contains(resumo, quero) {
			t.Errorf("dentro do <details> falta %q:\n%s", quero, resumo)
		}
	}
	if strings.Index(resumo, "<summary") > strings.Index(resumo, "0.2.0") {
		t.Errorf("<summary> deve vir antes das versões anteriores:\n%s", resumo)
	}
}

func TestPaginaNovidades_UmaVersaoSemControle(t *testing.T) {
	p := Pagina{Titulo: "Novidades", Usuario: &domain.Usuario{ID: 1, Nome: "Ana"}, Aba: AbaConta}
	versoes := []VersaoNovidades{
		{Titulo: "0.1.0 · 10/12/2026", Secoes: []SecaoNovidades{{Titulo: "Adicionado", Itens: []string{"Primeira versão"}}}},
	}
	html := renderizar(t, PaginaNovidades(p, versoes))
	if !strings.Contains(html, "Primeira versão") {
		t.Errorf("falta a única versão:\n%s", html)
	}
	if strings.Contains(html, "<details") || strings.Contains(html, "Ver versões anteriores") {
		t.Errorf("com uma versão só não há controle de expansão:\n%s", html)
	}

	html = renderizar(t, PaginaNovidades(p, nil))
	if strings.Contains(html, "<details") {
		t.Errorf("sem versões não há controle de expansão:\n%s", html)
	}
}
