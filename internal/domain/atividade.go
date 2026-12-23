package domain

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Limites das regras de negócio de atividades.
const (
	TamanhoMaxNome          = 60
	TamanhoMaxDescricao     = 280
	TamanhoMaxUnidade       = 12
	VezesSemanaMin          = 1
	VezesSemanaMax          = 7
	MaxAtividadesPorUsuario = 100
)

// UnidadePadraoContagem é a unidade exibida quando uma Contagem não tem uma.
const UnidadePadraoContagem = "vezes"

// Atividade é algo que o usuário quer acompanhar. O domínio é genérico (P3):
// tipo, unidade, valores rápidos e meta vêm da configuração do usuário.
type Atividade struct {
	ID             int64
	UsuarioID      int64
	Nome           string
	Descricao      string
	Tipo           TipoRegistro
	Unidade        string
	ValoresRapidos ValoresRapidos
	ModoMeta       ModoMeta
	AlvoDia        Centesimos // 0 em Sem meta
	VezesSemana    int        // só em X por semana
	DiasSemana     DiasSemana // só em Dias fixos
	MetaDesde      Data       // desde quando vale a meta atual
	SequenciaDesde Data       // última troca de modo; zero = nunca trocou
	ArquivadaEm    time.Time  // zero = ativa
	Cor            Cor
	CriadoEm       time.Time
	AtualizadoEm   time.Time
}

// Arquivada informa se a atividade está arquivada.
func (a Atividade) Arquivada() bool { return !a.ArquivadaEm.IsZero() }

// UnidadeExibida é a unidade para mostrar ao lado dos valores: em Contagem
// sem unidade, "vezes"; em Sim/não, nenhuma.
func (a Atividade) UnidadeExibida() string {
	if a.Tipo == TipoContagem && a.Unidade == "" {
		return UnidadePadraoContagem
	}
	return a.Unidade
}

// ResumoMeta descreve tipo e meta em texto: "Quantidade · 2.000 ml por dia",
// "Sim/não · 3x por semana", "Contagem · 8 vezes em seg, qua, sex".
func (a Atividade) ResumoMeta() string {
	return a.Tipo.Rotulo() + " · " + a.DescricaoMeta()
}

// DescricaoMeta é só a parte da meta do ResumoMeta: "2.000 ml por dia",
// "3x por semana", "sem meta".
func (a Atividade) DescricaoMeta() string { return a.DescricaoDe(a.Meta()) }

// DescricaoDe descreve a meta m com o tipo e a unidade da atividade, como
// DescricaoMeta: as metas anteriores da página da atividade ("até 01/11:
// 3x por semana", RF-11).
func (a Atividade) DescricaoDe(m Meta) string {
	alvo := m.AlvoDia.ComUnidade(a.UnidadeExibida())
	switch m.Modo {
	case MetaDiaria:
		if a.Tipo == TipoSimNao {
			return "todo dia"
		}
		return alvo + " por dia"
	case MetaSemanal:
		meta := fmt.Sprintf("%dx por semana", m.VezesSemana)
		if a.Tipo != TipoSimNao {
			meta = alvo + " por dia, " + meta
		}
		return meta
	case MetaDiasFixos:
		if a.Tipo == TipoSimNao {
			return m.DiasSemana.Resumo()
		}
		return alvo + " " + m.DiasSemana.ResumoComPreposicao()
	default:
		return "sem meta"
	}
}

// ProgressoDia é o progresso de um total v do dia, com a meta m com que o
// dia é avaliado (a da época, RN-14), em pt-BR e com a unidade exibida:
// "1.250 de 2.000 ml", com " ✓" acima do alvo ("2.300 de 2.000 ml ✓"); em
// Sem meta, só o total ("3 copos"); no Sim/não, "Feito". Sem registro (v =
// 0 no Sim/não e no Sem meta), "Sem registro": a Hoje troca esse caso pelos
// textos do card ("Pendente", "Nada hoje"). Usado pela Hoje e pelo MCP.
func (a Atividade) ProgressoDia(m Meta, v Centesimos) string {
	if a.Tipo == TipoSimNao {
		if v >= ValorFeito {
			return "Feito"
		}
		return "Sem registro"
	}
	u := a.UnidadeExibida()
	if m.Modo == MetaSemMeta {
		if v == 0 {
			return "Sem registro"
		}
		return v.ComUnidade(u)
	}
	s := v.String() + " de " + m.AlvoDia.ComUnidade(u)
	if v > m.AlvoDia {
		s += " ✓"
	}
	return s
}

// EntradaAtividade são os dados crus, como vieram do formulário.
type EntradaAtividade struct {
	Nome           string
	Descricao      string
	Tipo           string
	Unidade        string
	ValoresRapidos []string // um por campo; vazios são ignorados
	ModoMeta       string
	AlvoDia        string
	VezesSemana    string
	DiasSemana     []string // "0" = segunda … "6" = domingo
	Cor            string   // vazia = CorPadrao
}

// DadosAtividade são os dados já validados e normalizados, prontos para gravar.
// Campos que não se aplicam ao tipo/modo ficam zerados (o store grava NULL).
type DadosAtividade struct {
	Nome           string
	NomeChave      string
	Descricao      string
	Tipo           TipoRegistro
	Unidade        string
	ValoresRapidos ValoresRapidos
	ModoMeta       ModoMeta
	AlvoDia        Centesimos
	VezesSemana    int
	DiasSemana     DiasSemana
	Cor            Cor
}

