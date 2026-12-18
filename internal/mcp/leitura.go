package mcp

import (
	"context"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"checkin/internal/app"
	"checkin/internal/domain"
)

// Tools de leitura (docs/MCP.md §5.1 a §5.3), nos dois escopos. Os schemas
// de entrada são escritos à mão (sem "null" nos opcionais, com descrição
// em pt-BR); a saída não tem outputSchema (total é bool ou número conforme
// o tipo) e volta em structuredContent, com o mesmo JSON em texto.

var naoEAberto = false

func anotacoesLeitura(titulo string) *sdk.ToolAnnotations {
	return &sdk.ToolAnnotations{Title: titulo, ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &naoEAberto}
}

func objeto(props map[string]*jsonschema.Schema) *jsonschema.Schema {
	return &jsonschema.Schema{Type: "object", Properties: props, AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}}}
}

func data(descricao string) *jsonschema.Schema {
	return &jsonschema.Schema{Type: "string", Description: descricao + " Formato AAAA-MM-DD, de 2000-01-01 até hoje."}
}

func (s *Servidor) registrarLeitura(srv *sdk.Server) {
	sdk.AddTool(srv, &sdk.Tool{
		Name:  "ver_dia",
		Title: "Ver dia",
		Description: "Mostra um dia como a tela Hoje do app: as atividades para o dia e as fora dele, o total, a situação " +
			"(feito, parcial, nao_cumprido, pendente, extra, nao_programado, sem_registro), a meta vigente no dia e a sequência atual. " +
			"Use para \"o que falta hoje?\" ou \"como fui ontem?\".",
		Annotations: anotacoesLeitura("Ver dia"),
		InputSchema: objeto(map[string]*jsonschema.Schema{
			"data": data("Dia a consultar; padrão: hoje (calendario.hoje)."),
		}),
	}, s.verDia)

	sdk.AddTool(srv, &sdk.Tool{
		Name:  "listar_atividades",
		Title: "Listar atividades",
		Description: "Lista as atividades da pessoa com ID, tipo, unidade, valores rápidos e meta atual, em ordem alfabética. " +
			"Use para descobrir o atividade_id das outras tools.",
		Annotations: anotacoesLeitura("Listar atividades"),
		InputSchema: objeto(map[string]*jsonschema.Schema{
			"incluir_arquivadas": {Type: "boolean", Description: "Inclui as arquivadas, depois das ativas; padrão: false."},
		}),
	}, s.listarAtividades)

	sdk.AddTool(srv, &sdk.Tool{
		Name:  "ver_historico",
		Title: "Ver histórico",
		Description: fmt.Sprintf("Mostra dia a dia um período de até %d dias (padrão: os últimos 7), cada dia avaliado com a meta da época, "+
			"com a sequência e o recorde atuais. Sem atividade_id, traz todas as ativas e as arquivadas com registro no período. "+
			"Use para retrospectivas da semana ou do mês.", app.MaxDiasHistorico),
		Annotations: anotacoesLeitura("Ver histórico"),
		InputSchema: objeto(map[string]*jsonschema.Schema{
			"inicio":       data("Primeiro dia do período; padrão: 6 dias antes do fim."),
			"fim":          data("Último dia do período; padrão: hoje."),
			"atividade_id": {Type: "integer", Description: "Só esta atividade (ativa ou arquivada); padrão: todas."},
		}),
	}, s.verHistorico)
}

// lerData lê uma data opcional (vazia = padrao) e confere o intervalo
// 2000-01-01 ≤ d ≤ hoje (RN-07).
func lerData(s *string, padrao, hoje domain.Data) (domain.Data, bool) {
	if s == nil {
		return padrao, true
	}
	d, err := domain.ParseData(*s)
	if err != nil || d.Depois(hoje) || d.Antes(domain.DataMinimaCheckin) {
		return domain.Data{}, false
	}
	return d, true
}

// ---------- ver_dia ----------

type entradaVerDia struct {
	Data *string `json:"data"`
}

type saidaVerDia struct {
	Calendario     calendario `json:"calendario"`
	DataConsultada string     `json:"data_consultada"`
	Resumo         resumo     `json:"resumo"`
	ParaHoje       []itemDia  `json:"para_hoje"`
	ForaDeHoje     []itemDia  `json:"fora_de_hoje"`
}

