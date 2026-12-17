package views

import (
	"testing"

	"checkin/internal/domain"
)

func TestConfirmarExclusao_Perda(t *testing.T) {
	casos := []struct {
		dias int
		quer string
	}{
		{0, "Não dá para desfazer."},
		{1, "Isso apaga 1 dia de registro. Não dá para desfazer."},
		{37, "Isso apaga 37 dias de registro. Não dá para desfazer."},
		{1000, "Isso apaga 1.000 dias de registro. Não dá para desfazer."},
		{1234, "Isso apaga 1.234 dias de registro. Não dá para desfazer."},
	}
	for _, c := range casos {
		got := ConfirmarExclusao{Atividade: domain.Atividade{Nome: "Ler"}, Dias: c.dias}.perda()
		if got != c.quer {
			t.Errorf("perda(%d) = %q, quero %q", c.dias, got, c.quer)
		}
	}
}