// ValidarAtividade normaliza a entrada e aplica as regras de RF-02/RF-03/RF-04.
// Campos que não se aplicam ao tipo ou ao modo escolhidos são ignorados (o
// formulário sem JS mostra todos). Devolve erros por campo; se ErrosValidacao
// for nil, os dados são válidos.
func ValidarAtividade(e EntradaAtividade) (DadosAtividade, ErrosValidacao) {
	erros := ErrosValidacao{}
	d := DadosAtividade{
		Nome:      NormalizarNome(e.Nome),
		Descricao: strings.TrimSpace(e.Descricao),
		Tipo:      TipoRegistro(strings.ToUpper(strings.TrimSpace(e.Tipo))),
		ModoMeta:  ModoMeta(strings.ToUpper(strings.TrimSpace(e.ModoMeta))),
	}
	d.NomeChave = ChaveNome(d.Nome)

	switch n := utf8.RuneCountInString(d.Nome); {
	case n == 0:
		erros["nome"] = "Informe o nome da atividade."
	case n > TamanhoMaxNome:
		erros["nome"] = fmt.Sprintf("Use no máximo %d caracteres.", TamanhoMaxNome)
	}

	if utf8.RuneCountInString(d.Descricao) > TamanhoMaxDescricao {
		erros["descricao"] = fmt.Sprintf("Use no máximo %d caracteres.", TamanhoMaxDescricao)
	}

	if !d.Tipo.Valido() {
		erros["tipo"] = "Escolha um tipo."
	} else if d.Tipo != TipoSimNao {
		d.Unidade = NormalizarNome(e.Unidade)
		switch n := utf8.RuneCountInString(d.Unidade); {
		case n == 0 && d.Tipo == TipoQuantidade:
			erros["unidade"] = "Informe a unidade."
		case n > TamanhoMaxUnidade:
			erros["unidade"] = fmt.Sprintf("Use no máximo %d caracteres.", TamanhoMaxUnidade)
		}
		var msg string
		if d.ValoresRapidos, msg = ValidarValoresRapidos(d.Tipo, e.ValoresRapidos); msg != "" {
			erros["valores_rapidos"] = msg
		}
	}

	d.Cor = CorPadrao
	if e.Cor != "" {
		if d.Cor = Cor(e.Cor); !d.Cor.Valida() {
			erros["cor"] = "Escolha uma das cores da lista."
		}
	}

	if !d.ModoMeta.Valido() {
		erros["modo_meta"] = "Escolha uma meta."
	}

	// Alvo do dia: em toda meta, menos Sem meta; em Sim/não é sempre "feito".
	if d.ModoMeta.Valido() && d.ModoMeta != MetaSemMeta && d.Tipo.Valido() {
		var msg string
		if d.AlvoDia, msg = ValorDoTipo(d.Tipo, e.AlvoDia); msg != "" {
			erros["alvo_dia"] = msg
		}
	}

	switch d.ModoMeta {
	case MetaSemanal:
		x, err := strconv.Atoi(strings.TrimSpace(e.VezesSemana))
		if err != nil || x < VezesSemanaMin || x > VezesSemanaMax {
			erros["vezes_semana"] = fmt.Sprintf("Escolha de %d a %d vezes por semana.", VezesSemanaMin, VezesSemanaMax)
		} else {
			d.VezesSemana = x
		}
	case MetaDiasFixos:
		dias, ok := lerDiasSemana(e.DiasSemana)
		switch {
		case !ok:
			erros["dias_semana"] = "Dia da semana inválido."
		case dias == 0:
			erros["dias_semana"] = "Escolha pelo menos um dia."
		default:
			d.DiasSemana = dias
		}
	}

	if erros.Vazio() {
		return d, nil
	}
	return d, erros
}

// lerDiasSemana converte os índices do formulário ("0" = segunda …
// "6" = domingo) no conjunto de bits.
func lerDiasSemana(entradas []string) (DiasSemana, bool) {
	var dias DiasSemana
	for _, e := range entradas {
		i, err := strconv.Atoi(strings.TrimSpace(e))
		if err != nil || i < 0 || i > 6 {
			return 0, false
		}
		dias |= 1 << i
	}
	return dias, true
}

// ErrNomeDuplicado: cada usuário só pode ter uma atividade com o mesmo nome,
// sem diferenciar maiúsculas nem acentos (RN-09).
var ErrNomeDuplicado = &ErroRegra{Campo: "nome", Mensagem: "Você já tem uma atividade com esse nome."}

// ErrNomeArquivado: o nome colide com uma atividade arquivada, que continua
// contando para a unicidade (RF-06). O formulário mostra um link para
// Arquivadas, de onde ela pode ser desarquivada.
var ErrNomeArquivado = &ErroRegra{Campo: "nome", Mensagem: "Você já tem uma atividade com esse nome, mas ela está arquivada."}

// ErrAtividadeArquivada: arquivada é somente leitura; desarquive para editar.
var ErrAtividadeArquivada = errors.New("atividade arquivada")

// ErrTipoComRegistros: o tipo não muda se algum dia tem valor > 0 (RN-11, Q6).
var ErrTipoComRegistros = &ErroRegra{Campo: "tipo", Mensagem: "Para mudar o tipo, crie outra atividade."}

// ErrLimiteAtividades: proteção contra abuso, já que qualquer conta Google pode entrar
// se ALLOWED_EMAILS não estiver definido. As arquivadas contam (RF-06).
var ErrLimiteAtividades = &ErroRegra{
	Campo:    CampoGeral,
	Mensagem: fmt.Sprintf("Você atingiu o limite de %d atividades, contando as arquivadas.", MaxAtividadesPorUsuario),
}
