package app_test

import (
	"errors"
	"slices"
	"testing"

	"checkin/internal/app"
	"checkin/internal/domain"
)

func TestDefinirTotalDia_SequenciaRecuperada(t *testing.T) {
	c := novoCenario(t)
	agua := c.simNao("Água")
	c.definir(agua, domain.ValorFeito, dia12, dia13, dia15) // falta o 14: sequência 1

	var res app.ResultadoCorrecao
	var err error
	n := c.contar(func() { res, err = c.svc.DefinirTotalDia(c.ctx, c.u.ID, agua, dia14, domain.ValorFeito, dia15) })
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("%d consultas (quero 3: metas, registros e a gravação)", n)
	}
	if res.TotalAnterior != 0 || res.TotalNovo != domain.ValorFeito || res.Registros[dia14] != domain.ValorFeito {
		t.Errorf("totais: anterior %s, novo %s", res.TotalAnterior, res.TotalNovo)
	}
	if res.SequenciaAntes.Atual != 1 || res.Historico.Hoje.Sequencia.Atual != 4 || !res.Recuperada {
		t.Errorf("sequência %d → %d, recuperada=%v", res.SequenciaAntes.Atual, res.Historico.Hoje.Sequencia.Atual, res.Recuperada)
	}
	if res.Historico.Calendario.Mes != domain.InicioMes(dia14) {
		t.Errorf("calendário de %s, quero o mês do dia", res.Historico.Calendario.Mes)
	}
	quero := eventos(app.EventoMetaDiaFechada, app.EventoNovoRecorde, app.EventoSequenciaRecuperada)
	if !slices.Equal(res.Eventos, quero) {
		t.Errorf("eventos = %v, quero %v", res.Eventos, quero)
	}

	// Zerar de novo: nada recuperado, total anterior lido.
	res, err = c.svc.DefinirTotalDia(c.ctx, c.u.ID, agua, dia14, domain.ValorNaoFeito, dia15)
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalAnterior != domain.ValorFeito || res.TotalNovo != 0 || res.Recuperada || len(res.Eventos) != 0 {
		t.Errorf("zerar: %+v", res)
	}
}

func TestDefinirTotalDia_Contagem(t *testing.T) {
	c := novoCenario(t)
	copos := c.criar(domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "5"})
	c.definir(copos, 2_00, dia14)
	res, err := c.svc.DefinirTotalDia(c.ctx, c.u.ID, copos, dia14, 7_00, dia15)
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalAnterior != 2_00 || res.TotalNovo != 7_00 || !res.Card.Feito || res.CardAntes.Feito {
		t.Errorf("res: %+v", res)
	}
	for _, cs := range []struct {
		nome  string
		a     domain.Atividade
		dia   domain.Data
		total domain.Centesimos
		quer  error
	}{
		{"fracionário na contagem", copos, dia14, 1_50, domain.ErrCheckinAcao},
		{"negativo", copos, dia14, -1_00, domain.ErrCheckinAcao},
		{"acima do teto", copos, dia14, domain.TetoDia(domain.TipoContagem) + 1_00, domain.ErrCheckinAcao},
		{"futuro", copos, dia15.SomarDias(1), 1_00, domain.ErrCheckinFuturo},
	} {
		if _, err := c.svc.DefinirTotalDia(c.ctx, c.u.ID, cs.a, cs.dia, cs.total, dia15); !errors.Is(err, cs.quer) {
			t.Errorf("%s: erro %v, quero %v", cs.nome, err, cs.quer)
		}
	}
	arq, err := c.store.ArquivarAtividade(c.ctx, c.u.ID, copos.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.svc.DefinirTotalDia(c.ctx, c.u.ID, arq, dia14, 1_00, dia15); !errors.Is(err, domain.ErrCheckinArquivada) {
		t.Errorf("arquivada: %v", err)
	}
}

