package handlers_test

import (
	"net/http"
	"testing"

	"checkin/internal/domain"
)

// RF-10 de ponta a ponta: a Hoje lê todo o histórico (a sequência começa
// no primeiro registro, mesmo antes do mês), mostra o selo com o período,
// fica neutra em risco, marca o recorde e diz "Comece hoje" em 0. O
// check-in com htmx devolve o card com a sequência nova. Sem meta não tem
// selo. Tudo em ≤ 3 consultas.
func TestHoje_SequenciaNoCard(t *testing.T) {
	a, u := novoApp(t, true)
	meditar := a.diaria(u, "Meditar")
	// 25/11 a 14/12: 20 dias seguidos, atravessando o mês; hoje (15) pendente.
	for d := domain.NovaData(2026, 11, 25); !d.Depois(dia14); d = d.SomarDias(1) {
		a.marcar(u, meditar, d)
	}
	a.diaria(u, "Ler") // nunca registrado
	diario := a.criarCom(u, domain.EntradaAtividade{Nome: "Diário", Tipo: "SIM_NAO", ModoMeta: "SEM_META"})
	a.marcar(u, diario, dia14)

	a.consultas.Store(0)
	corpo := esperarStatus(t, a.req("GET", "/", nil, opcoes{}), http.StatusOK)
	if n := a.consultas.Load(); n > 3 {
		t.Errorf("Hoje com sequência: %d consultas (quero ≤ 3)", n)
	}
	contem(t, corpo,
		`<span class="selo selo-pendente">`, // em risco: neutro
		"20 dias", "faça hoje para manter",
		"Comece hoje",     // Ler
		"1 dia neste mês", // Diário (Sem meta)
	)
	naoContem(t, corpo, "selo-marca")

	// Marcar hoje: 21 dias, fora de risco, e é o recorde (coroa).
	res := a.req("POST", urlCheckin(meditar), formCheckin("1", dia15), opcoes{htmx: true})
	card := esperarStatus(t, res, http.StatusOK)
	contem(t, card, `<span class="selo selo-marca">`, "21 dias", ", recorde")
	naoContem(t, card, "faça hoje para manter")
}
