package static

import (
	"math"
	"os"
	"regexp"
	"strings"
	"testing"

	"checkin/internal/domain"
)

// Cor por atividade (CI-30, docs/IDENTIDADE_VISUAL.md §10): cada slug de
// domain.Cores tem os quatro --destaque* num bloco claro e num escuro.

// paresCor são os pares de cada cor. Sem --: token do tema (--cor-*).
var paresCor = []struct {
	frente, fundo string
	minimo        float64
}{
	{"cor-sobre-marca", "destaque", minTexto},            // chip do card e ✓ da amostra
	{"cor-sobre-marca", "destaque-hover", minTexto},      // chip em hover
	{"destaque-texto", "destaque-suave", minTexto},       // selo, chip da folha em hover, opção marcada
	{"destaque-texto", "cor-superficie", minTexto},       // chama e coroa dos números
	{"destaque", "cor-superficie", minNaoTexto},          // faixa do card, amostra
	{"destaque", "cor-superficie-sutil", minNaoTexto},    // barra vs. trilho
	{"destaque", "cor-fundo", minNaoTexto},               // borda da opção marcada
	{"destaque", "destaque-suave", minNaoTexto},          // amostra na opção marcada
	{"destaque-texto", "cor-superficie-sutil", minTexto}, // chip da folha, antes do fundo mudar
}

var (
	reBlocoCor = regexp.MustCompile(`\[data-cor="([a-z]+)"\]\s*\{([^{}]*)\}`)
	reDestaque = regexp.MustCompile(`--(destaque(?:-[a-z]+)?):\s*(?:oklch\(\s*([\d.]+)%\s+([\d.]+)\s+([\d.]+)\s*\)|var\(--(cor-[a-z-]+)\))\s*;(?:\s*/\*\s*(#[0-9A-Fa-f]{6}))?`)
)

type corAtividade struct {
	tokens map[string]cor // "destaque", "destaque-suave", "cor-fundo"…
	matiz  float64        // da base
}

// lerCores devolve as cores por slug, de um modo; tema são os --cor-* dele.
func lerCores(t *testing.T, trecho string, tema map[string]cor) map[string]corAtividade {
	t.Helper()
	out := map[string]corAtividade{}
	for _, b := range reBlocoCor.FindAllStringSubmatch(trecho, -1) {
		if _, repetido := out[b[1]]; repetido {
			t.Errorf("bloco repetido: %s", b[1])
		}
		c := corAtividade{tokens: map[string]cor{}, matiz: -1}
		for nome, v := range tema {
			c.tokens["cor-"+nome] = v
		}
		for _, m := range reDestaque.FindAllStringSubmatch(b[2], -1) {
			if m[5] != "" {
				v, ok := c.tokens[m[5]]
				if !ok {
					t.Fatalf("%s usa --%s, que não existe", b[1], m[5])
				}
				c.tokens[m[1]] = v
				continue
			}
			h := numero(t, m[4])
			r, g, bl := oklchParaSRGBLinear(numero(t, m[2])/100, numero(t, m[3]), h)
			v := cor{r: r, g: g, b: bl, declaracao: m[0]}
			if m[6] == "" || !hexProximo(v.hex(), strings.ToUpper(m[6])) {
				t.Errorf("%s --%s: OKLCH dá %s, comentário diz %q", b[1], m[1], v.hex(), m[6])
			}
			c.tokens[m[1]] = v
			if m[1] == "destaque" {
				c.matiz = h
			}
		}
		out[b[1]] = c
	}
	return out
}

func coresPorModo(t *testing.T) map[string]map[string]corAtividade {
	t.Helper()
	b, err := os.ReadFile(arquivoTailwind)
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	temaClaro, temaEscuro := lerTokens(t)
	var trechoEscuro strings.Builder
	trechoClaro := css
	for _, loc := range reEscuro.FindAllStringIndex(css, -1) {
		bloco := css[loc[1]:fimDoBloco(css, loc[1])]
		trechoEscuro.WriteString(bloco)
		trechoClaro = strings.Replace(trechoClaro, bloco, "", 1)
	}
	return map[string]map[string]corAtividade{
		"claro":  lerCores(t, trechoClaro, temaClaro),
		"escuro": lerCores(t, trechoEscuro.String(), temaEscuro),
	}
}

