package views

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"

	"checkin/internal/app"
	"checkin/internal/domain"
)

func renderizar(t *testing.T, c templ.Component) string {
	t.Helper()
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// vitrine usa todos os componentes base, em todas as variações, para os
// testes de CSP e de alvo de toque valerem também para o que ainda não está
// em nenhuma tela.
func vitrine() templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		p := Pagina{Titulo: "Vitrine"}
		filhos := templ.Join(
			Botao(OpBotao{Variante: BotaoPrimario}),
			Botao(OpBotao{Variante: BotaoSecundario, Href: "/x"}),
			Botao(OpBotao{Variante: BotaoPerigo, Tipo: "button"}),
			Botao(OpBotao{Variante: BotaoFantasma}),
			Campo(OpCampo{ID: "c", Nome: "c", Rotulo: "C", Erro: "Erro", Dica: "Dica"}),
			Grupo(OpCampo{ID: "g", Rotulo: "G", Nota: "opcional", Erro: "Erro"}),
			Marcador(OpMarcador{Nome: "m", Valor: "1", Rotulo: "S", RotuloAcessivel: "segunda", Marcado: true, Invalido: true}),
			Marcador(OpMarcador{Tipo: "radio", Nome: "r", Valor: "a", Rotulo: "A"}),
			Opcao(OpOpcao{Variante: OpcaoCartao, Nome: "o", Valor: "1", Rotulo: "Um", Descricao: "Primeiro", Marcado: true}),
			Opcao(OpOpcao{Variante: OpcaoSegmento, Nome: "o", Valor: "2", Rotulo: "Dois", Desativado: true}),
			Opcao(OpOpcao{Nome: "o", Valor: "3", Rotulo: "Três"}),
			Opcao(OpOpcao{Variante: OpcaoDia, Tipo: "checkbox", Nome: "d", Valor: "1", Rotulo: "S", Marcado: true, Atributos: templ.Attributes{"aria-label": "segunda-feira"}}),
			ErroFormulario("Erro geral"),
			Cartao(""),
			Selo(SeloSucesso), Selo(SeloParcial), Selo(SeloPendente), Selo(SeloMarca),
			ChipRapido(OpChip{Rotulo: "+250 ml", RotuloAcessivel: "Adicionar 250 ml", Primario: true}),
			ChipRapido(OpChip{Rotulo: "+5"}),
			BotaoCheckin(OpCheckin{Rotulo: "Feita hoje", Feito: true}),
			BotaoCheckin(OpCheckin{Rotulo: "Feita hoje"}),
			BarraProgresso(3, 8), BarraProgresso(8, 8),
			Aviso(OpAviso{Tipo: AvisoErro, Mensagem: "Falhou"}),
			EstadoVazio(OpEstadoVazio{Icone: IconeList("size-6"), Titulo: "Vazio", Texto: "Nada aqui"}),
		)
		return Base(p).Render(templ.WithChildren(ctx, filhos), w)
	})
}

