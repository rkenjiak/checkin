package domain_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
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
// time.Until), nem usando alias ou dot-import de "time". Quem chama passa o
// instante ou a data.
func TestDominioNaoLeORelogio(t *testing.T) {
	fset := token.NewFileSet()
	analisados := 0
	err := filepath.WalkDir(".", func(caminho string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(caminho, ".go") || strings.HasSuffix(caminho, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, caminho, nil, 0)
		if err != nil {
			return err
		}
		analisados++
		for _, v := range violacoesRelogio(fset, f) {
			t.Errorf("%s: domínio não pode ler o relógio (%s)", v.pos, v.chamada)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if analisados == 0 {
		t.Fatal("nenhum arquivo de produção encontrado em internal/domain")
	}
}

type violacaoRelogio struct {
	pos     token.Position
	chamada string
}

// violacoesRelogio inspeciona a AST de um arquivo Go e lista qualquer uso de
// time.Now, time.Since ou time.Until (com nome padrão ou alias), além de
// proibir dot-import de "time" (que esconderia chamadas sem qualificador).
func violacoesRelogio(fset *token.FileSet, f *ast.File) []violacaoRelogio {
	aliases := map[string]bool{}
	var violacoes []violacaoRelogio
	for _, imp := range f.Imports {
		caminho, err := strconv.Unquote(imp.Path.Value)
		if err != nil || caminho != "time" {
			continue
		}
		switch {
		case imp.Name == nil:
			aliases["time"] = true
		case imp.Name.Name == "_":
			// blank import (ex.: só inicialização) não expõe identificadores
		case imp.Name.Name == ".":
			violacoes = append(violacoes, violacaoRelogio{
				pos:     fset.Position(imp.Pos()),
				chamada: `import . "time"`,
			})
		default:
			aliases[imp.Name.Name] = true
		}
	}
	if len(aliases) == 0 {
		return violacoes
	}

	proibido := func(nome string) bool {
		return nome == "Now" || nome == "Since" || nome == "Until"
	}

	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if pkg, ok := sel.X.(*ast.Ident); ok && aliases[pkg.Name] && proibido(sel.Sel.Name) {
			violacoes = append(violacoes, violacaoRelogio{
				pos:     fset.Position(sel.Pos()),
				chamada: pkg.Name + "." + sel.Sel.Name,
			})
		}
		return true
	})
	return violacoes
}

func TestViolacoesRelogio_DetectaUsos(t *testing.T) {
	casos := []struct {
		nome  string
		fonte string
		quero int
	}{
		{"limpo com time.Date", `package p; import "time"; var _ = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)`, 0},
		{"time.Now direto", `package p; import "time"; var _ = time.Now()`, 1},
		{"time.Now encadeado", `package p; import "time"; var _ = time.Now().In(time.UTC).Format("2006-01-02")`, 1},
		{"time.Now como valor de função", `package p; import "time"; var _ = time.Now`, 1},
		{"time.Since e time.Until", `package p; import "time"; func f(t time.Time) { _ = time.Since(t); _ = time.Until(t) }`, 2},
		{"import com alias", `package p; import rel "time"; var _ = rel.Now().Unix()`, 1},
		{"dot-import proibido", `package p; import . "time"; var _ = Now()`, 1},
		{"outro pacote com método Now", `package p; import "fmt"; var _ = fmt.Sprint; type s struct{}; func (s) Now() {}`, 0},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, "teste.go", c.fonte, 0)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(violacoesRelogio(fset, f)); got != c.quero {
				t.Errorf("violações = %d, quero %d", got, c.quero)
			}
		})
	}
}
