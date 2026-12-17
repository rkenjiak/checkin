package domain_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"checkin/internal/domain"
)

func TestDataCalendario_UsaFusoDeSaoPaulo(t *testing.T) {
	// 01:30 UTC do dia 16 ainda é dia 15 em São Paulo (UTC-3).
	instante := time.Date(2026, 12, 16, 1, 30, 0, 0, time.UTC)
	if got := domain.DataCalendario(instante); got != "2026-12-15" {
		t.Errorf("DataCalendario = %q, quero 2026-12-15", got)
	}
	if got := domain.FormatarDataBR(instante); got != "15/12/2026" {
		t.Errorf("FormatarDataBR = %q, quero 15/12/2026", got)
	}
}

func TestData(t *testing.T) {
	// E2: 23h59 de 16/12 em SP (02h59 de 17/12 em UTC) é 16/12.
	d := domain.DataDe(time.Date(2026, 12, 17, 2, 59, 0, 0, time.UTC))
	if d != domain.NovaData(2026, time.December, 16) {
		t.Fatalf("DataDe = %v, quero 2026-12-16", d)
	}
	if d.String() != "2026-12-16" || d.FormatarBR() != "16/12/2026" {
		t.Errorf("formatos: %q, %q", d.String(), d.FormatarBR())
	}
	if d.DiaSemana() != time.Wednesday {
		t.Errorf("DiaSemana = %v, quero quarta", d.DiaSemana())
	}

	lida, err := domain.ParseData("2026-12-16")
	if err != nil || lida != d {
		t.Fatalf("ParseData = %v, %v", lida, err)
	}
	for _, ruim := range []string{"", "16/12/2026", "2026-13-01", "2026-02-30"} {
		if _, err := domain.ParseData(ruim); err == nil {
			t.Errorf("ParseData(%q) deveria falhar", ruim)
		}
	}

	// Virada de ano.
	if got := domain.NovaData(2026, time.December, 29).SomarDias(4); got != domain.NovaData(2027, time.January, 2) {
		t.Errorf("SomarDias = %v", got)
	}
	if !d.Antes(d.SomarDias(1)) || !d.Depois(d.SomarDias(-1)) || d.Antes(d) {
		t.Error("Antes/Depois incoerentes")
	}
	if !(domain.Data{}).Zero() || d.Zero() || (domain.Data{}).String() != "" {
		t.Error("Zero incoerente")
	}
}

func TestChaveNome(t *testing.T) {
	casos := map[string]string{
		"ÁGUA":            "agua",
		"água":            "agua",
		"  Beber   Água ": "beber agua",
		"Questões":        "questoes",
		"Açaí com PÃO":    "acai com pao",
		"Über":            "uber",
		"ler 10 páginas":  "ler 10 paginas",
	}
	for entrada, want := range casos {
		if got := domain.ChaveNome(entrada); got != want {
			t.Errorf("ChaveNome(%q) = %q, quero %q", entrada, got, want)
		}
	}
}

// RN-01: nenhuma função de internal/domain lê o relógio (time.Now, time.Since,
// time.Until). Quem chama passa o instante ou a data.
func TestDominioNaoLeORelogio(t *testing.T) {
	arquivos, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, arq := range arquivos {
		if strings.HasSuffix(arq, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, arq, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "time" {
				switch sel.Sel.Name {
				case "Now", "Since", "Until":
					t.Errorf("%s: domínio não pode chamar time.%s", fset.Position(sel.Pos()), sel.Sel.Name)
				}
			}
			return true
		})
	}
}
