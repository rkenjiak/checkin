package views

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// rePaletaPadrao pega classes da paleta padrão do Tailwind (stone-200,
// amber-600, red-50/40, bg-white, text-black…). O tailwind.css zera essa
// paleta (--color-*: initial), então elas não geram CSS: as telas devem usar
// só os tokens "Caderno Vivo" (bg-fundo, text-texto, bg-marca…).
var rePaletaPadrao = regexp.MustCompile(
	`(?:^|[\s"':])(?:[a-z0-9-]+-)?` +
		`(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)` +
		`-(?:50|[1-9]00|950)\b` +
		`|(?:^|[\s"':])[a-z0-9-]+-(?:white|black)(?:/\d+)?(?:$|[\s"'])`)

func TestTemplates_SemPaletaPadraoDoTailwind(t *testing.T) {
	// Recursivo, como o @source do tailwind.css (**/*.templ).
	var arquivos []string
	err := filepath.WalkDir(".", func(caminho string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(caminho, ".templ") {
			arquivos = append(arquivos, caminho)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(arquivos) == 0 {
		t.Fatal("nenhum .templ encontrado")
	}
	for _, arq := range arquivos {
		conteudo, err := os.ReadFile(arq)
		if err != nil {
			t.Fatal(err)
		}
		for i, linha := range strings.Split(string(conteudo), "\n") {
			for _, m := range rePaletaPadrao.FindAllString(linha, -1) {
				t.Errorf("%s:%d: classe da paleta padrão %q; use um token (IDENTIDADE_VISUAL §3)", arq, i+1, strings.TrimSpace(m))
			}
		}
	}
}

func TestRePaletaPadrao(t *testing.T) {
	casos := map[string]bool{
		`class="bg-stone-50"`:             true,
		`class="text-amber-600"`:          true,
		`class="hover:bg-red-50/40 p-2"`:  true,
		`class="bg-white"`:                true,
		`class="p-2 text-black"`:          true,
		`class="ring-white/20"`:           true,
		`class="bg-fundo text-texto"`:     false,
		`class="selo selo-marca"`:         false,
		`class="border-borda-forte"`:      false,
		`class="whitespace-nowrap"`:       false,
		`<p>Ex.: azul-claro</p>`:          false,
		`<p>fundo "white" ou "black"</p>`: false,
	}
	for entrada, esperado := range casos {
		if got := rePaletaPadrao.MatchString(entrada); got != esperado {
			t.Errorf("%s: casou=%v, esperado %v", entrada, got, esperado)
		}
	}
}
