package store_test

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"checkin/internal/domain"
	"checkin/internal/store"
)

func TestCheckins(t *testing.T) {
	db, st := abrirMemoria(t)
	testarCheckins(t, db, st)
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

	// Idempotente: marcar duas vezes deixa 100; desmarcar deixa 0 (a linha fica).
	definir(academia.ID, dia(16), domain.ValorFeito)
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

	// Arquivada: não aceita check-in (RN-08) e some da leitura da Hoje.
	if _, err := st.ArquivarAtividade(ctx, u.ID, academia.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DefinirCheckin(ctx, u.ID, academia.ID, dia(16), domain.ValorNaoFeito); !errors.Is(err, domain.ErrAtividadeArquivada) {
		t.Errorf("check-in em arquivada: %v", err)
	}
	if regs, err := st.ListarCheckinsDesde(ctx, u.ID, dia(1)); err != nil || len(regs) != 0 {
		t.Errorf("registros de arquivada na Hoje: %v (%v)", regs, err)
	}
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
