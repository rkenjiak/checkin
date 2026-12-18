package static

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Os testes deste arquivo leem a fonte do Tailwind (css/tailwind.css), não o
// app.css gerado: os tokens --cor-* são a fonte de verdade da paleta
// "Caderno Vivo" (docs/IDENTIDADE_VISUAL.md §3).

const arquivoTailwind = "css/tailwind.css"

// Mínimos WCAG 2.x: texto 4,5:1; bordas, ícones e estados 3:1.
const (
	minTexto    = 4.5
	minNaoTexto = 3.0
)

// paresContraste é a tabela de IDENTIDADE_VISUAL §3.3 (frente, fundo, mínimo),
// verificada nos modos claro e escuro.
var paresContraste = []struct {
	frente, fundo string
	minimo        float64
}{
	{"texto", "fundo", minTexto},
	{"texto", "superficie", minTexto},
	{"texto", "superficie-sutil", minTexto},
	{"texto-secundario", "fundo", minTexto},
	{"texto-secundario", "superficie", minTexto},
	{"texto-secundario", "superficie-sutil", minTexto},
	{"texto-suave", "fundo", minTexto},
	{"texto-suave", "superficie", minTexto},
	{"texto-suave", "superficie-sutil", minTexto},
	{"sobre-marca", "marca", minTexto},
	{"sobre-marca", "marca-hover", minTexto},
	{"marca-texto", "superficie", minTexto},
	{"marca-texto", "fundo", minTexto},
	{"marca-texto", "marca-suave", minTexto},
	{"sobre-marca", "sucesso", minTexto},
	{"sucesso-texto", "sucesso-suave", minTexto},
	{"sucesso-texto", "superficie", minTexto},
	{"parcial-texto", "parcial-suave", minTexto},
	{"pendente-texto", "pendente-suave", minTexto},
	{"perigo-texto", "perigo-suave", minTexto},
	{"perigo-texto", "superficie", minTexto},
	{"sobre-marca", "perigo", minTexto},
	{"aviso-texto", "aviso-suave", minTexto},
	{"marca-texto", "aviso-suave", minTexto},
	{"borda-forte", "superficie", minNaoTexto},
	{"borda-forte", "fundo", minNaoTexto},
	{"borda-forte", "superficie-sutil", minNaoTexto},
	{"marca", "superficie", minNaoTexto},
	{"marca", "fundo", minNaoTexto},
	{"sucesso", "superficie", minNaoTexto},
	{"parcial", "superficie", minNaoTexto},
	{"parcial", "parcial-suave", minNaoTexto},
	{"marca", "superficie-sutil", minNaoTexto},
	{"sucesso", "superficie-sutil", minNaoTexto},
}

// cor é um token convertido: os componentes sRGB lineares (0–1) e o hex
// anotado no comentário da linha (pode faltar).
type cor struct {
	r, g, b    float64
	hexAnotado string
	declaracao string
}

var (
	// --cor-nome: oklch(L% C H); /* #RRGGBB … */
	reToken  = regexp.MustCompile(`--cor-([a-z-]+):\s*oklch\(\s*([\d.]+)%\s+([\d.]+)\s+([\d.]+)\s*\)\s*;\s*(?:/\*\s*(#[0-9A-Fa-f]{6}))?`)
	reEscuro = regexp.MustCompile(`@media\s*\(\s*prefers-color-scheme:\s*dark\s*\)\s*\{`)
)

// lerTokens separa os --cor-* do :root (claro) e do bloco
// @media (prefers-color-scheme: dark) (escuro).
func lerTokens(t *testing.T) (claro, escuro map[string]cor) {
	t.Helper()
	css, err := os.ReadFile(arquivoTailwind)
	if err != nil {
		t.Fatalf("lendo %s: %v", arquivoTailwind, err)
	}
	texto := string(css)

	locEscuro := reEscuro.FindStringIndex(texto)
	if locEscuro == nil {
		t.Fatalf("%s sem bloco @media (prefers-color-scheme: dark)", arquivoTailwind)
	}
	fimEscuro := fimDoBloco(texto, locEscuro[1])
	if fimEscuro < 0 {
		t.Fatalf("%s: bloco escuro sem fechamento", arquivoTailwind)
	}

	claro = extrairTokens(t, texto[:locEscuro[0]])
	escuro = extrairTokens(t, texto[locEscuro[1]:fimEscuro])
	return claro, escuro
}

// fimDoBloco devolve o índice da chave que fecha o bloco aberto antes de inicio.
func fimDoBloco(s string, inicio int) int {
	nivel := 1
	for i := inicio; i < len(s); i++ {
		switch s[i] {
		case '{':
			nivel++
		case '}':
			nivel--
			if nivel == 0 {
				return i
			}
		}
	}
	return -1
}

func extrairTokens(t *testing.T, trecho string) map[string]cor {
	t.Helper()
	tokens := map[string]cor{}
	for _, m := range reToken.FindAllStringSubmatch(trecho, -1) {
		l := numero(t, m[2]) / 100
		c := numero(t, m[3])
		h := numero(t, m[4])
		r, g, b := oklchParaSRGBLinear(l, c, h)
		tokens[m[1]] = cor{r: r, g: g, b: b, hexAnotado: strings.ToUpper(m[5]), declaracao: strings.TrimSpace(m[0])}
	}
	return tokens
}

func numero(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatalf("número inválido %q: %v", s, err)
	}
	return v
}

