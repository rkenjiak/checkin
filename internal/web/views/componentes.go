package views

import (
	"maps"
	"strconv"
	"strings"

	"github.com/a-h/templ"
)

// VarianteBotao escolhe a classe .botao-<variante> do tailwind.css.
type VarianteBotao string

const (
	BotaoPrimario   VarianteBotao = "primario"
	BotaoSecundario VarianteBotao = "secundario"
	BotaoPerigo     VarianteBotao = "perigo"
	BotaoFantasma   VarianteBotao = "fantasma"
)

// OpBotao configura o componente Botao.
type OpBotao struct {
	Variante VarianteBotao // vazio = secundário
	// Href faz o botão ser um <a>. Vazio = <button>.
	Href templ.SafeURL
	// Tipo do <button>: "submit" (padrão) ou "button".
	Tipo string
	// Classe extra (margens, largura). Cores ficam na variante.
	Classe    string
	Atributos templ.Attributes // hx-*, aria-*, name/value…
}

func (o OpBotao) tipo() string { return tipoOuSubmit(o.Tipo) }

func (o OpBotao) classes() string {
	v := o.Variante
	if v == "" {
		v = BotaoSecundario
	}
	return classeCom("botao botao-"+string(v), o.Classe)
}

// OpCampo configura o componente Campo.
type OpCampo struct {
	ID     string // id do controle; o erro usa ID+"-erro" e a dica ID+"-dica"
	Nome   string // name do controle
	Rotulo string
	Nota   string // complemento discreto do rótulo, entre parênteses ("opcional")
	Dica   string // texto de ajuda sob o controle
	Erro   string // mensagem de erro; liga aria-invalid
	Classe string // classe do contêiner (ex.: colunas da grade)
	// NotaCondicional diz quando o campo vale ("Contagem e Quantidade"). Só
	// aparece sem suporte a :has(), quando os campos condicionais não somem.
	NotaCondicional string
	// Foco põe autofocus no controle (o primeiro campo com erro): o navegador
	// foca sem JS e o htmx foca depois de trocar o formulário.
	Foco bool
	// AcaoErro vem logo depois da mensagem de erro (ex.: link "Ver
	// arquivadas"). Só aparece quando há Erro.
	AcaoErro templ.Component
}

func (o OpCampo) idErro() string { return o.ID + "-erro" }
func (o OpCampo) idDica() string { return o.ID + "-dica" }

// Controle são os atributos do input/select/textarea do campo: id, name,
// class="campo" e, com erro, aria-invalid + aria-describedby.
func (o OpCampo) Controle() templ.Attributes {
	attrs := templ.Attributes{"id": o.ID, "class": "campo"}
	if o.Nome != "" {
		attrs["name"] = o.Nome
	}
	if o.Foco {
		attrs["autofocus"] = true
	}
	var descritores []string
	if o.Erro != "" {
		attrs["aria-invalid"] = "true"
		descritores = append(descritores, o.idErro())
	}
	if o.Dica != "" {
		descritores = append(descritores, o.idDica())
	}
	if len(descritores) > 0 {
		attrs["aria-describedby"] = strings.Join(descritores, " ")
	}
	return attrs
}

// ControleCom é o Controle com classes extras somadas a "campo" (largura,
// alinhamento), sem repetir o atributo class.
func (o OpCampo) ControleCom(classe string) templ.Attributes {
	attrs := o.Controle()
	attrs["class"] = classeCom("campo", classe)
	return attrs
}

// AtributosErro são só os atributos de erro (aria-invalid + aria-describedby),
// para controles dentro de um Grupo que têm id próprio (ex.: vários inputs
// do mesmo campo). Sem erro, vazio.
func (o OpCampo) AtributosErro() templ.Attributes {
	if o.Erro == "" {
		return nil
	}
	return templ.Attributes{"aria-invalid": "true", "aria-describedby": o.idErro()}
}

// AtributosItem são os atributos de erro do i-ésimo controle de um Grupo; o
// primeiro (i == 0) também recebe o autofocus quando o.Foco.
func (o OpCampo) AtributosItem(i int) templ.Attributes {
	attrs := templ.Attributes{}
	maps.Copy(attrs, o.AtributosErro())
	if o.Foco && i == 0 {
		attrs["autofocus"] = true
	}
	return attrs
}

// atributosGrupo ligam o <fieldset> à dica e ao erro. aria-invalid não vale
// em <fieldset>: fica nos controles de dentro (AtributosErro ou
// OpMarcador.Invalido).
func (o OpCampo) atributosGrupo() templ.Attributes {
	attrs := o.Controle()
	delete(attrs, "id")
	delete(attrs, "name")
	delete(attrs, "class")
	delete(attrs, "aria-invalid")
	delete(attrs, "autofocus")
	return attrs
}

// OpMarcador configura o componente Marcador (checkbox ou radio com rótulo).
type OpMarcador struct {
	Tipo            string // "checkbox" (padrão) ou "radio"
	Nome            string
	Valor           string
	Rotulo          string // texto visível
	RotuloAcessivel string // aria-label, quando o visível é abreviado ("S" → "segunda")
	Marcado         bool
	Invalido        bool // aria-invalid (o erro fica no Grupo)
	// Atributos extras do input: no formulário, os de OpCampo.AtributosItem
	// (aria-invalid + aria-describedby do erro e autofocus). Não use junto de
	// Invalido.
	Atributos templ.Attributes
}