func TestHistoricoPeriodo(t *testing.T) {
	c := novoCenario(t)
	agua := c.simNao("Água")
	copos := c.criar(domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "5"})
	livro := c.criar(domain.EntradaAtividade{Nome: "Livro", Tipo: "SIM_NAO", ModoMeta: "SEM_META"})
	c.definir(agua, domain.ValorFeito, dia12, dia14, dia15)
	c.definir(copos, 2_00, dia13)
	c.definir(livro, domain.ValorFeito, dia13)

	inicio := dia15.SomarDias(-6)
	var p app.Periodo
	var err error
	n := c.contar(func() { p, err = c.svc.HistoricoPeriodo(c.ctx, c.u.ID, inicio, dia15, nil, dia15) })
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("todas: %d consultas (quero 3, sem N+1)", n)
	}
	if len(p.Atividades) != 3 || p.Inicio != inicio || p.Fim != dia15 {
		t.Fatalf("período: %+v", p)
	}
	a := p.Atividades[0] // Água (ordem alfabética)
	if a.Atividade.ID != agua.ID || len(a.Dias) != 7 || a.Cumpridos != 3 || a.Sequencia.Atual != 2 {
		t.Errorf("água: dias=%d cumpridos=%d sequência=%d", len(a.Dias), a.Cumpridos, a.Sequencia.Atual)
	}
	estados := map[domain.Data]domain.EstadoDia{}
	for _, d := range a.Dias {
		estados[d.Data] = d.Estado
	}
	if estados[dia12] != domain.DiaFeito || estados[dia13] != domain.DiaNaoCumprido || estados[dia15.SomarDias(-6)] != domain.DiaNeutro {
		t.Errorf("estados da água: %v", estados)
	}
	if cp := p.Atividades[1]; cp.Dias[4].Data != dia13 || cp.Dias[4].Estado != domain.DiaParcial || cp.Dias[4].Valor != 2_00 {
		t.Errorf("copos em 13/12: %+v", cp.Dias[4])
	}
	if lv := p.Atividades[2]; lv.Sequencia.TemSequencia || lv.Cumpridos != 1 {
		t.Errorf("livro (sem meta): %+v", lv.Sequencia)
	}

	// Uma atividade, mesmo arquivada: três consultas.
	if _, err := c.store.ArquivarAtividade(c.ctx, c.u.ID, copos.ID); err != nil {
		t.Fatal(err)
	}
	n = c.contar(func() { p, err = c.svc.HistoricoPeriodo(c.ctx, c.u.ID, dia13, dia13, &copos.ID, dia15) })
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 || len(p.Atividades) != 1 || len(p.Atividades[0].Dias) != 1 || p.Atividades[0].Dias[0].Valor != 2_00 {
		t.Errorf("uma arquivada: consultas=%d período=%+v", n, p)
	}

	// Sem atividade_id, as arquivadas com registro no período entram depois
	// das ativas (docs/MCP.md §5.3); as sem registro nele, não. Continua em
	// três consultas, com qualquer número de arquivadas.
	yoga := c.simNao("Yoga")
	c.definir(yoga, domain.ValorFeito, dia15.SomarDias(-20))
	if _, err := c.store.ArquivarAtividade(c.ctx, c.u.ID, yoga.ID); err != nil {
		t.Fatal(err)
	}
	n = c.contar(func() { p, err = c.svc.HistoricoPeriodo(c.ctx, c.u.ID, inicio, dia15, nil, dia15) })
	if err != nil {
		t.Fatal(err)
	}
	var nomes []string
	for _, h := range p.Atividades {
		nomes = append(nomes, h.Atividade.Nome)
	}
	if quero := []string{"Água", "Livro", "Copos"}; n != 3 || !slices.Equal(nomes, quero) {
		t.Errorf("com arquivadas: consultas=%d atividades=%v, quero 3 e %v", n, nomes, quero)
	}
	if cp := p.Atividades[2]; !cp.Atividade.Arquivada() || cp.Dias[4].Valor != 2_00 || cp.Cumpridos != 0 {
		t.Errorf("copos arquivada: %+v", cp)
	}
	// O período de 20 dias atrás pega a Yoga (e o histórico inteiro dela).
	p, err = c.svc.HistoricoPeriodo(c.ctx, c.u.ID, dia15.SomarDias(-20), dia15.SomarDias(-20), nil, dia15)
	if err != nil {
		t.Fatal(err)
	}
	if last := p.Atividades[len(p.Atividades)-1]; last.Atividade.ID != yoga.ID || last.Cumpridos != 1 || last.Sequencia.Recorde != 1 {
		t.Errorf("yoga arquivada: %+v", last)
	}

	// Limites: 31 dias inclusive.
	if _, err := c.svc.HistoricoPeriodo(c.ctx, c.u.ID, dia15.SomarDias(-30), dia15, nil, dia15); err != nil {
		t.Errorf("31 dias: %v", err)
	}
	for _, cs := range []struct {
		nome        string
		inicio, fim domain.Data
		atividadeID *int64
		quer        error
	}{
		{"32 dias", dia15.SomarDias(-31), dia15, nil, app.ErrIntervaloInvalido},
		{"início depois do fim", dia15, dia14, nil, app.ErrIntervaloInvalido},
		{"fim no futuro", dia14, dia15.SomarDias(1), nil, domain.ErrCheckinFuturo},
		{"antes de 2000", domain.NovaData(1999, 12, 31), domain.NovaData(2000, 1, 2), nil, domain.ErrCheckinDataAntiga},
		{"outro usuário", dia14, dia15, id(9999), domain.ErrNaoEncontrado},
		{"id 0", dia14, dia15, id(0), domain.ErrNaoEncontrado},
		{"id negativo", dia14, dia15, id(-1), domain.ErrNaoEncontrado},
	} {
		if _, err := c.svc.HistoricoPeriodo(c.ctx, c.u.ID, cs.inicio, cs.fim, cs.atividadeID, dia15); !errors.Is(err, cs.quer) {
			t.Errorf("%s: erro %v, quero %v", cs.nome, err, cs.quer)
		}
	}
}

