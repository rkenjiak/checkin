package config_test

import (
	"slices"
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

func TestVercelProducaoRecusaAllowNoAuth(t *testing.T) {
	base := map[string]string{
		"VERCEL":             "1",
		"VERCEL_ENV":         "production",
		"APP_ENV":            "production",
		"TURSO_DATABASE_URL": "libsql://checkin-prod.turso.io",
		"TURSO_AUTH_TOKEN":   "token",
		"ALLOW_NO_AUTH":      "true",
	}
	if _, err := carregar(t, base); err == nil || !strings.Contains(err.Error(), "ALLOW_NO_AUTH") {
		t.Fatalf("esperava recusa de ALLOW_NO_AUTH na produção da Vercel, veio %v", err)
	}

	// Mesmo com Google configurado, ALLOW_NO_AUTH não pode vazar para a produção da Vercel.
	base["GOOGLE_CLIENT_ID"] = "id"
	base["GOOGLE_CLIENT_SECRET"] = "segredo"
	base["BASE_URL"] = "https://checkin.exemplo.com"
	base["AUTH_SECRET"] = strings.Repeat("x", 32)
	base["ADMIN_EMAILS"] = "dono@exemplo.com"
	if _, err := carregar(t, base); err == nil || !strings.Contains(err.Error(), "ALLOW_NO_AUTH") {
		t.Fatalf("esperava recusa de ALLOW_NO_AUTH na produção da Vercel com Google, veio %v", err)
	}

	// No preview da Vercel, ALLOW_NO_AUTH continua permitido (protegido pela Vercel Authentication).
	preview := map[string]string{
		"VERCEL":        "1",
		"VERCEL_ENV":    "preview",
		"APP_ENV":       "production",
		"ALLOW_NO_AUTH": "true",
	}
	if c, err := carregar(t, preview); err != nil || !c.SemAuth() || !c.BancoEfemero {
		t.Fatalf("preview com ALLOW_NO_AUTH deveria subir: err=%v, semAuth=%v, efemero=%v", err, c.SemAuth(), c.BancoEfemero)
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

// RN-24 e RF-15: combinações de ADMIN_EMAILS, ALLOWED_EMAILS e ALLOW_NO_AUTH.
func TestAdminsEEmailsPermitidos(t *testing.T) {
	producaoGoogle := func(extra map[string]string) map[string]string {
		v := map[string]string{
			"APP_ENV":              "production",
			"GOOGLE_CLIENT_ID":     "id",
			"GOOGLE_CLIENT_SECRET": "segredo",
			"BASE_URL":             "https://checkin.exemplo.com",
			"AUTH_SECRET":          strings.Repeat("x", 32),
		}
		for k, val := range extra {
			v[k] = val
		}
		return v
	}
	const erroListas = "sem ADMIN_EMAILS nem ALLOWED_EMAILS"
	const avisoLegado = "ALLOWED_EMAILS está descontinuada"
	const avisoSemListas = "sem ADMIN_EMAILS nem ALLOWED_EMAILS: só entram"

	casos := []struct {
		nome       string
		vars       map[string]string
		erro       string // trecho esperado; vazio = sobe
		admins     []string
		permitidos []string
		aviso      string // trecho esperado em Avisos(); vazio = nenhum aviso de legado
		semListas  bool   // espera o aviso de Google ativo sem nenhuma lista
	}{
		{
			nome: "produção com Google e nenhuma lista recusa subir",
			vars: producaoGoogle(nil), erro: erroListas,
		},
		{
			nome: "produção com Google e listas só com espaços e vírgulas recusa subir",
			vars: producaoGoogle(map[string]string{"ADMIN_EMAILS": " , ,", "ALLOWED_EMAILS": " "}), erro: erroListas,
		},
		{
			nome:   "produção com ADMIN_EMAILS sobe, normalizado e sem repetidos",
			vars:   producaoGoogle(map[string]string{"ADMIN_EMAILS": " Dono@Exemplo.com, ,dono@exemplo.com ,outra@exemplo.com"}),
			admins: []string{"dono@exemplo.com", "outra@exemplo.com"},
		},
		{
			nome:       "produção só com ALLOWED_EMAILS sobe com aviso de descontinuada",
			vars:       producaoGoogle(map[string]string{"ALLOWED_EMAILS": "Eu@Exemplo.com"}),
			permitidos: []string{"eu@exemplo.com"}, aviso: avisoLegado,
		},
		{
			nome:   "produção com as duas variáveis",
			vars:   producaoGoogle(map[string]string{"ADMIN_EMAILS": "dono@exemplo.com", "ALLOWED_EMAILS": "eu@exemplo.com"}),
			admins: []string{"dono@exemplo.com"}, permitidos: []string{"eu@exemplo.com"}, aviso: avisoLegado,
		},
		{
			nome: "produção com Google, sem listas e ALLOW_NO_AUTH=true sobe",
			vars: producaoGoogle(map[string]string{"ALLOW_NO_AUTH": "true"}), semListas: true,
		},
		{
			nome: "produção sem Google com ALLOW_NO_AUTH=true dispensa as listas",
			vars: map[string]string{"APP_ENV": "production", "ALLOW_NO_AUTH": "true"},
		},
		{
			nome: "desenvolvimento com Google e sem listas sobe (só a tabela libera)",
			vars: map[string]string{"GOOGLE_CLIENT_ID": "id", "GOOGLE_CLIENT_SECRET": "segredo"}, semListas: true,
		},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			cfg, err := carregar(t, c.vars)
			if c.erro != "" {
				if err == nil || !strings.Contains(err.Error(), c.erro) {
					t.Fatalf("esperava erro com %q, veio %v", c.erro, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("deveria subir, veio %v", err)
			}
			if !slices.Equal(cfg.Admins, c.admins) || !slices.Equal(cfg.EmailsPermitidos, c.permitidos) {
				t.Errorf("Admins = %q, EmailsPermitidos = %q; quero %q e %q", cfg.Admins, cfg.EmailsPermitidos, c.admins, c.permitidos)
			}
			avisos := strings.Join(cfg.Avisos(), "\n")
			if temAviso := strings.Contains(avisos, avisoLegado); temAviso != (c.aviso != "") {
				t.Errorf("aviso de ALLOWED_EMAILS descontinuada = %v, avisos: %q", temAviso, avisos)
			}
			if temAviso := strings.Contains(avisos, avisoSemListas); temAviso != c.semListas {
				t.Errorf("aviso de sem listas = %v, quero %v; avisos: %q", temAviso, c.semListas, avisos)
			}
		})
	}
}

// A mesma tabela está em internal/store (TestEhURLRemota): os dois pacotes têm
// de concordar sobre o que é banco remoto.
func TestBancoRemoto(t *testing.T) {
	for banco, quero := range map[string]bool{
		"libsql://checkin-eu.turso.io": true,
		"https://checkin-eu.turso.io":  true,
		"http://127.0.0.1:8080":        true,
		"wss://checkin-eu.turso.io":    true,
		"ws://127.0.0.1:8080":          true,
		"data/checkin.db":              false,
		"/tmp/libsql://x.db":           false,
		"file:checkin.db":              false,
		"libsql:checkin.db":            false,
		":memory:":                     false,
		"":                             false,
	} {
		if got := (config.Config{Banco: banco}).BancoRemoto(); got != quero {
			t.Errorf("BancoRemoto(%q) = %v, quero %v", banco, got, quero)
		}
	}
}
