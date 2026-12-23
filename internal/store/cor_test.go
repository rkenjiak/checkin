package store_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/pressly/goose/v3"

	"checkin/internal/domain"
	"checkin/internal/store"
	"checkin/internal/store/migrations"
)

func TestCor(t *testing.T) {
	sqlDB, st := abrirMemoria(t)
	testarMigracaoCor(t, sqlDB, st)
	testarCor(t, sqlDB, st)
}

// Os comandos abaixo são os da 1.0.0 (sqlc, colunas explícitas), copiados de
// propósito: durante o deploy, instâncias antigas usam o banco já migrado.
const (
	criar100 = `INSERT INTO atividades (
    usuario_id, nome, nome_chave, descricao, tipo, unidade, valores_rapidos,
    modo_meta, alvo_dia, vezes_semana, dias_semana, meta_desde, criado_em, atualizado_em
)
SELECT ?1, ?2, ?3, '', 'SIM_NAO', '', '',
       'DIARIA', 100, NULL, NULL,
       '2026-12-01', 0, 0
WHERE (SELECT count(*) FROM atividades AS a WHERE a.usuario_id = ?1) < 100
RETURNING id`
	atualizar100 = `UPDATE atividades
SET nome = ?1, nome_chave = ?2, atualizado_em = 1
WHERE id = ?3 AND usuario_id = ?4 AND arquivada_em IS NULL`
)

func criarNa100(t *testing.T, sqlDB *sql.DB, usuarioID int64, nome string) (id int64) {
	t.Helper()
	if err := sqlDB.QueryRowContext(context.Background(), criar100, usuarioID, nome, nome).Scan(&id); err != nil {
		t.Fatalf("INSERT da 1.0.0: %v", err)
	}
	return id
}

// testarMigracaoCor: o que existia na 1.0.0 fica em terracota e nada se perde,
// na ida e na volta.
func testarMigracaoCor(t *testing.T, sqlDB *sql.DB, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	u, err := st.SalvarUsuario(ctx, "migracao-cor@exemplo.com", "Migração")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	const da100 = 20261218120000 // última migração da 1.0.0
	if _, err := provider.DownTo(ctx, da100); err != nil {
		t.Fatal(err)
	}
	antiga := criarNa100(t, sqlDB, u.ID, "antiga")
	if _, err := sqlDB.ExecContext(ctx, "INSERT INTO checkins_dia VALUES (?, '2026-12-02', 100, 0)", antiga); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Migrar(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	a, err := st.ObterAtividade(ctx, u.ID, antiga)
	if err != nil || a.Cor != domain.CorPadrao || a.Nome != "antiga" {
		t.Errorf("depois da migração: %+v (%v)", a, err)
	}
	if n, err := st.ContarDiasComRegistro(ctx, u.ID, antiga); err != nil || n != 1 {
		t.Errorf("registros depois da migração: %d (%v)", n, err)
	}
}

func testarCor(t *testing.T, sqlDB *sql.DB, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	u, err := st.SalvarUsuario(ctx, "cor@exemplo.com", "Cor")
	if err != nil {
		t.Fatal(err)
	}
	comCor := func(nome string, c domain.Cor) domain.DadosAtividade {
		return dados(t, domain.EntradaAtividade{Nome: nome, Tipo: "SIM_NAO", ModoMeta: "DIARIA", Cor: string(c)})
	}
	obter := func(id int64) domain.Atividade {
		t.Helper()
		a, err := st.ObterAtividade(ctx, u.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	dia1, dia5 := domain.NovaData(2026, 12, 1), domain.NovaData(2026, 12, 5)

	a, err := st.CriarAtividade(ctx, u.ID, comCor("ler", "agua"), dia1)
	if err != nil || a.Cor != "agua" || obter(a.ID).Cor != "agua" {
		t.Fatalf("criar com cor: %+v (%v)", a, err)
	}
	// Trocar só a cor não mexe na meta (RN-13).
	a, err = st.AtualizarAtividade(ctx, u.ID, a.ID, comCor("ler", "turquesa"), dia5)
	if err != nil || a.Cor != "turquesa" || a.MetaDesde != dia1 {
		t.Errorf("trocar a cor: %+v (%v)", a, err)
	}
	// A leitura da Hoje e as listas trazem a cor.
	if l, _, err := st.ListarAtividadesComMetas(ctx, u.ID); err != nil || len(l) != 1 || l[0].Cor != "turquesa" {
		t.Errorf("ativas com metas: %+v (%v)", l, err)
	}
	if b, err := st.ArquivarAtividade(ctx, u.ID, a.ID); err != nil || b.Cor != "turquesa" {
		t.Errorf("arquivar: %+v (%v)", b, err)
	}
	if b, err := st.DesarquivarAtividade(ctx, u.ID, a.ID); err != nil || b.Cor != "turquesa" {
		t.Errorf("desarquivar: %+v (%v)", b, err)
	}

	// A 1.0.0 no schema novo: cria em terracota e, ao editar, não perde a cor.
	if c := obter(criarNa100(t, sqlDB, u.ID, "da antiga")).Cor; c != domain.CorPadrao {
		t.Errorf("criada pela 1.0.0: cor = %q", c)
	}
	if _, err := sqlDB.ExecContext(ctx, atualizar100, "ler mais", "ler mais", a.ID, u.ID); err != nil {
		t.Fatalf("UPDATE da 1.0.0: %v", err)
	}
	if b := obter(a.ID); b.Cor != "turquesa" || b.Nome != "ler mais" {
		t.Errorf("editada pela 1.0.0: %+v", b)
	}

	// Slug que esta versão não conhece (paleta mais nova): lido como o padrão.
	if _, err := sqlDB.ExecContext(ctx, "UPDATE atividades SET cor = 'coral' WHERE id = ?", a.ID); err != nil {
		t.Fatal(err)
	}
	if c := obter(a.ID).Cor; c != domain.CorPadrao {
		t.Errorf("slug desconhecido: cor = %q", c)
	}
}
