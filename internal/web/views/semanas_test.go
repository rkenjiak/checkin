package views

import (
	"testing"

	"checkin/internal/domain"
)

// O leitor de tela ouve o período com o mês por extenso e o valor ("1 dia"
// no singular); na virada de ano, com o ano dos dois lados (#147).
func TestRotuloSemana(t *testing.T) {
	casos := []struct {
		seg   domain.Data
		dias  int
		quero string
	}{
		{domain.NovaData(2026, 12, 14), 7, "14 a 20 de dezembro: 7 dias com registro"},
		{domain.NovaData(2026, 11, 30), 1, "30 de novembro a 6 de dezembro: 1 dia com registro"},
		{domain.NovaData(2026, 12, 28), 0, "28 de dezembro de 2026 a 3 de janeiro de 2027: 0 dias com registro"},
	}
	for _, c := range casos {
		if got := rotuloSemana(domain.SemanaRegistros{Segunda: c.seg, Dias: c.dias}); got != c.quero {
			t.Errorf("rotuloSemana = %q; quero %q", got, c.quero)
		}
	}
}

// Datas nas pontas: com o ano só quando as pontas são de anos diferentes.
func TestDatasPontas(t *testing.T) {
	o := OpAtividade{Historico: domain.Historico{Semanas: domain.UltimasSemanas{Semanas: []domain.SemanaRegistros{
		{Segunda: domain.NovaData(2026, 11, 16)}, {Segunda: domain.NovaData(2027, 1, 4)},
	}}}}
	if a, b := o.datasPontas(); a != "16 nov 2026" || b != "10 jan 2027" {
		t.Errorf("datasPontas = %q, %q", a, b)
	}
	o.Historico.Semanas.Semanas = o.Historico.Semanas.Semanas[:1]
	if a, b := o.datasPontas(); a != "16 nov" || b != "22 nov" {
		t.Errorf("datasPontas = %q, %q", a, b)
	}
}

// Regularidade por modo: "dias", "dias programados", "semanas".
func TestTextoRegularidade(t *testing.T) {
	casos := map[domain.ModoMeta]string{
		domain.MetaDiaria:    "Meta cumprida em 44 de 56 dias",
		domain.MetaDiasFixos: "Meta cumprida em 44 de 56 dias programados",
		domain.MetaSemanal:   "Meta cumprida em 44 de 56 semanas",
	}
	for modo, quero := range casos {
		o := OpAtividade{Historico: domain.Historico{Semanas: domain.UltimasSemanas{
			Regularidade: &domain.Regularidade{Modo: modo, Feitos: 44, Exigidos: 56}}}}
		if got := o.textoRegularidade(); got != quero {
			t.Errorf("%v: %q; quero %q", modo, got, quero)
		}
	}
	// Modo trocado no período: menos semanas que as barras.
	for modo, quero := range map[domain.ModoMeta]string{
		domain.MetaDiaria:    "Meta cumprida em 30 de 35 dias (últimas 5 semanas)",
		domain.MetaDiasFixos: "Meta cumprida em 30 de 35 dias programados (últimas 5 semanas)",
		domain.MetaSemanal:   "Meta cumprida em 30 de 35 semanas",
	} {
		o := OpAtividade{Historico: domain.Historico{Semanas: domain.UltimasSemanas{
			Semanas:      make([]domain.SemanaRegistros, 8),
			Regularidade: &domain.Regularidade{Modo: modo, Semanas: 5, Feitos: 30, Exigidos: 35}}}}
		if got := o.textoRegularidade(); got != quero {
			t.Errorf("%v: %q; quero %q", modo, got, quero)
		}
	}
	if got := (OpAtividade{}).textoRegularidade(); got != "" {
		t.Errorf("sem regularidade: %q", got)
	}
}
