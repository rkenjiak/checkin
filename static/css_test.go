package static

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Os testes deste arquivo leem o app.css GERADO (o que o navegador recebe):
// a minificação não pode juntar regras que precisam ficar separadas.

func lerAppCSS(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("css/app.css")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// reRegra pega "seletores{declarações}" sem blocos aninhados.
var reRegra = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)

// Chrome/Safari usam ::-webkit-progress-*; Firefox, ::-moz-progress-bar. Um
// pseudo-elemento desconhecido invalida a regra inteira, então -webkit- e
// -moz- nunca podem dividir a mesma lista de seletores, e a barra "feita"
// precisa de verde nas duas.
func TestCSS_BarraProgressoFeitaNosDoisMotores(t *testing.T) {
	css := lerAppCSS(t)
	verdes := map[string]bool{}
	for _, m := range reRegra.FindAllStringSubmatch(css, -1) {
		sel, decl := m[1], m[2]
		temWebkit := strings.Contains(sel, "::-webkit-progress")
		temMoz := strings.Contains(sel, "::-moz-progress")
		if temWebkit && temMoz {
			t.Errorf("regra agrupa -webkit- e -moz- (o navegador descarta a regra toda): %s", sel)
		}
		if strings.Contains(sel, `.barra-progresso[data-estado=feito]`) && strings.Contains(decl, "--cor-sucesso") {
			if strings.Contains(sel, "::-webkit-progress-value") {
				verdes["webkit"] = true
			}
			if strings.Contains(sel, "::-moz-progress-bar") {
				verdes["moz"] = true
			}
		}
	}
	for _, motor := range []string{"webkit", "moz"} {
		if !verdes[motor] {
			t.Errorf("barra de progresso feita sem verde (--cor-sucesso) no %s", motor)
		}
	}
}

func TestCSS_ReducedMotionAnulaAnimacoesEEscalas(t *testing.T) {
	css := lerAppCSS(t)
	i := strings.Index(css, "prefers-reduced-motion:reduce")
	if i < 0 {
		t.Fatal("sem @media (prefers-reduced-motion: reduce)")
	}
	bloco := blocoBalanceado(css[i:])
	for _, s := range []string{
		"animation-duration:.01ms!important",
		"animation-iteration-count:1!important",
		"transition-duration:.01ms!important",
		".botao:active", ".botao-checkin:active", ".chip-rapido:active", "scale:none",
	} {
		if !strings.Contains(bloco, s) {
			t.Errorf("prefers-reduced-motion sem %q", s)
		}
	}
}

// blocoBalanceado devolve s do início até fechar a primeira chave aberta,
// para olhar só o conteúdo do @media e não o resto do arquivo.
func blocoBalanceado(s string) string {
	nivel := 0
	for i, r := range s {
		switch r {
		case '{':
			nivel++
		case '}':
			nivel--
			if nivel == 0 {
				return s[:i+1]
			}
		}
	}
	return s
}

// Formulário de atividade (docs/UX.md §3.6): os campos condicionais só somem
// dentro de @supports selector(:has(*)); sem suporte, tudo aparece.
func TestCSS_FormularioAtividadeCondicionalPorHas(t *testing.T) {
	css := lerAppCSS(t)
	i := strings.Index(css, "@supports selector(:has(*))")
	if i < 0 {
		t.Fatal("sem @supports selector(:has(*))")
	}
	bloco := blocoBalanceado(css[i:])
	for _, s := range []string{
		".form-atividade:not(:has(#tipo-contagem:checked,#tipo-quantidade:checked))",
		".form-atividade:has(#meta-sem:checked) .so-alvo",
		".form-atividade:not(:has(#meta-semanal:checked)) .so-xsemana",
		".form-atividade:not(:has(#meta-dias:checked)) .so-dias",
		".form-atividade:not(:has(#unidade-outra:checked)) .so-outra",
		".form-atividade .nota-condicional",
		"display:none",
	} {
		if !strings.Contains(bloco, s) {
			t.Errorf("@supports :has() sem %q", s)
		}
	}
	// Fora do @supports, nada de .so-* escondido (senão some sem :has()).
	fora := strings.Replace(css, bloco, "", 1)
	for _, m := range reRegra.FindAllStringSubmatch(fora, -1) {
		if strings.Contains(m[1], ".so-") && strings.Contains(m[2], "display:none") {
			t.Errorf("regra esconde campo condicional fora do @supports: %s", m[0])
		}
	}
}

