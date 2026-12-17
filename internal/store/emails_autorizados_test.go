package store_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"checkin/internal/domain"
	"checkin/internal/store"
)

func TestEmailsAutorizados(t *testing.T) {
	sqlDB, _ := abrirMemoria(t)
	testarEmailsAutorizados(t, sqlDB)
}

// testarEmailsAutorizados roda nos dois drivers (local e libSQL): unicidade
// sem diferenciar maiúsculas, limite de 500 num comando só, a lista com o
// login de quem já entrou e ultimo_login_em gravado por RegistrarLogin.
func testarEmailsAutorizados(t *testing.T, sqlDB *sql.DB) {
	t.Helper()
	ctx := context.Background()
	instante := time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC)
	st := store.Novo(sqlDB).ComRelogio(func() time.Time { return instante })

	bia, err := st.AdicionarEmailAutorizado(ctx, " Bia@Gmail.com ", "Dono@Exemplo.com")
	if err != nil {
		t.Fatal(err)
	}
	if bia.Email != "bia@gmail.com" || bia.AdicionadoPor != "dono@exemplo.com" || !bia.CriadoEm.Equal(instante) {
		t.Errorf("adicionado = %+v", bia)
	}
	if _, err := st.AdicionarEmailAutorizado(ctx, "BIA@gmail.com", "dono@exemplo.com"); !errors.Is(err, domain.ErrEmailJaAutorizado) {
		t.Errorf("repetido com outras maiúsculas: %v", err)
	}
	// Mesmo gravado por fora sem normalizar, o COLLATE NOCASE barra o repetido.
	if _, err := sqlDB.ExecContext(ctx, "INSERT INTO emails_autorizados (email, adicionado_por, criado_em) VALUES ('BIA@GMAIL.COM', 'x', 0)"); err == nil {
		t.Error("o UNIQUE deveria ignorar maiúsculas")
	}
	caio, err := st.AdicionarEmailAutorizado(ctx, "caio@exemplo.com", "dono@exemplo.com")
	if err != nil {
		t.Fatal(err)
	}

	// Bia entra: RegistrarLogin cria o usuário e grava ultimo_login_em.
	instante = instante.Add(24 * time.Hour)
	u, err := st.RegistrarLogin(ctx, "Bia@gmail.com", " Bia ")
	if err != nil || u.Email != "bia@gmail.com" || u.Nome != "Bia" {
		t.Fatalf("RegistrarLogin = %+v (%v)", u, err)
	}
	primeiro := instante
	instante = instante.Add(48 * time.Hour)
	if u2, err := st.RegistrarLogin(ctx, "bia@gmail.com", "Bia Souza"); err != nil || u2.ID != u.ID || u2.Nome != "Bia Souza" {
		t.Fatalf("2º login = %+v (%v)", u2, err)
	}
	var ultimo sql.NullInt64
	if err := sqlDB.QueryRowContext(ctx, "SELECT ultimo_login_em FROM usuarios WHERE id = ?", u.ID).Scan(&ultimo); err != nil || ultimo.Int64 != instante.UnixMilli() {
		t.Errorf("ultimo_login_em = %v (%v), quero %d", ultimo, err, instante.UnixMilli())
	}
	// SalvarUsuario (usuário local) não mexe em ultimo_login_em.
	local, err := st.SalvarUsuario(ctx, "local@checkin.local", "Você")
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.QueryRowContext(ctx, "SELECT ultimo_login_em FROM usuarios WHERE id = ?", local.ID).Scan(&ultimo); err != nil || ultimo.Valid {
		t.Errorf("usuário local: ultimo_login_em = %v (%v), quero nulo", ultimo, err)
	}

	lista, err := st.ListarEmailsAutorizados(ctx)
	if err != nil || len(lista) != 2 {
		t.Fatalf("lista = %+v (%v)", lista, err)
	}
	if lista[0].Email != "bia@gmail.com" || !lista[0].PrimeiroLogin.Equal(primeiro) || !lista[0].UltimoLogin.Equal(instante) {
		t.Errorf("Bia na lista = %+v", lista[0])
	}
	if lista[1].Email != "caio@exemplo.com" || !lista[1].PrimeiroLogin.IsZero() || !lista[1].UltimoLogin.IsZero() {
		t.Errorf("Caio (ainda não entrou) = %+v", lista[1])
	}
	if emails, err := st.EmailsLiberados(ctx); err != nil || len(emails) != 2 {
		t.Errorf("EmailsLiberados = %q (%v)", emails, err)
	}

	// Remover não apaga o usuário (RN-27).
	if err := st.RemoverEmailAutorizado(ctx, bia.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.RemoverEmailAutorizado(ctx, bia.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("remover de novo: %v", err)
	}
	var usuarios int
	if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM usuarios WHERE id = ?", u.ID).Scan(&usuarios); err != nil || usuarios != 1 {
		t.Errorf("remover o e-mail apagou o usuário: %d (%v)", usuarios, err)
	}
	if err := st.RemoverEmailAutorizado(ctx, caio.ID); err != nil {
		t.Fatal(err)
	}

	// Limite de 500 (RN-27): enche até 499 num comando e confere a borda.
	if _, err := sqlDB.ExecContext(ctx, `
		INSERT INTO emails_autorizados (email, adicionado_por, criado_em)
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 499)
		SELECT 'pessoa' || i || '@exemplo.com', 'dono@exemplo.com', 0 FROM n`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AdicionarEmailAutorizado(ctx, "quingentesimo@exemplo.com", "dono@exemplo.com"); err != nil {
		t.Fatalf("o 500º deveria entrar: %v", err)
	}
	if _, err := st.AdicionarEmailAutorizado(ctx, "demais@exemplo.com", "dono@exemplo.com"); !errors.Is(err, domain.ErrLimiteEmailsAutorizados) {
		t.Errorf("o 501º: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx, "DELETE FROM emails_autorizados"); err != nil {
		t.Fatal(err)
	}
}
