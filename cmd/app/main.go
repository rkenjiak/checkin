// Comando checkin: servidor web do app de check-ins.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"checkin/internal/auth"
	"checkin/internal/config"
	"checkin/internal/store"
	"checkin/internal/web"
)

// Injetados no build: -ldflags "-X main.versao=... -X main.commit=...".
var (
	versao = "dev"
	commit = "desconhecido"
)

// Usuário único do modo sem autenticação.
const (
	emailLocal = "local@checkin.local"
	nomeLocal  = "Você"
)

// prazoPartida limita o banco na partida (abrir, migrar e, sem autenticação,
// gravar o usuário local), para um servidor pendurado não travar o processo.
const prazoPartida = 20 * time.Second

func main() {
	if err := executar(); err != nil {
		slog.Error("falha ao iniciar", "erro", err)
		os.Exit(1)
	}
}

func executar() error {
	cfg, err := config.Carregar(os.Getenv)
	if err != nil {
		return fmt.Errorf("configuração inválida: %w", err)
	}
	if os.Getenv("VERCEL_ENV") == "preview" {
		// O preview roda a develop: código ainda não lançado nesta versão.
		versao += "-preview"
	}
	if commit == "desconhecido" {
		// Na Vercel a imagem é construída sem build args; o commit vem do ambiente.
		if sha := os.Getenv("VERCEL_GIT_COMMIT_SHA"); len(sha) >= 7 {
			commit = sha[:7]
		}
	}
	log := novoLogger(cfg)
	slog.SetDefault(log)

	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()

	if cfg.BancoEfemero {
		log.Warn("preview sem Turso: usando SQLite descartável, os dados somem a cada partida a frio", "arquivo", cfg.Banco)
	}

	deps, sqlDB, err := montar(ctx, cfg, log, prazoPartida)
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           web.Handler(deps),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	erroServidor := make(chan error, 1)
	go func() {
		log.Info("servidor no ar", "addr", cfg.Addr, "url", cfg.BaseURL, "versao", versao, "commit", commit, "producao", cfg.Producao, "banco_remoto", cfg.BancoRemoto())
		erroServidor <- srv.ListenAndServe()
	}()

	select {
	case err := <-erroServidor:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("encerrando...")
	}

	ctxDesligar, cancelar := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelar()
	return srv.Shutdown(ctxDesligar)
}

// montar abre e migra o banco e reúne o que o servidor precisa. Todo acesso ao
// banco daqui divide um prazo só; o contexto dele morre no retorno e não chega
// ao servidor. Em caso de sucesso, quem chama fecha o banco.
func montar(ctx context.Context, cfg config.Config, log *slog.Logger, prazo time.Duration) (_ web.Deps, _ *sql.DB, err error) {
	ctx, cancelar := context.WithTimeout(ctx, prazo)
	defer cancelar()

	sqlDB, err := store.Abrir(ctx, cfg.Banco, cfg.TokenBanco)
	if err != nil {
		return web.Deps{}, nil, err
	}
	defer func() {
		if err != nil {
			_ = sqlDB.Close()
		}
	}()

	aplicadas, err := store.Migrar(ctx, sqlDB)
	if err != nil {
		return web.Deps{}, nil, err
	}
	for _, m := range aplicadas {
		log.Info("migração aplicada", "versao", m.Source.Version, "arquivo", m.Source.Path)
	}
	st := store.Novo(sqlDB)

	for _, aviso := range cfg.Avisos() {
		log.Warn(aviso)
	}

	deps := web.Deps{
		Store:   st,
		Sessoes: auth.NovasSessoes(cfg.SegredoAuth, cfg.CookiesSeguros()),
		HTTPS:   cfg.CookiesSeguros(),
		BaseURL: cfg.BaseURL,
		Log:     log,
		Versao:  versao,
		Commit:  commit,
	}

	if cfg.GoogleAtivo() {
		deps.Acesso = auth.NovoAcesso(cfg.Admins, cfg.EmailsPermitidos, st)
		deps.Google = auth.NovoGoogle(auth.ConfigGoogle{
			ClientID:     cfg.GoogleID,
			ClientSecret: cfg.GoogleSegredo,
			BaseURL:      cfg.BaseURL,
		}, deps.Acesso, deps.Sessoes, st, log)
	} else {
		local, err := st.SalvarUsuario(ctx, emailLocal, nomeLocal)
		if err != nil {
			return web.Deps{}, nil, err
		}
		deps.UsuarioLocal = &local
		log.Warn("rodando SEM autenticação: todas as requisições usam o usuário local (admin)")
	}
	return deps, sqlDB, nil
}

func novoLogger(cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.NivelLog}
	if cfg.Producao {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}

// Garante em tempo de compilação que o store satisfaz o que o login precisa.
var (
	_ auth.RepositorioUsuarios    = (*store.Store)(nil)
	_ auth.FonteEmailsAutorizados = (*store.Store)(nil)
)