func (o OpMarcador) tipo() string {
	if o.Tipo == "" {
		return "checkbox"
	}
	return o.Tipo
}

// VarianteOpcao escolhe a aparência do componente Opcao (classe .opcao-<variante>).
type VarianteOpcao string

const (
	// OpcaoCartao: cartão com título e descrição, em grade ("Como você registra?").
	OpcaoCartao VarianteOpcao = "cartao"
	// OpcaoSegmento: um segmento de um controle segmentado ("Todo dia · X por semana…").
	OpcaoSegmento VarianteOpcao = "segmento"
	// OpcaoChip: chip compacto de sugestão ("km", "ml", "outra").
	OpcaoChip VarianteOpcao = "chip"
	// OpcaoDia: chip redondo de uma letra (S T Q Q S S D).
	OpcaoDia VarianteOpcao = "dia"
	// OpcaoCor: amostra da cor em cima do nome ("Cor"); a marcada ganha um ✓.
	OpcaoCor VarianteOpcao = "cor"
)

// OpOpcao configura o componente Opcao: um radio (ou checkbox) escondido
// visualmente e o rótulo todo como alvo de toque (≥ 44 px). O estado marcado
// e o foco aparecem por CSS no irmão .opcao-corpo, sem depender de :has().
type OpOpcao struct {
	Variante   VarianteOpcao // vazio = chip
	Tipo       string        // "radio" (padrão) ou "checkbox"
	ID         string        // opcional; alvo de seletores :has() do CSS
	Nome       string
	Valor      string
	Rotulo     string
	Descricao  string // linha secundária (só no cartão)
	Cor        string // slug da amostra (só em OpcaoCor)
	Marcado    bool
	Desativado bool
	Atributos  templ.Attributes // aria-invalid, autofocus, data-*…
}

func (o OpOpcao) tipo() string {
	if o.Tipo == "" {
		return "radio"
	}
	return o.Tipo
}

func (o OpOpcao) classes() string {
	v := o.Variante
	if v == "" {
		v = OpcaoChip
	}
	return "opcao opcao-" + string(v)
}

// VarianteSelo escolhe a classe .selo-<variante>.
type VarianteSelo string

const (
	SeloSucesso  VarianteSelo = "sucesso"
	SeloParcial  VarianteSelo = "parcial"
	SeloPendente VarianteSelo = "pendente"
	SeloMarca    VarianteSelo = "marca"
)

// OpChip configura o componente ChipRapido.
type OpChip struct {
	Rotulo          string // rótulo livre, vindo dos dados ("+250 ml")
	RotuloAcessivel string // aria-label com contexto; vazio = só o rótulo
	Primario        bool   // chip preenchido (no card)
	Tipo            string // "submit" (padrão) ou "button"
	Atributos       templ.Attributes
}

func (o OpChip) classes() string {
	if o.Primario {
		return "chip-rapido chip-rapido-primario"
	}
	return "chip-rapido"
}

// OpCheckin configura o componente BotaoCheckin.
type OpCheckin struct {
	Rotulo    string // estável: "Academia feita hoje"
	Feito     bool   // aria-pressed
	Tipo      string // "submit" (padrão) ou "button"
	Atributos templ.Attributes
}

// TipoAviso escolhe a aparência do aviso e se ele vai para role="alert".
type TipoAviso string

const (
	AvisoInfo    TipoAviso = "info"
	AvisoSucesso TipoAviso = "sucesso"
	AvisoErro    TipoAviso = "erro"
)

// OpAviso configura o componente Aviso.
type OpAviso struct {
	Tipo     TipoAviso // vazio = info
	Mensagem string
	// IDMensagem é o id do <p> da mensagem, para uma ação do aviso apontar
	// para ela (aria-describedby); vazio = sem id.
	IDMensagem string
}

func (o OpAviso) tipoOuInfo() TipoAviso {
	if o.Tipo == "" {
		return AvisoInfo
	}
	return o.Tipo
}

// OpEstadoVazio configura o componente EstadoVazio.
type OpEstadoVazio struct {
	Icone  templ.Component // ex.: IconeList("size-6"); opcional
	Titulo string
	Texto  string
}

func tipoOuSubmit(tipo string) string {
	if tipo == "" {
		return "submit"
	}
	return tipo
}

func classeCom(base, extra string) string {
	if extra == "" {
		return base
	}
	return base + " " + extra
}

func simNao(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// numero formata para atributos HTML (ponto decimal, sem zeros à toa).
func numero(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// barra são os valores de <progress> já saneados: max > 0 e 0 ≤ valor ≤ max.
type barra struct {
	valor, maximo float64
	feito         bool
}

func novaBarra(valor, maximo float64) barra {
	if maximo <= 0 {
		return barra{valor: 0, maximo: 1}
	}
	feito := valor >= maximo
	return barra{valor: min(max(valor, 0), maximo), maximo: maximo, feito: feito}
}
