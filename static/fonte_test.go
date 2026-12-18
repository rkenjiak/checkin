package static

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Fonte auto-hospedada (CI-25, docs/IDENTIDADE_VISUAL.md §4 e §11).

const arquivoFonte = "fonts/plus-jakarta-sans.woff2"

// hashFonte amarra o conteúdo do woff2 ao ?v= de URLFonte: o arquivo é
// servido com cache immutable, então trocar a fonte sem subir a versão
// deixaria o navegador com a antiga para sempre. Ao regerar o subset, suba o
// ?v= (URLFonte e tailwind.css) e atualize as duas constantes.
const (
	versaoFonte = "?v=1"
	hashFonte   = "d3c165ee82217ffc"
)

func TestFonte_VersaoAcompanhaConteudo(t *testing.T) {
	b, err := fs.ReadFile(FS, arquivoFonte)
	if err != nil {
		t.Fatal(err)
	}
	soma := sha256.Sum256(b)
	if h := hex.EncodeToString(soma[:8]); h != hashFonte {
		t.Errorf("o woff2 mudou (hash %s, esperado %s): suba o ?v= em URLFonte e no tailwind.css e atualize versaoFonte/hashFonte", h, hashFonte)
	}
	if !strings.HasSuffix(URLFonte, versaoFonte) {
		t.Errorf("URLFonte = %q, esperado sufixo %q", URLFonte, versaoFonte)
	}
}

func TestFonte_ArquivoSubsetPequeno(t *testing.T) {
	b, err := fs.ReadFile(FS, arquivoFonte)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "wOF2") {
		t.Error("o arquivo não é woff2 (assinatura wOF2)")
	}
	if len(b) > 40*1024 {
		t.Errorf("woff2 com %d bytes; o limite é 40 KB", len(b))
	}
	// A OFL exige a licença junto da fonte.
	ofl, err := fs.ReadFile(FS, "fonts/OFL.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ofl), "SIL Open Font License, Version 1.1") {
		t.Error("fonts/OFL.txt sem o texto da OFL 1.1")
	}
}

// O preload só é aproveitado se a URL for idêntica à do @font-face (inclusive
// o ?v=); senão o navegador baixa a fonte duas vezes.
func TestFonte_FontFaceUsaAURLDoPreload(t *testing.T) {
	css := lerAppCSS(t)
	i := strings.Index(css, "@font-face{")
	if i < 0 {
		t.Fatal("app.css sem @font-face")
	}
	bloco := blocoBalanceado(css[i:])
	for _, s := range []string{
		"font-family:Plus Jakarta Sans",
		"src:url(" + URLFonte + ")",
		`format("woff2")`,
		"font-weight:400 700",
		"font-display:optional",
		"unicode-range:U+20-7E,U+A0-FF,",
		"U+2039-203A,U+2190-2192,U+2212",
	} {
		if !strings.Contains(bloco, s) {
			t.Errorf("@font-face sem %q: %s", s, bloco)
		}
	}
	if strings.Count(css, "@font-face{") != 1 {
		t.Error("o app.css deve ter exatamente um @font-face (o da fonte com preload)")
	}
	if strings.Count(css, "plus-jakarta-sans.woff2") != 1 {
		t.Error("o app.css deve referenciar o woff2 uma única vez (só no @font-face)")
	}

	fonte, err := os.ReadFile("css/tailwind.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(fonte), `url("`+URLFonte+`")`) {
		t.Errorf("tailwind.css sem url(%q) literal", URLFonte)
	}
}

// --font-sans começa pela Plus Jakarta Sans e mantém a pilha do sistema de
// reserva (font-display: optional pode ficar sem a fonte na primeira visita).
func TestFonte_PilhaComReservaDoSistema(t *testing.T) {
	css := lerAppCSS(t)
	if !strings.Contains(css, `--default-font-family:"Plus Jakarta Sans", ui-sans-serif, system-ui,`) &&
		!strings.Contains(css, `font-family:Plus Jakarta Sans,ui-sans-serif,system-ui,`) {
		t.Error("pilha de fontes não começa por Plus Jakarta Sans seguida da do sistema")
	}
}

func TestFonte_ServidaComTipoECacheImutavel(t *testing.T) {
	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, URLFonte, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "font/woff2" {
		t.Errorf("Content-Type = %q, quero font/woff2", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q", cc)
	}
}
