package app_test

import (
	"errors"
	"slices"
	"testing"

	"checkin/internal/app"
	"checkin/internal/domain"
)

func eventos(ev ...app.Evento) []app.Evento { return ev }

func TestRegistrarCheckin_SimNao(t *testing.T) {
	c := novoCenario(t)
	agua := c.simNao("Água")
	c.definir(agua, domain.ValorFeito, dia13, dia14) // sequência 2, recorde 2

	var res app.ResultadoCheckin
	var err error
	n := c.contar(func() {
		res, err = c.svc.RegistrarCheckin(c.ctx, c.u.ID, agua, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito, Data: dia15}, dia15, app.LerTudo)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("LerTudo: %d consultas (quero 3: ativas, registros e a gravação)", n)
	}
	if res.TotalAnterior != 0 || res.TotalNovo != domain.ValorFeito || res.Delta != domain.ValorFeito || !res.Mudou {
		t.Errorf("totais: %+v", res)
	}
	if !res.TemCard || !res.Card.Feito || res.CardAntes.Feito || res.Card.Sequencia.Atual != 3 || res.SequenciaAntes.Atual != 2 {
		t.Errorf("card: antes=%+v depois=%+v", res.CardAntes, res.Card)
	}
	if res.Fechou != domain.FechouDia || !res.ResumoMudou || res.PrimeiroCheckin {
		t.Errorf("Fechou=%v ResumoMudou=%v PrimeiroCheckin=%v", res.Fechou, res.ResumoMudou, res.PrimeiroCheckin)
	}
	quero := eventos(app.EventoMetaDiaFechada, app.EventoNovoRecorde, app.EventoTudoFeitoHoje)
	if !slices.Equal(res.Eventos, quero) {
		t.Errorf("eventos = %v, quero %v", res.Eventos, quero)
	}

	// Reenviar o mesmo estado não fecha de novo (idempotente).
	res, err = c.svc.RegistrarCheckin(c.ctx, c.u.ID, agua, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito, Data: dia15}, dia15, app.LerTudo)
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalAnterior != domain.ValorFeito || res.Fechou != domain.FechouNada || len(res.Eventos) != 0 || res.ResumoMudou {
		t.Errorf("reenvio: %+v", res)
	}

	// Sem JS: só grava.
	n = c.contar(func() {
		res, err = c.svc.RegistrarCheckin(c.ctx, c.u.ID, agua, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorNaoFeito, Data: dia15}, dia15, app.LerNada)
	})
	if err != nil || n != 1 || !res.Mudou || res.TotalNovo != 0 || res.TemCard {
		t.Errorf("LerNada: res=%+v err=%v consultas=%d", res, err, n)
	}
}

func TestRegistrarCheckin_PrimeiroCheckin(t *testing.T) {
	c := novoCenario(t)
	agua := c.simNao("Água")
	res, err := c.svc.RegistrarCheckin(c.ctx, c.u.ID, agua, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito, Data: dia14}, dia15, app.LerTudo)
	if err != nil {
		t.Fatal(err)
	}
	if !res.PrimeiroCheckin {
		t.Error("o 1º registro deveria ser PrimeiroCheckin")
	}
	// Ontem fechado, mas TUDO_FEITO_HOJE só vale para hoje.
	if quero := eventos(app.EventoMetaDiaFechada); !slices.Equal(res.Eventos, quero) {
		t.Errorf("eventos = %v, quero %v", res.Eventos, quero)
	}
}

