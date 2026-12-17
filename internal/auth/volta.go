package auth

import (
	"net/url"
	"path"
	"strings"
)

// ParamVolta é o parâmetro de /entrar e /auth/google com o caminho para onde
// voltar depois do login.
const ParamVolta = "volta"

// VoltaSegura devolve v normalizado se for um caminho local do app (ex.:
// "/atividades/3" ou "/?data=2026-12-15"), ou "" se não for. Recusa tudo que
// o navegador poderia levar para outra origem: URL absoluta ("https://…"),
// relativa ao protocolo ("//exemplo.com"), barra invertida ("/\exemplo.com",
// que alguns navegadores tratam como "//") e caracteres de controle, tanto
// no texto bruto quanto no caminho já decodificado ("/%2F%2Fexemplo.com",
// "/%5Cexemplo.com"). O caminho é limpo com path.Clean ("/a/../entrar" vira
// "/entrar") antes de recusar as rotas do próprio login, para não entrar em
// laço. Devolve o caminho limpo mais a query (o fragmento fica de fora).
func VoltaSegura(v string) string {
	if v == "" || len(v) > 2048 || v[0] != '/' {
		return ""
	}
	if strings.HasPrefix(v, "//") || temCaractereRuim(v) {
		return ""
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || !strings.HasPrefix(u.Path, "/") {
		return ""
	}
	if strings.HasPrefix(u.Path, "//") || temCaractereRuim(u.Path) {
		return ""
	}
	limpo := path.Clean(u.Path)
	if rotaDoLogin(limpo) {
		return ""
	}
	return (&url.URL{Path: limpo, RawQuery: u.RawQuery}).String()
}

// temCaractereRuim: barra invertida ou caractere de controle.
func temCaractereRuim(s string) bool {
	for _, c := range s {
		if c == '\\' || c < 0x20 || c == 0x7f {
			return true
		}
	}
	return false
}

// rotaDoLogin: /entrar, /auth e /auth/*, /sair (caminho já limpo).
func rotaDoLogin(p string) bool {
	return p == CaminhoLogin || p == "/auth" || strings.HasPrefix(p, "/auth/") || p == "/sair"
}

// URLEntrar monta /entrar com os parâmetros dados (os vazios ficam de fora).
// volta passa por VoltaSegura.
func URLEntrar(volta, erro string) string {
	q := url.Values{}
	if v := VoltaSegura(volta); v != "" && v != "/" {
		q.Set(ParamVolta, v)
	}
	if erro != "" {
		q.Set("erro", erro)
	}
	if len(q) == 0 {
		return CaminhoLogin
	}
	return CaminhoLogin + "?" + q.Encode()
}

// URLGoogle é o início do login com Google levando volta adiante.
func URLGoogle(volta string) string {
	if v := VoltaSegura(volta); v != "" && v != "/" {
		return CaminhoGoogle + "?" + url.Values{ParamVolta: {v}}.Encode()
	}
	return CaminhoGoogle
}
