package handlers

import (
	"testing"

	"checkin/internal/domain"
)

// Todo modelo tem de ser aceito pelo domínio como qualquer entrada do usuário.
func TestModelos_PassamNaValidacao(t *testing.T) {
	if len(modelos) != 6 {
		t.Errorf("RF-05 tem 6 modelos; há %d", len(modelos))
	}
	vistos := map[string]bool{}
	for _, m := range modelos {
		if _, erros := domain.ValidarAtividade(m.Entrada); erros != nil {
			t.Errorf("modelo %q inválido: %v", m.Slug, erros)
		}
		if m.Slug == "" || vistos[m.Slug] {
			t.Errorf("slug vazio ou repetido: %q", m.Slug)
		}
		vistos[m.Slug] = true
	}
}

func TestModelos_MetasDosAtalhos(t *testing.T) {
	quero := map[string]string{
		"agua":     "2.000 ml por dia",
		"academia": "3x por semana",
		"corrida":  "5 km em seg, qua, sex",
		"estudar":  "60 min por dia",
		"ler":      "10 páginas por dia",
		"meditar":  "todo dia",
	}
	for _, a := range atalhosModelos {
		if a.Meta != quero[a.Slug] {
			t.Errorf("%s: meta = %q, quero %q", a.Slug, a.Meta, quero[a.Slug])
		}
	}
}

func TestFormNova_SlugDesconhecidoEhVazio(t *testing.T) {
	for _, slug := range []string{"", "nao-existe", "AGUA"} {
		f := formNova(slug)
		if f.Nome != "" || f.Modelo != "" || len(f.Atalhos) != len(modelos) {
			t.Errorf("formNova(%q) = %+v", slug, f)
		}
	}
}
