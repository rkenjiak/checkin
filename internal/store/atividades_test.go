package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"checkin/internal/domain"
	"checkin/internal/store"
	"checkin/internal/store/migrations"
)

var hoje = domain.NovaData(2026, time.December, 16)

func abrirMemoria(t *testing.T) (*sql.DB, *store.Store) {
	t.Helper()
	ctx := context.Background()
	sqlDB, err := store.Abrir(ctx, store.Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if _, err := store.Migrar(ctx, sqlDB); err != nil {
		t.Fatal(err)
	}
	return sqlDB, store.Novo(sqlDB)
}

// dados valida a entrada pelo domínio, como o handler faz.
func dados(t *testing.T, e domain.EntradaAtividade) domain.DadosAtividade {
	t.Helper()
	d, erros := domain.ValidarAtividade(e)
	if erros != nil {
		t.Fatalf("entrada inválida %+v: %v", e, erros)
	}
	return d
}

func simNao(t *testing.T, nome string) domain.DadosAtividade {
	return dados(t, domain.EntradaAtividade{Nome: nome, Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
}

func TestCriarAtividadeRespeitaLimite(t *testing.T) {
	ctx := context.Background()
	_, st := abrirMemoria(t)
	ana, err := st.SalvarUsuario(ctx, "ana@exemplo.com", "Ana")
	if err != nil {
		t.Fatal(err)
	}
	bia, err := st.SalvarUsuario(ctx, "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}

	criar := func(u domain.Usuario, i int) error {
		_, err := st.CriarAtividade(ctx, u.ID, simNao(t, fmt.Sprintf("Atividade %d", i)), hoje)
		return err
	}
	for i := range domain.MaxAtividadesPorUsuario {
		if err := criar(ana, i); err != nil {
			t.Fatalf("atividade %d: %v", i, err)
		}
	}
	if err := criar(ana, domain.MaxAtividadesPorUsuario); !errors.Is(err, domain.ErrLimiteAtividades) {
		t.Fatalf("esperava ErrLimiteAtividades, veio %v", err)
	}
	// O limite é por usuário.
	if err := criar(bia, 0); err != nil {
		t.Fatalf("outro usuário deveria poder criar: %v", err)
	}
}

// testarAtividades roda o mesmo roteiro nos dois drivers (local e libSQL).
func testarAtividades(t *testing.T, sqlDB *sql.DB, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	u, err := st.SalvarUsuario(ctx, "ana@exemplo.com", "Ana")
	if err != nil {
		t.Fatal(err)
	}

	// Ida e volta com todos os campos.
	agua := dados(t, domain.EntradaAtividade{
		Nome: "Água", Descricao: "copo grande", Tipo: "QUANTIDADE", Unidade: "ml",
		ValoresRapidos: []string{"250", "500", "1000"}, ModoMeta: "DIARIA", AlvoDia: "2000",
	})
	a, err := st.CriarAtividade(ctx, u.ID, agua, hoje)
	if err != nil {
		t.Fatal(err)
	}
	lida, err := st.ObterAtividade(ctx, u.ID, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if lida.Nome != "Água" || lida.Tipo != domain.TipoQuantidade || lida.Unidade != "ml" ||
		lida.ModoMeta != domain.MetaDiaria || lida.AlvoDia != 200000 ||
		!reflect.DeepEqual(lida.ValoresRapidos, domain.ValoresRapidos{25000, 50000, 100000}) ||
		lida.MetaDesde != hoje || !lida.SequenciaDesde.Zero() || lida.Arquivada() {
		t.Errorf("atividade lida = %+v", lida)
	}

	// RN-09: nome duplicado sem diferenciar maiúsculas nem acentos.
	for _, nome := range []string{"ÁGUA", "agua", "  água "} {
		if _, err := st.CriarAtividade(ctx, u.ID, simNao(t, nome), hoje); !errors.Is(err, domain.ErrNomeDuplicado) {
			t.Errorf("criar %q: esperava ErrNomeDuplicado, veio %v", nome, err)
		}
	}

	// Outros modos: X por semana e dias fixos (colunas que só valem neles).
	semanal := dados(t, domain.EntradaAtividade{Nome: "Academia", Tipo: "SIM_NAO", ModoMeta: "SEMANAL", VezesSemana: "3"})
	academia, err := st.CriarAtividade(ctx, u.ID, semanal, hoje)
	if err != nil {
		t.Fatal(err)
	}
	if academia.VezesSemana != 3 || academia.AlvoDia != 100 || academia.DiasSemana != 0 {
		t.Errorf("academia = %+v", academia)
	}

	// Atualizar troca tipo e modo; renomear para um nome que colide dá ErrNomeDuplicado.
	fixos := dados(t, domain.EntradaAtividade{
		Nome: "Corrida", Tipo: "CONTAGEM", Unidade: "voltas", ValoresRapidos: []string{"5"},
		ModoMeta: "DIAS_FIXOS", AlvoDia: "10", DiasSemana: []string{"0", "2", "4"},
	})
	corrida, err := st.AtualizarAtividade(ctx, u.ID, academia.ID, fixos)
	if err != nil {
		t.Fatal(err)
	}
	if corrida.Nome != "Corrida" || corrida.Tipo != domain.TipoContagem || corrida.VezesSemana != 0 ||
		corrida.DiasSemana != 0b0010101 || corrida.AlvoDia != 1000 || corrida.MetaDesde != hoje {
		t.Errorf("corrida = %+v", corrida)
	}
	if _, err := st.AtualizarAtividade(ctx, u.ID, academia.ID, simNao(t, "AGUA")); !errors.Is(err, domain.ErrNomeDuplicado) {
		t.Errorf("renomear para AGUA: esperava ErrNomeDuplicado, veio %v", err)
	}

	// Sem meta: alvo, X e dias vão como NULL e voltam zerados.
	livre := dados(t, domain.EntradaAtividade{
		Nome: "Ler", Tipo: "QUANTIDADE", Unidade: "páginas", ModoMeta: "SEM_META",
		AlvoDia: "10", VezesSemana: "3", DiasSemana: []string{"0"},
	})
	ler, err := st.CriarAtividade(ctx, u.ID, livre, hoje)
	if err != nil {
		t.Fatal(err)
	}
	if ler, err = st.ObterAtividade(ctx, u.ID, ler.ID); err != nil {
		t.Fatal(err)
	}
	if ler.ModoMeta != domain.MetaSemMeta || ler.AlvoDia != 0 || ler.VezesSemana != 0 || ler.DiasSemana != 0 {
		t.Errorf("sem meta = %+v", ler)
	}
	if err := st.ExcluirAtividade(ctx, u.ID, ler.ID); err != nil {
		t.Fatal(err)
	}

	// Ordem alfabética ignorando acentos e caixa.
	if _, err := st.CriarAtividade(ctx, u.ID, simNao(t, "beber chá"), hoje); err != nil {
		t.Fatal(err)
	}
	lista, err := st.ListarAtividades(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	var nomes []string
	for _, a := range lista {
		nomes = append(nomes, a.Nome)
	}
	if want := []string{"Água", "beber chá", "Corrida"}; !slices.Equal(nomes, want) {
		t.Errorf("ordem = %v, quero %v", nomes, want)
	}

	// Arquivada não aparece na lista (o arquivar em si vem na CI-09).
	if _, err := sqlDB.ExecContext(ctx, "UPDATE atividades SET arquivada_em = 1 WHERE id = ?", corrida.ID); err != nil {
		t.Fatal(err)
	}
	if lista, err = st.ListarAtividades(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if len(lista) != 2 || slices.ContainsFunc(lista, func(a domain.Atividade) bool { return a.ID == corrida.ID }) {
		t.Errorf("lista com arquivada: %+v", lista)
	}

	if err := st.ExcluirAtividade(ctx, u.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.ExcluirAtividade(ctx, u.ID, a.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Fatalf("excluir de novo: esperava ErrNaoEncontrado, veio %v", err)
	}
}

func TestAtividades(t *testing.T) {
	sqlDB, st := abrirMemoria(t)
	testarAtividades(t, sqlDB, st)
}

// Os CHECK do schema seguram dados incoerentes mesmo que o domínio falhe.
func TestAtividades_ChecksDoBanco(t *testing.T) {
	ctx := context.Background()
	sqlDB, st := abrirMemoria(t)
	u, err := st.SalvarUsuario(ctx, "ana@exemplo.com", "Ana")
	if err != nil {
		t.Fatal(err)
	}
	inserir := func(chave int, tipo, valores, modo string, alvo, vezes, dias any) error {
		_, err := sqlDB.ExecContext(ctx, `INSERT INTO atividades
			(usuario_id, nome, nome_chave, tipo, valores_rapidos, modo_meta, alvo_dia, vezes_semana, dias_semana, meta_desde, criado_em, atualizado_em)
			VALUES (?, 'x', ?, ?, ?, ?, ?, ?, ?, '2026-12-16', 0, 0)`,
			u.ID, fmt.Sprint(chave), tipo, valores, modo, alvo, vezes, dias)
		return err
	}
	casos := []struct {
		nome                string
		tipo, valores, modo string
		alvo, vezes, dias   any
		valido              bool
	}{
		{"válido", "QUANTIDADE", "500", "DIARIA", 500, nil, nil, true},
		{"tipo desconhecido", "NUMERO", "", "DIARIA", 100, nil, nil, false},
		{"sem meta com alvo", "CONTAGEM", "", "SEM_META", 100, nil, nil, false},
		{"diária sem alvo", "CONTAGEM", "", "DIARIA", nil, nil, nil, false},
		{"semanal sem X", "SIM_NAO", "", "SEMANAL", 100, nil, nil, false},
		{"X fora do semanal", "SIM_NAO", "", "DIARIA", 100, 3, nil, false},
		{"dias fixos sem dias", "SIM_NAO", "", "DIAS_FIXOS", 100, nil, nil, false},
		{"dias fora do intervalo", "SIM_NAO", "", "DIAS_FIXOS", 100, nil, 128, false},
		{"sim/não com alvo ≠ 100", "SIM_NAO", "", "DIARIA", 200, nil, nil, false},
		{"sim/não com valores rápidos", "SIM_NAO", "500", "DIARIA", 100, nil, nil, false},
	}
	for i, c := range casos {
		err := inserir(i, c.tipo, c.valores, c.modo, c.alvo, c.vezes, c.dias)
		if (err == nil) != c.valido {
			t.Errorf("%s: erro = %v, quero válido=%v", c.nome, err, c.valido)
		}
	}
}

// O down da migração da 0.2.0 volta ao schema da 0.1.0, e o up de novo funciona.
func TestMigracaoAtividades_Down(t *testing.T) {
	ctx := context.Background()
	sqlDB, _ := abrirMemoria(t)
	provider, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	colunas := func() []string {
		t.Helper()
		linhas, err := sqlDB.QueryContext(ctx, "SELECT name FROM pragma_table_info('atividades') ORDER BY cid")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = linhas.Close() }()
		var out []string
		for linhas.Next() {
			var n string
			if err := linhas.Scan(&n); err != nil {
				t.Fatal(err)
			}
			out = append(out, n)
		}
		return out
	}
	if c := colunas(); !slices.Contains(c, "valores_rapidos") || !slices.Contains(c, "nome_chave") {
		t.Fatalf("colunas depois do up = %v", c)
	}
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal(err)
	}
	want := []string{"id", "usuario_id", "nome", "descricao", "frequencia", "meta", "criado_em", "atualizado_em"}
	if c := colunas(); !slices.Equal(c, want) {
		t.Fatalf("colunas depois do down = %v, quero %v", c, want)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
}
