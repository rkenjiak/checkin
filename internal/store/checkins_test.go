package store_test

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"checkin/internal/domain"
	"checkin/internal/store"
	"checkin/internal/store/db"
)

func TestCheckins(t *testing.T) {
	db, st := abrirMemoria(t)
	testarCheckins(t, db, st)
	testarPlanoCheckinsDesde(t, db)
	testarSomarSubtrair(t, st)
	testarArquivadasComRegistro(t, st)
}

// capturaConsulta guarda o SQL e os argumentos que o código gerado pelo sqlc
// manda ao banco.
type capturaConsulta struct {
	*sql.DB
	query string
	args  []any
}

func (c *capturaConsulta) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	c.query, c.args = query, args
	return c.DB.QueryContext(ctx, query, args...)
}

// testarPlanoCheckinsDesde roda nos dois drivers: a leitura da Hoje não pode
// ordenar, porque o Turso cobra de novo cada linha que passa pela TEMP B-TREE
// (#101). O plano é o do SQL gerado, não o de uma cópia.
func testarPlanoCheckinsDesde(t *testing.T, sqlDB *sql.DB) {
	t.Helper()
	ctx := context.Background()
	captura := &capturaConsulta{DB: sqlDB}
	if _, err := db.New(captura).ListarCheckinsDesde(ctx, db.ListarCheckinsDesdeParams{UsuarioID: 1, Desde: domain.DataMinimaCheckin.String()}); err != nil {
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
		plano = append(plano, detalhe)
	}
	if err := linhas.Err(); err != nil {
		t.Fatal(err)
	}
	texto := strings.Join(plano, "\n")
	if !strings.Contains(texto, "SEARCH") && !strings.Contains(texto, "SCAN") {
		t.Fatalf("plano de ListarCheckinsDesde não reconhecido:\n%s", texto)
	}
	if strings.Contains(texto, "TEMP B-TREE") {
		t.Errorf("ListarCheckinsDesde não deveria ordenar (dobra as linhas lidas no Turso):\n%s", texto)
	}
}

