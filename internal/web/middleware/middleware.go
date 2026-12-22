// Package middleware tem os middlewares HTTP próprios do app.
package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
)

// Middleware é a forma padrão: recebe o próximo handler e devolve outro.
type Middleware func(http.Handler) http.Handler

// Encadear aplica os middlewares na ordem dada: o primeiro é o mais externo.
func Encadear(h http.Handler, ms ...Middleware) http.Handler {
	for i := len(ms) - 1; i >= 0; i-- {
		h = ms[i](h)
	}
	return h
}

// respostaRegistrada guarda o status para o log.
type respostaRegistrada struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *respostaRegistrada) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *respostaRegistrada) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

// Unwrap permite que http.ResponseController alcance o writer original.
func (r *respostaRegistrada) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// Log registra cada requisição com método, caminho, status e duração, além do
// tempo de rede dos pedidos que ela fez ao banco (ver saida).
func Log(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			inicio := time.Now()
			rr := &respostaRegistrada{ResponseWriter: w}
			var fora saida
			next.ServeHTTP(rr, r.WithContext(medirSaida(r.Context(), &fora)))

			nivel := slog.LevelInfo
			switch {
			case rr.status >= 500:
				nivel = slog.LevelError
			case r.URL.Path == "/health" || strings.HasPrefix(r.URL.Path, "/static/"):
				nivel = slog.LevelDebug
			}
			log.LogAttrs(r.Context(), nivel, "requisição",
				slog.String("metodo", r.Method),
				slog.String("caminho", r.URL.Path),
				slog.Int("status", rr.status),
				slog.Int("bytes", rr.bytes),
				slog.Duration("duracao", time.Since(inicio)),
				slog.Bool("htmx", r.Header.Get("HX-Request") == "true"),
				fora.atributo(),
			)
		})
	}
}

// Recuperar transforma um panic em 500 e registra a pilha.
func Recuperar(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				if v == http.ErrAbortHandler { //nolint:errorlint // valor de panic, não erro encadeado
					panic(v)
				}
				log.ErrorContext(r.Context(), "panic", "valor", v, "pilha", string(debug.Stack()))
				http.Error(w, "Erro interno", http.StatusInternalServerError)
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// CabecalhosSeguranca define CSP e outros cabeçalhos defensivos.
// A CSP só permite scripts e estilos servidos pelo próprio app.
func CabecalhosSeguranca(https bool) Middleware {
	const csp = "default-src 'self'; script-src 'self'; style-src 'self'; " +
		"img-src 'self' data:; connect-src 'self'; form-action 'self'; " +
		"frame-ancestors 'none'; base-uri 'none'; object-src 'none'"
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", csp)
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Cross-Origin-Opener-Policy", "same-origin")
			if https {
				h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CSRF recusa (403) requisições não seguras (POST, PUT, DELETE...) vindas de
// outra origem, usando http.CrossOriginProtection da stdlib (Go 1.25+), que
// confere os cabeçalhos Sec-Fetch-Site/Origin enviados pelos navegadores.
// Somado a cookies SameSite=Lax, dispensa tokens CSRF nos formulários.
func CSRF(log *slog.Logger) Middleware {
	p := http.NewCrossOriginProtection()
	p.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.WarnContext(r.Context(), "requisição de outra origem bloqueada (CSRF)",
			"metodo", r.Method, "caminho", r.URL.Path, "origin", r.Header.Get("Origin"))
		http.Error(w, "Requisição de outra origem bloqueada", http.StatusForbidden)
	}))
	return p.Handler
}
