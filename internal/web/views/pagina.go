// Package views tem os componentes Templ: layout, páginas e os fragmentos que
// o htmx troca na página.
package views

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/a-h/templ"

	"checkin/internal/domain"
)

// Pagina são os dados comuns a todas as páginas completas.
type Pagina struct {
	Titulo  string
	Usuario *domain.Usuario // nil na tela de login
	// PodeSair é falso no modo sem autenticação (não há sessão para encerrar).
	PodeSair bool
	// Aviso já vem renderizado na região #avisos (ex.: depois de um 303 com
	// ?aviso=, que funciona sem JS). Mensagem vazia = nenhum.
	Aviso OpAviso
	// Aba é a aba ativa da navegação (aria-current="page"). AbaNenhuma em
	// páginas fora das abas (erro).
	Aba Aba
	// SemBarra esconde a barra inferior do celular: formulários e
	// confirmações, que têm "✕ Cancelar" / "← Voltar" no topo (docs/UX.md §2.2).
	SemBarra bool
	// DataHoje (AAAA-MM-DD, São Paulo) vira <body data-hoje>: só na Hoje. Em
	// visibilitychange, se a data mudou ou a página tem mais de 30 min, o
	// app.js navega para / (docs/UX.md §5.5).
	DataHoje string
	// Larga: no PC (≥ 1024 px), o conteúdo vai a 64rem (página da atividade:
	// calendário e números lado a lado, docs/UX.md §3.4).
	Larga bool
	// Offline marca a /offline (<body data-offline>): com JS, ela recarrega
	// quando a conexão volta.
	Offline bool
}

// Aba é uma das 3 abas da navegação principal (docs/UX.md §2).
type Aba int

const (
	AbaNenhuma Aba = iota
	AbaHoje
	AbaAtividades
	AbaConta
)

// itemAba é uma aba da navegação: o mesmo item serve à barra inferior do
// celular e à barra do topo do PC.
type itemAba struct {
	Aba    Aba
	Href   templ.SafeURL
	Rotulo string
	Icone  func(classe string) templ.Component
}

// URLs das abas.
const (
	URLHoje       = "/"
	URLAtividades = "/atividades"
	URLConta      = "/conta"
	URLDados      = "/conta/dados" // POST: Baixar meus dados
	URLNova       = "/atividades/nova"
)

var itensAba = []itemAba{
	{AbaHoje, URLHoje, "Hoje", IconeCircleCheck},
	{AbaAtividades, URLAtividades, "Atividades", IconeList},
	{AbaConta, URLConta, "Conta", IconeCircleUser},
}

// atributosAba marcam a aba ativa com aria-current="page".
func (p Pagina) atributosAba(a Aba) templ.Attributes {
	if p.Aba != AbaNenhuma && p.Aba == a {
		return templ.Attributes{"aria-current": "page"}
	}
	return templ.Attributes{}
}

// comNavegacao: as abas só aparecem com alguém logado (o login não tem
// navegação, docs/UX.md §3.10).
func (p Pagina) comNavegacao() bool { return p.Usuario != nil }

// comBarraInferior: a barra do celular aparece nas páginas das abas, não em
// formulários e confirmações.
func (p Pagina) comBarraInferior() bool { return p.comNavegacao() && !p.SemBarra }

// comLargura é p com o conteúdo largo no PC.
func comLargura(p Pagina) Pagina {
	p.Larga = true
	return p
}

// semBarra é p sem a barra inferior (formulários e confirmações).
func semBarra(p Pagina) Pagina {
	p.SemBarra = true
	return p
}

