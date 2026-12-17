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

func TestExcluir(t *testing.T) {
	db, st := abrirMemoria(t)
	testarExcluir(t, db, st)
}

// testarExcluir roda nos dois drivers (local e libSQL): a contagem da
// confirmação (dias com valor > 0, só do dono) e a exclusão em cascata de
// checkins_dia e metas_anteriores (RF-06).
func testarExcluir(t *testing.T, db *sql.DB, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	dia := func(d int) domain.Data { return domain.NovaData(2026, time.December, d) }
	u, err := st.SalvarUsuario(ctx, "excluir@exemplo.com", "Excluir")
	if err != nil {
		t.Fatal(err)
	}
	bia, err := st.SalvarUsuario(ctx, "bia-excluir@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	academia, err := st.CriarAtividade(ctx, u.ID, simNao(t, "Academia"), dia(1))
	if err != nil {
		t.Fatal(err)
	}
	ler, err := st.CriarAtividade(ctx, u.ID, simNao(t, "Ler"), dia(1))
	if err != nil {
		t.Fatal(err)
	}
	definir := func(id int64, d int, v domain.Centesimos) {
		t.Helper()
		if _, err := st.DefinirCheckin(ctx, u.ID, id, dia(d), v); err != nil {
			t.Fatal(err)
		}
	}
	contar := func(usuarioID, id int64) int {
		t.Helper()
		n, err := st.ContarDiasComRegistro(ctx, usuarioID, id)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	linhas := func(tabela string, id int64) int {
		t.Helper()
		var n int
		// Conta direto na tabela: as leituras do store fazem JOIN e esconderiam órfãos.
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+tabela+" WHERE atividade_id = ?", id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if n := contar(u.ID, academia.ID); n != 0 {
		t.Errorf("sem registros: %d dias, quero 0", n)
	}
	definir(academia.ID, 2, domain.ValorFeito)
	definir(academia.ID, 3, domain.ValorFeito)
	definir(academia.ID, 4, domain.ValorFeito)
	definir(academia.ID, 5, domain.ValorFeito)
	definir(academia.ID, 5, domain.ValorNaoFeito) // desmarcado: a linha fica com 0 e não conta
	definir(ler.ID, 3, domain.ValorFeito)

	if n := contar(u.ID, academia.ID); n != 3 {
		t.Errorf("Academia: %d dias com registro, quero 3 (valor 0 não conta; Ler não entra)", n)
	}
	if n := contar(bia.ID, academia.ID); n != 0 {
		t.Errorf("outro usuário contou %d dias da Academia, quero 0", n)
	}

	// Uma versão anterior da meta (RN-13), para a cascata de metas_anteriores.
	tresVezes := dados(t, domain.EntradaAtividade{Nome: "Academia", Tipo: "SIM_NAO", ModoMeta: "SEMANAL", VezesSemana: "3"})
	if _, err := st.AtualizarAtividade(ctx, u.ID, academia.ID, tresVezes, dia(10)); err != nil {
		t.Fatal(err)
	}
	if n := linhas("metas_anteriores", academia.ID); n != 1 {
		t.Fatalf("metas_anteriores antes de excluir: %d, quero 1", n)
	}

	// Outro usuário não exclui: ErrNaoEncontrado e nada some.
	if err := st.ExcluirAtividade(ctx, bia.ID, academia.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("excluir atividade de outro usuário: %v", err)
	}
	if n := contar(u.ID, academia.ID); n != 3 {
		t.Errorf("depois da tentativa de outro usuário: %d dias, quero 3", n)
	}

	// Arquivada também pode ser excluída (Arquivadas tem "Excluir…").
	if _, err := st.ArquivarAtividade(ctx, u.ID, academia.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.ExcluirAtividade(ctx, u.ID, academia.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ObterAtividade(ctx, u.ID, academia.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("atividade depois de excluir: %v", err)
	}
	for _, tabela := range []string{"checkins_dia", "metas_anteriores"} {
		if n := linhas(tabela, academia.ID); n != 0 {
			t.Errorf("%s depois de excluir: %d linhas, quero 0 (ON DELETE CASCADE)", tabela, n)
		}
	}
	// As outras atividades ficam intactas.
	if n := contar(u.ID, ler.ID); n != 1 {
		t.Errorf("Ler depois de excluir a Academia: %d dias, quero 1", n)
	}
}
