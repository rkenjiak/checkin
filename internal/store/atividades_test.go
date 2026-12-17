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
	// Arquivadas continuam contando para o limite (RF-06).
	lista, err := st.ListarAtividades(ctx, ana.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range lista[:10] {
		if _, err := st.ArquivarAtividade(ctx, ana.ID, a.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := criar(ana, domain.MaxAtividadesPorUsuario); !errors.Is(err, domain.ErrLimiteAtividades) {
		t.Fatalf("com arquivadas: esperava ErrLimiteAtividades, veio %v", err)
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
	corrida, err := st.AtualizarAtividade(ctx, u.ID, academia.ID, fixos, hoje)
	if err != nil {
		t.Fatal(err)
	}
	if corrida.Nome != "Corrida" || corrida.Tipo != domain.TipoContagem || corrida.VezesSemana != 0 ||
		corrida.DiasSemana != 0b0010101 || corrida.AlvoDia != 1000 || corrida.MetaDesde != hoje {
		t.Errorf("corrida = %+v", corrida)
	}
	if _, err := st.AtualizarAtividade(ctx, u.ID, academia.ID, simNao(t, "AGUA"), hoje); !errors.Is(err, domain.ErrNomeDuplicado) {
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

	testarArquivar(t, st, u, corrida)

	if err := st.ExcluirAtividade(ctx, u.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.ExcluirAtividade(ctx, u.ID, a.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Fatalf("excluir de novo: esperava ErrNaoEncontrado, veio %v", err)
	}
}

// testarArquivar: arquivar/desarquivar, Arquivadas e as regras de nome que
// contam arquivadas (RF-06). corrida é uma atividade ativa de u.
func testarArquivar(t *testing.T, st *store.Store, u domain.Usuario, corrida domain.Atividade) {
	t.Helper()
	ctx := context.Background()
	bia, err := st.SalvarUsuario(ctx, "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	contar := func() int {
		t.Helper()
		n, err := st.ContarArquivadas(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := contar(); n != 0 {
		t.Fatalf("arquivadas antes = %d", n)
	}
	// Relógio controlado: 02/12 01:30 UTC ainda é 01/12 em São Paulo.
	instante := time.Date(2026, 12, 2, 1, 30, 0, 0, time.UTC)
	st.ComRelogio(func() time.Time { return instante })

	// Outro usuário não arquiva nem desarquiva.
	if _, err := st.ArquivarAtividade(ctx, bia.ID, corrida.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("arquivar de outro usuário: esperava ErrNaoEncontrado, veio %v", err)
	}
	if _, err := st.ArquivarAtividade(ctx, u.ID, 999999); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("arquivar inexistente: esperava ErrNaoEncontrado, veio %v", err)
	}

	if _, err := st.ArquivarAtividade(ctx, u.ID, corrida.ID); err != nil {
		t.Fatal(err)
	}
	arquivada, err := st.ObterAtividade(ctx, u.ID, corrida.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !arquivada.ArquivadaEm.Equal(instante) || domain.FormatarDataBR(arquivada.ArquivadaEm) != "01/12/2026" {
		t.Errorf("arquivada_em = %v", arquivada.ArquivadaEm)
	}
	// Idempotente: arquivar de novo (dias depois) mantém a data.
	instante = instante.AddDate(0, 0, 3)
	if _, err := st.ArquivarAtividade(ctx, u.ID, corrida.ID); err != nil {
		t.Fatal(err)
	}
	if deNovo, _ := st.ObterAtividade(ctx, u.ID, corrida.ID); !deNovo.ArquivadaEm.Equal(arquivada.ArquivadaEm) {
		t.Errorf("arquivar de novo mudou a data: %v ≠ %v", deNovo.ArquivadaEm, arquivada.ArquivadaEm)
	}

	// Sai da lista principal e entra em Arquivadas.
	lista, err := st.ListarAtividades(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(lista, func(a domain.Atividade) bool { return a.ID == corrida.ID }) {
		t.Errorf("lista com arquivada: %+v", lista)
	}
	arquivadas, err := st.ListarArquivadas(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(arquivadas) != 1 || arquivadas[0].ID != corrida.ID || contar() != 1 {
		t.Errorf("arquivadas = %+v (contagem %d)", arquivadas, contar())
	}
	if deBia, err := st.ListarArquivadas(ctx, bia.ID); err != nil || len(deBia) != 0 {
		t.Errorf("arquivadas da Bia = %+v (%v)", deBia, err)
	}

	// Arquivadas em ordem alfabética sem diferenciar acento nem caixa
	// (nome_chave): pela ordem dos bytes, "Ásana" viria por último.
	var extras []domain.Atividade
	for _, nome := range []string{"bicicleta", "Ásana"} {
		x, err := st.CriarAtividade(ctx, u.ID, simNao(t, nome), hoje)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.ArquivarAtividade(ctx, u.ID, x.ID); err != nil {
			t.Fatal(err)
		}
		extras = append(extras, x)
	}
	if arquivadas, err = st.ListarArquivadas(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	var nomes []string
	for _, a := range arquivadas {
		nomes = append(nomes, a.Nome)
	}
	if want := []string{"Ásana", "bicicleta", "Corrida"}; !slices.Equal(nomes, want) || contar() != 3 {
		t.Errorf("arquivadas = %v (contagem %d), quero %v", nomes, contar(), want)
	}
	for _, x := range extras {
		if err := st.ExcluirAtividade(ctx, u.ID, x.ID); err != nil {
			t.Fatal(err)
		}
	}

	// Somente leitura: atualizar uma arquivada é recusado.
	if _, err := st.AtualizarAtividade(ctx, u.ID, corrida.ID, simNao(t, "Outro nome"), hoje); !errors.Is(err, domain.ErrAtividadeArquivada) {
		t.Errorf("atualizar arquivada: esperava ErrAtividadeArquivada, veio %v", err)
	}
	if _, err := st.AtualizarAtividade(ctx, bia.ID, corrida.ID, simNao(t, "Outro nome"), hoje); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("atualizar de outro usuário: esperava ErrNaoEncontrado, veio %v", err)
	}

	// O nome de uma arquivada continua ocupado: criar ou renomear para ele diz
	// que ela está arquivada.
	if _, err := st.CriarAtividade(ctx, u.ID, simNao(t, "CORRIDA"), hoje); !errors.Is(err, domain.ErrNomeArquivado) {
		t.Errorf("criar com nome de arquivada: esperava ErrNomeArquivado, veio %v", err)
	}
	cha, err := st.CriarAtividade(ctx, u.ID, simNao(t, "Chá"), hoje)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AtualizarAtividade(ctx, u.ID, cha.ID, simNao(t, "corrida"), hoje); !errors.Is(err, domain.ErrNomeArquivado) {
		t.Errorf("renomear para nome de arquivada: esperava ErrNomeArquivado, veio %v", err)
	}
	if err := st.ExcluirAtividade(ctx, u.ID, cha.ID); err != nil {
		t.Fatal(err)
	}
	// Na Bia o nome está livre.
	if _, err := st.CriarAtividade(ctx, bia.ID, simNao(t, "Corrida"), hoje); err != nil {
		t.Errorf("Bia criar Corrida: %v", err)
	}

	// Desarquivar devolve à lista; idempotente; de outro usuário é 404.
	if _, err := st.DesarquivarAtividade(ctx, bia.ID, corrida.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Errorf("desarquivar de outro usuário: esperava ErrNaoEncontrado, veio %v", err)
	}
	for range 2 {
		if _, err := st.DesarquivarAtividade(ctx, u.ID, corrida.ID); err != nil {
			t.Fatal(err)
		}
	}
	if volta, _ := st.ObterAtividade(ctx, u.ID, corrida.ID); volta.Arquivada() || contar() != 0 {
		t.Errorf("desarquivada = %+v (contagem %d)", volta, contar())
	}
	if lista, err = st.ListarAtividades(ctx, u.ID); err != nil || !slices.ContainsFunc(lista, func(a domain.Atividade) bool { return a.ID == corrida.ID }) {
		t.Errorf("desarquivada fora da lista: %+v (%v)", lista, err)
	}
}

func TestAtividades(t *testing.T) {
	sqlDB, st := abrirMemoria(t)
	testarAtividades(t, sqlDB, st)
}

func TestVersionamentoMeta(t *testing.T) {
	_, st := abrirMemoria(t)
	testarVersionamentoMeta(t, st)
}

// testarVersionamentoMeta roda nos dois drivers (local e libSQL): o UPDATE com
// CASE e o trigger guarda_meta_anterior (RN-13, RN-18, E6).
func testarVersionamentoMeta(t *testing.T, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	u, err := st.SalvarUsuario(ctx, "versoes@exemplo.com", "Versões")
	if err != nil {
		t.Fatal(err)
	}
	dia := func(d int) domain.Data { return domain.NovaData(2026, time.December, d) }
	contagem := func(nome, alvo string, valores ...string) domain.DadosAtividade {
		return dados(t, domain.EntradaAtividade{
			Nome: nome, Tipo: "CONTAGEM", Unidade: "copos", ValoresRapidos: valores, ModoMeta: "DIARIA", AlvoDia: alvo,
		})
	}
	atualizar := func(id int64, d domain.DadosAtividade, hoje domain.Data) domain.Atividade {
		t.Helper()
		a, err := st.AtualizarAtividade(ctx, u.ID, id, d, hoje)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	versoes := func(id int64) []domain.VersaoMeta {
		t.Helper()
		v, err := st.ListarMetasAnteriores(ctx, u.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	seis := domain.Meta{Modo: domain.MetaDiaria, AlvoDia: 600}

	// E6: alvo 6 desde 01/12.
	agua, err := st.CriarAtividade(ctx, u.ID, contagem("Água", "6", "1"), dia(1))
	if err != nil {
		t.Fatal(err)
	}

	// Mudar só nome, descrição, unidade e valores rápidos não versiona.
	outra := contagem("Beber água", "6", "2", "3")
	outra.Descricao, outra.Unidade = "copo grande", "copinhos"
	a := atualizar(agua.ID, outra, dia(10))
	if a.MetaDesde != dia(1) || !a.SequenciaDesde.Zero() || len(versoes(agua.ID)) != 0 {
		t.Fatalf("sem mudança de meta: meta_desde %s, sequencia_desde %q, versões %v", a.MetaDesde, a.SequenciaDesde, versoes(agua.ID))
	}

	// Em 14/12 muda para 8: meta_desde = 14/12 e uma versão (01/12 → 14/12, 6).
	a = atualizar(agua.ID, contagem("Beber água", "8"), dia(14))
	quero := []domain.VersaoMeta{{Meta: seis, Desde: dia(1), Ate: dia(14)}}
	if a.MetaDesde != dia(14) || a.AlvoDia != 800 || !reflect.DeepEqual(versoes(agua.ID), quero) {
		t.Fatalf("depois de 6 → 8: meta_desde %s, alvo %d, versões %+v", a.MetaDesde, a.AlvoDia, versoes(agua.ID))
	}
	// Trocar só o alvo não recomeça a sequência (RN-18).
	if !a.SequenciaDesde.Zero() {
		t.Errorf("trocar só o alvo não deveria mexer em sequencia_desde: %s", a.SequenciaDesde)
	}

	// No mesmo dia, 8 → 7: só sobrescreve; o histórico guarda UMA versão (E6).
	a = atualizar(agua.ID, contagem("Beber água", "7"), dia(14))
	if a.MetaDesde != dia(14) || a.AlvoDia != 700 || !reflect.DeepEqual(versoes(agua.ID), quero) {
		t.Fatalf("depois de 8 → 7 no mesmo dia: meta_desde %s, alvo %d, versões %+v", a.MetaDesde, a.AlvoDia, versoes(agua.ID))
	}
	if got := domain.MetaVigente(a.Meta(), a.MetaDesde, versoes(agua.ID), dia(13)); got != seis {
		t.Errorf("meta vigente em 13/12 = %+v, quero 6", got)
	}

	// Em 16/12 troca o modo (Diária → X por semana): nova versão e a sequência recomeça.
	semanal := dados(t, domain.EntradaAtividade{
		Nome: "Beber água", Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "SEMANAL", AlvoDia: "7", VezesSemana: "5",
	})
	a = atualizar(agua.ID, semanal, dia(16))
	quero = append(quero, domain.VersaoMeta{Meta: domain.Meta{Modo: domain.MetaDiaria, AlvoDia: 700}, Desde: dia(14), Ate: dia(16)})
	if a.MetaDesde != dia(16) || a.SequenciaDesde != dia(16) || !reflect.DeepEqual(versoes(agua.ID), quero) {
		t.Fatalf("troca de modo: meta_desde %s, sequencia_desde %s, versões %+v", a.MetaDesde, a.SequenciaDesde, versoes(agua.ID))
	}

	// Em 20/12 muda só o X: versiona, mas a sequência continua desde 16/12.
	semanal.VezesSemana = 3
	a = atualizar(agua.ID, semanal, dia(20))
	if a.MetaDesde != dia(20) || a.SequenciaDesde != dia(16) || len(versoes(agua.ID)) != 3 {
		t.Fatalf("troca de X: meta_desde %s, sequencia_desde %s, versões %+v", a.MetaDesde, a.SequenciaDesde, versoes(agua.ID))
	}
	if v := versoes(agua.ID)[2]; v.Modo != domain.MetaSemanal || v.VezesSemana != 5 || v.Desde != dia(16) || v.Ate != dia(20) {
		t.Errorf("3ª versão = %+v", v)
	}

	// Dias fixos: trocar os dias versiona (NULL × valor também conta, por IS NOT).
	fixos := func(dias ...string) domain.DadosAtividade {
		return dados(t, domain.EntradaAtividade{
			Nome: "Beber água", Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "DIAS_FIXOS", AlvoDia: "7", DiasSemana: dias,
		})
	}
	a = atualizar(agua.ID, fixos("0", "2"), dia(21))
	a = atualizar(agua.ID, fixos("0", "2", "4"), dia(22))
	if a.MetaDesde != dia(22) || a.SequenciaDesde != dia(21) || len(versoes(agua.ID)) != 5 {
		t.Fatalf("dias fixos: meta_desde %s, sequencia_desde %s, versões %+v", a.MetaDesde, a.SequenciaDesde, versoes(agua.ID))
	}
	if v := versoes(agua.ID)[4]; v.DiasSemana != 0b101 || v.Desde != dia(21) || v.Ate != dia(22) {
		t.Errorf("5ª versão = %+v", v)
	}

	// Para Sem meta (alvo, X e dias NULL): versiona; a meta anterior (dias fixos) fica guardada.
	semMeta := dados(t, domain.EntradaAtividade{Nome: "Beber água", Tipo: "CONTAGEM", Unidade: "copos", ModoMeta: "SEM_META"})
	a = atualizar(agua.ID, semMeta, dia(23))
	if a.ModoMeta != domain.MetaSemMeta || a.AlvoDia != 0 || a.MetaDesde != dia(23) || a.SequenciaDesde != dia(23) || len(versoes(agua.ID)) != 6 {
		t.Fatalf("sem meta: %+v, versões %+v", a, versoes(agua.ID))
	}
	if v := versoes(agua.ID)[5]; v.Modo != domain.MetaDiasFixos || v.DiasSemana != 0b10101 || v.Desde != dia(22) || v.Ate != dia(23) {
		t.Errorf("6ª versão = %+v", v)
	}
	// Em Sem meta, mudar só o nome não versiona (NULL IS NOT NULL é falso).
	semMeta.Nome, semMeta.NomeChave = "Água do dia", domain.ChaveNome("Água do dia")
	a = atualizar(agua.ID, semMeta, dia(24))
	if a.Nome != "Água do dia" || a.MetaDesde != dia(23) || a.SequenciaDesde != dia(23) || len(versoes(agua.ID)) != 6 {
		t.Fatalf("sem meta, só o nome: %+v, versões %+v", a, versoes(agua.ID))
	}

	// As mesmas versões chegam pela leitura da Hoje e do check-in com htmx:
	// as ativas com as versões de cada uma numa coluna JSON (NULL nas
	// colunas que não valem no modo), só as que já mudaram de meta no mapa.
	todas := versoes(agua.ID)
	quantidade := func(alvo string) domain.DadosAtividade {
		return dados(t, domain.EntradaAtividade{Nome: "Corrida", Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "DIARIA", AlvoDia: alvo})
	}
	corrida, err := st.CriarAtividade(ctx, u.ID, quantidade("5,25"), dia(1))
	if err != nil {
		t.Fatal(err)
	}
	atualizar(corrida.ID, quantidade("6"), dia(10))
	atualizar(corrida.ID, quantidade("7,5"), dia(15))
	querCorrida := []domain.VersaoMeta{
		{Meta: domain.Meta{Modo: domain.MetaDiaria, AlvoDia: 525}, Desde: dia(1), Ate: dia(10)},
		{Meta: domain.Meta{Modo: domain.MetaDiaria, AlvoDia: 600}, Desde: dia(10), Ate: dia(15)},
	}
	nova, err := st.CriarAtividade(ctx, u.ID, contagem("Sem versões", "2"), dia(24))
	if err != nil {
		t.Fatal(err)
	}
	comMetas := func(usuarioID int64) ([]domain.Atividade, map[int64][]domain.VersaoMeta) {
		t.Helper()
		atividades, anteriores, err := st.ListarAtividadesComMetas(ctx, usuarioID)
		if err != nil {
			t.Fatal(err)
		}
		lista, err := st.ListarAtividades(ctx, usuarioID)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(atividades, lista) {
			t.Errorf("atividades com metas = %+v, quero as de ListarAtividades %+v", atividades, lista)
		}
		return atividades, anteriores
	}
	atividades, anteriores := comMetas(u.ID)
	if len(atividades) != 3 || !reflect.DeepEqual(anteriores, map[int64][]domain.VersaoMeta{agua.ID: todas, corrida.ID: querCorrida}) {
		t.Errorf("ativas com metas: %d atividades, versões %+v; quero 3 e as de %d e %d", len(atividades), anteriores, agua.ID, corrida.ID)
	}
	if _, tem := anteriores[nova.ID]; tem {
		t.Errorf("atividade sem versões no mapa: %+v", anteriores[nova.ID])
	}
	// Arquivada fica fora da Hoje: as versões dela também.
	if _, err := st.ArquivarAtividade(ctx, u.ID, corrida.ID); err != nil {
		t.Fatal(err)
	}
	if atividades, anteriores = comMetas(u.ID); len(atividades) != 2 || !reflect.DeepEqual(anteriores, map[int64][]domain.VersaoMeta{agua.ID: todas}) {
		t.Errorf("com a corrida arquivada: %d atividades, versões %+v", len(atividades), anteriores)
	}

	// As versões são do dono: outro usuário não vê nada.
	bia, err := st.SalvarUsuario(ctx, "bia-versoes@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := st.ListarMetasAnteriores(ctx, bia.ID, agua.ID); err != nil || len(v) != 0 {
		t.Errorf("versões de outro usuário: %v (%v)", v, err)
	}
	if atividades, anteriores = comMetas(bia.ID); len(atividades) != 0 || len(anteriores) != 0 {
		t.Errorf("ativas com metas de outro usuário: %+v, %+v", atividades, anteriores)
	}

	// Excluir a atividade leva as versões junto (ON DELETE CASCADE).
	if err := st.ExcluirAtividade(ctx, u.ID, agua.ID); err != nil {
		t.Fatal(err)
	}
	if v := versoes(agua.ID); len(v) != 0 {
		t.Errorf("versões depois de excluir: %+v", v)
	}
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
	// Desce até a migração inicial (desfaz as da 0.2.0 e 0.3.0, inclusive metas_anteriores e checkins_dia).
	if _, err := provider.DownTo(ctx, 20261215120000); err != nil {
		t.Fatal(err)
	}
	want := []string{"id", "usuario_id", "nome", "descricao", "frequencia", "meta", "criado_em", "atualizado_em"}
	if c := colunas(); !slices.Equal(c, want) {
		t.Fatalf("colunas depois do down = %v, quero %v", c, want)
	}
	var sobras int
	if err := sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name IN ('metas_anteriores', 'guarda_meta_anterior', 'checkins_dia')").Scan(&sobras); err != nil || sobras != 0 {
		t.Fatalf("metas_anteriores/trigger/checkins_dia depois do down: %d (%v)", sobras, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
}
