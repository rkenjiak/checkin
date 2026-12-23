package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"checkin/internal/domain"
	"checkin/internal/store"
)

// semearCheckins grava dias check-ins em cada uma de n atividades do usuário,
// do mais novo para o mais antigo, com SQL recursivo (rápido também no remoto).
func semearCheckins(t testing.TB, sqlDB *sql.DB, usuarioID int64, n, dias int) {
	t.Helper()
	ctx := context.Background()
	if _, err := sqlDB.ExecContext(ctx, `WITH RECURSIVE k(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM k WHERE i < ?)
		INSERT INTO atividades (usuario_id, nome, nome_chave, descricao, tipo, unidade, modo_meta, alvo_dia, meta_desde, criado_em, atualizado_em)
		SELECT ?, printf('Atividade %03d', i), printf('atividade %03d', i), printf('%.*c', 280, 'x'), 'QUANTIDADE', 'ml', 'DIARIA', 200000, '2016-01-01', 0, 0 FROM k`, n, usuarioID); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.ExecContext(ctx, `WITH RECURSIVE k(i) AS (SELECT 0 UNION ALL SELECT i + 1 FROM k WHERE i < ? - 1)
		INSERT INTO checkins_dia (atividade_id, data, valor, atualizado_em)
		SELECT a.id, date('2026-12-22', '-' || k.i || ' days'), 99000000 + k.i, 1797720011000 FROM atividades AS a, k WHERE a.usuario_id = ? AND a.nome LIKE 'Atividade %'`, dias, usuarioID); err != nil {
		t.Fatal(err)
	}
}

func TestExportarDados(t *testing.T) {
	sqlDB := novoBanco(t)
	testarExportar(t, sqlDB, store.Novo(sqlDB), 5, 400)
}

// testarExportar roda nos dois drivers: conteúdo, ordem, isolamento e
// uma carga de n atividades com dias check-ins cada.
func testarExportar(t *testing.T, sqlDB *sql.DB, st *store.Store, n, dias int) {
	t.Helper()
	ctx := context.Background()
	u, err := st.RegistrarLogin(ctx, "exportar@example.com", "Ana")
	if err != nil {
		t.Fatal(err)
	}
	outra, err := st.SalvarUsuario(ctx, "outra-exportar@example.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	semearCheckins(t, sqlDB, outra.ID, 2, 3)

	dados, erros := domain.ValidarAtividade(domain.EntradaAtividade{Nome: "Água", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA", AlvoDia: "2,5"})
	if erros != nil {
		t.Fatal(erros)
	}
	dia := func(d int) domain.Data { return domain.NovaData(2026, time.December, d) }
	agua, err := st.CriarAtividade(ctx, u.ID, dados, dia(1))
	if err != nil {
		t.Fatal(err)
	}
	for _, alvo := range []domain.Centesimos{300, 400} {
		dados.AlvoDia = alvo
		if _, err := st.AtualizarAtividade(ctx, u.ID, agua.ID, dados, dia(int(alvo/100)+2)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		d int
		v domain.Centesimos
	}{{9, 855}, {7, 0}, {8, 100}} {
		if _, err := st.DefinirCheckin(ctx, u.ID, agua.ID, dia(c.d), c.v); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.ArquivarAtividade(ctx, u.ID, agua.ID); err != nil {
		t.Fatal(err)
	}
	semearCheckins(t, sqlDB, u.ID, n, dias)

	d, err := st.LerDadosUsuario(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Conta.Email != "exportar@example.com" || d.Conta.Nome != "Ana" || d.Conta.UltimoLogin.IsZero() || len(d.Chaves) != 0 {
		t.Errorf("conta = %+v, %d chaves", d.Conta, len(d.Chaves))
	}
	var nomes []string
	for a, err := range d.Atividades() {
		if err != nil {
			t.Fatal(err)
		}
		nomes = append(nomes, a.Nome)
		if a.UsuarioID != u.ID {
			t.Errorf("%s é do usuário %d", a.Nome, a.UsuarioID)
		}
		if a.ID != agua.ID {
			if len(a.Checkins) != dias || a.Checkins[0].Data != dia(22).SomarDias(1-dias) || a.Checkins[dias-1].Data != dia(22) {
				t.Errorf("%s: %d check-ins", a.Nome, len(a.Checkins))
			}
			continue
		}
		if !a.Arquivada() {
			t.Error("a arquivada perdeu a data")
		}
		var got []string
		for _, m := range a.MetasAnteriores {
			got = append(got, fmt.Sprintf("%s>%s=%d", m.Desde, m.Ate, m.AlvoDia))
		}
		for _, c := range a.Checkins {
			got = append(got, fmt.Sprintf("%s=%d", c.Data, c.Valor))
			if c.AtualizadoEm.IsZero() {
				t.Error("check-in sem atualizado_em")
			}
		}
		if s := strings.Join(got, " "); s != "2026-12-01>2026-12-05=250 2026-12-05>2026-12-06=300 2026-12-07=0 2026-12-08=100 2026-12-09=855" {
			t.Errorf("água = %s", s)
		}
	}
	if len(nomes) != n+1 || nomes[0] != "Água" || nomes[1] != "Atividade 001" || nomes[n] != fmt.Sprintf("Atividade %03d", n) {
		t.Errorf("atividades = %q", nomes)
	}
	for a, err := range d.Atividades() {
		t.Fatalf("a segunda passada deveria ser vazia: %s, %v", a.Nome, err)
	}

	if _, err := st.LerDadosUsuario(ctx, 1<<40); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("conta inexistente: %v", err)
	}
	for _, x := range []int64{u.ID, outra.ID} {
		if _, err := sqlDB.ExecContext(ctx, "DELETE FROM usuarios WHERE id = ?", x); err != nil {
			t.Fatal(err)
		}
	}
}

func novoBanco(t *testing.T) *sql.DB {
	t.Helper()
	sqlDB, err := store.Abrir(t.Context(), store.Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if _, err := store.Migrar(t.Context(), sqlDB); err != nil {
		t.Fatal(err)
	}
	return sqlDB
}
