package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"checkin/internal/auth"
	"checkin/internal/config"
	"checkin/internal/web"
)

func configDeTeste(t *testing.T, vars map[string]string) config.Config {
	t.Helper()
	cfg, err := config.Carregar(func(k string) string { return vars[k] })
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

type redeFora struct{ pedidos atomic.Int32 }

func (r *redeFora) RoundTrip(*http.Request) (*http.Response, error) {
	r.pedidos.Add(1)
	return nil, errors.New("sem rede")
}

// Com o Google inacessível, o app sobe sem tocar na rede e só o login falha. O
// banco segue respondendo, então o contexto da partida não vazou.
func TestMontar_GoogleForaDoAr(t *testing.T) {
	rede := &redeFora{}
	original := http.DefaultTransport
	http.DefaultTransport = rede
	t.Cleanup(func() { http.DefaultTransport = original })

	cfg := configDeTeste(t, map[string]string{
		"DATABASE_PATH": filepath.Join(t.TempDir(), "teste.db"), "BASE_URL": "http://localhost:8080",
		"GOOGLE_CLIENT_ID": "id", "GOOGLE_CLIENT_SECRET": "segredo", "ADMIN_EMAILS": "ana@exemplo.com",
	})
	deps, sqlDB, err := montar(context.Background(), cfg, slog.New(slog.DiscardHandler), prazoPartida)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	h := web.Handler(deps)
	if n := rede.pedidos.Load(); n != 0 {
		t.Fatalf("a partida fez %d requisições", n)
	}

	for _, c := range []struct {
		metodo, caminho string
		status          int
		destino         string
	}{
		{http.MethodGet, "/health", http.StatusOK, ""},
		{http.MethodPost, "/mcp", http.StatusUnauthorized, ""}, // respondeu: só falta a chave
		{http.MethodGet, "/", http.StatusSeeOther, auth.CaminhoLogin},
		{http.MethodGet, auth.CaminhoGoogle, http.StatusSeeOther, auth.URLEntrar("", auth.ErroLoginFalhou)},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.metodo, c.caminho, nil))
		if rec.Code != c.status || rec.Header().Get("Location") != c.destino {
			t.Errorf("%s %s: %d para %q, quero %d para %q", c.metodo, c.caminho, rec.Code, rec.Header().Get("Location"), c.status, c.destino)
		}
	}
	if n := rede.pedidos.Load(); n != 1 {
		t.Errorf("requisições = %d, quero 1 (só a do login)", n)
	}
}

func TestMontar_SemAutenticacao(t *testing.T) {
	cfg := configDeTeste(t, map[string]string{"DATABASE_PATH": filepath.Join(t.TempDir(), "teste.db")})
	deps, sqlDB, err := montar(context.Background(), cfg, slog.New(slog.DiscardHandler), prazoPartida)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	rec := httptest.NewRecorder()
	web.Handler(deps).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if deps.UsuarioLocal == nil || rec.Code != http.StatusOK {
		t.Errorf("usuário local %v, status %d", deps.UsuarioLocal, rec.Code)
	}
}

// Um banco remoto pendurado, já na conexão ou só na migração, encerra a
// partida no prazo.
func TestMontar_BancoPendurado(t *testing.T) {
	const respostaPing = `{"baton":null,"base_url":null,"results":[{"type":"ok","response":{"type":"execute",` +
		`"result":{"cols":[],"rows":[],"affected_row_count":0,"last_insert_rowid":null}}}]}`
	for nome, respondidas := range map[string]int32{"na conexão": 0, "na migração": 1} {
		t.Run(nome, func(t *testing.T) {
			var n atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				if n.Add(1) <= respondidas {
					_, _ = io.WriteString(w, respostaPing)
					return
				}
				<-r.Context().Done()
			}))
			t.Cleanup(srv.Close)
			cfg := configDeTeste(t, map[string]string{"TURSO_DATABASE_URL": srv.URL})

			inicio := time.Now()
			_, _, err := montar(context.Background(), cfg, slog.New(slog.DiscardHandler), 300*time.Millisecond)
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("erro = %v, quero context.DeadlineExceeded", err)
			}
			if d := time.Since(inicio); d > 5*time.Second {
				t.Errorf("demorou %v", d)
			}
			if n.Load() <= respondidas {
				t.Errorf("só %d requisições: não chegou à etapa pendurada", n.Load())
			}
		})
	}
}
