package app_test

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"checkin/internal/app"
	"checkin/internal/domain"
	"checkin/internal/store"
)

// agora é 22h00 de terça, 15/12/2026, em São Paulo (01h00 UTC de 16/12).
var agora = time.Date(2026, 12, 16, 1, 0, 0, 0, time.UTC)

var (
	criadaEm = domain.NovaData(2026, 11, 1)
	dia15    = domain.NovaData(2026, 12, 15) // hoje
	dia14    = dia15.SomarDias(-1)
	dia13    = dia15.SomarDias(-2)
	dia12    = dia15.SomarDias(-3)
)

type cenario struct {
	t         *testing.T
	ctx       context.Context
	store     *store.Store
	svc       *app.Servico
	consultas *atomic.Int64
	u         domain.Usuario
}

func novoCenario(t *testing.T) *cenario {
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
	relogio := func() time.Time { return agora }
	consultas := new(atomic.Int64)
	st := store.Novo(sqlDB).ComRelogio(relogio).ComContador(consultas)
	u, err := st.SalvarUsuario(ctx, "ana@exemplo.com", "Ana")
	if err != nil {
		t.Fatal(err)
	}
	return &cenario{t: t, ctx: ctx, store: st, svc: app.Novo(st, relogio), consultas: consultas, u: u}
}

func (c *cenario) criar(e domain.EntradaAtividade) domain.Atividade {
	c.t.Helper()
	d, erros := domain.ValidarAtividade(e)
	if erros != nil {
		c.t.Fatal(erros)
	}
	a, err := c.store.CriarAtividade(c.ctx, c.u.ID, d, criadaEm)
	if err != nil {
		c.t.Fatal(err)
	}
	return a
}

func (c *cenario) simNao(nome string) domain.Atividade {
	return c.criar(domain.EntradaAtividade{Nome: nome, Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
}

func (c *cenario) definir(a domain.Atividade, v domain.Centesimos, dias ...domain.Data) {
	c.t.Helper()
	for _, d := range dias {
		if _, err := c.store.DefinirCheckin(c.ctx, c.u.ID, a.ID, d, v); err != nil {
			c.t.Fatal(err)
		}
	}
}

// contar devolve quantas consultas f fez.
func (c *cenario) contar(f func()) int64 {
	c.consultas.Store(0)
	f()
	return c.consultas.Load()
}

func TestHoje(t *testing.T) {
	c := novoCenario(t)
	if got := c.svc.Hoje(); got != dia15 {
		t.Errorf("Hoje() = %s, quero %s", got, dia15)
	}
}

func TestLerDia(t *testing.T) {
	c := novoCenario(t)

	// Primeiro uso: nenhuma atividade, nenhuma arquivada.
	d, err := c.svc.LerDia(c.ctx, c.u.ID, dia15, dia15)
	if err != nil {
		t.Fatal(err)
	}
	if !d.Vazia() || d.Arquivadas != 0 || d.NenhumCheckin {
		t.Errorf("primeiro uso: %+v", d)
	}

	// Ativa sem registro: a dica (nenhum check-in).
	agua := c.simNao("Água")
	d, err = c.svc.LerDia(c.ctx, c.u.ID, dia15, dia15)
	if err != nil {
		t.Fatal(err)
	}
	if !d.NenhumCheckin || len(d.ParaHoje) != 1 {
		t.Errorf("ativa sem registro: NenhumCheckin=%v, ParaHoje=%d", d.NenhumCheckin, len(d.ParaHoje))
	}

	// Com sequência e outro dia: o card é o do dia, a sequência a de hoje.
	c.definir(agua, domain.ValorFeito, dia13, dia14)
	n := c.contar(func() { d, err = c.svc.LerDia(c.ctx, c.u.ID, dia14, dia15) })
	if err != nil {
		t.Fatal(err)
	}
	if n > 3 {
		t.Errorf("LerDia: %d consultas (quero ≤ 3)", n)
	}
	card, ok := d.Card(agua.ID)
	if !ok || !card.Feito || card.Sequencia.Atual != 2 || d.NenhumCheckin {
		t.Errorf("ontem: card=%+v ok=%v NenhumCheckin=%v", card, ok, d.NenhumCheckin)
	}

	// Qualquer data de 2000-01-01 a hoje.
	if _, err := c.svc.LerDia(c.ctx, c.u.ID, domain.NovaData(2001, 3, 4), dia15); err != nil {
		t.Errorf("data antiga: %v", err)
	}
	if _, err := c.svc.LerDia(c.ctx, c.u.ID, dia15.SomarDias(1), dia15); !errors.Is(err, domain.ErrCheckinFuturo) {
		t.Errorf("futuro: %v", err)
	}
	if _, err := c.svc.LerDia(c.ctx, c.u.ID, domain.NovaData(1999, 12, 31), dia15); !errors.Is(err, domain.ErrCheckinDataAntiga) {
		t.Errorf("antes de 2000: %v", err)
	}

	// Só arquivadas: conta as arquivadas.
	if _, err := c.store.ArquivarAtividade(c.ctx, c.u.ID, agua.ID); err != nil {
		t.Fatal(err)
	}
	n = c.contar(func() { d, err = c.svc.LerDia(c.ctx, c.u.ID, dia15, dia15) })
	if err != nil {
		t.Fatal(err)
	}
	if !d.Vazia() || d.Arquivadas != 1 || n > 3 {
		t.Errorf("só arquivadas: Vazia=%v Arquivadas=%d consultas=%d", d.Vazia(), d.Arquivadas, n)
	}
}

func TestLerDiaSemSequencia(t *testing.T) {
	c := novoCenario(t)
	agua := c.simNao("Água")
	c.definir(agua, domain.ValorFeito, dia14, dia15)
	var v domain.Hoje
	var err error
	n := c.contar(func() { v, err = c.svc.LerDiaSemSequencia(c.ctx, c.u.ID, dia15, dia15) })
	if err != nil {
		t.Fatal(err)
	}
	card, _ := v.Card(agua.ID)
	if !card.Feito || card.Sequencia.Atual != 0 || n != 2 {
		t.Errorf("card=%+v consultas=%d (quero sem sequência, 2 consultas)", card, n)
	}
}

func TestListarAtividades(t *testing.T) {
	c := novoCenario(t)
	zumba := c.simNao("Zumba")
	agua := c.simNao("Água")
	yoga := c.simNao("Yoga")
	if _, err := c.store.ArquivarAtividade(c.ctx, c.u.ID, yoga.ID); err != nil {
		t.Fatal(err)
	}
	ids := func(as []domain.Atividade) []int64 {
		var out []int64
		for _, a := range as {
			out = append(out, a.ID)
		}
		return out
	}
	ativas, err := c.svc.ListarAtividades(c.ctx, c.u.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, quero := ids(ativas), []int64{agua.ID, zumba.ID}; !slices.Equal(got, quero) {
		t.Errorf("ativas = %v, quero %v", got, quero)
	}
	todas, err := c.svc.ListarAtividades(c.ctx, c.u.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if got, quero := ids(todas), []int64{agua.ID, zumba.ID, yoga.ID}; !slices.Equal(got, quero) {
		t.Errorf("com arquivadas = %v, quero %v", got, quero)
	}
}
