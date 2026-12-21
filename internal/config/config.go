// Package config lê a configuração das variáveis de ambiente e valida as
// combinações proibidas (ex.: produção sem autenticação).
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"checkin/internal/domain"
)

// SegredoDev é usado só em desenvolvimento quando AUTH_SECRET não é definido,
// para que as sessões sobrevivam aos restarts do air.
const SegredoDev = "segredo-de-desenvolvimento-nao-use-em-producao"

const tamanhoMinSegredo = 32

// BancoEfemeroVercel é o arquivo do banco descartável dos previews da Vercel
// sem Turso; /tmp é o único lugar gravável garantido numa função.
const BancoEfemeroVercel = "/tmp/checkin.db"

// Config é a configuração do processo.
type Config struct {
	Producao bool   // APP_ENV=production
	Addr     string // ADDR (padrão :8080; PORT também é aceito, p/ Vercel, Fly.io etc.)
	BaseURL  string // BASE_URL, ex. https://checkin.exemplo.com (sem barra final; na Vercel, deduzida se vazia)
	// Banco é a URL do Turso/libSQL (TURSO_DATABASE_URL) ou, sem ela, o caminho de
	// um arquivo SQLite local (DATABASE_PATH).
	Banco      string
	TokenBanco string // TURSO_AUTH_TOKEN
	Vercel     bool   // VERCEL=1, definida pela própria Vercel
	// BancoEfemero indica o SQLite descartável dos previews da Vercel sem Turso:
	// some a cada partida a frio e cada instância tem o seu.
	BancoEfemero  bool
	SegredoAuth   string // AUTH_SECRET (HMAC dos cookies)
	GoogleID      string // GOOGLE_CLIENT_ID
	GoogleSegredo string // GOOGLE_CLIENT_SECRET
	// Admins (ADMIN_EMAILS, separados por vírgula): administradores, que
	// sempre podem entrar e gerenciam os e-mails autorizados (RN-23, RN-26).
	Admins []string
	// EmailsPermitidos (ALLOWED_EMAILS, separados por vírgula): allow list
	// legada, descontinuada (RF-15). Ainda libera a entrada (RN-23).
	EmailsPermitidos []string
	PermitirSemAuth  bool       // ALLOW_NO_AUTH
	NivelLog         slog.Level // LOG_LEVEL: debug, info, warn, error
}

// GoogleAtivo informa se o login com Google está configurado.
func (c Config) GoogleAtivo() bool { return c.GoogleID != "" }

// SemAuth informa se o app roda sem login (usuário local único).
func (c Config) SemAuth() bool { return !c.GoogleAtivo() }

// BancoRemoto informa se o banco é um servidor libSQL (Turso) em vez de um arquivo.
func (c Config) BancoRemoto() bool { return ehURLRemota(c.Banco) }

// ehURLRemota informa se banco é uma URL de servidor libSQL (libsql://, https://,
// http://, wss:// ou ws://) e não um caminho de arquivo. O store tem uma igual,
// para nenhum dos dois pacotes importar o outro: mude as duas juntas (os testes
// dos dois lados usam a mesma tabela).
func ehURLRemota(banco string) bool {
	for _, esquema := range []string{"libsql://", "https://", "http://", "wss://", "ws://"} {
		if strings.HasPrefix(banco, esquema) {
			return true
		}
	}
	return false
}

// CookiesSeguros informa se os cookies devem ter a flag Secure.
func (c Config) CookiesSeguros() bool { return strings.HasPrefix(c.BaseURL, "https://") }

// Carregar lê a configuração usando getenv (normalmente os.Getenv).
func Carregar(getenv func(string) string) (Config, error) {
	env := func(chave, padrao string) string {
		if v := strings.TrimSpace(getenv(chave)); v != "" {
			return v
		}
		return padrao
	}

	c := Config{
		Producao:      env("APP_ENV", "development") == "production",
		Addr:          env("ADDR", ""),
		BaseURL:       strings.TrimRight(env("BASE_URL", ""), "/"),
		Banco:         env("TURSO_DATABASE_URL", env("DATABASE_PATH", "data/checkin.db")),
		TokenBanco:    env("TURSO_AUTH_TOKEN", ""),
		Vercel:        env("VERCEL", "") == "1",
		SegredoAuth:   env("AUTH_SECRET", ""),
		GoogleID:      env("GOOGLE_CLIENT_ID", ""),
		GoogleSegredo: env("GOOGLE_CLIENT_SECRET", ""),
	}

	if c.Vercel && !c.BancoRemoto() && env("VERCEL_ENV", "") == "preview" {
		c.Banco = BancoEfemeroVercel
		c.BancoEfemero = true
	}

	if c.Addr == "" {
		c.Addr = ":" + env("PORT", "8080")
	}
	if c.BaseURL == "" && c.Vercel {
		c.BaseURL = urlVercel(env)
	}
	if c.BaseURL == "" && !c.Producao {
		c.BaseURL = "http://localhost" + c.Addr
		if strings.HasPrefix(c.Addr, "localhost:") || strings.HasPrefix(c.Addr, "127.0.0.1:") {
			c.BaseURL = "http://" + c.Addr
		}
	}

	c.Admins = listaEmails(env("ADMIN_EMAILS", ""))
	c.EmailsPermitidos = listaEmails(env("ALLOWED_EMAILS", ""))

	var errs []error

	semAuth, err := strconv.ParseBool(env("ALLOW_NO_AUTH", "false"))
	if err != nil {
		errs = append(errs, fmt.Errorf("ALLOW_NO_AUTH inválido: %q", getenv("ALLOW_NO_AUTH")))
	}
	c.PermitirSemAuth = semAuth

	if err := c.NivelLog.UnmarshalText([]byte(env("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL inválido: %w", err))
	}

	if c.SegredoAuth == "" && !c.Producao {
		c.SegredoAuth = SegredoDev
	}

	vercelProducao := c.Vercel && env("VERCEL_ENV", "") == "production"
	errs = append(errs, c.validar(vercelProducao)...)
	return c, errors.Join(errs...)
}

