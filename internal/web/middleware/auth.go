package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"checkin/internal/auth"
	"checkin/internal/domain"
)

// RequerUsuario coloca o usuário da sessão no contexto ou manda para o login.
// A sessão é deslizante: quando faltam < 15 dias para vencer, a resposta já
// leva um cookie novo de 30 dias. Com usuarioLocal != nil (modo sem
// autenticação), todas as requisições usam esse usuário, que é admin.
//
// A sessão é um cookie sem estado, então o acesso (RN-23) é conferido a cada
// requisição contra acesso, que guarda a allow list por 60 s (RN-25): quem sai
// da lista perde o acesso na requisição seguinte ao fim do cache.
//
// Sem sessão, ou sem acesso (docs/ARQUITETURA.md › Segurança):
//   - htmx: 401 + HX-Redirect: /entrar?volta=<caminho>. O htmx faz uma
//     navegação completa; a página de login nunca entra num card.
//   - sem htmx: 303 para /entrar?volta=<caminho>.
//
// Sessão vencida ou adulterada, e sessão de quem perdeu o acesso, também
// apagam o cookie, para que as próximas visitas não repitam a mensagem para
// sempre. As respostas variam com HX-Request (Vary), para nenhum cache trocar
// o 401 do htmx pelo 303.
//
// acesso só pode ser nil no modo sem autenticação. log recebe as falhas ao
// conferir o acesso e ao renovar a sessão.
func RequerUsuario(sessoes *auth.Sessoes, acesso *auth.Acesso, usuarioLocal *domain.Usuario, log *slog.Logger) Middleware {
	if usuarioLocal == nil && acesso == nil {
		panic("middleware.RequerUsuario: sem usuário local, o controle de acesso é obrigatório")
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Página autenticada nunca fica em cache HTTP nem em proxies: sair
			// ou perder o acesso não pode deixar dados para trás. no-store não
			// garante que ela fique fora do bfcache: o Chrome pode restaurá-la
			// ao voltar (e a descarta se os cookies mudam). Por isso Sair manda
			// Clear-Site-Data, e o app.js recarrega a página restaurada depois
			// de uma gravação (docs/UX.md §5.8).
			w.Header().Set("Cache-Control", "no-store")
			if usuarioLocal != nil {
				u := *usuarioLocal
				u.Admin = true // RN-24: em dev sem Google, o usuário local é admin
				next.ServeHTTP(w, r.WithContext(auth.ComUsuario(r.Context(), u)))
				return
			}
			u, expira, err := sessoes.UsuarioEValidade(r)
			if err != nil {
				expirada := errors.Is(err, auth.ErrSessaoExpirada)
				// "Sua sessão expirou" só quando havia sessão: cookie vencido ou
				// inválido, ou uma requisição htmx (só sai de uma página do app
				// já aberta; o navegador apaga o cookie vencido sozinho).
				erro := ""
				if expirada || r.Header.Get("HX-Request") == "true" {
					erro = auth.ErroSessaoExpirada
				}
				recusar(w, r, sessoes, erro, expirada)
				return
			}
			pode, err := acesso.PodeEntrar(r.Context(), u.Email)
			if err != nil {
				log.ErrorContext(r.Context(), "conferir acesso", "erro", err)
				http.Error(w, "Não deu para conferir seu acesso agora. Tente de novo em instantes.", http.StatusServiceUnavailable)
				return
			}
			if !pode {
				// O e-mail saiu da lista: mesmo caminho da sessão expirada,
				// com "Esta conta não tem acesso ao CheckIn.".
				recusar(w, r, sessoes, auth.ErroLoginNaoPermitido, true)
				return
			}
			// Só renova depois de conferir o acesso: quem perdeu o acesso
			// nunca ganha um cookie novo.
			if err := sessoes.Renovar(w, u, expira); err != nil {
				log.ErrorContext(r.Context(), "renovar sessão", "erro", err)
			}
			u.Admin = acesso.EhAdmin(u.Email)
			next.ServeHTTP(w, r.WithContext(auth.ComUsuario(r.Context(), u)))
		})
	}
}

// recusar manda para /entrar com a mensagem erro: htmx recebe 401 +
// HX-Redirect; o resto, 303. apagar encerra a sessão (cookie inválido ou de
// quem perdeu o acesso).
func recusar(w http.ResponseWriter, r *http.Request, sessoes *auth.Sessoes, erro string, apagar bool) {
	// A recusa varia com HX-Request; a página autenticada já ganha o Vary no
	// render dos handlers.
	w.Header().Add("Vary", "HX-Request")
	htmx := r.Header.Get("HX-Request") == "true"
	if apagar {
		sessoes.Encerrar(w)
	}
	destino := auth.URLEntrar(caminhoDeVolta(r, htmx), erro)
	if htmx {
		w.Header().Set("HX-Redirect", destino)
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	http.Redirect(w, r, destino, http.StatusSeeOther) //nolint:gosec // G710: /entrar fixo; volta passou por auth.VoltaSegura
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
