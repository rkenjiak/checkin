package views

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

// icones lista todos os componentes de icones.templ: um por ícone de
// docs/IDENTIDADE_VISUAL.md §5. Ícone novo entra aqui também.
var icones = map[string]func(string) templ.Component{
	"circle-check":  IconeCircleCheck,
	"list":          IconeList,
	"circle-user":   IconeCircleUser,
	"check":         IconeCheck,
	"plus":          IconePlus,
	"minus":         IconeMinus,
	"ellipsis":      IconeEllipsis,
	"chevron-left":  IconeChevronLeft,
	"chevron-right": IconeChevronRight,
	"arrow-left":    IconeArrowLeft,
	"x":             IconeX,
	"flame":         IconeFlame,
	"crown":         IconeCrown,
	"contrast":      IconeContrast,
	"pencil":        IconePencil,
	"archive":       IconeArchive,
	"trash-2":       IconeTrash2,
	"wifi-off":      IconeWifiOff,
	"download":      IconeDownload,
}

func TestIcones(t *testing.T) {
	exigidos := map[string]string{
		"xmlns":           "http://www.w3.org/2000/svg",
		"viewBox":         "0 0 24 24",
		"fill":            "none",
		"stroke":          "currentColor",
		"stroke-width":    "2",
		"stroke-linecap":  "round",
		"stroke-linejoin": "round",
		"aria-hidden":     "true",
		"focusable":       "false",
		"class":           "size-5 text-acento",
	}
	permitidos := map[string]bool{"svg": true, "path": true, "circle": true, "rect": true, "line": true, "polyline": true}

	for nome, icone := range icones {
		t.Run(nome, func(t *testing.T) {
			var buf bytes.Buffer
			if err := icone("size-5 text-acento").Render(context.Background(), &buf); err != nil {
				t.Fatalf("render: %v", err)
			}
			saida := buf.String()
			if !strings.HasPrefix(saida, "<svg ") {
				t.Fatalf("não começa com <svg: %q", saida)
			}

			dec := xml.NewDecoder(strings.NewReader(saida))
			raiz, formas := true, 0
			for {
				tok, err := dec.Token()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("SVG inválido: %v\n%s", err, saida)
				}
				el, ok := tok.(xml.StartElement)
				if !ok {
					continue
				}
				if !permitidos[el.Name.Local] {
					t.Errorf("elemento <%s> não permitido", el.Name.Local)
				}
				if raiz != (el.Name.Local == "svg") {
					t.Errorf("<svg> precisa ser a raiz e única: achei <%s>", el.Name.Local)
				}
				attrs := map[string]string{}
				for _, a := range el.Attr {
					if a.Name.Local == "style" || a.Name.Local == "id" || strings.HasPrefix(a.Name.Local, "on") {
						t.Errorf("atributo %q proibido em <%s>", a.Name.Local, el.Name.Local)
					}
					attrs[a.Name.Local] = a.Value
				}
				if raiz {
					for k, v := range exigidos {
						if attrs[k] != v {
							t.Errorf("<svg> %s=%q, quero %q", k, attrs[k], v)
						}
					}
				} else {
					formas++
				}
				raiz = false
			}
			if formas == 0 {
				t.Error("ícone sem nenhuma forma")
			}
		})
	}
}

func TestIcones_ClasseVazia(t *testing.T) {
	var buf bytes.Buffer
	if err := IconeCheck("").Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `aria-hidden="true"`) {
		t.Errorf("faltou aria-hidden: %s", buf.String())
	}
}
