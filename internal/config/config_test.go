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

func TestBancoLocalPorPadrao(t *testing.T) {
	c, err := carregar(t, map[string]string{"DATABASE_PATH": "/tmp/x.db"})
	if err != nil {
		t.Fatal(err)
	}
	if c.Banco != "/tmp/x.db" || c.BancoRemoto() {
		t.Errorf("Banco = %q, remoto = %v", c.Banco, c.BancoRemoto())
	}
}

func TestTursoTemPrioridadeSobreArquivo(t *testing.T) {
	c, err := carregar(t, map[string]string{
		"DATABASE_PATH":      "/tmp/x.db",
		"TURSO_DATABASE_URL": "libsql://checkin-eu.turso.io",
		"TURSO_AUTH_TOKEN":   "token",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Banco != "libsql://checkin-eu.turso.io" || !c.BancoRemoto() || c.TokenBanco != "token" {
		t.Errorf("config do banco inesperada: %+v", c)
	}
}

func TestTursoExigeToken(t *testing.T) {
	_, err := carregar(t, map[string]string{"TURSO_DATABASE_URL": "libsql://checkin-eu.turso.io"})
	if err == nil || !strings.Contains(err.Error(), "TURSO_AUTH_TOKEN") {
		t.Fatalf("esperava erro de token, veio %v", err)
	}
	// Um sqld local por http dispensa o token.
	if _, err := carregar(t, map[string]string{"TURSO_DATABASE_URL": "http://127.0.0.1:8081"}); err != nil {
		t.Fatalf("http local sem token deveria passar, veio %v", err)
	}
}

func TestVercelProducaoRecusaBancoEmArquivo(t *testing.T) {
	_, err := carregar(t, map[string]string{"VERCEL": "1", "VERCEL_ENV": "production", "DATABASE_PATH": "/data/checkin.db"})
	if err == nil || !strings.Contains(err.Error(), "TURSO_DATABASE_URL") {
		t.Fatalf("esperava recusa do SQLite em arquivo na produção da Vercel, veio %v", err)
	}
}

func TestVercelPreviewSemTursoUsaBancoEfemero(t *testing.T) {
	base := map[string]string{"VERCEL": "1", "VERCEL_ENV": "preview", "DATABASE_PATH": "/data/checkin.db"}
	c, err := carregar(t, base)
	if err != nil {
		t.Fatal(err)
	}
	if !c.BancoEfemero || c.Banco != config.BancoEfemeroVercel {
		t.Errorf("preview sem Turso: efêmero = %v, banco = %q", c.BancoEfemero, c.Banco)
	}

	// Com Turso configurado no preview, usa o Turso.
	base["TURSO_DATABASE_URL"] = "libsql://checkin-preview.turso.io"
	base["TURSO_AUTH_TOKEN"] = "token"
	if c, err = carregar(t, base); err != nil || c.BancoEfemero || !c.BancoRemoto() {
		t.Errorf("preview com Turso: %v, efêmero = %v, remoto = %v", err, c.BancoEfemero, c.BancoRemoto())
	}
}

func TestVercelDeduzBaseURL(t *testing.T) {
	base := map[string]string{
		"VERCEL":                        "1",
		"TURSO_DATABASE_URL":            "libsql://checkin-eu.turso.io",
		"TURSO_AUTH_TOKEN":              "token",
		"VERCEL_URL":                    "checkin-abc123.vercel.app",
		"VERCEL_PROJECT_PRODUCTION_URL": "checkin.vercel.app",
	}

	c, err := carregar(t, base)
	if err != nil {
		t.Fatal(err)
	}
	if c.BaseURL != "https://checkin-abc123.vercel.app" {
		t.Errorf("preview: BaseURL = %q", c.BaseURL)
	}

	base["VERCEL_BRANCH_URL"] = "checkin-git-develop-eu.vercel.app"
	if c, _ = carregar(t, base); c.BaseURL != "https://checkin-git-develop-eu.vercel.app" {
		t.Errorf("preview: deveria preferir a URL da branch, veio %q", c.BaseURL)
	}

	base["VERCEL_ENV"] = "production"
	if c, _ = carregar(t, base); c.BaseURL != "https://checkin.vercel.app" {
		t.Errorf("produção: BaseURL = %q", c.BaseURL)
	}

	base["BASE_URL"] = "https://checkin.exemplo.com"
	if c, _ = carregar(t, base); c.BaseURL != "https://checkin.exemplo.com" {
		t.Errorf("BASE_URL explícita deveria vencer: %q", c.BaseURL)
	}
}
