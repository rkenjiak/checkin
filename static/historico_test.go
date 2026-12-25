package static

import (
	"os"
	"regexp"
	"testing"
)

// Só as telas do app servem de destino ao sair do formulário (docs/UX.md
// §5.8): voltar nunca para num formulário, numa confirmação, no login, na
// /offline nem num endereço que não é página.
func TestAppJS_TelasParaVoltar(t *testing.T) {
	b, err := os.ReadFile("js/app.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^const TELAS = /(.+)/;$`).FindSubmatch(b)
	if m == nil {
		t.Fatal("app.js sem a constante TELAS")
	}
	telas := regexp.MustCompile(string(m[1]))
	for caminho, quer := range map[string]bool{
		"/":                                true,
		"/atividades":                      true,
		"/atividades/arquivadas":           true,
		"/atividades/12":                   true,
		"/conta":                           true,
		"/conta/assistentes":               true,
		"/novidades":                       true,
		"/admin":                           true,
		"/atividades/nova":                 false,
		"/atividades/12/editar":            false,
		"/atividades/12/excluir":           false,
		"/atividades/12/registrar":         false,
		"/atividades/12/dias/2026-12-16":   false,
		"/conta/assistentes/3/desconectar": false,
		"/admin/emails/3/remover":          false,
		"/entrar":                          false,
		"/auth/google":                     false,
		"/offline":                         false,
		"/health":                          false,
		"/static/js/app.js":                false,
	} {
		if got := telas.MatchString(caminho); got != quer {
			t.Errorf("TELAS em %q = %v, quero %v", caminho, got, quer)
		}
	}
}
