package main

import (
	"strings"
	"testing"
)

const base = "https://github.com/dono/repo"

const semLancamentos = `# Changelog

## [Não lançado]

### Adicionado

- Primeira coisa.

[Não lançado]: https://github.com/dono/repo/compare/main...develop
`

func TestLancar_Primeira(t *testing.T) {
	got, err := lancar(semLancamentos, "0.1.0", "2026-12-15")
	if err != nil {
		t.Fatal(err)
	}
	want := `# Changelog

## [Não lançado]

## [0.1.0] - 2026-12-15

### Adicionado

- Primeira coisa.

[Não lançado]: ` + base + `/compare/v0.1.0...develop
[0.1.0]: ` + base + `/releases/tag/v0.1.0
`
	if got != want {
		t.Errorf("resultado:\n%s\nquero:\n%s", got, want)
	}

	if v, _ := ultimaVersao(got); v != "0.1.0" {
		t.Errorf("ultimaVersao = %q", v)
	}
	n, err := notas(got, "0.1.0")
	if err != nil || n != "### Adicionado\n\n- Primeira coisa." {
		t.Errorf("notas = %q, %v", n, err)
	}
}

func TestLancar_Segunda(t *testing.T) {
	v1, _ := lancar(semLancamentos, "0.1.0", "2026-12-15")
	comItem := strings.Replace(v1, "## [Não lançado]\n", "## [Não lançado]\n\n### Corrigido\n\n- Um bug.\n", 1)

	got, err := lancar(comItem, "0.1.1", "2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		"## [0.1.1] - 2026-12-20\n\n### Corrigido\n\n- Um bug.\n\n## [0.1.0] - 2026-12-15",
		"[Não lançado]: " + base + "/compare/v0.1.1...develop\n[0.1.1]: " + base + "/compare/v0.1.0...v0.1.1\n[0.1.0]: ",
	} {
		if !strings.Contains(got, s) {
			t.Errorf("deveria conter:\n%s\n---\nresultado:\n%s", s, got)
		}
	}
	if n, _ := notas(got, "0.1.1"); n != "### Corrigido\n\n- Um bug." {
		t.Errorf("notas 0.1.1 = %q", n)
	}
}

func TestLancar_Erros(t *testing.T) {
	v1, _ := lancar(semLancamentos, "0.1.0", "2026-12-15")
	casos := map[string]struct{ texto, versao, contem string }{
		"não semver":     {semLancamentos, "v1.0", "SemVer"},
		"não semver 2":   {semLancamentos, "1.0", "SemVer"},
		"menor/igual":    {v1, "0.1.0", "maior"},
		"seção vazia":    {v1, "0.2.0", "vazia"},
		"sem link final": {strings.Replace(semLancamentos, "[Não lançado]: ", "", 1), "0.1.0", "link"},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			_, err := lancar(c.texto, c.versao, "2026-12-15")
			if err == nil || !strings.Contains(err.Error(), c.contem) {
				t.Errorf("erro = %v, deveria conter %q", err, c.contem)
			}
		})
	}
}

func TestMaior(t *testing.T) {
	casos := []struct {
		a, b string
		want bool
	}{
		{"0.10.0", "0.9.9", true},
		{"1.0.0", "0.99.99", true},
		{"0.1.1", "0.1.1", false},
		{"0.1.0", "0.1.1", false},
	}
	for _, c := range casos {
		if got := maior(c.a, c.b); got != c.want {
			t.Errorf("maior(%s, %s) = %v", c.a, c.b, got)
		}
	}
}
