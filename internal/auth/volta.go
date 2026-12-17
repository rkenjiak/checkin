package auth

import (
	"net/url"
	"strings"
)

// ParamVolta é o parâmetro de /entrar e /auth/google com o caminho para onde
// voltar depois do login.
const ParamVolta = "volta"

// VoltaSegura devolve v se for um caminho local do app (ex.: "/atividades/3"
// ou "/?data=2026-12-15"), ou "" se não for. Recusa tudo que o navegador
// poderia levar para outra origem: URL absoluta ("https://…"), relativa ao
// protocolo ("//exemplo.com"), barra invertida ("/\exemplo.com", que alguns
// navegadores tratam como "//") e caracteres de controle. Também recusa as
// rotas do próprio login, para não entrar em laço.
func VoltaSegura(v string) string {
	if v == "" || len(v) > 2048 || v[0] != '/' {
		return ""
	}
	if strings.HasPrefix(v, "//") || strings.ContainsAny(v, "\\") {
		return ""
	}
	for _, c := range v {
		if c < 0x20 || c == 0x7f {
			return ""
		}
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || !strings.HasPrefix(u.Path, "/") {
		return ""
	}
	if u.Path == CaminhoLogin || strings.HasPrefix(u.Path, "/auth/") || u.Path == "/sair" {
		return ""
	}
	return v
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