// "Instale o CheckIn" (Conta) some no app instalado: a classe arbitrária do
// template precisa virar @media (display-mode: standalone) { display: none }.
func TestCSS_InstalarEscondidoNoModoStandalone(t *testing.T) {
	css := strings.ReplaceAll(lerAppCSS(t), "display-mode: standalone", "display-mode:standalone")
	// Pode haver mais de um @media standalone (ex.: overscroll em html/body).
	partes := strings.Split(css, "display-mode:standalone")
	if len(partes) < 2 {
		t.Fatal("app.css sem @media (display-mode: standalone)")
	}
	for _, resto := range partes[1:] {
		if strings.Contains(blocoBalanceado(resto), "display:none") {
			return
		}
	}
	t.Error("nenhuma regra standalone esconde o bloco de instalação")
}

// Auditoria de acessibilidade (CI-27, docs/UX.md §7):
//   - WCAG 2.4.11: o foco por Tab não fica atrás da barra inferior fixa do
//     celular nem da faixa "Editando…" presa no topo (scroll-padding);
//   - WCAG 1.4.4/1.4.10: com texto grande (zoom 200 %, fonte do sistema) e
//     320 px, palavra maior que a linha quebra (overflow-wrap) e os números
//     da página da atividade descem para a linha de baixo (auto-fit) em vez
//     de vazar da tela.
func TestCSS_TextoGrandeEFocoVisivel(t *testing.T) {
	css := lerAppCSS(t)
	declaracoes := func(trechoSeletor string) string {
		var todas []string
		for _, m := range reRegra.FindAllStringSubmatch(css, -1) {
			if strings.Contains(m[1], trechoSeletor) {
				todas = append(todas, m[2])
			}
		}
		return strings.Join(todas, ";")
	}
	casos := []struct {
		seletor, quer string
	}{
		{"body[data-barra-inferior]", "scroll-padding-bottom:calc(3.5rem"},
		{":has(.faixa-fixa)", "scroll-padding-top:calc(env(safe-area-inset-top) + 8rem)"},
		{"body", "overflow-wrap:break-word"},
		{".numeros", "grid-template-columns:repeat(auto-fit,minmax(min(100%,5.5rem),1fr))"},
		{".numero-rotulo", "overflow-wrap:break-word"},
		// Hoje (#127): com fonte grande o botão desce; o selo nunca fica sob ele.
		{".card-hoje", "flex-wrap:wrap"},
		// O gap em rem acompanha o -my-2 do corpo: o link não invade o botão.
		{".card-hoje", "gap:calc(var(--spacing) * 3)"},
		{".linha-sequencia .selo", "max-width:calc(100cqi + .5rem)"},
		{".vaga-selo", "max-width:100%"},
		{".card-hoje-corpo", "flex-basis:calc(var(--spacing) * 40)"},
		// O maior texto reserva a altura sem entrar no nome acessível.
		{".reserva-texto:after", "visibility:hidden"},
	}
	for _, c := range casos {
		if d := declaracoes(c.seletor); !strings.Contains(d, c.quer) {
			t.Errorf("regra de %q sem %q; declarações: %s", c.seletor, c.quer, d)
		}
	}
}

