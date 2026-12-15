package middleware

import (
	"net/http"

	"checkin/internal/auth"
	"checkin/internal/domain"
)

// RequerUsuario coloca o usuário da sessão no contexto ou manda para o login.
// Com usuarioLocal != nil (modo sem autenticação), todas as requisições usam
// esse usuário.
func RequerUsuario(sessoes *auth.Sessoes, usuarioLocal *domain.Usuario) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if usuarioLocal != nil {
				next.ServeHTTP(w, r.WithContext(auth.ComUsuario(r.Context(), *usuarioLocal)))
				return
			}
			u, err := sessoes.Usuario(r)
			if err != nil {
				if r.Header.Get("HX-Request") == "true" {
					// O htmx segue este cabeçalho com uma navegação completa.
					w.Header().Set("HX-Redirect", auth.CaminhoLogin)
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				http.Redirect(w, r, auth.CaminhoLogin, http.StatusSeeOther)
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.ComUsuario(r.Context(), u)))
		})
	}
}