// paginas são todas as telas (e fragmentos htmx) do app, em estados variados.
func paginas() map[string]templ.Component {
	usuario := &domain.Usuario{ID: 1, Nome: "Ana Souza", Email: "ana@exemplo.com"}
	p := Pagina{Titulo: "Atividades", Usuario: usuario, PodeSair: true}
	atividades := []domain.Atividade{
		{ID: 1, Nome: "Academia", Descricao: "Treino", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiasFixos,
			DiasSemana: domain.BitDia(time.Monday) | domain.BitDia(time.Thursday), CriadoEm: time.Now()},
		{ID: 2, Nome: "Beber água", Tipo: domain.TipoQuantidade, Unidade: "ml", ModoMeta: domain.MetaDiaria,
			AlvoDia: 200000, ValoresRapidos: domain.ValoresRapidos{25000, 50000}, CriadoEm: time.Now()},
	}
	dia16 := domain.NovaData(2026, 12, 16)
	hoje := domain.MontarHoje(append(atividades,
		domain.Atividade{ID: 3, Nome: "Meditar", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria, AlvoDia: 100},
		domain.Atividade{ID: 4, Nome: "Yoga", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaSemanal, AlvoDia: 100, VezesSemana: 3},
		// Contagem com valor > 0 ([−] visível) e Quantidade sem valores rápidos
		// (campo no card), com detalhe (X por semana e Sem meta).
		domain.Atividade{ID: 5, Nome: "Questões", Tipo: domain.TipoContagem, Unidade: "questões", ModoMeta: domain.MetaSemanal,
			AlvoDia: 1000, VezesSemana: 3, ValoresRapidos: domain.ValoresRapidos{500, 1000}},
		domain.Atividade{ID: 6, Nome: "Corrida", Tipo: domain.TipoQuantidade, Unidade: "quilômetros percorridos", ModoMeta: domain.MetaSemMeta},
		domain.Atividade{ID: 7, Nome: "Copos", Tipo: domain.TipoContagem, ModoMeta: domain.MetaDiaria, AlvoDia: 800},
	), map[int64]domain.Registros{3: {dia16: 100}, 5: {dia16: 300}, 6: {dia16: 520}, 7: {dia16: 200}, 2: {dia16: 125000}}, nil, dia16, dia16)
	dia15 := domain.NovaData(2026, 12, 15)
	reg := func(id int64, acao string, v domain.Centesimos, dia domain.Data, f domain.Fechamento) OpRegistro {
		c, _ := hoje.Card(id)
		return OpRegistro{Atividade: c.Atividade, Acao: acao, Valor: v, Dia: dia, Hoje: dia16, Fechou: f}
	}
	pr := Pagina{Titulo: "Registrar", Usuario: usuario}
	erroValor := OpValor{Digitado: "5,255", Erro: "Use no máximo 2 casas decimais."}
	comErros := FormVazio()
	comErros.Erros = domain.ErrosValidacao{
		"nome": "Informe o nome.", "alvo_dia": "Inválido.", "valores_rapidos": "Inválidos.",
		"dias_semana": "Escolha um dia.", domain.CampoGeral: "Falhou.",
	}
	edicao := FormDeAtividade(atividades[1])
	edicao.Erros = domain.ErrosValidacao{"nome": "Já existe."}
	pf := Pagina{Titulo: "Nova atividade", Usuario: usuario, PodeSair: true}
	comModelos := FormVazio()
	comModelos.Atalhos = []AtalhoModelo{{Slug: "a", Nome: "Água", Meta: "2.000 ml por dia"}, {Slug: "b", Nome: "Ler", Meta: "todo dia"}}
	comModelos.Modelo = "a"
	arquivada := atividades[0]
	arquivada.ArquivadaEm = time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	nomeArquivado := FormVazio()
	nomeArquivado.Erros = domain.ErrosValidacao{"nome": domain.ErrNomeArquivado.Mensagem}

	usuarioAdmin := &domain.Usuario{ID: 1, Nome: "Ana Souza", Email: "ana@exemplo.com", Admin: true}
	pAdmin := Pagina{Titulo: "Administração", Usuario: usuarioAdmin, PodeSair: true, Aba: AbaConta}
	emailBia := domain.EmailAutorizado{
		ID: 1, Email: "bia@exemplo.com", AdicionadoPor: "ana@exemplo.com",
		CriadoEm:      time.Date(2026, 12, 17, 15, 0, 0, 0, time.UTC),
		PrimeiroLogin: time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC),
		UltimoLogin:   time.Date(2027, 1, 2, 15, 0, 0, 0, time.UTC),
	}
	emailCaio := domain.EmailAutorizado{
		ID: 2, Email: "caio@exemplo.com", AdicionadoPor: "ana@exemplo.com",
		CriadoEm: time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC),
	}
	dadosAdmin := DadosAdmin{
		Admins:      []string{"ana@exemplo.com"},
		Legado:      []string{"legado@exemplo.com"},
		Autorizados: []domain.EmailAutorizado{emailBia, emailCaio},
	}
	dadosAdminErro := dadosAdmin
	dadosAdminErro.Form = FormAdminEmail{Email: "invalido", Erro: "Informe um e-mail válido."}

	return map[string]templ.Component{
		"atividades vazia":     PaginaAtividades(p, nil, 0),
		"atividades com itens": PaginaAtividades(p, atividades, 3),
		"só arquivadas":        PaginaAtividades(p, nil, 1),
		"resumo da semana": PaginaResumo(p, OpResumo{Hoje: dia16, Resumo: app.ResumoSemana{Segunda: domain.NovaData(2026, 12, 14), Atividades: []app.AtividadeNaSemana{
			{Atividade: atividades[1], Resumo: domain.ResumoSemana{Meta: domain.Meta{Modo: domain.MetaDiaria}, Iniciada: true, EmAndamento: true, Feitos: 2, Exigidos: 3, DiasComRegistro: 2, Total: 400000}},
			{Atividade: arquivada, Resumo: domain.ResumoSemana{Meta: domain.Meta{Modo: domain.MetaSemanal}, Iniciada: true, Feitos: 3, Exigidos: 3, Cumprida: true, DiasComRegistro: 3}},
		}}}),
		"resumo vazio":               PaginaResumo(p, OpResumo{Hoje: dia16, Resumo: app.ResumoSemana{Segunda: domain.NovaData(2026, 12, 7)}, TemArquivadas: true}),
		"arquivadas":                 PaginaArquivadas(p, []domain.Atividade{arquivada}),
		"arquivadas vazia":           PaginaArquivadas(p, nil),
		"atividade":                  PaginaAtividade(p, opAtividade(atividades[1], dia16)),
		"dia sim/não (folha)":        FolhaDia(OpDia{Atividade: atividades[0], Dia: dia15, Hoje: dia16, Meta: atividades[0].Meta(), Valor: 100}),
		"dia contagem (folha)":       FolhaDia(OpDia{Atividade: hojeAtividade(hoje, 7), Dia: dia15, Hoje: dia16, Meta: hojeAtividade(hoje, 7).Meta(), Valor: 300}),
		"dia quantidade (folha)":     FolhaDia(OpDia{Atividade: atividades[1], Dia: dia15, Hoje: dia16, Meta: atividades[1].Meta(), Valor: 120000}),
		"dia quantidade com erro":    FolhaDia(OpDia{Atividade: atividades[1], Dia: dia15, Hoje: dia16, Meta: atividades[1].Meta(), Digitado: "abc", Erro: "Use só números."}),
		"dia (página sem JS)":        PaginaDia(p, OpDia{Atividade: atividades[1], Dia: dia15, Hoje: dia16, Meta: atividades[1].Meta(), Valor: 120000}),
		"dia salvo (htmx)":           RespostaDia(opAtividade(atividades[1], dia16), OpAviso{Tipo: AvisoSucesso, Mensagem: "Sequência recuperada: 5 dias"}),
		"atividade semanal":          PaginaAtividade(p, opAtividade(hojeAtividade(hoje, 5), dia16)),
		"atividade dias fixos":       PaginaAtividade(p, opAtividade(atividades[0], dia16)),
		"atividade arquivada":        PaginaAtividade(p, opAtividade(arquivada, dia16)),
		"calendário (htmx)":          RespostaCalendario(opAtividade(atividades[1], dia16), false),
		"calendário e números":       RespostaCalendario(opAtividade(atividades[1], dia16), true),
		"nome de arquivada":          PaginaFormAtividade(pf, nomeArquivado),
		"nova":                       PaginaFormAtividade(pf, FormVazio()),
		"nova com erros":             PaginaFormAtividade(pf, comErros),
		"nova com modelos":           PaginaFormAtividade(pf, comModelos),
		"editar com erro":            PaginaFormAtividade(pf, edicao),
		"formulário (htmx)":          FormularioAtividade(comErros),
		"entrar":                     PaginaEntrar(Pagina{Titulo: "Entrar"}, OpEntrar{}),
		"entrar com erro":            PaginaEntrar(Pagina{Titulo: "Entrar"}, OpEntrar{Erro: "Não deu para entrar. Tente de novo."}),
		"erro":                       PaginaErro(p, 404, "Página não encontrada."),
		"offline":                    PaginaOffline(Pagina{Titulo: "Sem internet", Offline: true}),
		"hoje vazia":                 PaginaHoje(Pagina{Titulo: "Hoje", Usuario: usuario, Aba: AbaHoje}, domain.MontarHoje(nil, nil, nil, dia16, dia16), dia16, OpHoje{}),
		"hoje primeiro uso":          PaginaHoje(Pagina{Titulo: "Hoje", Usuario: usuario, Aba: AbaHoje}, domain.MontarHoje(nil, nil, nil, dia16, dia16), dia16, OpHoje{Modelos: comModelos.Atalhos}),
		"hoje só arquivadas":         PaginaHoje(Pagina{Titulo: "Hoje", Usuario: usuario, Aba: AbaHoje}, domain.MontarHoje(nil, nil, nil, dia16, dia16), dia16, OpHoje{Arquivadas: 2}),
		"hoje com dica":              PaginaHoje(Pagina{Titulo: "Hoje", Usuario: usuario, Aba: AbaHoje}, hoje, dia16, OpHoje{Dica: true}),
		"hoje":                       PaginaHoje(Pagina{Titulo: "Hoje", Usuario: usuario, Aba: AbaHoje}, hoje, dia16, OpHoje{}),
		"hoje dia passado":           PaginaHoje(Pagina{Titulo: "Hoje", Usuario: usuario, Aba: AbaHoje}, domain.MontarHoje(atividades, nil, nil, dia15, dia16), dia16, OpHoje{}),
		"hoje há 7 dias":             PaginaHoje(Pagina{Titulo: "Hoje", Usuario: usuario, Aba: AbaHoje}, domain.MontarHoje(atividades, nil, nil, domain.NovaData(2026, 12, 9), dia16), dia16, OpHoje{}),
		"hoje sem JS":                PaginaHoje(Pagina{Titulo: "Hoje", Usuario: usuario, Aba: AbaHoje}, hoje, dia16, OpHoje{Aviso: "Beber água +250 ml"}),
		"check-in (htmx)":            RespostaCheckin(hoje, dia16, 1, reg(1, AcaoDefinir, 100, dia15, domain.FechouNada), true),
		"check-in fechou dia":        RespostaCheckin(hoje, dia16, 3, reg(3, AcaoDefinir, 100, dia16, domain.FechouDia), true),
		"check-in contagem":          RespostaCheckin(hoje, dia16, 5, reg(5, AcaoSomar, 500, dia16, domain.FechouSemana), true),
		"check-in contagem 1":        RespostaCheckin(hoje, dia16, 7, reg(7, AcaoSubtrair, 100, dia16, domain.FechouNada), true),
		"check-in quantidade":        RespostaCheckin(hoje, dia16, 6, reg(6, AcaoSomar, 520, dia16, domain.FechouNada), true),
		"check-in com chip":          RespostaCheckin(hoje, dia16, 2, reg(2, AcaoSomar, 25000, dia16, domain.FechouDia), true),
		"campo do card (422)":        RespostaCampoValor(hoje, dia16, 6, erroValor),
		"folha registrar":            FolhaRegistrar(hoje, dia16, 2, OpValor{}),
		"folha com erro":             FolhaRegistrar(hoje, dia16, 5, erroValor),
		"folha sem chips":            FolhaRegistrar(hoje, dia16, 6, OpValor{}),
		"registrar":                  PaginaRegistrar(pr, hoje, dia16, 2, OpValor{}),
		"registrar com erro":         PaginaRegistrar(pr, hoje, dia16, 6, erroValor),
		"erro na folha (htmx)":       ErroFolhaOOB("Desarquive a atividade para registrar."),
		"conta":                      PaginaConta(Pagina{Titulo: "Conta", Usuario: usuario, PodeSair: true, Aba: AbaConta}, OpConta{Versao: "0.3.0", Commit: "abc1234"}),
		"novidades":                  PaginaNovidades(Pagina{Titulo: "Novidades", Usuario: usuario, Aba: AbaConta}, LerChangelog(changelogTeste)),
		"conta admin":                PaginaConta(Pagina{Titulo: "Conta", Usuario: usuarioAdmin, PodeSair: true, Aba: AbaConta}, OpConta{Versao: "0.3.0", Commit: "abc1234"}),
		"admin":                      PaginaAdmin(pAdmin, dadosAdmin),
		"admin vazia":                PaginaAdmin(pAdmin, DadosAdmin{}),
		"admin com erro":             PaginaAdmin(pAdmin, dadosAdminErro),
		"admin form (htmx)":          FormularioAdminEmail(dadosAdminErro.Form),
		"admin adicionar (htmx)":     RespostaAdminAdicionar(dadosAdmin, OpAviso{Tipo: AvisoSucesso, Mensagem: "bia@exemplo.com pode entrar."}),
		"admin remover lista (htmx)": RespostaAdminLista(dadosAdmin, OpAviso{Tipo: AvisoSucesso, Mensagem: "E-mail removido."}),
		"admin remover folha (htmx)": FolhaRemoverEmail(emailCaio),
		"admin remover página":       PaginaRemoverEmail(pAdmin, emailCaio),
		"excluir":                    PaginaExclusao(pf, ConfirmarExclusao{Atividade: atividades[1], Dias: 37}),
		"excluir arquivada":          PaginaExclusao(pf, ConfirmarExclusao{Atividade: arquivada, Voltar: VoltarArquivadas}),
		"excluir (htmx)":             FolhaExclusao(ConfirmarExclusao{Atividade: atividades[1], Dias: 1}),
		"vitrine":                    vitrine(),
	}
}

