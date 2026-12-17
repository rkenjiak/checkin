package views

import (
	"reflect"
	"strings"
	"testing"

	"checkin"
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
