package config_test

import (
	"strings"
	"testing"

	"checkin/internal/config"
)

func carregar(t *testing.T, vars map[string]string) (config.Config, error) {
	t.Helper()
	return config.Carregar(func(k string) string { return vars[k] })
}

func TestPadroesEmDesenvolvimento(t *testing.T) {
	c, err := carregar(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Producao || !c.SemAuth() || c.Addr != ":8080" || c.BaseURL != "http://localhost:8080" {
		t.Errorf("padrões inesperados: %+v", c)
	}
	if c.SegredoAuth != config.SegredoDev {
		t.Errorf("em dev deveria usar o segredo de desenvolvimento")
	}
}

func TestProducaoRecusaSemAuth(t *testing.T) {
	_, err := carregar(t, map[string]string{"APP_ENV": "production"})
	if err == nil || !strings.Contains(err.Error(), "sem autenticação") {
		t.Fatalf("esperava recusa por falta de auth, veio %v", err)
	}
}

func TestProducaoAceitaSemAuthExplicito(t *testing.T) {
	c, err := carregar(t, map[string]string{"APP_ENV": "production", "ALLOW_NO_AUTH": "true"})
	if err != nil {
		t.Fatalf("ALLOW_NO_AUTH=true deveria permitir, veio %v", err)
	}
	if !c.SemAuth() {
		t.Error("esperava modo sem auth")
	}
}

func TestProducaoComGoogleExigeSegredoForte(t *testing.T) {
	base := map[string]string{
		"APP_ENV":              "production",
		"GOOGLE_CLIENT_ID":     "id",
		"GOOGLE_CLIENT_SECRET": "segredo",
		"BASE_URL":             "https://checkin.exemplo.com/",
	}
	if _, err := carregar(t, base); err == nil || !strings.Contains(err.Error(), "AUTH_SECRET") {
		t.Fatalf("esperava erro de AUTH_SECRET, veio %v", err)
	}

	base["AUTH_SECRET"] = strings.Repeat("x", 32)
	base["ALLOWED_EMAILS"] = " Eu@Exemplo.com , ,outra@exemplo.com"
	c, err := carregar(t, base)
	if err != nil {
		t.Fatal(err)
	}
	if c.BaseURL != "https://checkin.exemplo.com" || !c.CookiesSeguros() {
		t.Errorf("BaseURL/cookies: %q %v", c.BaseURL, c.CookiesSeguros())
	}
	if len(c.EmailsPermitidos) != 2 || c.EmailsPermitidos[0] != "eu@exemplo.com" {
		t.Errorf("EmailsPermitidos = %v", c.EmailsPermitidos)
	}
}

func TestPortaPorPORT(t *testing.T) {
	c, err := carregar(t, map[string]string{"PORT": "3000"})
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":3000" {
		t.Errorf("Addr = %q", c.Addr)
	}
}