// Setas ‹ › da Hoje (#118, #128): 44 px em px (não crescem com a fonte), com o
// traço na borda dos cards; no PC, a › fica ao lado da ‹, com o ícone no centro.
func TestCSS_SetasDaHoje(t *testing.T) {
	css := lerAppCSS(t)
	regra := func(css, seletor string) string {
		for _, m := range reRegra.FindAllStringSubmatch(css, -1) {
			if m[1] == seletor {
				return m[2]
			}
		}
		t.Errorf("app.css sem a regra %q", seletor)
		return ""
	}
	const mediaPC = "@media (min-width:48rem){.botao-nav-proximo{"
	i := strings.Index(css, mediaPC)
	if i < 0 {
		t.Fatalf("app.css sem %q", mediaPC)
	}
	base, pc := css[:i], css[i+len("@media (min-width:48rem){"):]
	casos := []struct {
		css, seletor string
		quer         []string
	}{
		{base, ".botao-nav-dia", []string{"width:44px", "height:44px", "flex-shrink:0"}},
		{base, ".botao-nav-anterior", []string{"margin-left:-10px", "justify-content:flex-start"}},
		{base, ".botao-nav-anterior>svg", []string{"margin-left:calc(10px - .416667rem)"}},
		{base, ".botao-nav-proximo", []string{"margin-right:-10px", "justify-content:flex-end"}},
		{base, ".botao-nav-proximo>svg", []string{"margin-right:calc(10px - .416667rem)"}},
		{pc, ".botao-nav-proximo", []string{"justify-content:center", "margin-right:0"}},
		{pc, ".botao-nav-proximo>svg", []string{"margin-right:0"}},
	}
	for _, c := range casos {
		d := regra(c.css, c.seletor)
		for _, q := range c.quer {
			if !strings.Contains(d, q) {
				t.Errorf("regra %q sem %q; declarações: %s", c.seletor, q, d)
			}
		}
	}
}

// Troca de página (docs/UX.md §5.7): o fade entre documentos só existe em
// prefers-reduced-motion: no-preference (o * do bloco reduce não alcança os
// ::view-transition-*), com o cabeçalho e a barra inferior em grupos próprios.
func TestCSS_TransicaoDePaginaSoSemReducedMotion(t *testing.T) {
	css := lerAppCSS(t)
	i := strings.Index(css, "@media (prefers-reduced-motion:no-preference)")
	if i < 0 {
		t.Fatal("sem @media (prefers-reduced-motion: no-preference)")
	}
	bloco := blocoBalanceado(css[i:])
	for _, s := range []string{
		"@view-transition{navigation:auto}",
		"view-transition-name:cabecalho",
		"view-transition-name:barra-inferior",
		"animation-duration:.15s",
	} {
		if !strings.Contains(bloco, s) {
			t.Errorf("transição de página sem %q", s)
		}
	}
	if fora := strings.Replace(css, bloco, "", 1); strings.Contains(fora, "view-transition") {
		t.Error("view-transition fora do no-preference: animaria com reduced-motion")
	}
}

// Aba pendente (docs/UX.md §5.7): marcada como a atual, a anterior perde o
// destaque e o traço de espera só começa depois de 400 ms.
func TestCSS_AbaPendente(t *testing.T) {
	css := lerAppCSS(t)
	for _, s := range []string{
		":is([aria-current=page],[data-pendente],:active){color:var(--cor-marca-texto)}",
		"nav[data-navegando] :is(.aba-topo,.aba-inferior):not([data-pendente],:active){color:var(--cor-texto-secundario)}",
		"animation:.7s ease-in-out .4s infinite alternate both aba-espera",
	} {
		if !strings.Contains(css, s) {
			t.Errorf("app.css sem %q", s)
		}
	}
}

// O estado pendente é só visual: o app.js nunca escreve aria-current.
func TestAppJS_NaoAlteraAriaCurrent(t *testing.T) {
	b, err := os.ReadFile("js/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`(set|remove|toggle)Attribute\("aria-current"|ariaCurrent`).Match(b) {
		t.Error("app.js altera aria-current")
	}
}