// resumo é o "X de Y feitas" (RN-22): só as atividades para o dia, sem Sem
// meta.
type resumo struct {
	Feitas         int    `json:"feitas"`
	TotalEsperadas int    `json:"total_esperadas"`
	TudoFeito      bool   `json:"tudo_feito"`
	Texto          string `json:"texto"`
}

type itemDia struct {
	AtividadeID     int64            `json:"atividade_id"`
	Nome            string           `json:"nome"`
	Tipo            string           `json:"tipo"`
	Unidade         *string          `json:"unidade"`
	ValoresRapidos  []numero         `json:"valores_rapidos"`
	MetaVigente     meta             `json:"meta_vigente"`
	TemRegistro     bool             `json:"tem_registro"`
	Total           any              `json:"total"`
	ProgressoTexto  string           `json:"progresso_texto"`
	Situacao        string           `json:"situacao"`
	ProgressoSemana *progressoSemana `json:"progresso_semana,omitempty"`
	Sequencia       *sequencia       `json:"sequencia"`
	DiasNoMes       *int             `json:"dias_no_mes,omitempty"`
}

type progressoSemana struct {
	DiasCumpridos int  `json:"dias_cumpridos"`
	VezesSemana   int  `json:"vezes_semana"`
	Cumprida      bool `json:"cumprida"`
}

// sequencia é a sequência em hoje (RF-10); unidade: "dias" (Diária),
// "semanas" (X por semana) ou "dias_programados" (Dias fixos).
type sequencia struct {
	Valor   int    `json:"valor"`
	Unidade string `json:"unidade"`
	EmRisco bool   `json:"em_risco"`
	Recorde int    `json:"recorde"`
}

func sequenciaDe(e domain.EstadoSequencia) *sequencia {
	if !e.TemSequencia {
		return nil // Sem meta não tem sequência (RN-21)
	}
	u := "dias"
	switch e.Modo {
	case domain.MetaSemanal:
		u = "semanas"
	case domain.MetaDiasFixos:
		u = "dias_programados"
	}
	return &sequencia{Valor: e.Atual, Unidade: u, EmRisco: e.EmRisco, Recorde: e.Recorde}
}

func (s *Servidor) verDia(ctx context.Context, req *sdk.CallToolRequest, in entradaVerDia) (*sdk.CallToolResult, any, error) {
	hoje := s.app.Hoje()
	cred, ok := credencialDa(req)
	if !ok {
		return nil, nil, errSemCredencial
	}
	dia, ok := lerData(in.Data, hoje, hoje)
	if !ok {
		return resultadoErro(erroData(hoje), hoje), nil, nil
	}
	d, err := s.app.LerDia(ctx, cred.Usuario.ID, dia, hoje)
	if err != nil {
		return resultadoErro(s.traduzir(ctx, "ver_dia", err, hoje), hoje), nil, nil
	}
	out := saidaVerDia{
		Calendario:     calendarioDe(hoje),
		DataConsultada: dia.String(),
		Resumo:         resumoDe(d.Resumo, dia, hoje),
		ParaHoje:       make([]itemDia, 0, len(d.ParaHoje)),
		ForaDeHoje:     make([]itemDia, 0, len(d.ForaDeHoje)),
	}
	for _, c := range d.ParaHoje {
		out.ParaHoje = append(out.ParaHoje, itemDiaDe(c, d.Estados[c.Atividade.ID], dia))
	}
	for _, c := range d.ForaDeHoje {
		out.ForaDeHoje = append(out.ForaDeHoje, itemDiaDe(c, d.Estados[c.Atividade.ID], dia))
	}
	return nil, out, nil
}

func resumoDe(r domain.ResumoHoje, dia, hoje domain.Data) resumo {
	out := resumo{Feitas: r.Feitas, TotalEsperadas: r.Total, TudoFeito: r.TudoFeito()}
	switch {
	case r.Total == 0:
		out.Texto = "Nenhuma atividade com meta para este dia."
	case out.TudoFeito && dia == hoje:
		out.Texto = "Tudo feito hoje."
	case out.TudoFeito:
		out.Texto = "Tudo feito neste dia."
	default:
		out.Texto = fmt.Sprintf("%d de %d feitas.", r.Feitas, r.Total)
	}
	return out
}