var (
	reEstiloInline = regexp.MustCompile(`(?i)\sstyle\s*=|<style\b`)
	reScriptTag    = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`)
	reHxOn         = regexp.MustCompile(`(?i)\shx-on[:-]`)
	reInterativo   = regexp.MustCompile(`(?is)<(a|button|select|textarea|input|summary)\b([^>]*)>`)
	reClasse       = regexp.MustCompile(`\sclass="([^"]*)"`)
	reTipo         = regexp.MustCompile(`\stype="([^"]*)"`)
	// O texto antes do checkbox/radio termina num <label class="marcador"> ou
	// <label class="opcao …"> aberto (o rótulo inteiro é o alvo).
	reDentroDeMarcador = regexp.MustCompile(`<label class="(?:marcador|opcao opcao-[a-z]+)">\s*$`)
)

// CSP 'self' (IDENTIDADE_VISUAL §12): nenhum style=""/<style>, nenhum
// <script> inline (só com src) e nenhum hx-on (exige eval).
func TestPaginas_CompativeisComCSP(t *testing.T) {
	for nome, c := range paginas() {
		html := renderizar(t, c)
		if m := reEstiloInline.FindString(html); m != "" {
			t.Errorf("%s: estilo inline %q (CSP style-src 'self')", nome, m)
		}
		for _, m := range reScriptTag.FindAllStringSubmatch(html, -1) {
			if !strings.Contains(m[1], "src=") || strings.TrimSpace(m[2]) != "" {
				t.Errorf("%s: <script> inline %q (CSP script-src 'self')", nome, m[0])
			}
		}
		if m := reHxOn.FindString(html); m != "" {
			t.Errorf("%s: %q depende de eval (allowEval: false)", nome, m)
		}
	}
}

