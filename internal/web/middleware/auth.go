package middleware

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"checkin/internal/auth"
	"checkin/internal/domain"
)

// RequerUsuario coloca o usuário da sessão no contexto ou manda para o login.
// A sessão é deslizante: quando faltam < 15 dias para vencer, a resposta já
// leva um cookie novo de 30 dias. Com usuarioLocal != nil (modo sem
// autenticação), todas as requisições usam esse usuário.
//
// Sem sessão (docs/ARQUITETURA.md › Segurança):
//   - htmx: 401 + HX-Redirect: /entrar?volta=<caminho>. O htmx faz uma
//     navegação completa; a página de login nunca entra num card.
//   - sem htmx: 303 para /entrar?volta=<caminho>.
//
// Sessão vencida ou adulterada também apaga o cookie, para que as próximas
// visitas não mostrem "Sua sessão expirou" para sempre. As respostas variam
// com HX-Request (Vary), para nenhum cache trocar o 401 do htmx pelo 303.
func RequerUsuario(sessoes *auth.Sessoes, usuarioLocal *domain.Usuario) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if usuarioLocal != nil {
				next.ServeHTTP(w, r.WithContext(auth.ComUsuario(r.Context(), *usuarioLocal)))
				return
			}
			u, err := sessoes.UsuarioRenovando(w, r)
			if err != nil {
				// A recusa varia com HX-Request; a página autenticada já ganha
				// o Vary no render dos handlers.
				w.Header().Add("Vary", "HX-Request")
				htmx := r.Header.Get("HX-Request") == "true"
				expirada := errors.Is(err, auth.ErrSessaoExpirada)
				if expirada {
					sessoes.Encerrar(w)
				}
				erro := ""
				// "Sua sessão expirou" só quando havia sessão: cookie vencido ou
				// inválido, ou uma requisição htmx (só sai de uma página do app
				// já aberta; o navegador apaga o cookie vencido sozinho).
				if expirada || htmx {
					erro = auth.ErroSessaoExpirada
				}
				destino := auth.URLEntrar(caminhoDeVolta(r, htmx), erro)
				if htmx {
					w.Header().Set("HX-Redirect", destino)
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				http.Redirect(w, r, destino, http.StatusSeeOther) //nolint:gosec // G710: /entrar fixo; volta passou por auth.VoltaSegura
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.ComUsuario(r.Context(), u)))
		})
	}
}

// caminhoDeVolta é a página a reabrir depois do login. Um GET sem htmx é a
// própria página pedida. Já um pedido htmx (fragmento) ou um POST não são
// páginas que dê para reabrir: volta para a página em que a pessoa estava
// (HX-Current-URL, ou Referer da mesma origem) ou, sem isso, para a Hoje.
func caminhoDeVolta(r *http.Request, htmx bool) string {
	if !htmx && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		return r.URL.RequestURI()
	}
	for _, cab := range []string{"HX-Current-URL", "Referer"} {
		if c := caminhoLocal(r, r.Header.Get(cab)); c != "" {
			return c
		}
	}
	return "/"
}

// caminhoLocal extrai caminho+query de uma URL http(s) absoluta do próprio
// host (sem usuário embutido, ex.: "https://evil.com@example.com/").
func caminhoLocal(r *http.Request, bruto string) string {
	if bruto == "" || r.Host == "" {
		return ""
	}
	u, err := url.Parse(bruto)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil ||
		!strings.EqualFold(u.Host, r.Host) {
		return ""
	}
	return auth.VoltaSegura(u.RequestURI())
}