// htmxConfig: por padrão o htmx 2 não troca o conteúdo em respostas 4xx;
// liberamos o 422 para exibir os erros de validação do formulário.
// includeIndicatorStyles=false evita o <style> inline e allowEval=false
// desliga hx-on, filtros em hx-trigger e js: em hx-vals (CSP script-src 'self',
// docs/IDENTIDADE_VISUAL.md §12). historyCacheSize=0: o Voltar do navegador
// depois de um hx-push-url busca a página fresca no servidor em vez de um
// retrato velho do <body> no sessionStorage (que também guardaria HTML de
// página autenticada). refreshOnHistoryMiss=true: esse Voltar recarrega a
// página como navegação normal em vez de buscá-la por XHR, que não segue
// HX-Redirect (sessão expirada congelaria a tela) nem falha para a /offline
// do service worker sem rede.
const htmxConfig = `{"allowEval":false,"includeIndicatorStyles":false,"historyCacheSize":0,"refreshOnHistoryMiss":true,"responseHandling":[` +
	`{"code":"204","swap":false},{"code":"[23]..","swap":true},` +
	`{"code":"422","swap":true},{"code":"[45]..","swap":false,"error":true}]}`

// FormAtividade é o estado do formulário de criar/editar atividade. Guarda o
// texto como foi digitado, para reexibir com os erros.
type FormAtividade struct {
	ID        int64 // 0 = nova
	Nome      string
	Descricao string
	Tipo      string
	Unidade   string
	// UnidadeOutra: a unidade veio do campo livre ("outra"), não de um chip.
	UnidadeOutra   bool
	ValoresRapidos [domain.MaxValoresRapidos]string
	ModoMeta       string
	AlvoDia        string
	VezesSemana    string
	DiasSemana     []string // índices marcados: "0" = segunda … "6" = domingo
	Cor            string
	// MetaAtual é a descrição da meta salva ("2.000 ml por dia"), só na edição.
	MetaAtual string
	// ModoSalvo é o modo da meta salva, só na edição: escolher outro mostra o
	// aviso de que a sequência recomeça (RN-18), por CSS :has().
	ModoSalvo string
	Erros     domain.ErrosValidacao
	// Atalhos são os modelos prontos mostrados acima do formulário de nova
	// atividade (só na página inteira); Modelo é o slug do que o preencheu.
	Atalhos []AtalhoModelo
	Modelo  string
}

// AtalhoModelo é um cartão de modelo pronto (RF-05): um link para
// /atividades/nova?modelo=<slug> que só pré-preenche o formulário. A lista
// vem da camada de handlers; views e domínio não conhecem nenhum modelo.
type AtalhoModelo struct {
	Slug string
	Nome string
	Meta string // "2.000 ml por dia"
}

// URL é o endereço do atalho.
func (m AtalhoModelo) URL() string { return "/atividades/nova?modelo=" + url.QueryEscape(m.Slug) }

// UnidadeOutra é o valor do chip "outra" (name="unidade_opcao"): a unidade
// vem do campo livre (name="unidade").
const UnidadeOutra = "outra"

// sugestaoUnidade é um chip de unidade do formulário com os valores rápidos
// que o app.js sugere ao escolhê-lo (só se os campos estiverem vazios). É
// conveniência de interface: o domínio não conhece unidades (princípio P3).
type sugestaoUnidade struct {
	Unidade   string
	Sugestoes string // separados por espaço, no formato do campo
}

// unidadesSugeridas são os chips de unidade, na ordem da tela (UX §3.6).
// Sugestões inteiras; com Contagem, o app.js descarta as acima do máximo do
// tipo (data-maximo no cartão de Contagem).
var unidadesSugeridas = []sugestaoUnidade{
	{"km", "1 5 10"},
	{"min", "15 30 60"},
	{"h", "1 2 3"},
	{"ml", "250 500 1000"},
	{"L", "1 2 3"},
	{"páginas", "5 10 20"},
	{"copos", "1 2 3"},
}

// LerUnidade junta o chip escolhido (unidade_opcao) e o campo livre
// (unidade): um chip vale por si; "outra" ou nenhum chip usa o campo livre.
// outra informa se o campo livre foi o escolhido, para reexibir o formulário.
func LerUnidade(opcao, livre string) (unidade string, outra bool) {
	if opcao != "" && opcao != UnidadeOutra {
		return opcao, false
	}
	return livre, opcao == UnidadeOutra
}

