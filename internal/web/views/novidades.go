package views

import (
	"regexp"
	"strings"
)

// VersaoNovidades é uma versão do CHANGELOG ("0.2.0 · 16/12/2026").
type VersaoNovidades struct {
	Titulo string
	Secoes []SecaoNovidades
}

// SecaoNovidades é um grupo de mudanças ("Adicionado", "Corrigido").
type SecaoNovidades struct {
	Titulo string
	Itens  []string
}

var (
	reLinkMarkdown = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	reVersao       = regexp.MustCompile(`^\[([^\]]+)\](?:\s*-\s*(\d{4})-(\d{2})-(\d{2}))?`)
)

// LerChangelog converte o CHANGELOG.md (Keep a Changelog) em versões para a
// página Novidades. Só o subconjunto que o arquivo usa: "## [versão] - data",
// "### Seção" e itens "- texto". O texto antes da 1ª versão (instruções para
// quem contribui) é ignorado, assim como versões e seções sem itens.
// Marcação em linha vira texto puro: o Templ escapa tudo.
func LerChangelog(md string) []VersaoNovidades {
	var versoes []VersaoNovidades
	var versao *VersaoNovidades
	var secao *SecaoNovidades
	fechar := func() {
		if versao == nil {
			return
		}
		if secao != nil && len(secao.Itens) > 0 {
			versao.Secoes = append(versao.Secoes, *secao)
		}
		secao = nil
		if len(versao.Secoes) > 0 {
			versoes = append(versoes, *versao)
		}
		versao = nil
	}
	for linha := range strings.SplitSeq(md, "\n") {
		linha = strings.TrimRight(linha, " \r")
		switch {
		case strings.HasPrefix(linha, "## "):
			fechar()
			versao = &VersaoNovidades{Titulo: tituloVersao(strings.TrimPrefix(linha, "## "))}
		case versao == nil:
			// Introdução do arquivo, antes da primeira versão. (Os links de
			// referência do fim não casam com nenhum caso abaixo e são ignorados.)
		case strings.HasPrefix(linha, "### "):
			if secao != nil && len(secao.Itens) > 0 {
				versao.Secoes = append(versao.Secoes, *secao)
			}
			secao = &SecaoNovidades{Titulo: textoPuro(strings.TrimPrefix(linha, "### "))}
		case strings.HasPrefix(linha, "- ") && secao != nil:
			secao.Itens = append(secao.Itens, textoPuro(strings.TrimPrefix(linha, "- ")))
		case strings.HasPrefix(linha, "  ") && secao != nil && len(secao.Itens) > 0:
			// Continuação do item na linha seguinte.
			i := len(secao.Itens) - 1
			secao.Itens[i] += " " + textoPuro(strings.TrimSpace(linha))
		}
	}
	fechar()
	return versoes
}

// tituloVersao: "[0.2.0] - 2026-12-16" → "0.2.0 · 16/12/2026";
// "[Não lançado]" → "Ainda não lançado".
func tituloVersao(s string) string {
	m := reVersao.FindStringSubmatch(s)
	if m == nil {
		return textoPuro(s)
	}
	if strings.EqualFold(m[1], "Não lançado") {
		return "Ainda não lançado"
	}
	if m[2] == "" {
		return m[1]
	}
	return m[1] + " · " + m[4] + "/" + m[3] + "/" + m[2]
}

// textoPuro tira a marcação em linha do Markdown: links viram o texto deles,
// e **, ` somem.
func textoPuro(s string) string {
	s = reLinkMarkdown.ReplaceAllString(s, "$1")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "`", "")
	return strings.TrimSpace(s)
}

// OpConta são os dados da aba Conta além da Pagina.
type OpConta struct {
	Versao string
	Commit string // vazio ou "desconhecido" = não mostra
}

// textoVersao: "Versão 0.3.0 (abc1234)", a mesma fonte do /health.
func (o OpConta) textoVersao() string {
	v := "Versão " + o.Versao
	if o.Commit != "" && o.Commit != "desconhecido" {
		v += " (" + o.Commit + ")"
	}
	return v
}

// URLNovidades é a página com o CHANGELOG.
const URLNovidades = "/novidades"

// versoesAnteriores são as versões depois da mais recente: as que a página
// Novidades guarda no <details> "Ver versões anteriores".
func versoesAnteriores(versoes []VersaoNovidades) []VersaoNovidades {
	if len(versoes) < 2 {
		return nil
	}
	return versoes[1:]
}