// testarCheckins roda nos dois drivers (local e libSQL): o upsert
// INSERT … SELECT … ON CONFLICT, a guarda de dono/arquivada no próprio
// comando, a leitura da Hoje numa consulta e a guarda do tipo (RN-11).
func testarCheckins(t *testing.T, db *sql.DB, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	dia := func(d int) domain.Data { return domain.NovaData(2026, time.December, d) }
	u, err := st.SalvarUsuario(ctx, "checkins@exemplo.com", "Check")
	if err != nil {
		t.Fatal(err)
	}
	bia, err := st.SalvarUsuario(ctx, "bia-checkins@exemplo.com", "Bia")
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
	definir := func(id int64, d domain.Data, v domain.Centesimos) {
		t.Helper()
		got, err := st.DefinirCheckin(ctx, u.ID, id, d, v)
		if err != nil || got != v {
			t.Fatalf("definir %d em %s = %d (%v), quero %d", id, d, got, err, v)
		}
	}

	temCheckin := func(id int64, quero bool, quando string) {
		t.Helper()
		if tem, err := st.TemCheckin(ctx, id); err != nil || tem != quero {
			t.Errorf("TemCheckin %s = %v (%v), quero %v", quando, tem, err, quero)
		}
	}
	// Dica da Hoje (RF-07): uma linha com valor 0 não é check-in.
	temCheckin(u.ID, false, "sem nenhum registro")
	definir(ler.ID, dia(16), domain.ValorNaoFeito)
	temCheckin(u.ID, false, "só com valor 0")

	// Idempotente: marcar duas vezes deixa 100; desmarcar deixa 0 (a linha fica).
	definir(academia.ID, dia(16), domain.ValorFeito)
	temCheckin(u.ID, true, "depois do 1º check-in")
	temCheckin(bia.ID, false, "de outro usuário")
	definir(academia.ID, dia(16), domain.ValorFeito)
	definir(academia.ID, dia(14), domain.ValorFeito)
	definir(academia.ID, dia(10), domain.ValorFeito)
	definir(ler.ID, dia(15), domain.ValorFeito)
	definir(ler.ID, dia(15), domain.ValorNaoFeito)

	regs, err := st.ListarCheckinsDesde(ctx, u.ID, dia(14))
	if err != nil {
		t.Fatal(err)
	}
	quero := map[int64]domain.Registros{academia.ID: {dia(14): 100, dia(16): 100}}
	if !reflect.DeepEqual(regs, quero) {
		t.Errorf("registros desde 14/12 = %v, quero %v (valor 0 = sem registro; 10/12 fora da janela)", regs, quero)
	}

	// Outro usuário: não grava nem lê.
	if _, err := st.DefinirCheckin(ctx, bia.ID, academia.ID, dia(16), domain.ValorNaoFeito); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("check-in de outro usuário: %v", err)
	}
	if regs, err := st.ListarCheckinsDesde(ctx, bia.ID, dia(1)); err != nil || len(regs) != 0 {
		t.Errorf("registros de outro usuário: %v (%v)", regs, err)
	}
	if _, err := st.DefinirCheckin(ctx, u.ID, 999999, dia(16), domain.ValorFeito); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("atividade inexistente: %v", err)
	}

	// RN-11: com registro, trocar o tipo falha e nada muda (nem o nome).
	contagem := dados(t, domain.EntradaAtividade{Nome: "Academia nova", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "3"})
	if _, err := st.AtualizarAtividade(ctx, u.ID, academia.ID, contagem, dia(16)); !errors.Is(err, domain.ErrTipoComRegistros) {
		t.Fatalf("trocar o tipo com registros: %v", err)
	}
	if a, err := st.ObterAtividade(ctx, u.ID, academia.ID); err != nil || a.Nome != "Academia" || a.Tipo != domain.TipoSimNao {
		t.Errorf("alteração parcial: %+v (%v)", a, err)
	}
	if ev, ok := domain.ComoErrosValidacao(domain.ErrTipoComRegistros); !ok || ev["tipo"] == "" {
		t.Errorf("ErrTipoComRegistros deveria ir para o campo tipo: %v", ev)
	}
	// Mesmo tipo com registros: pode editar o resto.
	if a, err := st.AtualizarAtividade(ctx, u.ID, academia.ID, simNao(t, "Academia 2"), dia(16)); err != nil || a.Nome != "Academia 2" {
		t.Errorf("editar sem trocar o tipo: %+v (%v)", a, err)
	}
	// Só linhas com valor 0: o tipo pode mudar.
	contagem.Nome, contagem.NomeChave = "Ler mais", domain.ChaveNome("Ler mais")
	if a, err := st.AtualizarAtividade(ctx, u.ID, ler.ID, contagem, dia(16)); err != nil || a.Tipo != domain.TipoContagem {
		t.Errorf("trocar o tipo sem registros (só zeros): %+v (%v)", a, err)
	}

	// Página da atividade: todo o histórico de uma atividade, mesmo
	// arquivada; de outro usuário, nada.
	antes, err := st.ListarCheckinsDesde(ctx, u.ID, domain.DataMinimaCheckin)
	if err != nil || len(antes[academia.ID]) == 0 {
		t.Fatalf("registros da Academia: %v (%v)", antes, err)
	}
	if regs, err := st.ListarCheckinsAtividade(ctx, bia.ID, academia.ID); err != nil || len(regs) != 0 {
		t.Errorf("histórico de outro usuário: %v (%v)", regs, err)
	}

	// Arquivada: não aceita check-in (RN-08) e some da leitura da Hoje.
	if _, err := st.ArquivarAtividade(ctx, u.ID, academia.ID); err != nil {
		t.Fatal(err)
	}
	if regs, err := st.ListarCheckinsAtividade(ctx, u.ID, academia.ID); err != nil || !maps.Equal(regs, antes[academia.ID]) {
		t.Errorf("histórico da arquivada = %v (%v), quero %v", regs, err, antes[academia.ID])
	}
	if _, err := st.DefinirCheckin(ctx, u.ID, academia.ID, dia(16), domain.ValorNaoFeito); !errors.Is(err, domain.ErrAtividadeArquivada) {
		t.Errorf("check-in em arquivada: %v", err)
	}
	if regs, err := st.ListarCheckinsDesde(ctx, u.ID, dia(1)); err != nil || len(regs) != 0 {
		t.Errorf("registros de arquivada na Hoje: %v (%v)", regs, err)
	}
	temCheckin(u.ID, true, "com os registros só em arquivada")
	if _, err := st.DesarquivarAtividade(ctx, u.ID, academia.ID); err != nil {
		t.Fatal(err)
	}
	if regs, err := st.ListarCheckinsDesde(ctx, u.ID, dia(1)); err != nil || len(regs[academia.ID]) != 3 {
		t.Errorf("o histórico volta ao desarquivar: %v (%v)", regs, err)
	}

	// Excluir leva os registros junto (ON DELETE CASCADE).
	if err := st.ExcluirAtividade(ctx, u.ID, academia.ID); err != nil {
		t.Fatal(err)
	}
	// Conta direto na tabela: a leitura da Hoje faz JOIN e esconderia órfãos.
	var orfaos int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM checkins_dia WHERE atividade_id = ?", academia.ID).Scan(&orfaos); err != nil || orfaos != 0 {
		t.Errorf("registros depois de excluir: %d (%v)", orfaos, err)
	}
}