// oklchParaSRGBLinear converte OKLCH (L 0–1, C, H em graus) para sRGB linear,
// limitado a 0–1 (Björn Ottosson, "A perceptual color space for image processing").
func oklchParaSRGBLinear(l, c, h float64) (r, g, b float64) {
	rad := h * math.Pi / 180
	a := c * math.Cos(rad)
	bb := c * math.Sin(rad)

	l1 := l + 0.3963377774*a + 0.2158037573*bb
	m1 := l - 0.1055613458*a - 0.0638541728*bb
	s1 := l - 0.0894841775*a - 1.2914855480*bb
	l3, m3, s3 := l1*l1*l1, m1*m1*m1, s1*s1*s1

	r = +4.0767416621*l3 - 3.3077115913*m3 + 0.2309699292*s3
	g = -1.2684380046*l3 + 2.6097574011*m3 - 0.3413193965*s3
	b = -0.0041960863*l3 - 0.7034186147*m3 + 1.7076147010*s3
	return limitar(r), limitar(g), limitar(b)
}

func limitar(v float64) float64 { return math.Min(1, math.Max(0, v)) }

// luminancia relativa WCAG a partir do sRGB linear.
func (c cor) luminancia() float64 { return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b }

func (c cor) hex() string {
	canal := func(v float64) int {
		var s float64
		if v <= 0.0031308 {
			s = 12.92 * v
		} else {
			s = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		return int(math.Round(s * 255))
	}
	return fmt.Sprintf("#%02X%02X%02X", canal(c.r), canal(c.g), canal(c.b))
}

func razaoContraste(a, b cor) float64 {
	la, lb := a.luminancia(), b.luminancia()
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestContraste_TokensCadernoVivo(t *testing.T) {
	claro, escuro := lerTokens(t)
	for _, modo := range []struct {
		nome   string
		tokens map[string]cor
	}{{"claro", claro}, {"escuro", escuro}} {
		for _, p := range paresContraste {
			nome := fmt.Sprintf("%s/%s sobre %s", modo.nome, p.frente, p.fundo)
			t.Run(nome, func(t *testing.T) {
				frente, ok1 := modo.tokens[p.frente]
				fundo, ok2 := modo.tokens[p.fundo]
				if !ok1 || !ok2 {
					t.Fatalf("token ausente no modo %s (--cor-%s: %v, --cor-%s: %v)", modo.nome, p.frente, ok1, p.fundo, ok2)
				}
				if r := razaoContraste(frente, fundo); r < p.minimo {
					t.Errorf("contraste %.2f:1 abaixo do mínimo %.1f:1\n  %s\n  %s", r, p.minimo, frente.declaracao, fundo.declaracao)
				}
			})
		}
	}
}

// Os dois modos definem o mesmo conjunto de tokens: esquecer um no escuro
// faria a cor clara vazar para o modo noturno.
func TestContraste_ModosComMesmosTokens(t *testing.T) {
	claro, escuro := lerTokens(t)
	if len(claro) == 0 {
		t.Fatal("nenhum --cor-* encontrado no :root")
	}
	for nome := range claro {
		if _, ok := escuro[nome]; !ok {
			t.Errorf("--cor-%s não tem valor no modo escuro", nome)
		}
	}
	for nome := range escuro {
		if _, ok := claro[nome]; !ok {
			t.Errorf("--cor-%s só existe no modo escuro", nome)
		}
	}
}

// O hex anotado em cada token (e usado no <meta name="theme-color">) tem de
// corresponder ao OKLCH real, com folga de 1 por canal pelo arredondamento.
func TestContraste_HexAnotadoConfere(t *testing.T) {
	claro, escuro := lerTokens(t)
	for modo, tokens := range map[string]map[string]cor{"claro": claro, "escuro": escuro} {
		for nome, c := range tokens {
			if c.hexAnotado == "" {
				continue
			}
			if !hexProximo(c.hex(), c.hexAnotado) {
				t.Errorf("%s --cor-%s: OKLCH dá %s, comentário diz %s", modo, nome, c.hex(), c.hexAnotado)
			}
		}
	}
	if got := claro["fundo"].hex(); got != "#FAF7F1" {
		t.Errorf("--cor-fundo claro = %s; o theme-color do layout usa #FAF7F1", got)
	}
	if got := escuro["fundo"].hex(); got != "#15120F" {
		t.Errorf("--cor-fundo escuro = %s; o theme-color do layout usa #15120F", got)
	}
}

func hexProximo(a, b string) bool {
	for i := 1; i < 7; i += 2 {
		x, _ := strconv.ParseUint(a[i:i+2], 16, 8)
		y, _ := strconv.ParseUint(b[i:i+2], 16, 8)
		if d := int(x) - int(y); d < -1 || d > 1 {
			return false
		}
	}
	return true
}

// Escuro só por prefers-color-scheme (IDENTIDADE_VISUAL §12): nada de
// seletor de tema, cookie ou data-tema; e a paleta padrão do Tailwind fica de fora.
func TestTailwind_TemaAutomaticoSemPaletaPadrao(t *testing.T) {
	css, err := os.ReadFile(arquivoTailwind)
	if err != nil {
		t.Fatal(err)
	}
	texto := string(css)
	for _, obrigatorio := range []string{"color-scheme: light dark", "--color-*: initial", "@theme inline"} {
		if !strings.Contains(texto, obrigatorio) {
			t.Errorf("%s deveria conter %q", arquivoTailwind, obrigatorio)
		}
	}
	for _, proibido := range []string{"[data-tema", "@font-face", "@custom-variant dark"} {
		if strings.Contains(texto, proibido) {
			t.Errorf("%s não deveria conter %q", arquivoTailwind, proibido)
		}
	}
}
