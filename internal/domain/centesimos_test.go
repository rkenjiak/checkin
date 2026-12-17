package domain_test

import (
	"errors"
	"testing"

	"checkin/internal/domain"
)

func TestParseCentesimos(t *testing.T) {
	casos := []struct {
		entrada string
		want    domain.Centesimos
		err     error
	}{
		{"5,2", 520, nil},
		{"5.2", 520, nil},
		{" 5,25 ", 525, nil},
		{"0,5", 50, nil},
		{"0.05", 5, nil},
		{"5", 500, nil},
		{"007", 700, nil},
		{"0", 0, nil},
		{"1.000", 0, domain.ErrCasasDecimais}, // um só separador é sempre decimal
		{"1.500", 0, domain.ErrCasasDecimais},
		{"12.345.678", 0, domain.ErrNumeroInvalido},
		{"1.250,5", 125050, nil}, // milhar só com os dois separadores
		{"12.345.678,9", 1234567890, nil},
		{"1250,5", 125050, nil},
		{"1,250.5", 0, domain.ErrNumeroInvalido},
		{"12.34,5", 0, domain.ErrNumeroInvalido},
		{"0.250,5", 0, domain.ErrNumeroInvalido},
		{"99.999,99", 9999999, nil},
		{"999.999,99", 99999999, nil},
		{"5,255", 0, domain.ErrCasasDecimais},
		{"5.255", 0, domain.ErrCasasDecimais},
		{"0.500", 0, domain.ErrCasasDecimais},
		{"", 0, domain.ErrNumeroInvalido},
		{"abc", 0, domain.ErrNumeroInvalido},
		{"5,", 0, domain.ErrNumeroInvalido},
		{",5", 0, domain.ErrNumeroInvalido},
		{"5,2,1", 0, domain.ErrNumeroInvalido},
		{"5.2.1", 0, domain.ErrNumeroInvalido},
		{"1.00,5", 0, domain.ErrNumeroInvalido},
		{"-5", 0, domain.ErrNumeroInvalido},
		{"+5", 0, domain.ErrNumeroInvalido},
		{"5 000", 0, domain.ErrNumeroInvalido},
		{"1e3", 0, domain.ErrNumeroInvalido},
		{"9999999999999", 0, domain.ErrNumeroGrande},
	}
	for _, c := range casos {
		t.Run(c.entrada, func(t *testing.T) {
			got, err := domain.ParseCentesimos(c.entrada)
			if !errors.Is(err, c.err) {
				t.Fatalf("erro = %v, quero %v", err, c.err)
			}
			if err == nil && got != c.want {
				t.Errorf("= %d, quero %d", got, c.want)
			}
		})
	}
}

// E11 — Formatação.
func TestCentesimos_String(t *testing.T) {
	casos := []struct {
		c    domain.Centesimos
		want string
	}{
		{520, "5,2"},
		{500, "5"},
		{125000, "1.250"},
		{520 + 335, "8,55"},
		{99999999, "999.999,99"},
		{0, "0"},
		{1, "0,01"},
		{50, "0,5"},
		{100000, "1.000"},
		{-520, "-5,2"},
	}
	for _, c := range casos {
		if got := c.c.String(); got != c.want {
			t.Errorf("%d.String() = %q, quero %q", c.c, got, c.want)
		}
		if c.c < 0 {
			continue
		}
		// O texto de Entrada (formulário de edição) volta ao mesmo valor.
		if volta, err := domain.ParseCentesimos(c.c.Entrada()); err != nil || volta != c.c {
			t.Errorf("ParseCentesimos(%q) = %d, %v; quero %d", c.c.Entrada(), volta, err, c.c)
		}
	}
	for c, want := range map[domain.Centesimos]string{200000: "2000", 520: "5,2", 99999999: "999999,99", 1: "0,01", 500: "5"} {
		if got := c.Entrada(); got != want {
			t.Errorf("%d.Entrada() = %q, quero %q", c, got, want)
		}
	}
	if got := domain.Centesimos(855).ComUnidade("km"); got != "8,55 km" {
		t.Errorf("ComUnidade = %q, quero \"8,55 km\"", got)
	}
	if got := domain.Centesimos(855).ComUnidade(""); got != "8,55" {
		t.Errorf("ComUnidade sem unidade = %q", got)
	}
}