func TestRegistrarCheckin_SomarSubtrair(t *testing.T) {
	c := novoCenario(t)
	copos := c.criar(domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "5"})
	somar := func(acao app.Acao, v domain.Centesimos, leitura app.Leitura) app.ResultadoCheckin {
		t.Helper()
		res, err := c.svc.RegistrarCheckin(c.ctx, c.u.ID, copos, app.Checkin{Acao: acao, Valor: v, Data: dia15}, dia15, leitura)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	res := somar(app.AcaoSomar, 3_00, app.LerTudo)
	if res.TotalAnterior != 0 || res.TotalNovo != 3_00 || res.Delta != 3_00 || res.Fechou != domain.FechouNada {
		t.Errorf("somar 3: %+v", res)
	}
	res = somar(app.AcaoSomar, 2_00, app.LerTudo)
	if res.TotalAnterior != 3_00 || res.TotalNovo != 5_00 || res.Fechou != domain.FechouDia {
		t.Errorf("somar 2 (fecha o dia): %+v", res)
	}
	if !slices.Contains(res.Eventos, app.EventoMetaDiaFechada) {
		t.Errorf("eventos = %v", res.Eventos)
	}

	// Piso: subtrair além do total tira só o que havia.
	n := c.contar(func() { res = somar(app.AcaoSubtrair, 9_00, app.LerJanela) })
	if res.TotalAnterior != 5_00 || res.TotalNovo != 0 || res.Delta != 5_00 || !res.Mudou || n != 3 {
		t.Errorf("subtrair no piso: %+v (consultas %d)", res, n)
	}
	res = somar(app.AcaoSubtrair, 1_00, app.LerJanela)
	if res.Delta != 0 || res.Mudou {
		t.Errorf("subtrair do zero: %+v", res)
	}

	// Teto: somar além do teto soma só o que cabia.
	teto := domain.TetoDia(domain.TipoContagem)
	c.definir(copos, teto-1_00, dia15)
	res = somar(app.AcaoSomar, 5_00, app.LerJanela)
	if res.TotalNovo != teto || res.Delta != 1_00 || res.TotalAnterior != teto-1_00 {
		t.Errorf("somar no teto: %+v", res)
	}
	res = somar(app.AcaoSomar, 5_00, app.LerJanela)
	if res.Delta != 0 || res.Mudou {
		t.Errorf("somar já no teto: %+v", res)
	}
}

func TestRegistrarCheckin_SemanaCumprida(t *testing.T) {
	c := novoCenario(t)
	yoga := c.criar(domain.EntradaAtividade{Nome: "Yoga", Tipo: "SIM_NAO", ModoMeta: "SEMANAL", VezesSemana: "2"})
	c.definir(yoga, domain.ValorFeito, dia14) // segunda
	res, err := c.svc.RegistrarCheckin(c.ctx, c.u.ID, yoga, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito, Data: dia15}, dia15, app.LerTudo)
	if err != nil {
		t.Fatal(err)
	}
	if res.Fechou != domain.FechouSemana || !slices.Contains(res.Eventos, app.EventoSemanaCumprida) {
		t.Errorf("Fechou=%v eventos=%v", res.Fechou, res.Eventos)
	}
}

func TestRegistrarCheckin_Recusas(t *testing.T) {
	c := novoCenario(t)
	agua := c.simNao("Água")
	copos := c.criar(domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "5"})
	arquivada := c.simNao("Velha")
	arquivada, err := c.store.ArquivarAtividade(c.ctx, c.u.ID, arquivada.ID)
	if err != nil {
		t.Fatal(err)
	}
	outra := agua
	outra.ID = 9999
	agua2 := c.criar(domain.EntradaAtividade{Nome: "Água ml", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA", AlvoDia: "2000"})
	tipoInvalido := copos
	tipoInvalido.Tipo = "OUTRO"

	casos := []struct {
		nome string
		a    domain.Atividade
		c    app.Checkin
		quer error
	}{
		{"futuro", agua, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito, Data: dia15.SomarDias(1)}, domain.ErrCheckinFuturo},
		{"antiga", agua, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito, Data: domain.NovaData(1999, 1, 1)}, domain.ErrCheckinDataAntiga},
		{"data zero", agua, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito}, domain.ErrCheckinData},
		{"arquivada", arquivada, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito, Data: dia15}, domain.ErrCheckinArquivada},
		{"somar no sim/não", agua, app.Checkin{Acao: app.AcaoSomar, Valor: 1_00, Data: dia15}, domain.ErrCheckinAcao},
		{"definir na contagem", copos, app.Checkin{Acao: app.AcaoDefinir, Valor: 1_00, Data: dia15}, domain.ErrCheckinAcao},
		{"sim/não com 50", agua, app.Checkin{Acao: app.AcaoDefinir, Valor: 50, Data: dia15}, domain.ErrCheckinAcao},
		{"somar 0", copos, app.Checkin{Acao: app.AcaoSomar, Data: dia15}, app.ErrValorInvalido},
		{"fracionário na contagem", copos, app.Checkin{Acao: app.AcaoSomar, Valor: 1_50, Data: dia15}, app.ErrValorInvalido},
		{"contagem acima de 999", copos, app.Checkin{Acao: app.AcaoSubtrair, Valor: domain.ContagemMax + 1_00, Data: dia15}, app.ErrValorInvalido},
		{"quantidade acima do máximo", agua2, app.Checkin{Acao: app.AcaoSomar, Valor: domain.QuantidadeMax + 1, Data: dia15}, app.ErrValorInvalido},
		{"quantidade negativa", agua2, app.Checkin{Acao: app.AcaoSubtrair, Valor: -1, Data: dia15}, app.ErrValorInvalido},
		{"tipo inválido", tipoInvalido, app.Checkin{Acao: app.AcaoSomar, Valor: 1_00, Data: dia15}, domain.ErrCheckinAcao},
		{"outro usuário", outra, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito, Data: dia15}, domain.ErrNaoEncontrado},
	}
	for _, cs := range casos {
		_, err := c.svc.RegistrarCheckin(c.ctx, c.u.ID, cs.a, cs.c, dia15, app.LerTudo)
		if !errors.Is(err, cs.quer) {
			t.Errorf("%s: erro %v, quero %v", cs.nome, err, cs.quer)
		}
	}
}

