package handlers_test

import (
	"net/http"
	"regexp"
	"testing"
)

var reAbaAtual = regexp.MustCompile(`<a href="([^"]*)" class="aba-(?:topo|inferior)" aria-current="page"`)

// Cada página marca a aba a que pertence, nas duas barras (topo e inferior).
func TestNavegacao_AbaAtivaPorRota(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.criar(u, "Ler")
	id := itoa(at.ID)
	casos := map[string]string{
		"/":                             "/",
		"/atividades":                   "/atividades",
		"/atividades/arquivadas":        "/atividades",
		"/atividades/" + id:             "/atividades",
		"/atividades/nova":              "/atividades",
		"/atividades/" + id + "/editar": "/atividades",
		"/conta":                        "/conta",
		"/novidades":                    "/conta",
	}
	for caminho, quero := range casos {
		corpo := esperarStatus(t, a.req("GET", caminho, nil, opcoes{}), http.StatusOK)
		atuais := reAbaAtual.FindAllStringSubmatch(corpo, -1)
		if len(atuais) == 0 {
			t.Errorf("%s: nenhuma aba ativa", caminho)
		}
		for _, m := range atuais {
			if m[1] != quero {
				t.Errorf("%s: aba ativa %q, quero %q", caminho, m[1], quero)
			}
		}
	}
}

// Hoje (provisória até a CI-14) lista as atividades ativas e é o destino
// depois de criar uma.
func TestHoje_ListaAtividades(t *testing.T) {
	a, u := novoApp(t, true)
	vazia := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, vazia, "Hoje", "terça-feira, 15/12/2026", "Você ainda não acompanha nada.")

	at := a.criar(u, "Caminhar")
	corpo := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Caminhar", `href="/atividades/`+itoa(at.ID)+`"`)
}

// Conta: nome, e-mail, versão (a mesma do /health), Novidades, textos
// informativos, como instalar e [Sair]; sem autenticação não há o que encerrar.
func TestConta(t *testing.T) {
	a, u := novoApp(t, false)
	corpo := esperarStatus(t, a.req("GET", "/conta", nil, opcoes{usuario: &u}), http.StatusOK)
	contem(t, corpo, "Ana Souza", "ana@exemplo.com", `action="/sair"`,
		"Versão teste (abc1234)", `href="/novidades"`, "Novidades",
		"Semana de segunda a domingo", "Horário de Brasília",
		"Para apagar sua conta e seus dados, fale com o administrador.",
		"Instale o CheckIn", "Android:", "iPhone:", "[@media(display-mode:standalone)]:hidden")
	naoContem(t, corpo, "<select")

	semAuth, _ := novoApp(t, true)
	corpo = esperarStatus(t, semAuth.req("GET", "/conta", nil, opcoes{}), http.StatusOK)
	naoContem(t, corpo, `action="/sair"`)

	res := a.req("GET", "/conta", nil, opcoes{})
	ler(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Errorf("/conta sem sessão = %d, quero 303 para o login", res.StatusCode)
	}
}

// Novidades mostra o CHANGELOG embutido, com o caminho de volta para a Conta.
func TestNovidades(t *testing.T) {
	a, _ := novoApp(t, true)
	corpo := esperarStatus(t, a.req("GET", "/novidades", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "<h1", "Novidades", "0.2.0 · 16/12/2026", "Adicionado", `href="/conta"`)
	naoContem(t, corpo, "Keep a Changelog")

	// O changelog não é público: sem sessão, vai para o login.
	comAuth, _ := novoApp(t, false)
	res := comAuth.req("GET", "/novidades", nil, opcoes{})
	ler(t, res)
	if res.StatusCode != http.StatusSeeOther {
		t.Errorf("/novidades sem sessão = %d, quero 303 para o login", res.StatusCode)
	}
}

// Página de erro não pertence a nenhuma aba, mesmo numa rota de aba.
func TestNavegacao_ErroSemAbaAtiva(t *testing.T) {
	a, _ := novoApp(t, true)
	corpo := esperarStatus(t, a.req("GET", "/atividades/999999", nil, opcoes{}), http.StatusNotFound)
	if atuais := reAbaAtual.FindAllString(corpo, -1); len(atuais) != 0 {
		t.Errorf("404 marcou aba ativa: %v", atuais)
	}
}
