package handlers_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"checkin/internal/domain"
)

// Resumo da semana (#144). No relógio dos testes, hoje = terça 15/12/2026:
// a semana atual é 14 a 20/12.

func (a *app) totalEm(u domain.Usuario, at domain.Atividade, v domain.Centesimos, dias ...domain.Data) {
	a.t.Helper()
	for _, d := range dias {
		if _, err := a.store.DefinirCheckin(context.Background(), u.ID, at.ID, d, v); err != nil {
			a.t.Fatal(err)
		}
	}
}

func dezembro(d int) domain.Data { return domain.NovaData(2026, 12, d) }

func TestResumo_LinkNaPaginaAtividades(t *testing.T) {
	a, u := novoApp(t, true)
	a.diaria(u, "Academia")
	contem(t, esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK),
		`href="/atividades/resumo"`, "Resumo da semana")
}

func TestResumo_Semana(t *testing.T) {
	a, u := novoApp(t, true)
	academia := a.diaria(u, "Academia")
	a.marcar(u, academia, dezembro(1), dezembro(7), dezembro(8), dezembro(10), dezembro(14))
	agua := a.agua(u)
	a.totalEm(u, agua, 2000_00, dezembro(7), dezembro(8))
	a.totalEm(u, agua, 1250_00, dezembro(9))
	ingles := a.criarCom(u, domain.EntradaAtividade{Nome: "Inglês", Tipo: "SIM_NAO", ModoMeta: "DIAS_FIXOS", DiasSemana: []string{"0", "2", "4"}})
	a.marcar(u, ingles, dezembro(1), dezembro(7), dezembro(11), dezembro(12))
	leitura := a.criarCom(u, domain.EntradaAtividade{Nome: "Leitura", Tipo: "CONTAGEM", Unidade: "páginas", ModoMeta: "SEM_META"})
	a.totalEm(u, leitura, 30_00, dezembro(8), dezembro(13))
	corrida := a.criar(u, "Corrida") // 3x por semana
	a.marcar(u, corrida, dezembro(7), dezembro(9), dezembro(11))
	velha := a.diaria(u, "Velha arquivada")
	a.marcar(u, velha, dezembro(9))
	a.arquivar(u, velha)
	sumida := a.diaria(u, "Sumida arquivada")
	a.marcar(u, sumida, dezembro(1))
	a.arquivar(u, sumida)
	bia, err := a.store.SalvarUsuario(context.Background(), "bia@exemplo.com", "Bia")
	if err != nil {
		t.Fatal(err)
	}
	daBia := a.diaria(bia, "Da Bia")
	a.marcar(bia, daBia, dezembro(9))

	corpo := a.medir("resumo da semana", 1, func() string {
		return esperarStatus(t, a.req("GET", "/atividades/resumo?semana=2026-12-10", nil, opcoes{}), http.StatusOK)
	})
	contem(t, corpo, "<h1", "Resumo da semana", "7 a 13 de dezembro",
		"3 de 7 dias",                       // Academia
		"2 de 7 dias · 5.250 ml",            // Beber água (09 parcial)
		"2 de 3 dias programados · 1 extra", // Inglês: seg 7 e sex 11; sáb 12 extra
		"2 dias com registro · 60 páginas",
		"3 de 3 na semana ✓",
		"Velha arquivada", "(arquivada)",
		`href="/atividades/`+itoa(academia.ID)+`?mes=2026-12"`,
		`href="/atividades/resumo?semana=2026-11-30"`, `href="/atividades/resumo"`, `aria-label="Próxima semana"`)
	naoContem(t, corpo, "Sumida arquivada", "Da Bia", "Semana atual", "%")
	depoisDe(t, corpo, "Leitura", "Velha arquivada") // arquivadas depois das ativas

	// Semana atual: até agora, sem "próxima"; hoje (ter 15) pendente não
	// conta como perdido.
	atual := esperarStatus(t, a.req("GET", "/atividades/resumo", nil, opcoes{}), http.StatusOK)
	contem(t, atual, "14 a 20 de dezembro", "Semana atual, até hoje.", "1 de 1 dia até agora", "0 de 3 nesta semana",
		`href="/atividades/resumo?semana=2026-12-07"`, `href="/atividades/`+itoa(academia.ID)+`"`)
	naoContem(t, atual, `aria-label="Próxima semana"`, "Velha arquivada")
	a.marcar(u, academia, dia15)
	contem(t, esperarStatus(t, a.req("GET", "/atividades/resumo", nil, opcoes{}), http.StatusOK), "2 de 2 dias até agora")
}

// Dia de qualquer ponto da semana; inválido, futuro ou antes de 2000 → 404.
func TestResumo_ParametroSemana(t *testing.T) {
	a, u := novoApp(t, true)
	a.diaria(u, "Academia")
	for _, s := range []string{"2026-12-15", "2026-12-14", "2000-01-01", "2025-06-04"} {
		esperarStatus(t, a.req("GET", "/atividades/resumo?semana="+s, nil, opcoes{}), http.StatusOK)
	}
	for _, s := range []string{"2026-12-16", "2026-12-20", "2027-01-01", "1999-12-31", "2026-13-01", "ontem", ""} {
		esperarStatus(t, a.req("GET", "/atividades/resumo?semana="+s, nil, opcoes{}), http.StatusNotFound)
	}
	// A primeira semana aceita (27/12/1999 a 02/01/2000) não tem "anterior".
	primeira := esperarStatus(t, a.req("GET", "/atividades/resumo?semana=2000-01-01", nil, opcoes{}), http.StatusOK)
	contem(t, primeira, "27 de dezembro de 1999 a 2 de janeiro de 2000", `href="/atividades/resumo?semana=2000-01-03"`)
	naoContem(t, primeira, `aria-label="Semana anterior"`)
	contem(t, esperarStatus(t, a.req("GET", "/atividades/resumo?semana=2000-01-03", nil, opcoes{}), http.StatusOK),
		`href="/atividades/resumo?semana=2000-01-01"`)
	// Fora do ano de hoje, com o ano.
	contem(t, esperarStatus(t, a.req("GET", "/atividades/resumo?semana=2025-06-04", nil, opcoes{}), http.StatusOK),
		"2 a 8 de junho de 2025")
}

