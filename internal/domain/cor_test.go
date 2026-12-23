package domain_test

import (
	"testing"

	"checkin/internal/domain"
)

func TestCores(t *testing.T) {
	if len(domain.Cores) != 9 || domain.Cores[0] != domain.CorPadrao {
		t.Fatalf("paleta = %v", domain.Cores)
	}
	vistos := map[string]bool{}
	for _, c := range domain.Cores {
		if !c.Valida() || c.OuPadrao() != c {
			t.Errorf("%s deveria ser válida", c)
		}
		if r := c.Rotulo(); r == string(c) || vistos[r] {
			t.Errorf("%s: rótulo %q ausente ou repetido", c, r)
		} else {
			vistos[r] = true
		}
	}
	for _, c := range []domain.Cor{"", "roxo", "AGUA", " agua"} {
		if c.Valida() || c.OuPadrao() != domain.CorPadrao {
			t.Errorf("%q deveria ser inválida e cair na padrão", c)
		}
	}
}

func TestValidarAtividade_Cor(t *testing.T) {
	validar := func(cor string) (domain.DadosAtividade, domain.ErrosValidacao) {
		return domain.ValidarAtividade(domain.EntradaAtividade{Nome: "Ler", Tipo: "SIM_NAO", ModoMeta: "DIARIA", Cor: cor})
	}
	for _, c := range domain.Cores {
		if d, erros := validar(string(c)); erros != nil || d.Cor != c {
			t.Errorf("%s: cor = %q, erros = %v", c, d.Cor, erros)
		}
	}
	if d, erros := validar(""); erros != nil || d.Cor != domain.CorPadrao {
		t.Errorf("sem cor: %q, %v; quero a padrão", d.Cor, erros)
	}
	for _, c := range []string{"roxo", "AGUA", " ", `agua"><script>`} {
		if _, erros := validar(c); len(erros) != 1 || erros["cor"] == "" {
			t.Errorf("%q: erros = %v; quero só o de cor", c, erros)
		}
	}
}