// classesAlvo garantem alvo ≥ 44 × 44 px no tailwind.css (min-h-11/size-11+).
// Checkbox/radio do Marcador e da Opcao não contam: o alvo é o <label> em
// volta (TestPaginas_InterativosComAlvoMinimo os pula por isso).
var classesAlvo = []string{"dia", "botao", "chip-rapido", "botao-checkin", "aviso-fechar", "campo", "alvo", "pular-conteudo", "aba-topo", "aba-inferior", "card-hoje-corpo", "folha-fechar", "aviso-acao", "interruptor", "seletor-mes-titulo", "seletor-mes-item"}

func TestPaginas_InterativosComAlvoMinimo(t *testing.T) {
	for nome, c := range paginas() {
		html := renderizar(t, c)
		for _, idx := range reInterativo.FindAllStringSubmatchIndex(html, -1) {
			m := make([]string, len(idx)/2)
			for k := range m {
				if idx[2*k] >= 0 {
					m[k] = html[idx[2*k]:idx[2*k+1]]
				}
			}
			if tipo := reTipo.FindStringSubmatch(m[2]); m[1] == "input" && tipo != nil {
				switch tipo[1] {
				case "hidden":
					continue
				case "checkbox", "radio":
					if !reDentroDeMarcador.MatchString(html[:idx[0]]) {
						t.Errorf("%s: %s fora de <label class=\"marcador\">: %s", nome, tipo[1], m[0])
					}
					continue
				}
			}
			var classes []string
			if cl := reClasse.FindStringSubmatch(m[2]); cl != nil {
				classes = strings.Fields(cl[1])
			}
			if !temAlguma(classes, classesAlvo) {
				t.Errorf("%s: %s sem classe de alvo ≥ 44 px (%v): %s", nome, m[1], classesAlvo, m[0])
			}
		}
	}
}