func TestCores_ContrasteNosDoisModos(t *testing.T) {
	for modo, cores := range coresPorModo(t) {
		if len(cores) != len(domain.Cores) {
			t.Errorf("%s: %d blocos [data-cor], quero %d", modo, len(cores), len(domain.Cores))
		}
		for _, slug := range domain.Cores {
			c, ok := cores[string(slug)]
			if !ok {
				t.Errorf("%s: sem bloco para %s", modo, slug)
				continue
			}
			for _, p := range paresCor {
				frente, ok1 := c.tokens[p.frente]
				fundo, ok2 := c.tokens[p.fundo]
				if !ok1 || !ok2 {
					t.Errorf("%s/%s: falta --%s (%v) ou --%s (%v)", modo, slug, p.frente, ok1, p.fundo, ok2)
					continue
				}
				if r := razaoContraste(frente, fundo); r < p.minimo {
					t.Errorf("%s/%s: %s sobre %s = %.2f:1, mínimo %.1f:1", modo, slug, p.frente, p.fundo, r, p.minimo)
				}
			}
		}
	}
}

// Quem não escolhe cor vê o mesmo de antes: terracota são os tokens da marca.
func TestCores_TerracotaEhAMarca(t *testing.T) {
	for modo, cores := range coresPorModo(t) {
		c := cores[string(domain.CorPadrao)]
		for _, sufixo := range []string{"", "-hover", "-suave", "-texto"} {
			if c.tokens["destaque"+sufixo] != c.tokens["cor-marca"+sufixo] {
				t.Errorf("%s: --destaque%s de terracota ≠ --cor-marca%s", modo, sufixo, sufixo)
			}
		}
	}
}

// Verde é "feito": nenhuma cor pode ter o matiz de --cor-sucesso, nem repetir
// o de outra (grafite é neutro).
func TestCores_MatizesDistintos(t *testing.T) {
	const minimo = 15.0
	b, err := os.ReadFile(arquivoTailwind)
	if err != nil {
		t.Fatal(err)
	}
	sucessos := regexp.MustCompile(`--cor-sucesso:\s*oklch\([\d.]+% [\d.]+ ([\d.]+)\)`).FindAllStringSubmatch(string(b), -1)
	if len(sucessos) != 2 {
		t.Fatalf("--cor-sucesso em %d modos", len(sucessos))
	}
	distancia := func(a, b float64) float64 {
		d := math.Abs(a - b)
		return math.Min(d, 360-d)
	}
	for modo, cores := range coresPorModo(t) {
		matizes := map[string]float64{}
		for slug, c := range cores {
			if slug != string(domain.CorPadrao) && slug != "grafite" {
				matizes[slug] = c.matiz
			}
		}
		for slug, h := range matizes {
			for _, s := range sucessos {
				if d := distancia(h, numero(t, s[1])); d < minimo {
					t.Errorf("%s: %s a %.0f° de --cor-sucesso, mínimo %.0f°", modo, slug, d, minimo)
				}
			}
			for outro, g := range matizes {
				if outro != slug && distancia(h, g) < minimo {
					t.Errorf("%s: %s e %s com matiz quase igual", modo, slug, outro)
				}
			}
		}
	}
}

// O app.css gerado tem os blocos dos dois modos (o que o navegador recebe).
func TestCSS_CoresGeradas(t *testing.T) {
	css := lerAppCSS(t)
	for _, slug := range domain.Cores {
		if n := strings.Count(css, "[data-cor="+string(slug)+"]{--destaque:"); n != 2 {
			t.Errorf("%s: %d blocos no app.css, quero 2 (claro e escuro)", slug, n)
		}
	}
}
