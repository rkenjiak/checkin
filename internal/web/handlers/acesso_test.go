package handlers_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"checkin/internal/auth"
	"checkin/internal/store"
	"checkin/internal/web"
)

// Ponta a ponta (roteador + middleware + store): quem sai da tabela
// emails_autorizados perde o acesso na requisição seguinte ao fim do cache
// de 60 s, e quem nunca esteve nela não entra nem com sessão válida.
func TestAcesso_RemovidoDaTabelaPerdeAcesso(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := store.Abrir(ctx, store.Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if _, err := store.Migrar(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	agora := agoraPadrao
	relogio := func() time.Time { return agora }
	st := store.Novo(sqlDB).ComRelogio(relogio)
	bia, err := st.RegistrarLogin(ctx, "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	estranho, err := st.RegistrarLogin(ctx, "estranho@exemplo.com", "Estranho")
	if err != nil {
		t.Fatal(err)
	}
	linha, err := st.AdicionarEmailAutorizado(ctx, "Bia@Exemplo.com", "dono@exemplo.com")
	if err != nil {
		t.Fatal(err)
	}

	sessoes := auth.NovasSessoes("segredo-de-teste", false).ComRelogio(relogio)
	h := web.Handler(web.Deps{
		Store: st, Sessoes: sessoes, Log: slog.New(slog.DiscardHandler), Agora: relogio,
		Acesso: auth.NovoAcesso([]string{"dono@exemplo.com"}, nil, st).ComRelogio(relogio),
	})
	cookie := func(email string, id int64) *http.Cookie {
		rec := httptest.NewRecorder()
		u := bia
		u.ID, u.Email = id, email
		if err := sessoes.Iniciar(rec, u); err != nil {
			t.Fatal(err)
		}
		return rec.Result().Cookies()[0]
	}
	pedir := func(ck *http.Cookie) *http.Response {
		req := httptest.NewRequest(http.MethodGet, "/atividades", nil)
		req.AddCookie(ck)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Result()
	}
	const recusa = "/entrar?erro=nao-permitido&volta=%2Fatividades"

	ckBia := cookie(bia.Email, bia.ID)
	if r := pedir(ckBia); r.StatusCode != http.StatusOK {
		t.Fatalf("Bia na lista: status %d", r.StatusCode)
	}
	if r := pedir(cookie(estranho.Email, estranho.ID)); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != recusa {
		t.Errorf("fora da lista com sessão válida: status %d, Location %q", r.StatusCode, r.Header.Get("Location"))
	}

	if err := st.RemoverEmailAutorizado(ctx, linha.ID); err != nil {
		t.Fatal(err)
	}
	agora = agora.Add(59 * time.Second)
	if r := pedir(ckBia); r.StatusCode != http.StatusOK {
		t.Errorf("dentro dos 60 s: status %d", r.StatusCode)
	}
	agora = agora.Add(time.Second)
	if r := pedir(ckBia); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != recusa {
		t.Errorf("depois de 60 s: status %d, Location %q; quero 303 para %q", r.StatusCode, r.Header.Get("Location"), recusa)
	}
}