func itemDiaDe(c domain.CardHoje, e domain.EstadoDia, dia domain.Data) itemDia {
	a := c.Atividade
	it := itemDia{
		AtividadeID:    a.ID,
		Nome:           a.Nome,
		Tipo:           string(a.Tipo),
		Unidade:        unidade(a),
		ValoresRapidos: valoresRapidos(a),
		MetaVigente:    metaDe(a.Tipo, c.Meta),
		TemRegistro:    c.Valor > 0,
		Total:          total(a.Tipo, c.Valor),
		ProgressoTexto: progressoTexto(a, c.Meta, c.Valor),
		Situacao:       situacao(e, c.Meta, dia),
		Sequencia:      sequenciaDe(c.Sequencia),
	}
	switch c.Meta.Modo {
	case domain.MetaSemanal:
		it.ProgressoSemana = &progressoSemana{
			DiasCumpridos: c.NaSemana,
			VezesSemana:   c.Meta.VezesSemana,
			Cumprida:      c.NaSemana >= c.Meta.VezesSemana,
		}
	case domain.MetaSemMeta:
		n := c.DiasNoMes
		it.DiasNoMes = &n
	}
	return it
}

// ---------- listar_atividades ----------

type entradaListar struct {
	IncluirArquivadas *bool `json:"incluir_arquivadas"`
}

type saidaListar struct {
	Calendario calendario      `json:"calendario"`
	Atividades []itemAtividade `json:"atividades"`
}

type itemAtividade struct {
	AtividadeID    int64    `json:"atividade_id"`
	Nome           string   `json:"nome"`
	Descricao      string   `json:"descricao"`
	Tipo           string   `json:"tipo"`
	Unidade        *string  `json:"unidade"`
	ValoresRapidos []numero `json:"valores_rapidos"`
	MetaAtual      meta     `json:"meta_atual"`
	MetaDesde      string   `json:"meta_desde"`
	Arquivada      bool     `json:"arquivada"`
	ArquivadaEm    *string  `json:"arquivada_em"`
}

func (s *Servidor) listarAtividades(ctx context.Context, req *sdk.CallToolRequest, in entradaListar) (*sdk.CallToolResult, any, error) {
	hoje := s.app.Hoje()
	cred, ok := credencialDa(req)
	if !ok {
		return nil, nil, errSemCredencial
	}
	as, err := s.app.ListarAtividades(ctx, cred.Usuario.ID, in.IncluirArquivadas != nil && *in.IncluirArquivadas)
	if err != nil {
		return resultadoErro(s.traduzir(ctx, "listar_atividades", err, hoje), hoje), nil, nil
	}
	out := saidaListar{Calendario: calendarioDe(hoje), Atividades: make([]itemAtividade, 0, len(as))}
	for _, a := range as {
		it := itemAtividade{
			AtividadeID:    a.ID,
			Nome:           a.Nome,
			Descricao:      a.Descricao,
			Tipo:           string(a.Tipo),
			Unidade:        unidade(a),
			ValoresRapidos: valoresRapidos(a),
			MetaAtual:      metaDe(a.Tipo, a.Meta()),
			MetaDesde:      a.MetaDesde.String(),
			Arquivada:      a.Arquivada(),
		}
		if a.Arquivada() {
			em := domain.DataDe(a.ArquivadaEm).String() // dia em São Paulo
			it.ArquivadaEm = &em
		}
		out.Atividades = append(out.Atividades, it)
	}
	return nil, out, nil
}

// ---------- ver_historico ----------

type entradaHistorico struct {
	Inicio      *string `json:"inicio"`
	Fim         *string `json:"fim"`
	AtividadeID *int64  `json:"atividade_id"`
}

type saidaHistorico struct {
	Calendario calendario      `json:"calendario"`
	Inicio     string          `json:"inicio"`
	Fim        string          `json:"fim"`
	Atividades []itemHistorico `json:"atividades"`
}

type itemHistorico struct {
	AtividadeID        int64        `json:"atividade_id"`
	Nome               string       `json:"nome"`
	Tipo               string       `json:"tipo"`
	Unidade            *string      `json:"unidade"`
	Arquivada          bool         `json:"arquivada"`
	Sequencia          *int         `json:"sequencia"`
	Recorde            *int         `json:"recorde"`
	CumpridosNoPeriodo int          `json:"cumpridos_no_periodo"`
	MetasNoPeriodo     []versaoMeta `json:"metas_no_periodo"`
	Dias               []diaPeriodo `json:"dias"`
}

// versaoMeta é uma meta que valeu em algum dia do período: de desde
// (inclusive) até ate (exclusive; null = a atual).
type versaoMeta struct {
	Desde string  `json:"desde"`
	Ate   *string `json:"ate"`
	Meta  meta    `json:"meta"`
}

