package static

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestMime_TiposRegistrados(t *testing.T) {
	for ext, quero := range map[string]string{
		".webmanifest": "application/manifest+json",
		".woff2":       "font/woff2",
	} {
		if got := mime.TypeByExtension(ext); got != quero {
			t.Errorf("mime %s = %q, quero %q", ext, got, quero)
		}
	}
}

func TestManifestHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	ManifestHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, CaminhoManifest, nil))
	res := rec.Result()
	if ct := res.Header.Get("Content-Type"); ct != "application/manifest+json" {
		t.Errorf("Content-Type = %q", ct)
	}
	var m map[string]any
	if err := json.NewDecoder(res.Body).Decode(&m); err != nil {
		t.Fatal(err)
	}
	for campo, quero := range map[string]string{
		"id": "/", "scope": "/", "start_url": "/", "display": "standalone",
		"lang": "pt-BR", "name": "CheckIn", "short_name": "CheckIn",
		"background_color": "#FAF7F1", "theme_color": "#FAF7F1",
	} {
		if m[campo] != quero {
			t.Errorf("%s = %v, quero %q", campo, m[campo], quero)
		}
	}
}

// Cada ícone do manifest existe, é PNG do tamanho declarado e a URL traz o
// hash do conteúdo; há 192 e 512 "any" e um 512 "maskable".
func TestManifest_Icones(t *testing.T) {
	m := Manifest()
	propositos := map[string]bool{}
	for _, ic := range m.Icons {
		propositos[ic.Sizes+" "+ic.Purpose] = true
		conferirIcone(t, ic)
	}
	for _, k := range []string{"192x192 any", "512x512 any", "512x512 maskable"} {
		if !propositos[k] {
			t.Errorf("falta ícone %s", k)
		}
	}
	if len(m.Shortcuts) != 1 {
		t.Fatalf("atalhos = %+v, quero 1", m.Shortcuts)
	}
	if m.Shortcuts[0].Name != "Nova atividade" || m.Shortcuts[0].URL != "/atividades/nova" {
		t.Errorf("atalho = %+v", m.Shortcuts[0])
	}
	for _, ic := range m.Shortcuts[0].Icons {
		conferirIcone(t, ic)
	}
}

func conferirIcone(t *testing.T, ic IconeManifest) {
	t.Helper()
	caminho, _, ok := strings.Cut(ic.Src, "?v=")
	if ic.Type != "image/png" || !strings.HasPrefix(caminho, Prefixo+"img/") || !ok {
		t.Errorf("ícone %+v", ic)
		return
	}
	conferirPNG(t, strings.TrimPrefix(caminho, Prefixo), ic.Sizes)
}

// iOS pinta de preto o transparente e o maskable é recortado: os dois são
// opacos, com o fundo da marca nos cantos.
func TestIcones_OpacosComFundoDaMarca(t *testing.T) {
	for _, nome := range []string{"img/apple-touch-icon.png", "img/icon-maskable-512.png"} {
		f, err := FS.Open(nome)
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := image.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("%s: %v", nome, err)
		}
		b := img.Bounds()
		for _, p := range []image.Point{b.Min, {b.Max.X - 1, b.Min.Y}, {b.Min.X, b.Max.Y - 1}, {b.Max.X - 1, b.Max.Y - 1}} {
			c := color.NRGBAModel.Convert(img.At(p.X, p.Y)).(color.NRGBA)
			if c != (color.NRGBA{0xBD, 0x49, 0x19, 0xFF}) {
				t.Errorf("%s: canto %v = %v, quero #BD4919 opaco", nome, p, c)
			}
		}
	}
}

func TestIcones_PNGsDoTamanhoCerto(t *testing.T) {
	conferirPNG(t, "img/favicon-32.png", "32x32")
	conferirPNG(t, "img/apple-touch-icon.png", "180x180")
}

func conferirPNG(t *testing.T, nome, tamanho string) {
	t.Helper()
	f, err := FS.Open(nome)
	if err != nil {
		t.Errorf("%s: %v", nome, err)
		return
	}
	defer func() { _ = f.Close() }()
	cfg, formato, err := image.DecodeConfig(f)
	if err != nil {
		t.Errorf("%s: %v", nome, err)
		return
	}
	if got := fmt.Sprintf("%dx%d", cfg.Width, cfg.Height); formato != "png" || got != tamanho {
		t.Errorf("%s: %s %s, quero png %s", nome, formato, got, tamanho)
	}
}

// Os SVG não podem ter gradiente, id/<defs> (colidem entre SVGs inline) nem
// opacidade, e o fundo é o terracota sólido (docs/IDENTIDADE_VISUAL.md §6).
func TestIcones_SVGSolidos(t *testing.T) {
	proibido := regexp.MustCompile(`(?i)gradient|\bid=|<defs|opacity|url\(`)
	arquivos := map[string]string{}
	for _, nome := range []string{"img/icon.svg", "img/favicon.svg"} {
		b, err := fs.ReadFile(FS, nome)
		if err != nil {
			t.Fatal(err)
		}
		arquivos[nome] = string(b)
	}
	for _, nome := range []string{"../assets/icon.svg", "../assets/icon-maskable.svg", "../assets/apple-touch-icon.svg"} {
		b, err := os.ReadFile(nome)
		if err != nil {
			t.Fatal(err)
		}
		arquivos[nome] = string(b)
	}
	for nome, svg := range arquivos {
		if proibido.MatchString(svg) {
			t.Errorf("%s: tem %q", nome, proibido.FindString(svg))
		}
		if !strings.Contains(svg, `fill="#BD4919"`) {
			t.Errorf("%s: sem o fundo #BD4919", nome)
		}
	}
	if arquivos["img/icon.svg"] != arquivos["../assets/icon.svg"] {
		t.Error("assets/icon.svg difere de static/img/icon.svg")
	}
	if strings.Contains(arquivos["img/favicon.svg"], "A15.5") || !strings.Contains(arquivos["img/favicon.svg"], `stroke-width="9"`) {
		t.Error("favicon.svg deve ter só o ✓, com traço 9")
	}
	if !strings.Contains(arquivos["../assets/icon-maskable.svg"], `translate(32 32) scale(7)`) {
		t.Error("icon-maskable.svg deve usar translate(32 32) scale(7)")
	}
}