// testarSomarSubtrair roda nos dois drivers: somar acumula com teto
// 99.999.999 centésimos, subtrair tem piso 0 (dia sem linha continua 0), e as
// mesmas guardas de dono e "não arquivada" do DefinirCheckin (RF-08).
func testarSomarSubtrair(t *testing.T, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	dia := func(d int) domain.Data { return domain.NovaData(2026, time.December, d) }
	u, err := st.SalvarUsuario(ctx, "somar@exemplo.com", "Soma")
	if err != nil {
		t.Fatal(err)
	}
	bia, err := st.SalvarUsuario(ctx, "bia-somar@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	agua, err := st.CriarAtividade(ctx, u.ID, dados(t, domain.EntradaAtividade{
		Nome: "Água", Tipo: "QUANTIDADE", Unidade: "ml", ValoresRapidos: []string{"250"}, ModoMeta: "DIARIA", AlvoDia: "2000",
	}), dia(1))
	if err != nil {
		t.Fatal(err)
	}
	somar := func(d domain.Data, v, quero domain.Centesimos) {
		t.Helper()
		got, err := st.SomarCheckin(ctx, u.ID, agua.ID, d, v)
		if err != nil || got != quero {
			t.Fatalf("somar %d em %s = %d (%v), quero %d", v, d, got, err, quero)
		}
	}
	subtrair := func(d domain.Data, v, quero domain.Centesimos) {
		t.Helper()
		got, err := st.SubtrairCheckin(ctx, u.ID, agua.ID, d, v)
		if err != nil || got != quero {
			t.Fatalf("subtrair %d em %s = %d (%v), quero %d", v, d, got, err, quero)
		}
	}

	somar(dia(16), 250_00, 250_00) // 1º registro do dia: INSERT
	somar(dia(16), 1000_00, 1250_00)
	somar(dia(16), 5_20, 1255_20)
	subtrair(dia(16), 5_20, 1250_00)
	subtrair(dia(16), 2000_00, 0) // piso 0
	subtrair(dia(16), 1_00, 0)
	subtrair(dia(15), 1_00, 0) // dia sem linha: nada a subtrair, sem erro
	somar(dia(11), 5_00, 5_00)
	subtrair(dia(11), 1<<40, 0) // delta acima do CHECK: zera, sem violar a restrição

	// Teto: o total nunca passa de 99.999.999 centésimos (o CHECK do banco).
	somar(dia(14), domain.ValorMaximoDia-1_00, domain.ValorMaximoDia-1_00)
	somar(dia(14), 99_999_99, domain.ValorMaximoDia)
	somar(dia(14), 1, domain.ValorMaximoDia)
	subtrair(dia(14), 99_999_99, domain.ValorMaximoDia-99_999_99)

	// Contagem: teto inteiro (999.999), para o total nunca ficar fracionário.
	copos, err := st.CriarAtividade(ctx, u.ID, dados(t, domain.EntradaAtividade{
		Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "8",
	}), dia(1))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ v, quero domain.Centesimos }{{999_998_00, 999_998_00}, {5_00, 999_999_00}, {1_00, 999_999_00}} {
		if got, err := st.SomarCheckin(ctx, u.ID, copos.ID, dia(13), c.v); err != nil || got != c.quero {
			t.Fatalf("contagem: somar %d = %d (%v), quero %d", c.v, got, err, c.quero)
		}
	}
	if got, err := st.SomarCheckin(ctx, u.ID, copos.ID, dia(12), 999_999_99); err != nil || got != domain.TetoDia(domain.TipoContagem) {
		t.Fatalf("contagem: 1º registro acima do teto = %d (%v)", got, err)
	}

	regs, err := st.ListarCheckinsDesde(ctx, u.ID, dia(1))
	if err != nil {
		t.Fatal(err)
	}
	quero := domain.Registros{dia(14): domain.ValorMaximoDia - 99_999_99} // 16/12 voltou a 0 = sem registro
	if !reflect.DeepEqual(regs[agua.ID], quero) {
		t.Errorf("registros = %v, quero %v", regs[agua.ID], quero)
	}

	// Outro usuário e inexistente: 404, nada muda.
	if _, err := st.SomarCheckin(ctx, bia.ID, agua.ID, dia(16), 1_00); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("somar de outro usuário: %v", err)
	}
	if _, err := st.SubtrairCheckin(ctx, bia.ID, agua.ID, dia(14), 1_00); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("subtrair de outro usuário: %v", err)
	}
	if _, err := st.SubtrairCheckin(ctx, u.ID, 999999, dia(14), 1_00); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("subtrair de inexistente: %v", err)
	}

	// Arquivada: não soma nem subtrai (RN-08), com ou sem linha no dia.
	if _, err := st.ArquivarAtividade(ctx, u.ID, agua.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SomarCheckin(ctx, u.ID, agua.ID, dia(16), 1_00); !errors.Is(err, domain.ErrAtividadeArquivada) {
		t.Errorf("somar em arquivada: %v", err)
	}
	for _, d := range []domain.Data{dia(14), dia(13)} {
		if _, err := st.SubtrairCheckin(ctx, u.ID, agua.ID, d, 1_00); !errors.Is(err, domain.ErrAtividadeArquivada) {
			t.Errorf("subtrair em arquivada (%s): %v", d, err)
		}
	}
	if _, err := st.DesarquivarAtividade(ctx, u.ID, agua.ID); err != nil {
		t.Fatal(err)
	}
	if regs, err := st.ListarCheckinsDesde(ctx, u.ID, dia(1)); err != nil || !reflect.DeepEqual(regs[agua.ID], quero) {
		t.Errorf("arquivada mudou os registros: %v (%v)", regs[agua.ID], err)
	}
}