// opAtividade é a página da atividade a em hoje, com registros variados no
// mês (feito, parcial, não cumprido) e uma meta anterior.
func opAtividade(a domain.Atividade, hoje domain.Data) OpAtividade {
	r := domain.Registros{}
	alvo := max(a.AlvoDia, domain.ValorFeito)
	for i := 1; i <= 12; i += 2 {
		r[hoje.SomarDias(-i)] = alvo
	}
	if a.Tipo != domain.TipoSimNao {
		r[hoje.SomarDias(-4)] = alvo / 2
		r[hoje] = alvo / 3
	}
	anteriores := []domain.VersaoMeta{{Meta: a.Meta(), Desde: hoje.SomarDias(-40), Ate: hoje.SomarDias(-20)}}
	a.MetaDesde = hoje.SomarDias(-20)
	return OpAtividade{
		Atividade: a, Anteriores: anteriores, Hoje: hoje,
		Historico: domain.MontarHistorico(a, anteriores, r, hoje, hoje),
	}
}

func hojeAtividade(h domain.Hoje, id int64) domain.Atividade {
	c, _ := h.Card(id)
	return c.Atividade
}

func temAlguma(classes, permitidas []string) bool {
	for _, c := range classes {
		for _, p := range permitidas {
			if c == p {
				return true
			}
		}
	}
	return false
}

func TestLayout_RegiaoDeAvisosUnica(t *testing.T) {
	html := renderizar(t, PaginaEntrar(Pagina{}, OpEntrar{}))
	if n := strings.Count(html, `id="avisos"`); n != 1 {
		t.Fatalf("id=\"avisos\" aparece %d vezes, esperado 1", n)
	}
	re := regexp.MustCompile(`<div id="avisos" role="status" aria-live="polite"[^>]*>\s*<div id="avisos-erro" role="alert"`)
	if !re.MatchString(html) {
		t.Errorf("#avisos deve ter role=status e um filho role=alert; HTML:\n%s", html)
	}
	if strings.Contains(html, `id="aviso"`) {
		t.Error("região antiga #aviso ainda presente")
	}
	if !strings.Contains(html, `<template id="modelo-aviso">`) {
		t.Error("molde do aviso (template#modelo-aviso) ausente: o app.js depende dele")
	}
}

