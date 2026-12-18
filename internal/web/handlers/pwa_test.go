package handlers_test

import (
	"net/http"
	"regexp"
	"testing"

	"checkin/static"
)

// Manifest e apple-touch-icon ficam na raiz e são públicos (o navegador os
// busca sem sessão).
func TestPWA_RotasPublicasNaRaiz(t *testing.T) {
	a, _ := novoApp(t, false)
	res := a.req("GET", "/manifest.webmanifest", nil, opcoes{})
	corpo := esperarStatus(t, res, http.StatusOK)
	if ct := res.Header.Get("Content-Type"); ct != "application/manifest+json" {
		t.Errorf("Content-Type = %q", ct)
	}
	contem(t, corpo, `"start_url": "/"`, `"display": "standalone"`, `"Nova atividade"`)
	if cc := res.Header.Get("Cache-Control"); cc != "public, max-age=300" {
		t.Errorf("manifest Cache-Control = %q", cc)
	}
	for _, m := range reSrcIcone.FindAllStringSubmatch(corpo, -1) {
		res := a.req("GET", m[1], nil, opcoes{})
		esperarStatus(t, res, http.StatusOK)
		if ct := res.Header.Get("Content-Type"); ct != "image/png" {
			t.Errorf("%s: Content-Type = %q", m[1], ct)
		}
	}

	for _, caminho := range []string{"/apple-touch-icon.png", "/apple-touch-icon-precomposed.png"} {
		res := a.req("GET", caminho, nil, opcoes{})
		esperarStatus(t, res, http.StatusOK)
		if ct := res.Header.Get("Content-Type"); ct != "image/png" {
			t.Errorf("%s: Content-Type = %q", caminho, ct)
		}
		if cc := res.Header.Get("Cache-Control"); cc != "public, max-age=86400" {
			t.Errorf("%s: Cache-Control = %q", caminho, cc)
		}
	}
}

var reSrcIcone = regexp.MustCompile(`"src": "([^"]+)"`)

// O <head> aponta favicon (só o ✓), reserva PNG, apple-touch-icon, manifest
// e as metas do iOS, também na tela de login.
func TestPWA_HeadComIconesEMetas(t *testing.T) {
	a, _ := novoApp(t, false)
	corpo := esperarStatus(t, a.req("GET", "/entrar", nil, opcoes{}), http.StatusOK)
	contem(t, corpo,
		`<link rel="icon" href="/static/img/favicon.svg?v=`, `sizes="any" type="image/svg+xml"`,
		`<link rel="icon" href="/static/img/favicon-32.png?v=`,
		`<link rel="apple-touch-icon" href="/static/img/apple-touch-icon.png?v=`,
		`<link rel="manifest" href="/manifest.webmanifest">`,
		`<meta name="apple-mobile-web-app-capable" content="yes">`,
		`<meta name="mobile-web-app-capable" content="yes">`,
		`<meta name="apple-mobile-web-app-title" content="CheckIn">`,
		`<meta name="apple-mobile-web-app-status-bar-style" content="default">`,
	)
}

// A fonte (CI-25) é pré-carregada em toda página, inclusive no login, com a
// mesma URL do @font-face e crossorigin (fonte sempre é buscada em modo CORS;
// sem o atributo o preload é descartado e a fonte baixa duas vezes). A
// resposta passa pelo middleware real (CSP default-src 'self' cobre a fonte).
func TestFonte_PreloadNoHeadEServida(t *testing.T) {
	a, _ := novoApp(t, false)
	corpo := esperarStatus(t, a.req("GET", "/entrar", nil, opcoes{}), http.StatusOK)
	contem(t, corpo,
		`<link rel="preload" href="`+static.URLFonte+`" as="font" type="font/woff2" crossorigin="anonymous">`,
	)

	res := a.req("GET", static.URLFonte, nil, opcoes{})
	esperarStatus(t, res, http.StatusOK)
	if ct := res.Header.Get("Content-Type"); ct != "font/woff2" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cc := res.Header.Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q", cc)
	}
}