// Arquivada entre a leitura (a de quem chama) e o comando: o mesmo erro de
// regra da recusa antes de gravar.
func TestRegistrarCheckin_ArquivadaNoMeio(t *testing.T) {
	c := novoCenario(t)
	agua := c.simNao("Água")
	if _, err := c.store.ArquivarAtividade(c.ctx, c.u.ID, agua.ID); err != nil {
		t.Fatal(err)
	}
	_, err := c.svc.RegistrarCheckin(c.ctx, c.u.ID, agua, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito, Data: dia15}, dia15, app.LerNada)
	if !errors.Is(err, domain.ErrCheckinArquivada) {
		t.Errorf("registrar: erro %v, quero ErrCheckinArquivada", err)
	}
	_, err = c.svc.DefinirTotalDia(c.ctx, c.u.ID, agua, dia14, domain.ValorFeito, dia15)
	if !errors.Is(err, domain.ErrCheckinArquivada) {
		t.Errorf("corrigir: erro %v, quero ErrCheckinArquivada", err)
	}
}

// O estado do dia distingue "não cumprido" (exigido depois do início da
// avaliação, RN-19) de "sem registro" (neutro).
func TestEstadoDoDia(t *testing.T) {
	c := novoCenario(t)
	agua := c.simNao("Água")
	nova := c.simNao("Nova") // nenhum registro: nada a cobrar
	c.definir(agua, domain.ValorFeito, dia12)

	d, err := c.svc.LerDia(c.ctx, c.u.ID, dia13, dia15)
	if err != nil {
		t.Fatal(err)
	}
	if d.Estados[agua.ID] != domain.DiaNaoCumprido || d.Estados[nova.ID] != domain.DiaNeutro {
		t.Errorf("13/12: água %v, nova %v (quero não cumprido e neutro)", d.Estados[agua.ID], d.Estados[nova.ID])
	}
	d, err = c.svc.LerDia(c.ctx, c.u.ID, dia15, dia15)
	if err != nil {
		t.Fatal(err)
	}
	if d.Estados[agua.ID] != domain.DiaPendente {
		t.Errorf("hoje: água %v, quero pendente", d.Estados[agua.ID])
	}

	res, err := c.svc.RegistrarCheckin(c.ctx, c.u.ID, agua, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito, Data: dia13}, dia15, app.LerTudo)
	if err != nil {
		t.Fatal(err)
	}
	if res.EstadoAntes != domain.DiaNaoCumprido || res.Estado != domain.DiaFeito {
		t.Errorf("registrar 13/12: %v → %v, quero não cumprido → feito", res.EstadoAntes, res.Estado)
	}
	// Sem o histórico (LerJanela), o estado não é avaliado: valor zero.
	res, err = c.svc.RegistrarCheckin(c.ctx, c.u.ID, agua, app.Checkin{Acao: app.AcaoDefinir, Valor: domain.ValorFeito, Data: dia14}, dia15, app.LerJanela)
	if err != nil {
		t.Fatal(err)
	}
	if res.Estado != domain.DiaNeutro || res.Eventos != nil {
		t.Errorf("LerJanela: estado %v, eventos %v (quero valor zero)", res.Estado, res.Eventos)
	}
}