// FormDeEntrada reexibe o que o usuário enviou (com os erros).
func FormDeEntrada(id int64, e domain.EntradaAtividade, unidadeOutra bool, erros domain.ErrosValidacao) FormAtividade {
	f := FormAtividade{
		ID: id, Nome: e.Nome, Descricao: e.Descricao, Tipo: e.Tipo, Unidade: e.Unidade,
		UnidadeOutra: unidadeOutra, ModoMeta: e.ModoMeta, AlvoDia: e.AlvoDia,
		VezesSemana: e.VezesSemana, DiasSemana: e.DiasSemana, Cor: e.Cor, Erros: erros,
	}
	if f.Cor == "" {
		f.Cor = string(domain.CorPadrao)
	}
	copy(f.ValoresRapidos[:], e.ValoresRapidos)
	return f
}

// FormDeAtividade preenche o formulário de edição com uma atividade existente.
// Os números saem sem milhar e com "," decimal (Centesimos.Entrada), que o
// domínio lê de volta sem ambiguidade.
func FormDeAtividade(a domain.Atividade) FormAtividade {
	f := FormAtividade{
		ID:        a.ID,
		Nome:      a.Nome,
		Descricao: a.Descricao,
		Tipo:      string(a.Tipo),
		Unidade:   a.Unidade,
		ModoMeta:  string(a.ModoMeta),
		MetaAtual: a.DescricaoMeta(),
		ModoSalvo: string(a.ModoMeta),
		Cor:       string(a.Cor),
	}
	for i, v := range a.ValoresRapidos {
		if i < len(f.ValoresRapidos) {
			f.ValoresRapidos[i] = v.Entrada()
		}
	}
	if a.Tipo != domain.TipoSimNao && a.AlvoDia > 0 {
		f.AlvoDia = a.AlvoDia.Entrada()
	}
	if a.VezesSemana > 0 {
		f.VezesSemana = strconv.Itoa(a.VezesSemana)
	} else {
		f.VezesSemana = FormVazio().VezesSemana // valor inicial do stepper
	}
	for i, d := range domain.DiasDaSemana {
		if a.DiasSemana.Tem(d) {
			f.DiasSemana = append(f.DiasSemana, strconv.Itoa(i))
		}
	}
	return f
}

// FormVazio é o formulário de nova atividade com valores iniciais.
func FormVazio() FormAtividade {
	return FormAtividade{
		Tipo: string(domain.TipoSimNao), ModoMeta: string(domain.MetaDiaria), VezesSemana: "3",
		Cor: string(domain.CorPadrao),
	}
}

func (f FormAtividade) diaMarcado(i int) bool {
	return slices.Contains(f.DiasSemana, strconv.Itoa(i))
}

// atributosDia acrescenta o nome do dia por extenso ("segunda-feira") aos
// atributos de erro/foco do chip.
func atributosDia(attrs templ.Attributes, d time.Weekday) templ.Attributes {
	attrs["aria-label"] = domain.NomeDia(d)
	return attrs
}

func (f FormAtividade) novo() bool { return f.ID == 0 }

// atributosSubstituir marcam os links do formulário de atividade que, com JS,
// trocam a entrada atual do histórico em vez de empilhar outra
// (docs/UX.md §5.8).
func atributosSubstituir() templ.Attributes {
	return templ.Attributes{"data-substituir": true}
}

// atributosCancelar são os do ✕ Cancelar do formulário: com a Navigation API,
// o app.js volta para a tela anterior; senão, troca a entrada pelo href.
func atributosCancelar() templ.Attributes {
	attrs := atributosSubstituir()
	attrs["data-cancelar"] = true
	return attrs
}

// Avisos que uma gravação pede com ?aviso= no redirecionamento. Vão também em
// data-aviso-destino no formulário: quando o app.js volta para uma tela que já
// está no histórico, em vez de abrir o destino, é ele que mostra o texto
// (docs/UX.md §5.8).
const (
	MensagemMetaNova = "A nova meta vale a partir de hoje."
	MensagemExcluida = "Atividade excluída."
)

