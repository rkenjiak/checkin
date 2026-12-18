package static

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

// CaminhoServiceWorker é onde o service worker é servido: na raiz, para que o
// escopo seja o site inteiro (docs/UX.md §8).
const CaminhoServiceWorker = "/sw.js"

// CaminhoOffline é a página mostrada pelo service worker quando a navegação
// falha sem rede. É pública e não tem dados do usuário.
const CaminhoOffline = "/offline"

//go:embed sw.js
var corpoServiceWorker string

// assetsOffline são os assets que a /offline usa: entram no cache já na
// instalação, para a página abrir sem rede com estilo, ícone e app.js.
var assetsOffline = []string{
	"css/app.css",
	"js/htmx.min.js",
	"js/app.js",
	"img/icon.svg",
	"img/favicon.svg",
	"img/favicon-32.png",
}

// PrecacheServiceWorker é a lista de URLs guardadas na instalação: a /offline
// e os assets dela, sempre com ?v= (o hash do conteúdo, ou a versão manual
// da fonte, URLFonte, que o layout pré-carrega). Nada além disso entra no
// cache do service worker.
func PrecacheServiceWorker() []string {
	urls := []string{CaminhoOffline}
	for _, nome := range assetsOffline {
		urls = append(urls, URL(nome))
	}
	return append(urls, URLFonte)
}

// NomeCacheServiceWorker é o nome do cache: a versão do app mais um resumo das
// URLs pré-carregadas. Uma versão nova (ou, em dev, um asset alterado) troca o
// nome, e o activate apaga os caches antigos.
func NomeCacheServiceWorker(versao string) string {
	soma := sha256.Sum256([]byte(strings.Join(PrecacheServiceWorker(), "\n")))
	if versao == "" {
		versao = "dev"
	}
	return "checkin-" + versao + "-" + hex.EncodeToString(soma[:4])
}

// ServiceWorker monta o script: as constantes (em JSON, à prova de aspas na
// versão) seguidas do corpo de sw.js.
func ServiceWorker(versao string) []byte {
	js := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			panic("static: service worker: " + err.Error())
		}
		return string(b)
	}
	var b bytes.Buffer
	b.WriteString("\"use strict\";\n")
	b.WriteString("const CACHE = " + js(NomeCacheServiceWorker(versao)) + ";\n")
	b.WriteString("const CAMINHO_OFFLINE = " + js(CaminhoOffline) + ";\n")
	b.WriteString("const PRECACHE = " + js(PrecacheServiceWorker()) + ";\n\n")
	b.WriteString(corpoServiceWorker)
	return b.Bytes()
}

// ServiceWorkerHandler serve o script em CaminhoServiceWorker. no-cache: o
// navegador confere a versão a cada visita e instala a nova logo.
func ServiceWorkerHandler(versao string) http.Handler {
	var (
		script []byte
		uma    sync.Once
	)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uma.Do(func() { script = ServiceWorker(versao) })
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "sw.js", time.Time{}, bytes.NewReader(script))
	})
}
