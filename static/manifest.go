package static

import (
	"bytes"
	"encoding/json"
	"mime"
	"net/http"
	"sync"
	"time"
)

// Tipos que o pacote mime do Go não conhece em todo sistema (ele também lê
// /etc/mime.types, que varia entre máquinas e imagens Docker).
func init() {
	for ext, tipo := range map[string]string{
		".webmanifest": "application/manifest+json",
		".woff2":       "font/woff2",
	} {
		if err := mime.AddExtensionType(ext, tipo); err != nil {
			panic("static: registrar tipo " + ext + ": " + err.Error())
		}
	}
}

// CaminhoManifest é onde o manifest do PWA é servido: na raiz, para que o
// escopo do app seja o site inteiro.
const CaminhoManifest = "/manifest.webmanifest"

// CorFundoPWA é o background_color/theme_color do manifest (docs/IDENTIDADE_VISUAL.md §6).
const CorFundoPWA = "#FAF7F1"

// IconeManifest é um item de "icons" do manifest.
type IconeManifest struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose"`
}

// AtalhoManifest é um item de "shortcuts" do manifest.
type AtalhoManifest struct {
	Name      string          `json:"name"`
	ShortName string          `json:"short_name,omitempty"`
	URL       string          `json:"url"`
	Icons     []IconeManifest `json:"icons,omitempty"`
}

// WebManifest é o manifest do PWA (docs/UX.md §8).
type WebManifest struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	ShortName       string           `json:"short_name"`
	Description     string           `json:"description"`
	Lang            string           `json:"lang"`
	Dir             string           `json:"dir"`
	StartURL        string           `json:"start_url"`
	Scope           string           `json:"scope"`
	Display         string           `json:"display"`
	BackgroundColor string           `json:"background_color"`
	ThemeColor      string           `json:"theme_color"`
	Icons           []IconeManifest  `json:"icons"`
	Shortcuts       []AtalhoManifest `json:"shortcuts"`
}

// Manifest monta o manifest com as URLs dos ícones já com ?v=<hash>.
func Manifest() WebManifest {
	png := func(nome, tamanho, proposito string) IconeManifest {
		return IconeManifest{Src: URL("img/" + nome), Sizes: tamanho, Type: "image/png", Purpose: proposito}
	}
	return WebManifest{
		ID:              "/",
		Name:            "CheckIn",
		ShortName:       "CheckIn",
		Description:     "Check-ins nas suas atividades do dia a dia.",
		Lang:            "pt-BR",
		Dir:             "ltr",
		StartURL:        "/",
		Scope:           "/",
		Display:         "standalone",
		BackgroundColor: CorFundoPWA,
		ThemeColor:      CorFundoPWA,
		Icons: []IconeManifest{
			png("icon-192.png", "192x192", "any"),
			png("icon-512.png", "512x512", "any"),
			png("icon-maskable-512.png", "512x512", "maskable"),
		},
		Shortcuts: []AtalhoManifest{{
			Name:      "Nova atividade",
			ShortName: "Nova",
			URL:       "/atividades/nova",
			Icons:     []IconeManifest{png("icon-192.png", "192x192", "any")},
		}},
	}
}

var (
	manifestJSON []byte
	manifestUma  sync.Once
)

// ManifestHandler serve o manifest em CaminhoManifest. Ele não leva ?v=, então
// fica pouco tempo em cache; os ícones que ele aponta, sim, são imutáveis.
func ManifestHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		manifestUma.Do(func() {
			b, err := json.MarshalIndent(Manifest(), "", "  ")
			if err != nil {
				panic("static: manifest: " + err.Error())
			}
			manifestJSON = b
		})
		w.Header().Set("Content-Type", mime.TypeByExtension(".webmanifest"))
		w.Header().Set("Cache-Control", "public, max-age=300")
		http.ServeContent(w, r, "manifest.webmanifest", time.Time{}, bytes.NewReader(manifestJSON))
	})
}

// AppleTouchIconHandler serve o apple-touch-icon também na raiz, onde o iOS
// procura quando a página não aponta um (ex.: favoritos e atalhos antigos).
func AppleTouchIconHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeFileFS(w, r, FS, "img/apple-touch-icon.png")
	})
}