// atributosAtalho são os do cartão de modelo dentro do formulário: marcam o
// que o preencheu e não deixam rastro no histórico.
func (f FormAtividade) atributosAtalho(m AtalhoModelo) templ.Attributes {
	attrs := atributosSubstituir()
	if m.Slug == f.Modelo {
		attrs["aria-current"] = "true"
	}
	return attrs
}

func (f FormAtividade) prefixoID() string {
	if f.novo() {
		return "nova"
	}
	return fmt.Sprintf("atividade-%d", f.ID)
}

func (f FormAtividade) idCampo(campo string) string { return f.prefixoID() + "-" + campo }

// ordemCampos é a ordem dos campos na tela: o primeiro com erro recebe o foco.
var ordemCampos = []string{
	"nome", "tipo", "unidade", "valores_rapidos", "modo_meta", "alvo_dia", "vezes_semana", "dias_semana",
	"cor", "descricao",
}

// primeiroErro é o primeiro campo com erro, na ordem da tela ("" = nenhum).
func (f FormAtividade) primeiroErro() string {
	for _, c := range ordemCampos {
		if f.Erros[c] != "" {
			return c
		}
	}
	return ""
}

// campo monta as opções dos componentes Campo/Grupo para um campo do
// formulário, com o erro de validação dele (se houver). A mensagem de erro
// fica em idCampo(nome)+"-erro". O primeiro campo com erro ganha autofocus.
func (f FormAtividade) campo(nome, rotulo string) OpCampo {
	o := OpCampo{
		ID:     f.idCampo(nome),
		Nome:   nome,
		Rotulo: rotulo,
		Erro:   f.Erros[nome],
		Foco:   nome == f.primeiroErro(),
	}
	if nome == "nome" && o.Erro == domain.ErrNomeArquivado.Mensagem {
		o.AcaoErro = linkArquivadas()
	}
	return o
}

// unidadeMarcada informa se o chip u está escolhido.
func (f FormAtividade) unidadeMarcada(u string) bool {
	return !f.UnidadeOutra && f.Unidade == u
}

// unidadeOutraMarcada: o chip "outra" fica marcado quando o usuário o
// escolheu ou quando a unidade salva não é um dos chips.
func (f FormAtividade) unidadeOutraMarcada() bool {
	if f.UnidadeOutra {
		return true
	}
	return f.Unidade != "" && !slices.ContainsFunc(unidadesSugeridas, func(s sugestaoUnidade) bool { return s.Unidade == f.Unidade })
}

// unidadeLivre é o valor do campo livre: só quando "outra" está marcada.
func (f FormAtividade) unidadeLivre() string {
	if f.unidadeOutraMarcada() {
		return f.Unidade
	}
	return ""
}

// modoNumero é o inputmode dos campos numéricos: Contagem só aceita
// inteiros; Quantidade aceita decimais. O app.js troca ao mudar o tipo.
func (f FormAtividade) modoNumero() string {
	return modoNumeroDoTipo(f.Tipo)
}

func modoNumeroDoTipo(tipo string) string {
	if tipo == string(domain.TipoContagem) {
		return "numeric"
	}
	return "decimal"
}

// descricaoAberta: "Mais opções" já vem aberto se a descrição tem texto ou erro.
func (f FormAtividade) descricaoAberta() bool {
	return f.Descricao != "" || f.Erros["descricao"] != ""
}

// acao é o endereço do POST (e do hx-post).
func (f FormAtividade) acao() string {
	if f.novo() {
		return "/atividades/nova"
	}
	return urlAtividade(f.ID) + "/editar"
}

// voltar é para onde o ✕ (cancelar) leva.
func (f FormAtividade) voltar() string {
	if f.novo() {
		return "/atividades"
	}
	return urlAtividade(f.ID)
}

// URLArquivadas é a página das atividades arquivadas.
const URLArquivadas = "/atividades/arquivadas"

// VoltarArquivadas é o valor do campo "voltar" do [Desarquivar] da página
// Arquivadas: depois de desarquivar, volta para ela (e não para a atividade).
const VoltarArquivadas = "arquivadas"

