package handlers_test

import (
	"net/http"
	"testing"
	"time"

	"checkin/internal/domain"
)

// "nesta semana" e "neste mês" só quando o dia exibido é da semana (segunda a
// domingo) ou do mês atual; antes, "na semana" e "no mês" (#122). Vale na
// página e nas respostas htmx de check-in e Desfazer.
func TestHoje_PeriodoDoDiaExibido(t *testing.T) {
	d := domain.NovaData
	casos := []struct {
		nome        string
		hoje, dia   domain.Data
		semana, mes string
	}{
		{"hoje", d(2026, 12, 15), d(2026, 12, 15), "nesta semana", "neste mês"},
		{"ontem, na mesma semana", d(2026, 12, 15), d(2026, 12, 14), "nesta semana", "neste mês"},
		{"domingo visto na segunda", d(2026, 12, 14), d(2026, 12, 13), "na semana", "neste mês"},
		{"segunda vista no domingo", d(2026, 12, 20), d(2026, 12, 14), "nesta semana", "neste mês"},
		{"domingo visto no domingo seguinte", d(2026, 12, 20), d(2026, 12, 13), "na semana", "neste mês"},
		{"virada de mês no meio da semana", d(2026, 12, 2), d(2026, 11, 30), "nesta semana", "no mês"},
		{"dia 1 visto no dia 2", d(2026, 12, 2), d(2026, 12, 1), "nesta semana", "neste mês"},
		{"semana e mês anteriores", d(2026, 12, 2), d(2026, 11, 29), "na semana", "no mês"},
		{"virada de ano na mesma semana", d(2027, 1, 1), d(2026, 12, 31), "nesta semana", "no mês"},
		{"virada de ano, semana anterior", d(2027, 1, 1), d(2026, 12, 27), "na semana", "no mês"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			// 23h em São Paulo: em UTC já é o dia seguinte.
			instante := time.Date(c.hoje.Ano(), c.hoje.Mes(), c.hoje.Dia()+1, 2, 0, 0, 0, time.UTC)
			a, u := novoAppEm(t, true, instante)
			verificar := func(corpo string, querem ...string) {
				t.Helper()
				contem(t, corpo, querem...)
				for _, par := range [][2]string{{c.semana, "nesta semana"}, {c.semana, "na semana"}, {c.mes, "neste mês"}, {c.mes, "no mês"}} {
					if par[0] != par[1] {
						naoContem(t, corpo, par[1])
					}
				}
			}
			pagina := func(caminho string) string {
				t.Helper()
				return esperarStatus(t, a.req("GET", caminho, nil, opcoes{}), http.StatusOK)
			}

			for _, tipo := range []string{"SIM_NAO", "CONTAGEM"} {
				marcar, desfazer := formCheckin("1", c.dia), formCheckin("0", c.dia)
				semanal := domain.EntradaAtividade{Nome: "Correr " + tipo, Tipo: tipo, ModoMeta: "SEMANAL", VezesSemana: "3"}
				livre := domain.EntradaAtividade{Nome: "Diário " + tipo, Tipo: tipo, ModoMeta: "SEM_META"}
				if tipo == "CONTAGEM" {
					marcar, desfazer = formValor("somar", "1", c.dia), formValor("subtrair", "1", c.dia)
					semanal.Unidade, semanal.AlvoDia, livre.Unidade = "vezes", "1", "vezes"
				}
				for _, at := range []struct {
					domain.Atividade
					zero, um string
				}{
					{a.criarCom(u, semanal), "0 de 3 " + c.semana, "1 de 3 " + c.semana},
					{a.criarCom(u, livre), "0 dias " + c.mes, "1 dia " + c.mes},
				} {
					url := urlCheckin(at.Atividade)
					verificar(pagina("/?data="+c.dia.String()), at.zero)
					verificar(esperarStatus(t, a.req("POST", url, marcar, opcoes{htmx: true}), http.StatusOK), at.um)
					verificar(pagina("/?data="+c.dia.String()), at.um)
					verificar(esperarStatus(t, a.req("POST", url, desfazer, opcoes{htmx: true}), http.StatusOK), at.zero)

					// Hoje e a página da atividade usam sempre a data real.
					for _, caminho := range []string{"/", "/atividades/" + itoa(at.ID)} {
						corpo := pagina(caminho)
						if at.ModoMeta == domain.MetaSemanal {
							contem(t, corpo, "0 de 3 nesta semana")
						} else {
							contem(t, corpo, "0 dias neste mês")
						}
					}
				}
			}
		})
	}
}