type diaPeriodo struct {
	Data        string  `json:"data"`
	TemRegistro bool    `json:"tem_registro"`
	Total       any     `json:"total"`
	AlvoVigente *numero `json:"alvo_vigente"`
	Situacao    string  `json:"situacao"`
	MetaModo    string  `json:"meta_modo"`
}

func (s *Servidor) verHistorico(ctx context.Context, req *sdk.CallToolRequest, in entradaHistorico) (*sdk.CallToolResult, any, error) {
	hoje := s.app.Hoje()
	cred, ok := credencialDa(req)
	if !ok {
		return nil, nil, errSemCredencial
	}
	fim, ok := lerData(in.Fim, hoje, hoje)
	if !ok {
		return resultadoErro(erroData(hoje), hoje), nil, nil
	}
	padraoInicio := fim.SomarDias(-6)
	if padraoInicio.Antes(domain.DataMinimaCheckin) {
		padraoInicio = domain.DataMinimaCheckin
	}
	inicio, ok := lerData(in.Inicio, padraoInicio, hoje)
	if !ok {
		return resultadoErro(erroData(hoje), hoje), nil, nil
	}
	p, err := s.app.HistoricoPeriodo(ctx, cred.Usuario.ID, inicio, fim, in.AtividadeID, hoje)
	if err != nil {
		return resultadoErro(s.traduzir(ctx, "ver_historico", err, hoje), hoje), nil, nil
	}
	out := saidaHistorico{
		Calendario: calendarioDe(hoje),
		Inicio:     p.Inicio.String(),
		Fim:        p.Fim.String(),
		Atividades: make([]itemHistorico, 0, len(p.Atividades)),
	}
	for _, h := range p.Atividades {
		out.Atividades = append(out.Atividades, itemHistoricoDe(h, p.Inicio, p.Fim))
	}
	return nil, out, nil
}

func itemHistoricoDe(h app.HistoricoPeriodo, inicio, fim domain.Data) itemHistorico {
	a := h.Atividade
	it := itemHistorico{
		AtividadeID:        a.ID,
		Nome:               a.Nome,
		Tipo:               string(a.Tipo),
		Unidade:            unidade(a),
		Arquivada:          a.Arquivada(),
		CumpridosNoPeriodo: h.Cumpridos,
		MetasNoPeriodo:     metasNoPeriodo(a, h.Anteriores, inicio, fim),
		Dias:               make([]diaPeriodo, 0, len(h.Dias)),
	}
	if h.Sequencia.TemSequencia {
		atual, recorde := h.Sequencia.Atual, h.Sequencia.Recorde
		it.Sequencia, it.Recorde = &atual, &recorde
	}
	for _, d := range h.Dias {
		dia := diaPeriodo{
			Data:        d.Data.String(),
			TemRegistro: d.Valor > 0,
			Total:       total(a.Tipo, d.Valor),
			Situacao:    situacao(d.Estado, d.Meta, d.Data),
			MetaModo:    string(d.Meta.Modo),
		}
		if a.Tipo != domain.TipoSimNao && d.Meta.Modo != domain.MetaSemMeta {
			alvo := numero(d.Meta.AlvoDia)
			dia.AlvoVigente = &alvo
		}
		it.Dias = append(it.Dias, dia)
	}
	return it
}

// metasNoPeriodo são as versões da meta vigentes em algum dia de inicio a
// fim, na ordem, com a mesma regra de domain.MetaVigente (antes da versão
// mais antiga, vale a mais antiga).
func metasNoPeriodo(a domain.Atividade, anteriores []domain.VersaoMeta, inicio, fim domain.Data) []versaoMeta {
	atual := len(anteriores) // índice da meta atual
	indice := func(d domain.Data) int {
		if !d.Antes(a.MetaDesde) {
			return atual
		}
		for i, v := range anteriores {
			if d.Antes(v.Ate) {
				return i
			}
		}
		return atual
	}
	out := []versaoMeta{}
	ultimo := -1
	for d := inicio; !d.Depois(fim); d = d.SomarDias(1) {
		i := indice(d)
		if i == ultimo {
			continue
		}
		ultimo = i
		if i == atual {
			out = append(out, versaoMeta{Desde: a.MetaDesde.String(), Meta: metaDe(a.Tipo, a.Meta())})
			continue
		}
		v := anteriores[i]
		ate := v.Ate.String()
		out = append(out, versaoMeta{Desde: v.Desde.String(), Ate: &ate, Meta: metaDe(a.Tipo, v.Meta)})
	}
	return out
}
