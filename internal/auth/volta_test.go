package auth

import "testing"

func TestVoltaSegura(t *testing.T) {
	aceitos := []string{
		"/", "/atividades", "/atividades/3/editar", "/?data=2026-12-15",
		"/atividades?x=1&y=%2F%2Fexemplo.com", // query não é caminho: pode ter barras
	}
	for _, v := range aceitos {
		if got := VoltaSegura(v); got != v {
			t.Errorf("VoltaSegura(%q) = %q, quero o próprio caminho", v, got)
		}
	}
	recusados := []string{
		"", "//exemplo.com", "//exemplo.com/x", "https://exemplo.com", "https://exemplo.com/",
		"http://localhost/atividades", "javascript:alert(1)", "exemplo.com", "atividades",
		"/\\exemplo.com", "\\\\exemplo.com", "/\texemplo", "/a\nb",
		"/entrar", "/entrar?volta=/", "/auth", "/auth/google", "/auth/google/callback", "/sair",
		// decodificados, viram "//", "\\" ou controle
		"/%2F%2Fexemplo.com", "/%2f%2fexemplo.com/x", "/%5Cexemplo.com", "/%5cexemplo.com",
		"/%0d%0aSet-Cookie:x", "/a%00b", "/a%7F",
		// depois de path.Clean, rotas do login
		"/./auth/google", "/%2e/auth/google", "/a/../entrar", "/atividades/../../sair", "/auth/", "/entrar/",
		"//app@exemplo.com",
	}
	for _, v := range recusados {
		if got := VoltaSegura(v); got != "" {
			t.Errorf("VoltaSegura(%q) = %q, quero recusado", v, got)
		}
	}
}

func TestVoltaSegura_Normaliza(t *testing.T) {
	casos := map[string]string{
		"/atividades/":            "/atividades",
		"/./atividades/3":         "/atividades/3",
		"/a/../atividades?x=1":    "/atividades?x=1",
		"/atividades/3#topo":      "/atividades/3",
		"/%61tividades":           "/atividades",
		"/../atividades":          "/atividades",
		"/?data=2026-12-15":       "/?data=2026-12-15",
		"/atividades/a%20b?q=a+b": "/atividades/a%20b?q=a+b",
	}
	for v, quero := range casos {
		if got := VoltaSegura(v); got != quero {
			t.Errorf("VoltaSegura(%q) = %q, quero %q", v, got, quero)
		}
	}
}

func TestURLEntrarEGoogle(t *testing.T) {
	casos := []struct{ volta, erro, entrar, google string }{
		{"", "", "/entrar", "/auth/google"},
		{"/", "expirou", "/entrar?erro=expirou", "/auth/google"},
		{"/atividades/3", "", "/entrar?volta=%2Fatividades%2F3", "/auth/google?volta=%2Fatividades%2F3"},
		{"//exemplo.com", "falhou", "/entrar?erro=falhou", "/auth/google"},
		{"https://exemplo.com/", "", "/entrar", "/auth/google"},
	}
	for _, c := range casos {
		if got := URLEntrar(c.volta, c.erro); got != c.entrar {
			t.Errorf("URLEntrar(%q, %q) = %q, quero %q", c.volta, c.erro, got, c.entrar)
		}
		if got := URLGoogle(c.volta); got != c.google {
			t.Errorf("URLGoogle(%q) = %q, quero %q", c.volta, got, c.google)
		}
	}
}