// listaEmails separa por vírgula, normaliza (domain.NormalizarEmail) e
// descarta vazios e repetidos.
func listaEmails(bruto string) []string {
	var lista []string
	for e := range strings.SplitSeq(bruto, ",") {
		if e = domain.NormalizarEmail(e); e != "" && !slices.Contains(lista, e) {
			lista = append(lista, e)
		}
	}
	return lista
}

// Avisos são alertas de configuração que não impedem a subida; o main os
// registra no log.
func (c Config) Avisos() []string {
	var avisos []string
	if len(c.EmailsPermitidos) > 0 {
		avisos = append(avisos, "ALLOWED_EMAILS está descontinuada e sai depois da 1.0: defina os administradores em ADMIN_EMAILS e cadastre os demais e-mails em /admin")
	}
	if c.GoogleAtivo() && len(c.Admins) == 0 && len(c.EmailsPermitidos) == 0 {
		avisos = append(avisos, "sem ADMIN_EMAILS nem ALLOWED_EMAILS: só entram os e-mails da tabela emails_autorizados (lista vazia não libera ninguém)")
	}
	return avisos
}

// urlVercel deduz a URL pública a partir das variáveis de sistema da Vercel:
// o domínio de produção em produção; nos previews, o domínio fixo da branch
// (ex. checkin-git-develop-<time>.vercel.app), que dá para cadastrar no Google.
func urlVercel(env func(chave, padrao string) string) string {
	host := env("VERCEL_BRANCH_URL", env("VERCEL_URL", ""))
	if env("VERCEL_ENV", "") == "production" {
		host = env("VERCEL_PROJECT_PRODUCTION_URL", host)
	}
	if host == "" {
		return ""
	}
	return "https://" + host
}

func (c Config) validar(vercelProducao bool) []error {
	var errs []error

	if c.Vercel && !c.BancoRemoto() && !c.BancoEfemero {
		errs = append(errs, errors.New("na produção da Vercel o disco é efêmero e os dados se perderiam: configure TURSO_DATABASE_URL e TURSO_AUTH_TOKEN"))
	}
	if vercelProducao && c.PermitirSemAuth {
		errs = append(errs, errors.New("ALLOW_NO_AUTH não é permitido na produção da Vercel (mantenha-a só no ambiente Preview)"))
	}
	if c.BancoRemoto() && c.TokenBanco == "" && !strings.HasPrefix(c.Banco, "http://") && !strings.HasPrefix(c.Banco, "ws://") {
		errs = append(errs, errors.New("TURSO_AUTH_TOKEN é obrigatório para um banco Turso remoto"))
	}

	if c.GoogleAtivo() {
		if c.GoogleSegredo == "" {
			errs = append(errs, errors.New("GOOGLE_CLIENT_SECRET é obrigatório quando GOOGLE_CLIENT_ID está definido"))
		}
		if u, err := url.Parse(c.BaseURL); err != nil || u.Scheme == "" || u.Host == "" {
			errs = append(errs, errors.New("BASE_URL precisa ser uma URL absoluta (ex. https://checkin.exemplo.com) para o login com Google"))
		}
	}

	if !c.Producao {
		return errs
	}

	if c.SemAuth() && !c.PermitirSemAuth {
		errs = append(errs, errors.New("produção sem autenticação: configure GOOGLE_CLIENT_ID/GOOGLE_CLIENT_SECRET ou defina ALLOW_NO_AUTH=true"))
	}
	// RN-24: lista vazia não libera todo mundo; sem nenhum admin nem a lista
	// legada, ninguém conseguiria cadastrar o primeiro e-mail.
	if c.GoogleAtivo() && !c.PermitirSemAuth && len(c.Admins) == 0 && len(c.EmailsPermitidos) == 0 {
		errs = append(errs, errors.New("produção sem ADMIN_EMAILS nem ALLOWED_EMAILS: defina ADMIN_EMAILS (e-mails dos administradores, separados por vírgula) ou ALLOW_NO_AUTH=true"))
	}
	if c.GoogleAtivo() {
		if len(c.SegredoAuth) < tamanhoMinSegredo {
			errs = append(errs, fmt.Errorf("AUTH_SECRET precisa ter pelo menos %d caracteres em produção (gere com: openssl rand -base64 32)", tamanhoMinSegredo))
		}
		if c.SegredoAuth == SegredoDev {
			errs = append(errs, errors.New("AUTH_SECRET não pode ser o segredo de desenvolvimento em produção"))
		}
	}
	return errs
}
