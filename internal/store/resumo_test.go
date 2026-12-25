package store_test

import (
	"context"
	"database/sql"
	"maps"
	"strings"
	"testing"
	"time"

	"checkin/internal/domain"
	"checkin/internal/store/db"
)

// Resumo da semana (#144): ativas (com ou sem registro) e arquivadas com
// registro na semana, ativas primeiro; só os registros da semana e o
// primeiro registro de todo o histórico (RN-19); nada de outro usuário.
func TestListarResumoSemana(t *testing.T) {
	sqlDB, st := abrirMemoria(t)
	ctx := context.Background()
	dia := func(d int) domain.Data { return domain.NovaData(2026, time.December, d) }
	u, err := st.SalvarUsuario(ctx, "resumo@exemplo.com", "Ana")
	if err != nil {
		t.Fatal(err)
	}
	bia, err := st.SalvarUsuario(ctx, "bia-resumo@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	criar := func(uid int64, nome string, registros map[int]domain.Centesimos, arquivar bool) domain.Atividade {
		t.Helper()
		a, err := st.CriarAtividade(ctx, uid, simNao(t, nome), dia(1))
		if err != nil {
			t.Fatal(err)
		}
		for n, v := range registros {
			if _, err := st.DefinirCheckin(ctx, uid, a.ID, dia(n), v); err != nil {
				t.Fatal(err)
			}
		}
		if arquivar {
			if _, err := st.ArquivarAtividade(ctx, uid, a.ID); err != nil {
				t.Fatal(err)
			}
		}
		return a
	}
	feito := domain.ValorFeito
	ler := criar(u.ID, "Ler", map[int]domain.Centesimos{2: 0, 3: feito, 8: feito, 14: feito}, false)
	academia := criar(u.ID, "Academia", nil, false)
	arqCom := criar(u.ID, "Arquivada com", map[int]domain.Centesimos{9: feito}, true)
	criar(u.ID, "Arquivada sem", map[int]domain.Centesimos{1: feito, 7: 0}, true)
	criar(bia.ID, "Da Bia", map[int]domain.Centesimos{8: feito}, false)

	linhas, err := st.ListarResumoSemana(ctx, u.ID, dia(7), dia(13))
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, l := range linhas {
		ids = append(ids, l.Atividade.ID)
	}
	if len(ids) != 3 || ids[0] != academia.ID || ids[1] != ler.ID || ids[2] != arqCom.ID {
		t.Fatalf("atividades = %v; quero Academia, Ler, Arquivada com", ids)
	}
	if l := linhas[1]; !maps.Equal(l.Registros, domain.Registros{dia(8): feito}) || l.PrimeiroRegistro != dia(3) {
		t.Errorf("Ler: registros %v, primeiro %s; quero só 08/12 e primeiro 03/12", l.Registros, l.PrimeiroRegistro)
	}
	if l := linhas[0]; len(l.Registros) != 0 || !l.PrimeiroRegistro.Zero() {
		t.Errorf("Academia sem registro: %v, primeiro %s", l.Registros, l.PrimeiroRegistro)
	}
	if !linhas[2].Atividade.Arquivada() {
		t.Error("Arquivada com: deveria vir arquivada")
	}
	testarPlanoResumoSemana(t, sqlDB)
}

// O plano do SQL gerado: checkins_dia só é lido pela chave (atividade_id,
// data), nunca varrido; o primeiro registro sai na ordem da chave, sem
// ordenar o histórico. Assim as linhas lidas não crescem com os anos.
func testarPlanoResumoSemana(t *testing.T, sqlDB *sql.DB) {
	t.Helper()
	ctx := context.Background()
	captura := &capturaConsulta{DB: sqlDB}
	if _, err := db.New(captura).ListarResumoSemana(ctx, db.ListarResumoSemanaParams{UsuarioID: 1, Inicio: "2026-12-07", Fim: "2026-12-13"}); err != nil {
		t.Fatal(err)
	}
	linhas, err := sqlDB.QueryContext(ctx, "EXPLAIN QUERY PLAN "+captura.query, captura.args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = linhas.Close() }()
	var plano []string
	for linhas.Next() {
		var id, pai, naoUsado int
		var detalhe string
		if err := linhas.Scan(&id, &pai, &naoUsado, &detalhe); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(detalhe, "TEMP B-TREE") && pai != 0 {
			// Ordenar dentro de uma subconsulta seria ordenar registros.
			t.Errorf("ordenação dentro de subconsulta: %q", detalhe)
		}
		plano = append(plano, detalhe)
	}
	if err := linhas.Err(); err != nil {
		t.Fatal(err)
	}
	texto := strings.Join(plano, "\n")
	buscas := 0
	for _, p := range plano {
		if !strings.Contains(p, "checkins_dia") {
			continue
		}
		if !strings.HasPrefix(p, "SEARCH") || !strings.Contains(p, "atividade_id=?") {
			t.Errorf("checkins_dia lido sem a chave: %q\n%s", p, texto)
		}
		buscas++
	}
	if buscas != 3 {
		t.Errorf("quero 3 buscas em checkins_dia (semana, primeiro, filtro das arquivadas), achei %d:\n%s", buscas, texto)
	}
}
