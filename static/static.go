// Package static embute CSS, JS, imagens e a fonte no binário e gera URLs com hash do
// conteúdo, para que possam ser servidos com cache "immutable".
package static

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"sync"
)

//go:embed css/app.css js img fonts
var arquivos embed.FS

// FS expõe os arquivos embutidos (caminhos relativos, ex. "css/app.css").
var FS fs.FS = arquivos

// Prefixo é onde os arquivos são servidos.
const Prefixo = "/static/"

// URLFonte é a URL literal da Plus Jakarta Sans (subset em fonts/). O
// @font-face do tailwind.css não tem como calcular o hash do conteúdo, então
// a versão é manual: o <link rel="preload"> do layout e o @font-face usam
// EXATAMENTE esta string (senão o navegador baixa a fonte duas vezes). Ao
// trocar o arquivo, suba o ?v= aqui e no tailwind.css (fonte_test.go cobra).
const URLFonte = Prefixo + "fonts/plus-jakarta-sans.woff2?v=1"

var (
	hashes   = map[string]string{}
	hashesMu sync.Mutex
)

// URL devolve o caminho público do arquivo com ?v=<hash do conteúdo>.
func URL(nome string) string {
	hashesMu.Lock()
	defer hashesMu.Unlock()
	h, ok := hashes[nome]
	if !ok {
		conteudo, err := fs.ReadFile(FS, nome)
		if err != nil {
			panic("static: arquivo inexistente: " + nome)
		}
		soma := sha256.Sum256(conteudo)
		h = hex.EncodeToString(soma[:4])
		hashes[nome] = h
	}
	return Prefixo + nome + "?v=" + h
}

// Handler serve os arquivos embutidos. Como as URLs carregam o hash do
// conteúdo, o navegador pode guardar por um ano.
func Handler() http.Handler {
	arquivos := http.StripPrefix(Prefixo, http.FileServerFS(FS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("v") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=300")
		}
		arquivos.ServeHTTP(w, r)
	})
}