func TestHtmxConfig(t *testing.T) {
	var cfg struct {
		AllowEval              *bool `json:"allowEval"`
		IncludeIndicatorStyles *bool `json:"includeIndicatorStyles"`
		ResponseHandling       []struct {
			Code string `json:"code"`
			Swap bool   `json:"swap"`
		} `json:"responseHandling"`
	}
	if err := json.Unmarshal([]byte(htmxConfig), &cfg); err != nil {
		t.Fatalf("htmxConfig não é JSON válido: %v", err)
	}
	if cfg.AllowEval == nil || *cfg.AllowEval {
		t.Error("allowEval deve ser false")
	}
	if cfg.IncludeIndicatorStyles == nil || *cfg.IncludeIndicatorStyles {
		t.Error("includeIndicatorStyles deve ser false")
	}
	// O htmx usa a primeira regra que casa: 422 precisa vir antes de [45]..
	for _, r := range cfg.ResponseHandling {
		if ok, _ := regexp.MatchString("^(?:"+r.Code+")$", "422"); ok {
			if !r.Swap {
				t.Errorf("422 casa primeiro com %q, que não troca o conteúdo", r.Code)
			}
			return
		}
	}
	t.Error("nenhuma regra de responseHandling para 422")
}

// Fontes dos templates: nada que dependa de eval, nenhum texto < 12 px.
func TestTemplates_SemEvalNemTextoPequeno(t *testing.T) {
	proibidos := map[*regexp.Regexp]string{
		regexp.MustCompile(`hx-on`):                                    "hx-on depende de eval",
		regexp.MustCompile(`hx-trigger="[^"]*\[`):                      "filtro em hx-trigger depende de eval",
		regexp.MustCompile(`hx-vals=['"]\s*(?:js|javascript):`):        "js: em hx-vals depende de eval",
		regexp.MustCompile(`\bstyle=`):                                 "style= é bloqueado pela CSP",
		regexp.MustCompile(`text-\[(?:\d|1[01])(?:\.\d+)?px\]`):        "texto < 12 px",
		regexp.MustCompile(`text-\[0?\.(?:[0-6]\d*|7[0-4]\d*|7)rem\]`): "texto < 12 px",
	}
	err := filepath.WalkDir(".", func(caminho string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(caminho, ".templ") {
			return err
		}
		conteudo, err := os.ReadFile(caminho)
		if err != nil {
			return err
		}
		for i, linha := range strings.Split(string(conteudo), "\n") {
			for re, motivo := range proibidos {
				if re.MatchString(linha) {
					t.Errorf("%s:%d: %s", caminho, i+1, motivo)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// entrada é o filho típico de um Campo: um <input> com os atributos do controle.
func entrada(o OpCampo) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if _, err := io.WriteString(w, "<input"); err != nil {
			return err
		}
		attrs := o.Controle()
		chaves := make([]string, 0, len(attrs))
		for k := range attrs {
			chaves = append(chaves, k)
		}
		sort.Strings(chaves)
		for _, k := range chaves {
			if _, err := fmt.Fprintf(w, ` %s="%s"`, k, templ.EscapeString(fmt.Sprint(attrs[k]))); err != nil {
				return err
			}
		}
		_, err := io.WriteString(w, ">")
		return err
	})
}

func renderizarCampo(t *testing.T, o OpCampo) string {
	t.Helper()
	return renderizar(t, templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		return Campo(o).Render(templ.WithChildren(ctx, entrada(o)), w)
	}))
}

func TestCampo(t *testing.T) {
	t.Run("com erro", func(t *testing.T) {
		html := renderizarCampo(t, OpCampo{ID: "x-nome", Nome: "nome", Rotulo: "Nome", Erro: "Obrigatório."})
		for _, s := range []string{
			`<label for="x-nome" class="rotulo">`,
			` id="x-nome"`, ` name="nome"`, ` class="campo"`,
			` aria-invalid="true"`, ` aria-describedby="x-nome-erro"`,
			`<p id="x-nome-erro" class="erro-campo">Obrigatório.</p>`,
		} {
			if !strings.Contains(html, s) {
				t.Errorf("falta %q em:\n%s", s, html)
			}
		}
	})
	t.Run("sem erro", func(t *testing.T) {
		html := renderizarCampo(t, OpCampo{ID: "x-nome", Nome: "nome", Rotulo: "Nome"})
		for _, s := range []string{"aria-invalid", "aria-describedby", "erro-campo"} {
			if strings.Contains(html, s) {
				t.Errorf("sem erro não deveria ter %q:\n%s", s, html)
			}
		}
	})
	t.Run("dica e erro", func(t *testing.T) {
		html := renderizarCampo(t, OpCampo{ID: "q", Rotulo: "Q", Nota: "opcional", Dica: "Em ml.", Erro: "Inválido."})
		for _, s := range []string{`aria-describedby="q-erro q-dica"`, `<p id="q-dica" class="dica-campo">Em ml.</p>`, "(opcional)"} {
			if !strings.Contains(html, s) {
				t.Errorf("falta %q em:\n%s", s, html)
			}
		}
	})
}

// Grupos (fieldset) ligam o erro por aria-describedby; aria-invalid fica nos
// controles de dentro, nunca no fieldset.
func TestFormulario_GruposComErro(t *testing.T) {
	f := FormVazio()
	f.Erros = domain.ErrosValidacao{"valores_rapidos": "Inválidos.", "dias_semana": "Escolha um dia."}
	html := renderizar(t, FormularioAtividade(f))
	for _, campo := range []string{"valores_rapidos", "dias_semana"} {
		idErro := "nova-" + campo + "-erro"
		re := regexp.MustCompile(`<fieldset [^>]*aria-describedby="` + idErro + `[ "][^>]*>`)
		fs := re.FindString(html)
		if fs == "" {
			t.Errorf("%s: fieldset sem aria-describedby=%q", campo, idErro)
		}
		if strings.Contains(fs, "aria-invalid") {
			t.Errorf("%s: aria-invalid no fieldset: %s", campo, fs)
		}
		if !strings.Contains(html, `<p id="`+idErro+`" class="erro-campo">`) {
			t.Errorf("%s: mensagem de erro sem id %q", campo, idErro)
		}
	}
	reValor := regexp.MustCompile(`<input[^>]*name="valor_rapido"[^>]*>`)
	for _, in := range reValor.FindAllString(html, -1) {
		if !strings.Contains(in, `aria-invalid="true"`) || !strings.Contains(in, `aria-describedby="nova-valores_rapidos-erro"`) {
			t.Errorf("valor rápido sem aria-invalid/aria-describedby: %s", in)
		}
	}
	reDia := regexp.MustCompile(`<input[^>]*name="dias"[^>]*>`)
	dias := reDia.FindAllString(html, -1)
	if len(dias) != 7 {
		t.Fatalf("esperava 7 dias, achei %d", len(dias))
	}
	for _, in := range dias {
		if !strings.Contains(in, `aria-invalid="true"`) || !strings.Contains(in, `aria-label=`) ||
			!strings.Contains(in, `aria-describedby="nova-dias_semana-erro"`) {
			t.Errorf("dia sem aria-invalid/aria-describedby/aria-label: %s", in)
		}
	}
}

// Dias fixos: chips S T Q Q S S D (checkbox) num fieldset com legend, com o
// nome do dia por extenso como rótulo acessível.
func TestFormulario_ChipsDias(t *testing.T) {
	f := FormVazio()
	f.DiasSemana = []string{"0", "6"}
	html := renderizar(t, FormularioAtividade(f))
	reGrupo := regexp.MustCompile(`(?s)<fieldset class="so-dias"[^>]*>\s*<legend[^>]*>\s*Dias da semana.*?</fieldset>`)
	grupo := reGrupo.FindString(html)
	if grupo == "" {
		t.Fatal("sem fieldset/legend dos dias")
	}
	reChip := regexp.MustCompile(`<label class="opcao opcao-dia">\s*<input([^>]*)>\s*<span class="opcao-corpo">\s*<span class="opcao-rotulo">([^<]*)</span>`)
	chips := reChip.FindAllStringSubmatch(grupo, -1)
	extenso := []string{"segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado", "domingo"}
	if len(chips) != 7 {
		t.Fatalf("esperava 7 chips, achei %d", len(chips))
	}
	var letras string
	for i, c := range chips {
		in := c[1]
		letras += c[2]
		for _, quero := range []string{`type="checkbox"`, `name="dias"`, fmt.Sprintf(`value="%d"`, i), `aria-label="` + extenso[i] + `"`} {
			if !strings.Contains(in, quero) {
				t.Errorf("chip %d sem %s: %s", i, quero, in)
			}
		}
		if marcado := strings.Contains(in, "checked"); marcado != (i == 0 || i == 6) {
			t.Errorf("chip %d checked = %v", i, marcado)
		}
	}
	if letras != "STQQSSD" {
		t.Errorf("letras = %q", letras)
	}
}

func TestBotao(t *testing.T) {
	casos := map[string]struct {
		o     OpBotao
		quero []string
	}{
		"primário padrão submit": {OpBotao{Variante: BotaoPrimario}, []string{`<button type="submit" class="botao botao-primario"`}},
		"secundário por padrão":  {OpBotao{Tipo: "button"}, []string{`<button type="button" class="botao botao-secundario"`}},
		"perigo":                 {OpBotao{Variante: BotaoPerigo}, []string{`class="botao botao-perigo"`}},
		"fantasma com classe":    {OpBotao{Variante: BotaoFantasma, Classe: "w-full"}, []string{`class="botao botao-fantasma w-full"`}},
		"link com hx":            {OpBotao{Href: "/a", Atributos: templ.Attributes{"hx-get": "/b"}}, []string{`<a href="/a" class="botao botao-secundario" hx-get="/b"`}},
	}
	for nome, c := range casos {
		html := renderizar(t, Botao(c.o))
		for _, s := range c.quero {
			if !strings.Contains(html, s) {
				t.Errorf("%s: falta %q em %s", nome, s, html)
			}
		}
	}
}

func TestBotaoCheckin_RotuloEstavel(t *testing.T) {
	for _, feito := range []bool{false, true} {
		html := renderizar(t, BotaoCheckin(OpCheckin{Rotulo: "Leitura feita hoje", Feito: feito}))
		for _, s := range []string{
			`class="botao-checkin"`,
			`aria-pressed="` + strconv.FormatBool(feito) + `"`,
			`aria-label="Leitura feita hoje"`,
			`type="submit"`,
		} {
			if !strings.Contains(html, s) {
				t.Errorf("feito=%v: falta %q em %s", feito, s, html)
			}
		}
	}
}

func TestChipRapido(t *testing.T) {
	html := renderizar(t, ChipRapido(OpChip{Rotulo: "+0,5 h", RotuloAcessivel: "Adicionar 0,5 h a Leitura", Primario: true}))
	for _, s := range []string{`class="chip-rapido chip-rapido-primario"`, `aria-label="Adicionar 0,5 h a Leitura"`, `>+0,5 h</button>`} {
		if !strings.Contains(html, s) {
			t.Errorf("falta %q em %s", s, html)
		}
	}
}

func TestBarraProgresso(t *testing.T) {
	casos := []struct {
		valor, maximo float64
		quero         string
		feito         bool
	}{
		{0, 8, `value="0" max="8"`, false},
		{3, 8, `value="3" max="8"`, false},
		{1.5, 2, `value="1.5" max="2"`, false},
		{8, 8, `value="8" max="8"`, true},
		{12, 8, `value="8" max="8"`, true},
		{-1, 8, `value="0" max="8"`, false},
		{3, 0, `value="0" max="1"`, false},
	}
	for _, c := range casos {
		html := renderizar(t, BarraProgresso(c.valor, c.maximo))
		if !strings.Contains(html, c.quero) || !strings.Contains(html, `aria-hidden="true"`) || !strings.Contains(html, `class="barra-progresso"`) {
			t.Errorf("BarraProgresso(%v, %v) = %s; quero %s e aria-hidden", c.valor, c.maximo, html, c.quero)
		}
		if got := strings.Contains(html, `data-estado="feito"`); got != c.feito {
			t.Errorf("BarraProgresso(%v, %v): feito=%v, quero %v", c.valor, c.maximo, got, c.feito)
		}
	}
}

func TestAvisoESelo(t *testing.T) {
	html := renderizar(t, Aviso(OpAviso{Mensagem: "Salvo"}))
	for _, s := range []string{`data-tipo="info"`, `<p data-mensagem`, `>Salvo</p>`, `data-fechar-aviso`, `aria-label="Fechar aviso"`} {
		if !strings.Contains(html, s) {
			t.Errorf("Aviso: falta %q em %s", s, html)
		}
	}
	if html := renderizar(t, Aviso(OpAviso{Tipo: AvisoErro, Mensagem: "x"})); !strings.Contains(html, `data-tipo="erro"`) {
		t.Errorf("Aviso de erro sem data-tipo=erro: %s", html)
	}
	if html := renderizar(t, Selo(SeloParcial)); !strings.Contains(html, `class="selo selo-parcial"`) {
		t.Errorf("Selo: %s", html)
	}
}

var (
	reTag      = regexp.MustCompile(`<[a-zA-Z][a-zA-Z0-9-]*\b([^>]*)>`)
	reAtributo = regexp.MustCompile(`\s([a-zA-Z_:][-a-zA-Z0-9_:.]*)(?:="[^"]*")?`)
)

// Atributo repetido (ex.: class do Controle + class no template) faz o
// navegador ignorar o segundo em silêncio.
func TestPaginas_SemAtributoRepetido(t *testing.T) {
	for nome, c := range paginas() {
		html := renderizar(t, c)
		for _, tag := range reTag.FindAllStringSubmatch(html, -1) {
			vistos := map[string]bool{}
			for _, a := range reAtributo.FindAllStringSubmatch(tag[1], -1) {
				if vistos[a[1]] {
					t.Errorf("%s: atributo %q repetido em %s", nome, a[1], tag[0])
				}
				vistos[a[1]] = true
			}
		}
	}
}