func id(v int64) *int64 { return &v }

// A semana cumprida olha a semana inteira, não só os dias até o
// registrado: corrigir um dia passado da semana também a fecha (e não a
// fecha de novo). No relógio dos testes, hoje é terça (15/12); a semana
// começa na segunda, 14/12.
func TestEventoSemanaCumprida_DiaPassadoDaSemana(t *testing.T) {
	semanal := func(c *cenario) domain.Atividade {
		return c.criar(domain.EntradaAtividade{Nome: "Yoga", Tipo: "SIM_NAO", ModoMeta: "SEMANAL", VezesSemana: "2"})
	}
	feito := app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito, Data: dia14}

	// Falso negativo antigo: só hoje feito; marcar segunda leva a 2/2.
	c := novoCenario(t)
	yoga := semanal(c)
	c.definir(yoga, domain.ValorFeito, dia15)
	res, err := c.svc.RegistrarCheckin(c.ctx, c.u.ID, yoga, feito, dia15, app.LerTudo)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(res.Eventos, app.EventoSemanaCumprida) {
		t.Errorf("registrar segunda com terça feita: eventos %v, quero SEMANA_CUMPRIDA", res.Eventos)
	}
	c.definir(yoga, domain.ValorNaoFeito, dia14)
	cor, err := c.svc.DefinirTotalDia(c.ctx, c.u.ID, yoga, dia14, domain.ValorFeito, dia15)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(cor.Eventos, app.EventoSemanaCumprida) {
		t.Errorf("corrigir segunda com terça feita: eventos %v, quero SEMANA_CUMPRIDA", cor.Eventos)
	}

	// Falso positivo antigo: 1× por semana já cumprida na terça; marcar a
	// segunda contava só seg..seg (0 → 1) e "fechava" a semana de novo.
	c = novoCenario(t)
	yoga = c.criar(domain.EntradaAtividade{Nome: "Yoga", Tipo: "SIM_NAO", ModoMeta: "SEMANAL", VezesSemana: "1"})
	c.definir(yoga, domain.ValorFeito, dia15)
	res, err = c.svc.RegistrarCheckin(c.ctx, c.u.ID, yoga, feito, dia15, app.LerTudo)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(res.Eventos, app.EventoSemanaCumprida) {
		t.Errorf("registrar com a semana já cumprida: eventos %v, sem SEMANA_CUMPRIDA", res.Eventos)
	}
	c.definir(yoga, domain.ValorNaoFeito, dia14)
	cor, err = c.svc.DefinirTotalDia(c.ctx, c.u.ID, yoga, dia14, domain.ValorFeito, dia15)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(cor.Eventos, app.EventoSemanaCumprida) {
		t.Errorf("corrigir com a semana já cumprida: eventos %v, sem SEMANA_CUMPRIDA", cor.Eventos)
	}
}

func TestDefinirTotalDia_TudoFeitoHoje(t *testing.T) {
	c := novoCenario(t)
	agua := c.simNao("Água")
	livro := c.simNao("Livro")
	c.definir(livro, domain.ValorFeito, dia15)

	var res app.ResultadoCorrecao
	var err error
	n := c.contar(func() { res, err = c.svc.DefinirTotalDia(c.ctx, c.u.ID, agua, dia15, domain.ValorFeito, dia15) })
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("corrigir hoje: %d consultas (quero 3)", n)
	}
	quero := eventos(app.EventoMetaDiaFechada, app.EventoTudoFeitoHoje)
	if !slices.Equal(res.Eventos, quero) {
		t.Errorf("eventos = %v, quero %v", res.Eventos, quero)
	}
	if res.EstadoAntes != domain.DiaPendente || res.Estado != domain.DiaFeito {
		t.Errorf("estado %v → %v, quero pendente → feito", res.EstadoAntes, res.Estado)
	}

	// Num dia passado, a correção não fala de hoje.
	res, err = c.svc.DefinirTotalDia(c.ctx, c.u.ID, agua, dia14, domain.ValorFeito, dia15)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(res.Eventos, app.EventoTudoFeitoHoje) {
		t.Errorf("dia passado: eventos %v", res.Eventos)
	}
}