// testarArquivadasComRegistro roda nos dois drivers: as arquivadas com
// registro no período, já com as metas anteriores e todo o histórico de
// registros, numa consulta (docs/MCP.md §5.3); nada de ativas, de arquivadas
// sem registro no período, de valor 0 nem de outro usuário.
func testarArquivadasComRegistro(t *testing.T, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	dia := func(d int) domain.Data { return domain.NovaData(2026, time.December, d) }
	u, err := st.SalvarUsuario(ctx, "arquivadas-registro@exemplo.com", "Arq")
	if err != nil {
		t.Fatal(err)
	}
	bia, err := st.SalvarUsuario(ctx, "bia-arquivadas-registro@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	criar := func(uid int64, d domain.DadosAtividade, registros map[int]domain.Centesimos) domain.Atividade {
		t.Helper()
		a, err := st.CriarAtividade(ctx, uid, d, dia(1))
		if err != nil {
			t.Fatal(err)
		}
		for n, v := range registros {
			if _, err := st.DefinirCheckin(ctx, uid, a.ID, dia(n), v); err != nil {
				t.Fatal(err)
			}
		}
		return a
	}
	arquivar := func(uid, id int64) {
		t.Helper()
		if _, err := st.ArquivarAtividade(ctx, uid, id); err != nil {
			t.Fatal(err)
		}
	}

	copos := criar(u.ID, dados(t, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "5"}),
		map[int]domain.Centesimos{3: 2_00, 10: 6_00})
	// Meta nova em 08/12: a versão anterior vem na mesma linha.
	if _, err := st.AtualizarAtividade(ctx, u.ID, copos.ID,
		dados(t, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "8"}), dia(8)); err != nil {
		t.Fatal(err)
	}
	arquivar(u.ID, copos.ID)
	antiga := criar(u.ID, simNao(t, "Antiga"), map[int]domain.Centesimos{1: domain.ValorFeito})
	arquivar(u.ID, antiga.ID)
	zerada := criar(u.ID, simNao(t, "Zerada"), map[int]domain.Centesimos{7: 0})
	arquivar(u.ID, zerada.ID)
	criar(u.ID, simNao(t, "Ativa"), map[int]domain.Centesimos{7: domain.ValorFeito})
	daBia := criar(bia.ID, simNao(t, "Da Bia"), map[int]domain.Centesimos{7: domain.ValorFeito})
	arquivar(bia.ID, daBia.ID)

	atividades, anteriores, registros, err := st.ListarArquivadasComRegistro(ctx, u.ID, dia(5), dia(10))
	if err != nil {
		t.Fatal(err)
	}
	if len(atividades) != 1 || atividades[0].ID != copos.ID || !atividades[0].Arquivada() {
		t.Fatalf("arquivadas com registro em 05–10/12 = %+v, quero só Copos", atividades)
	}
	if quero := (domain.Registros{dia(3): 2_00, dia(10): 6_00}); !maps.Equal(registros[copos.ID], quero) {
		t.Errorf("registros de Copos = %v, quero %v (o histórico inteiro)", registros[copos.ID], quero)
	}
	if v := anteriores[copos.ID]; len(v) != 1 || v[0].AlvoDia != 5_00 || v[0].Ate != dia(8) {
		t.Errorf("metas anteriores de Copos = %+v", v)
	}
	// Limites inclusivos; fora do período, nada.
	if as, _, _, err := st.ListarArquivadasComRegistro(ctx, u.ID, dia(1), dia(1)); err != nil || len(as) != 1 || as[0].ID != antiga.ID {
		t.Errorf("em 01/12 = %+v (%v), quero só Antiga", as, err)
	}
	if as, _, _, err := st.ListarArquivadasComRegistro(ctx, u.ID, dia(11), dia(31)); err != nil || len(as) != 0 {
		t.Errorf("em 11–31/12 = %+v (%v), quero nenhuma", as, err)
	}
}