// Mensagens neutras: sem atividade e sem registro na semana.
func TestResumo_Vazio(t *testing.T) {
	a, u := novoApp(t, true)
	contem(t, esperarStatus(t, a.req("GET", "/atividades/resumo", nil, opcoes{}), http.StatusOK), "Nenhuma atividade ainda.")
	at := a.diaria(u, "Academia")
	a.marcar(u, at, dezembro(1))
	corpo := esperarStatus(t, a.req("GET", "/atividades/resumo?semana=2026-12-07", nil, opcoes{}), http.StatusOK)
	contem(t, corpo, "Nenhum registro nesta semana.")
	naoContem(t, corpo, "0 de 7", "Academia")
}

// Número fixo de consultas: não cresce com as atividades.
func TestResumo_ConsultasFixas(t *testing.T) {
	a, u := novoApp(t, true)
	for i := range 12 {
		at := a.diaria(u, fmt.Sprintf("Atividade %02d", i))
		a.marcar(u, at, dezembro(1+i), dezembro(9))
		if i%3 == 0 {
			a.arquivar(u, at)
		}
	}
	a.medir("resumo com 12 atividades", 1, func() string {
		return esperarStatus(t, a.req("GET", "/atividades/resumo?semana=2026-12-09", nil, opcoes{}), http.StatusOK)
	})
}

// Linha do mês na página da atividade (Contagem e Quantidade): acompanha o
// ‹ mês › (com e sem htmx) e a correção de um dia; some sem registro no mês
// e no Sim/não.
func TestPaginaAtividade_LinhaDoMes(t *testing.T) {
	a, u := novoApp(t, true)
	agua := a.agua(u)
	a.totalEm(u, agua, 2000_00, dezembro(1), dezembro(2))
	a.totalEm(u, agua, 1250_00, dezembro(14))
	a.totalEm(u, agua, 500_00, domain.NovaData(2026, 11, 20))
	url := urlPagina(agua)

	contem(t, esperarStatus(t, a.req("GET", url, nil, opcoes{}), http.StatusOK),
		"5.250 ml no mês · média de 1.750 ml em 3 dias")
	contem(t, esperarStatus(t, a.req("GET", url+"?mes=2026-11", nil, opcoes{}), http.StatusOK), "500 ml no mês")
	naoContem(t, esperarStatus(t, a.req("GET", url+"?mes=2026-11", nil, opcoes{}), http.StatusOK), "média")
	naoContem(t, esperarStatus(t, a.req("GET", url+"?mes=2026-10", nil, opcoes{}), http.StatusOK), "no mês ·", "ml no mês")
	nav := esperarStatus(t, a.req("GET", url+"?mes=2026-11", nil, opcoes{htmx: true,
		cabec: map[string]string{"HX-Target": "calendario-corpo", "HX-Trigger": "mes-anterior"}}), http.StatusOK)
	contem(t, nav, "500 ml no mês")

	// Recarga depois de um check-in na página e resposta do editor de dia.
	a.totalEm(u, agua, 1000_00, dia15)
	recarga := esperarStatus(t, a.req("GET", url+"?mes=2026-12", nil, opcoes{htmx: true,
		cabec: map[string]string{"HX-Target": "calendario-corpo", "HX-Trigger": "calendario-corpo"}}), http.StatusOK)
	contem(t, recarga, "6.250 ml no mês · média de 1.563 ml em 4 dias")
	corrigido := esperarStatus(t, a.req("POST", urlDia(agua, "2026-12-13"), formTotal("750"), daAtividade(agua)), http.StatusOK)
	contem(t, corrigido, `id="calendario-corpo"`, "7.000 ml no mês · média de 1.400 ml em 5 dias")

	sn := a.diaria(u, "Academia")
	a.marcar(u, sn, dezembro(1), dezembro(2))
	naoContem(t, esperarStatus(t, a.req("GET", urlPagina(sn), nil, opcoes{}), http.StatusOK), "no mês ·")
}

// Só com arquivadas: o link aparece em Atividades e a semana vazia diz
// "Nenhum registro nesta semana.", não "Nenhuma atividade ainda.".
func TestResumo_SoArquivadas(t *testing.T) {
	a, u := novoApp(t, true)
	at := a.diaria(u, "Antiga")
	a.marcar(u, at, dezembro(1))
	a.arquivar(u, at)
	contem(t, esperarStatus(t, a.req("GET", "/atividades", nil, opcoes{}), http.StatusOK), `href="/atividades/resumo"`)
	vazia := esperarStatus(t, a.req("GET", "/atividades/resumo", nil, opcoes{}), http.StatusOK)
	contem(t, vazia, "Nenhum registro nesta semana.")
	naoContem(t, vazia, "Nenhuma atividade ainda.")
	contem(t, esperarStatus(t, a.req("GET", "/atividades/resumo?semana=2026-12-01", nil, opcoes{}), http.StatusOK),
		"Antiga", "(arquivada)")
	// Sem nenhuma atividade: sem link.
	b, _ := novoApp(t, true)
	naoContem(t, esperarStatus(t, b.req("GET", "/atividades", nil, opcoes{}), http.StatusOK), `href="/atividades/resumo"`)
}
