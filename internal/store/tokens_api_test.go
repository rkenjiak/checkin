package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"checkin/internal/domain"
	"checkin/internal/store"
	"checkin/internal/store/migrations"
)

func TestChaves(t *testing.T) {
	sqlDB, st := abrirMemoria(t)
	testarChaves(t, sqlDB, st)
}

// A migração 20261218120000 desce e sobe de novo: somem a tabela e o
// trigger, e voltam com os CHECKs.
func TestMigracaoTokensAPI_DownUp(t *testing.T) {
	ctx := context.Background()
	sqlDB, _ := abrirMemoria(t)
	provider, err := goose.NewProvider(goose.DialectSQLite3, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	const versao = 20261218120000
	contar := func() (tabela, gatilho int) {
		t.Helper()
		if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'tokens_api'").Scan(&tabela); err != nil {
			t.Fatal(err)
		}
		if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND name = 'apaga_tokens_ao_remover_email'").Scan(&gatilho); err != nil {
			t.Fatal(err)
		}
		return tabela, gatilho
	}
	if tab, gat := contar(); tab != 1 || gat != 1 {
		t.Fatalf("antes do down: tabela=%d trigger=%d", tab, gat)
	}
	if _, err := provider.DownTo(ctx, versao-1); err != nil {
		t.Fatal(err)
	}
	if tab, gat := contar(); tab != 0 || gat != 0 {
		t.Fatalf("depois do down: tabela=%d trigger=%d", tab, gat)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if tab, gat := contar(); tab != 1 || gat != 1 {
		t.Fatalf("depois do up: tabela=%d trigger=%d", tab, gat)
	}
}

// hashFalso é um hex de 64 caracteres distinto por n (o store não calcula
// hash: recebe o que auth.Tokens calculou).
func hashFalso(prefixo string, n int) string {
	return fmt.Sprintf("%s%0*d", prefixo, 64-len(prefixo), n)
}