// URLAtividade é a página da atividade.
func URLAtividade(id int64) string { return urlAtividade(id) }

func urlAtividade(id int64) string { return fmt.Sprintf("/atividades/%d", id) }

// opcaoTipo é um cartão-opção de "Como você registra?" (UX §3.6).
type opcaoTipo struct {
	Tipo      domain.TipoRegistro
	ID        string // alvo dos seletores :has() do tailwind.css
	Rotulo    string
	Descricao string
}

var opcoesTipo = []opcaoTipo{
	{domain.TipoSimNao, "tipo-simnao", "Sim ou não", "Fui à academia"},
	{domain.TipoContagem, "tipo-contagem", "Contagem", "+1, +5"},
	{domain.TipoQuantidade, "tipo-quantidade", "Quantidade", "5 km, 250 ml"},
}

// opcaoMeta é um segmento do controle de meta (UX §3.6).
type opcaoMeta struct {
	Modo   domain.ModoMeta
	ID     string
	Rotulo string
}

var opcoesMeta = []opcaoMeta{
	{domain.MetaDiaria, "meta-diaria", "Todo dia"},
	{domain.MetaSemanal, "meta-semanal", "X por semana"},
	{domain.MetaDiasFixos, "meta-dias", "Dias fixos"},
	{domain.MetaSemMeta, "meta-sem", "Sem meta"},
}

// AvisoTrocaModo aparece na edição quando o usuário escolhe outro modo de meta.
const AvisoTrocaModo = "Trocar o tipo de meta recomeça a sequência e o recorde. Os registros continuam."

// atributosModo são os do i-ésimo segmento de meta: erro/foco e, no modo que
// está salvo, data-modo-salvo (o CSS esconde o AvisoTrocaModo enquanto ele
// estiver marcado).
func atributosModo(grupo OpCampo, i int, modo domain.ModoMeta, salvo string) templ.Attributes {
	attrs := grupo.AtributosItem(i)
	if salvo != "" && string(modo) == salvo {
		attrs["data-modo-salvo"] = true
	}
	return attrs
}

// atributosTipo são os do i-ésimo cartão de tipo: erro/foco, o inputmode que
// os campos numéricos devem usar com esse tipo (data-modo-numero) e, em
// Contagem, o valor máximo (data-maximo), ambos lidos pelo app.js.
func atributosTipo(grupo OpCampo, i int, tipo domain.TipoRegistro) templ.Attributes {
	attrs := grupo.AtributosItem(i)
	attrs["data-modo-numero"] = modoNumeroDoTipo(string(tipo))
	if tipo == domain.TipoContagem {
		// Teto das sugestões de valores rápidos no app.js.
		attrs["data-maximo"] = domain.ContagemMax.Entrada()
	}
	return attrs
}

// atributosChipUnidade são os do i-ésimo chip de unidade, com as sugestões.
func atributosChipUnidade(grupo OpCampo, i int, sugestoes string) templ.Attributes {
	attrs := grupo.AtributosItem(i)
	attrs["data-sugestoes"] = sugestoes
	return attrs
}

func urlArquivar(id int64) string    { return urlAtividade(id) + "/arquivar" }
func urlDesarquivar(id int64) string { return urlAtividade(id) + "/desarquivar" }

// rotuloArquivadas é o link de /atividades: "Arquivadas (3)".
func rotuloArquivadas(n int) string { return fmt.Sprintf("Arquivadas (%d)", n) }

// arquivadaEm é a data de arquivamento em dd/mm/aaaa (São Paulo).
func arquivadaEm(a domain.Atividade) string {
	return "arquivada em " + domain.FormatarDataBR(a.ArquivadaEm)
}

// tituloListaVazia: sem nenhuma ativa, diferencia quem nunca criou de quem
// arquivou tudo (UX §3.1, "Só arquivadas").
func tituloListaVazia(arquivadas int) string {
	if arquivadas > 0 {
		return "Nenhuma atividade ativa."
	}
	return "Você ainda não acompanha nada."
}
