package web

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"regexp"
	"strings"
	"testing"

	"checkin/internal/auth"
	"checkin/internal/mcp"
	"checkin/static"
)

// rotasGET classifica toda rota de web.go que atende GET, com um endereço de
// exemplo. tela = serve de destino ao sair do formulário de atividade
// (docs/UX.md §5.8); não são tela os formulários, as confirmações, as folhas
// abertas como página, o login, a /offline e o que não é página. A chave é o
// padrão como está escrito em web.go.
var rotasGET = map[string]struct {
	exemplo string
	tela    bool
}{
	`"GET /{$}"`:                                {"/", true},
	`"GET /atividades"`:                         {"/atividades", true},
	`"GET /atividades/arquivadas"`:              {"/atividades/arquivadas", true},
	`"GET /atividades/{id}"`:                    {"/atividades/12", true},
	`"GET /atividades/{id}/semanas"`:            {"/atividades/12/semanas", true},
	`"GET " + views.URLResumo`:                  {"/atividades/resumo", true},
	`"GET /conta"`:                              {"/conta", true},
	`"GET /conta/assistentes"`:                  {"/conta/assistentes", true},
	`"GET /novidades"`:                          {"/novidades", true},
	`"/admin"`:                                  {"/admin", true},
	`"GET /atividades/nova"`:                    {"/atividades/nova", false},
	`"GET /atividades/{id}/editar"`:             {"/atividades/12/editar", false},
	`"GET /atividades/{id}/excluir"`:            {"/atividades/12/excluir", false},
	`"GET /atividades/{id}/registrar"`:          {"/atividades/12/registrar", false},
	`"GET /atividades/{id}/dias/{data}"`:        {"/atividades/12/dias/2026-12-16", false},
	`"GET /conta/assistentes/{id}/desconectar"`: {"/conta/assistentes/3/desconectar", false},
	`"/admin/emails/{id}/remover"`:              {"/admin/emails/3/remover", false},
	`"GET " + auth.CaminhoLogin`:                {auth.CaminhoLogin, false},
	`"GET " + auth.CaminhoGoogle`:               {auth.CaminhoGoogle, false},
	`"GET " + auth.CaminhoCallback`:             {auth.CaminhoCallback, false},
	`"GET " + static.CaminhoOffline`:            {static.CaminhoOffline, false},
	`"GET " + static.CaminhoManifest`:           {static.CaminhoManifest, false},
	`"GET " + static.CaminhoServiceWorker`:      {static.CaminhoServiceWorker, false},
	`"GET /static/"`:                            {"/static/js/app.js", false},
	`"GET /health"`:                             {"/health", false},
	`"GET /apple-touch-icon.png"`:               {"/apple-touch-icon.png", false},
	`"GET /apple-touch-icon-precomposed.png"`:   {"/apple-touch-icon-precomposed.png", false},
	`mcp.Caminho`:                               {mcp.Caminho, false},
	`"/"`:                                       {"/nao-existe", false},
}

// Rota nova que atende GET precisa ser classificada acima, e o TELAS do app.js
// tem de concordar: senão, Cancelar pularia uma tela ou voltaria para um
// formulário.
func TestRotas_TelasParaVoltar(t *testing.T) {
	js, err := os.ReadFile("../../static/js/app.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^const TELAS = /(.+)/;$`).FindSubmatch(js)
	if m == nil {
		t.Fatal("app.js sem a constante TELAS")
	}
	telas := regexp.MustCompile(string(m[1]))

	registradas := padroesDoMux(t, "web.go")
	for padrao := range registradas {
		if _, ok := rotasGET[padrao]; !ok {
			t.Errorf("rota %s sem classificação: ponha em rotasGET e, se for uma tela, em TELAS (static/js/app.js)", padrao)
		}
	}
	for padrao, r := range rotasGET {
		if !registradas[padrao] {
			t.Errorf("rota %s não existe mais em web.go: tire de rotasGET", padrao)
		}
		if got := telas.MatchString(r.exemplo); got != r.tela {
			t.Errorf("TELAS em %q = %v, quero %v", r.exemplo, got, r.tela)
		}
	}
}

// padroesDoMux lê os padrões de mux.Handle e mux.HandleFunc que atendem GET:
// os "GET …" e os sem método. O http.ServeMux não lista as próprias rotas.
func padroesDoMux(t *testing.T, arquivo string) map[string]bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), arquivo, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	padroes := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok || len(c.Args) != 2 {
			return true
		}
		if fn := types.ExprString(c.Fun); fn != "mux.Handle" && fn != "mux.HandleFunc" {
			return true
		}
		if p := types.ExprString(c.Args[0]); !strings.HasPrefix(p, `"POST `) {
			padroes[p] = true
		}
		return true
	})
	return padroes
}