// testarChaves roda nos dois drivers (local e libSQL): limite atômico de 5
// ativas, CHECKs, isolamento por usuário, desconectar, último uso 1×/h e o
// trigger da allow list.
func testarChaves(t *testing.T, sqlDB *sql.DB, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	agora := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	ana, err := st.SalvarUsuario(ctx, "chaves-ana@exemplo.com", "Ana")
	if err != nil {
		t.Fatal(err)
	}
	bia, err := st.SalvarUsuario(ctx, "chaves-bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	nova := func(nome string, v domain.ValidadeChave) domain.NovaChave {
		return domain.NovaChave{Nome: nome, Escopo: domain.EscopoEscrita, Validade: v}
	}

	// Uma vencida não conta no limite.
	vencida, err := st.CriarChave(ctx, ana.ID, nova("Velha", domain.Validade90Dias), hashFalso("a", 0), "AAAA", agora.Add(-100*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !vencida.Vencida(agora) {
		t.Fatalf("chave de 100 dias atrás com 90 dias deveria estar vencida: %+v", vencida)
	}

	// Até 5 ativas; a 6ª recusa com ErrLimiteChaves, inclusive em paralelo.
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		criadas []domain.ChaveConexao
		limites int
	)
	for i := 1; i <= 8; i++ {
		wg.Go(func() {
			v := domain.Validade1Ano
			if i%2 == 0 {
				v = domain.ValidadeSemVencimento
			}
			c, err := st.CriarChave(ctx, ana.ID, nova(fmt.Sprintf("Chave %d", i), v), hashFalso("b", i), fmt.Sprintf("%04d", i), agora)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case errors.Is(err, domain.ErrLimiteChaves):
				limites++
			case err != nil:
				t.Error(err)
			default:
				criadas = append(criadas, c)
			}
		})
	}
	wg.Wait()
	if len(criadas) != domain.MaxChavesAtivas || limites != 3 {
		t.Fatalf("criadas = %d, limites = %d; quero %d e 3", len(criadas), limites, domain.MaxChavesAtivas)
	}
	for _, c := range criadas {
		if c.ID == 0 || c.UsuarioID != ana.ID || !c.CriadaEm.Equal(agora) || c.Escopo != domain.EscopoEscrita || !c.UltimoUso.IsZero() {
			t.Errorf("chave criada = %+v", c)
		}
		if !c.SemVencimento() && !c.ExpiraEm.Equal(agora.AddDate(1, 0, 0)) {
			t.Errorf("expira = %v, quero 1 ano", c.ExpiraEm)
		}
	}
	// Bia tem o próprio limite.
	daBia, err := st.CriarChave(ctx, bia.ID, domain.NovaChave{Nome: "Grokbot", Escopo: domain.EscopoLeitura, Validade: domain.Validade1Ano}, hashFalso("c", 1), "BBBB", agora)
	if err != nil {
		t.Fatal(err)
	}

	// Hash repetido viola UNIQUE (nunca acontece com chaves aleatórias).
	if _, err := st.CriarChave(ctx, bia.ID, nova("Repetida", domain.Validade1Ano), hashFalso("c", 1), "BBBB", agora); err == nil {
		t.Error("hash repetido deveria falhar")
	}
	// CHECKs do banco: escopo, nome, sufixo, hash e expira_em > criado_em.
	for nome, sqlInvalido := range map[string]string{
		"escopo":      fmt.Sprintf("INSERT INTO tokens_api (usuario_id, nome, hash, sufixo, escopo, criado_em) VALUES (%d, 'x', '%s', 'ABCD', 'ADMIN', 0)", bia.ID, hashFalso("d", 1)),
		"nome vazio":  fmt.Sprintf("INSERT INTO tokens_api (usuario_id, nome, hash, sufixo, escopo, criado_em) VALUES (%d, '  ', '%s', 'ABCD', 'LEITURA', 0)", bia.ID, hashFalso("d", 2)),
		"nome longo":  fmt.Sprintf("INSERT INTO tokens_api (usuario_id, nome, hash, sufixo, escopo, criado_em) VALUES (%d, '%s', '%s', 'ABCD', 'LEITURA', 0)", bia.ID, strings.Repeat("é", 41), hashFalso("d", 3)),
		"sufixo":      fmt.Sprintf("INSERT INTO tokens_api (usuario_id, nome, hash, sufixo, escopo, criado_em) VALUES (%d, 'x', '%s', 'ABC', 'LEITURA', 0)", bia.ID, hashFalso("d", 4)),
		"hash":        fmt.Sprintf("INSERT INTO tokens_api (usuario_id, nome, hash, sufixo, escopo, criado_em) VALUES (%d, 'x', 'curto', 'ABCD', 'LEITURA', 0)", bia.ID),
		"expira_em":   fmt.Sprintf("INSERT INTO tokens_api (usuario_id, nome, hash, sufixo, escopo, expira_em, criado_em) VALUES (%d, 'x', '%s', 'ABCD', 'LEITURA', 10, 10)", bia.ID, hashFalso("d", 5)),
		"sem usuário": fmt.Sprintf("INSERT INTO tokens_api (usuario_id, nome, hash, sufixo, escopo, criado_em) VALUES (999999, 'x', '%s', 'ABCD', 'LEITURA', 0)", hashFalso("d", 6)),
	} {
		if _, err := sqlDB.ExecContext(ctx, sqlInvalido); err == nil {
			t.Errorf("CHECK %s não recusou", nome)
		}
	}
	// 40 caracteres com acento cabem (length conta caracteres).
	if _, err := st.CriarChave(ctx, bia.ID, nova(strings.Repeat("é", 40), domain.Validade1Ano), hashFalso("c", 2), "CCCC", agora); err != nil {
		t.Errorf("nome de 40 caracteres com acento: %v", err)
	}

	// Lista: só as do usuário, mais novas primeiro, com a vencida.
	lista, err := st.ListarChaves(ctx, ana.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(lista) != 6 || lista[len(lista)-1].ID != vencida.ID || domain.ContarAtivas(lista, agora) != 5 {
		t.Fatalf("lista da Ana = %+v", lista)
	}
	for _, c := range lista {
		if c.UsuarioID != ana.ID {
			t.Errorf("chave de outro usuário na lista: %+v", c)
		}
	}

	// Obter e remover são isolados por usuário.
	if _, err := st.ObterChave(ctx, ana.ID, daBia.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("Ana obteve a chave da Bia: %v", err)
	}
	if _, err := st.RemoverChave(ctx, ana.ID, daBia.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("Ana removeu a chave da Bia: %v", err)
	}
	if c, err := st.ObterChave(ctx, bia.ID, daBia.ID); err != nil || c.Nome != "Grokbot" || c.Escopo != domain.EscopoLeitura || c.Sufixo != "BBBB" {
		t.Errorf("obter chave da Bia = %+v (%v)", c, err)
	}

	// Por hash: chave e dono (para o /mcp).
	c, u, err := st.ChavePorHash(ctx, hashFalso("c", 1))
	if err != nil || c.ID != daBia.ID || u.ID != bia.ID || u.Email != bia.Email || c.Escopo != domain.EscopoLeitura || !c.ExpiraEm.Equal(agora.AddDate(1, 0, 0)) {
		t.Errorf("ChavePorHash = %+v, %+v (%v)", c, u, err)
	}
	if _, _, err := st.ChavePorHash(ctx, hashFalso("z", 9)); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("hash inexistente: %v", err)
	}

	// Último uso: grava, não regrava antes de 1 h, regrava depois.
	marcar := func(em time.Time) bool {
		t.Helper()
		ok, err := st.MarcarUsoChave(ctx, daBia.ID, em, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !marcar(agora) || marcar(agora.Add(59*time.Minute)) || !marcar(agora.Add(time.Hour)) {
		t.Error("ultimo_uso_em deveria gravar só 1× por hora")
	}
	if c, err := st.ObterChave(ctx, bia.ID, daBia.ID); err != nil || !c.UltimoUso.Equal(agora.Add(time.Hour)) {
		t.Errorf("ultimo uso = %v (%v)", c.UltimoUso, err)
	}

	// Desconectar devolve o hash e libera vaga no limite.
	hash, err := st.RemoverChave(ctx, ana.ID, criadas[0].ID)
	if err != nil || len(hash) != 64 {
		t.Fatalf("remover = %q (%v)", hash, err)
	}
	if _, err := st.RemoverChave(ctx, ana.ID, criadas[0].ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("remover de novo: %v", err)
	}
	if _, err := st.CriarChave(ctx, ana.ID, nova("Nova", domain.Validade1Ano), hashFalso("b", 99), "9999", agora); err != nil {
		t.Errorf("depois de desconectar deveria caber outra: %v", err)
	}

	// Trigger: remover o e-mail da allow list apaga as chaves da pessoa (e só
	// as dela), inclusive com o e-mail gravado em outra caixa.
	e, err := st.AdicionarEmailAutorizado(ctx, "CHAVES-ANA@exemplo.com", "dono@exemplo.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RemoverEmailAutorizado(ctx, e.ID); err != nil {
		t.Fatal(err)
	}
	if lista, err := st.ListarChaves(ctx, ana.ID); err != nil || len(lista) != 0 {
		t.Errorf("chaves da Ana depois de remover o e-mail: %d (%v)", len(lista), err)
	}
	if lista, err := st.ListarChaves(ctx, bia.ID); err != nil || len(lista) != 2 {
		t.Errorf("chaves da Bia não deveriam mudar: %d (%v)", len(lista), err)
	}
	// Readicionar o e-mail não traz as chaves de volta.
	if _, err := st.AdicionarEmailAutorizado(ctx, "chaves-ana@exemplo.com", "dono@exemplo.com"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.ChavePorHash(ctx, hashFalso("b", 99)); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("chave apagada voltou: %v", err)
	}

	// Cascata: apagar o usuário apaga as chaves.
	if _, err := sqlDB.ExecContext(ctx, "DELETE FROM usuarios WHERE id = ?", bia.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM tokens_api WHERE usuario_id = ?", bia.ID).Scan(&n); err != nil || n != 0 {
		t.Errorf("chaves da Bia depois de apagar o usuário: %d (%v)", n, err)
	}
}
