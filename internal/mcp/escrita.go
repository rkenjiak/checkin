package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"checkin/internal/app"
	"checkin/internal/domain"
)

// Tools de escrita (docs/MCP.md §5.4 e §5.5), só no servidor de ESCRITA.
// Os handlers são crus (sdk.Server.AddTool): os argumentos chegam como o
// JSON recebido e os números são lidos pelo literal, sem passar por
// float64 (0.29 é 29 centésimos, não 28,999…), com as mesmas regras da web
// (domain.LerValorCheckin e domain.LerTotalDia).

const (
	toolRegistrar = "registrar_checkin"
	toolCorrigir  = "corrigir_dia"
)

// ehEscrita diz se a tool grava (só no escopo ESCRITA).
func ehEscrita(tool string) bool { return tool == toolRegistrar || tool == toolCorrigir }

// tempoMaxEscrita limita uma escrita desligada do cancelamento do cliente.
const tempoMaxEscrita = 20 * time.Second

var (
	falso      = false
	verdadeiro = true
)

func (s *Servidor) registrarEscrita(srv *sdk.Server) {
	registrar := objeto(map[string]*jsonschema.Schema{
		"atividade_id": {Type: "integer", Description: "ID da atividade (listar_atividades ou ver_dia)."},
		"acao": {Type: "string", Enum: []any{"definir", "somar", "subtrair"},
			Description: "definir: só em SIM_NAO, com feito. somar ou subtrair: só em CONTAGEM e QUANTIDADE, com valor (subtrair para em 0)."},
		"feito": {Type: "boolean", Description: "Só em SIM_NAO com definir: true marca como feito, false desmarca."},
		"valor": {Type: "number", Description: "Só com somar ou subtrair: quanto somar ou tirar do total do dia, maior que 0, " +
			"na unidade da atividade e com até 2 casas decimais (CONTAGEM: inteiro). Ex.: 250, 5.2."},
		"data": data("Dia do registro; padrão: hoje (calendario.hoje)."),
	})
	registrar.Required = []string{"atividade_id", "acao"}
	srv.AddTool(&sdk.Tool{
		Name:  toolRegistrar,
		Title: "Registrar check-in",
		Description: "Registra um check-in em uma atividade num dia (padrão: hoje): em SIM_NAO, marca ou desmarca como feito; " +
			"em CONTAGEM e QUANTIDADE, soma ou subtrai do total do dia. Devolve total_anterior e total_novo, o progresso, " +
			"a situação, a sequência e os eventos de celebração. Use para \"fui na academia\", \"bebi 500 ml\", \"tira 1 copo\". " +
			"Se a chamada falhar por rede ou timeout, confira com ver_dia antes de repetir um somar ou subtrair.",
		Annotations: &sdk.ToolAnnotations{
			Title: "Registrar check-in", DestructiveHint: &falso, IdempotentHint: false, OpenWorldHint: &falso,
		},
		InputSchema: registrar,
	}, s.registrarCheckin)

	corrigir := objeto(map[string]*jsonschema.Schema{
		"atividade_id": {Type: "integer", Description: "ID da atividade (listar_atividades ou ver_dia)."},
		"data":         data("Dia a corrigir."),
		"feito":        {Type: "boolean", Description: "Obrigatório em SIM_NAO: true = feito, false = sem registro."},
		"total": {Type: "number", Description: "Obrigatório em CONTAGEM e QUANTIDADE: o total exato do dia, de 0 em diante " +
			"(0 zera o dia), na unidade da atividade e com até 2 casas decimais (CONTAGEM: inteiro)."},
	})
	corrigir.Required = []string{"atividade_id", "data"}
	srv.AddTool(&sdk.Tool{
		Name:  toolCorrigir,
		Title: "Corrigir dia",
		Description: "Define o total exato de uma atividade num dia, de 2000-01-01 até hoje, substituindo o que havia (inclusive zerar), " +
			"como o editor de dia do app. Use só quando a pessoa pedir para acertar ou zerar um dia (\"ontem na verdade bebi 1.800 ml\", " +
			"\"zera hoje\"); para somar ao dia, use registrar_checkin. Devolve o mesmo recibo de registrar_checkin e pode " +
			"trazer SEQUENCIA_RECUPERADA.",
		Annotations: &sdk.ToolAnnotations{
			Title: "Corrigir dia", DestructiveHint: &verdadeiro, IdempotentHint: true, OpenWorldHint: &falso,
		},
		InputSchema: corrigir,
	}, s.corrigirDia)
}

// bloquearEscrita é o middleware do servidor de LEITURA: uma chave "Só
// consultar" não vê as tools de escrita no tools/list, e chamá-las mesmo
// assim dá ESCOPO_INSUFICIENTE (em vez do "unknown tool" do SDK).
func (s *Servidor) bloquearEscrita(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		if r, ok := req.(*sdk.CallToolRequest); ok && method == "tools/call" && r.Params != nil && ehEscrita(r.Params.Name) {
			return resultadoErro(erroEscopo, s.app.Hoje()), nil
		}
		return next(ctx, method, req)
	}
}

// desacoplar separa a tool de escrita do cancelamento da requisição: se o
// cliente desiste (timeout, conexão fechada) com a tool já em andamento, a
// gravação termina do mesmo jeito, com um limite de tempo próprio.
func desacoplar(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), tempoMaxEscrita)
}

// recibo é a saída das tools de escrita (docs/MCP.md §5.4): total_anterior
// e total_novo sempre presentes (bool no Sim/não, número nos demais).
type recibo struct {
	OK             bool       `json:"ok"`
	Calendario     calendario `json:"calendario"`
	AtividadeID    int64      `json:"atividade_id"`
	Nome           string     `json:"nome"`
	Data           string     `json:"data"`
	Acao           string     `json:"acao,omitempty"`
	Unidade        *string    `json:"unidade"`
	TotalAnterior  any        `json:"total_anterior"`
	TotalNovo      any        `json:"total_novo"`
	ProgressoTexto string     `json:"progresso_texto"`
	Situacao       string     `json:"situacao"`
	Sequencia      *sequencia `json:"sequencia"`
	Eventos        []string   `json:"eventos"`
}

func novoRecibo(a domain.Atividade, dia, hoje domain.Data, antes, depois domain.Centesimos, c domain.CardHoje, e domain.EstadoDia, ev []app.Evento) recibo {
	r := recibo{
		OK:             true,
		Calendario:     calendarioDe(hoje),
		AtividadeID:    a.ID,
		Nome:           a.Nome,
		Data:           dia.String(),
		Unidade:        unidade(a),
		TotalAnterior:  total(a.Tipo, antes),
		TotalNovo:      total(a.Tipo, depois),
		ProgressoTexto: a.ProgressoDia(c.Meta, depois),
		Situacao:       situacao(e, c.Meta, dia),
		Sequencia:      sequenciaDe(c.Sequencia),
		Eventos:        make([]string, 0, len(ev)),
	}
	for _, x := range ev {
		r.Eventos = append(r.Eventos, string(x))
	}
	return r
}

// resultadoOK é o resultado de sucesso: o JSON em structuredContent e o
// mesmo JSON como texto (como fazem as tools tipadas do SDK).
func resultadoOK(v any) (*sdk.CallToolResult, error) {
	bruto, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return &sdk.CallToolResult{
		Content:           []sdk.Content{&sdk.TextContent{Text: string(bruto)}},
		StructuredContent: json.RawMessage(bruto),
	}, nil
}

// ---------- argumentos crus ----------

// argumentos são os argumentos da chamada, cada um com o literal JSON
// recebido.
type argumentos map[string]json.RawMessage

// lerArgumentos lê o objeto de argumentos token a token: recusa campo
// repetido (json.Unmarshal ficaria com o último, e {"valor":5.255,"valor":1}
// esconderia o inválido), tokens depois do objeto e campos fora da lista
// (additionalProperties: false).
func lerArgumentos(bruto json.RawMessage, campos ...string) (argumentos, error) {
	args := argumentos{}
	b := bytes.TrimSpace(bruto)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return args, nil
	}
	naoObjeto := erroValor("Os argumentos precisam ser um objeto JSON.")
	dec := json.NewDecoder(bytes.NewReader(b))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, naoObjeto
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, naoObjeto
		}
		k, _ := t.(string) // dentro de um objeto, a chave é sempre string
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, naoObjeto
		}
		if _, ok := args[k]; ok {
			return nil, erroValor(fmt.Sprintf("Campo repetido: %s.", k))
		}
		args[k] = v
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('}') {
		return nil, naoObjeto
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, naoObjeto
	}
	for k := range args {
		if !slices.Contains(campos, k) {
			return nil, erroValor(fmt.Sprintf("Campo desconhecido: %s. Aceitos: %s.", k, strings.Join(campos, ", ")))
		}
	}
	// null vale como ausente.
	for k, v := range args {
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			delete(args, k)
		}
	}
	return args, nil
}

func (a argumentos) tem(campo string) bool { _, ok := a[campo]; return ok }

// id lê o atividade_id: um inteiro JSON (2.0 vale 2, como no JSON Schema
// integer). Texto, booleano, fração ou expoente: VALOR_INVALIDO (o formato
// está errado, não a atividade). Inteiro ≤ 0 (ou grande demais) não existe:
// ATIVIDADE_NAO_ENCONTRADA.
func (a argumentos) id() (int64, error) {
	formato := func(msg string) error {
		return erroTool{
			Codigo: codigoValorInvalido, Mensagem: msg,
			Sugestao: "Chame listar_atividades para descobrir o atividade_id.",
		}
	}
	bruto, ok := a["atividade_id"]
	if !ok {
		return 0, formato("Informe atividade_id.")
	}
	s := string(bytes.TrimSpace(bruto))
	if !json.Valid(bruto) || s == "" || (s[0] != '-' && (s[0] < '0' || s[0] > '9')) || strings.ContainsAny(s, "eE") {
		return 0, formato("atividade_id deve ser um número inteiro JSON (não texto), como 17.")
	}
	if inteira, fracao, ok := strings.Cut(s, "."); ok {
		if strings.Trim(fracao, "0") != "" {
			return 0, formato("atividade_id deve ser um número inteiro JSON (sem fração), como 17.")
		}
		s = inteira
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 0, erroAtividadeNaoEncontrada
	}
	return n, nil
}

// dia lê a data (YYYY-MM-DD); ausente, padrao (nil = obrigatória). Confere
// 2000-01-01 ≤ data ≤ hoje (RN-07).
func (a argumentos) dia(padrao *domain.Data, hoje domain.Data) (domain.Data, error) {
	bruto, ok := a["data"]
	if !ok {
		if padrao == nil {
			return domain.Data{}, erroData(hoje)
		}
		return *padrao, nil
	}
	var s string
	if err := json.Unmarshal(bruto, &s); err != nil {
		return domain.Data{}, erroData(hoje)
	}
	d, ok := lerData(&s, hoje, hoje)
	if !ok {
		return domain.Data{}, erroData(hoje)
	}
	return d, nil
}

// feito lê o feito do Sim/não (obrigatório).
func (a argumentos) feito() (domain.Centesimos, error) {
	var f bool
	bruto, ok := a["feito"]
	if !ok || json.Unmarshal(bruto, &f) != nil {
		return 0, erroValor("Informe feito: true ou false.")
	}
	if f {
		return domain.ValorFeito, nil
	}
	return domain.ValorNaoFeito, nil
}

// literalNumero devolve o literal do número JSON do campo pronto para o
// domínio (domain.ParseCentesimos): sem sinal, sem expoente e sem zeros à
// direita na fração ("5.250" → "5.25", "2.0" → "2"). Nunca passa por
// float64.
func (a argumentos) literalNumero(campo string) (string, error) {
	bruto, ok := a[campo]
	if !ok {
		return "", erroValor(fmt.Sprintf("Informe %s.", campo))
	}
	s := string(bytes.TrimSpace(bruto))
	if !json.Valid(bruto) || s == "" || (s[0] != '-' && (s[0] < '0' || s[0] > '9')) {
		return "", erroValor(fmt.Sprintf("%s deve ser um número JSON, como 250 ou 5.2 (não texto).", campo))
	}
	if s[0] == '-' {
		return "", erroValor(fmt.Sprintf("%s não pode ser negativo.", campo))
	}
	if strings.ContainsAny(s, "eE") {
		return "", erroValor(fmt.Sprintf("Escreva %s sem notação científica, como 1500.", campo))
	}
	if strings.Contains(s, ".") {
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	}
	return s, nil
}

// ---------- registrar_checkin ----------

func (s *Servidor) registrarCheckin(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
	ctx, cancelar := desacoplar(ctx)
	defer cancelar()
	hoje := s.app.Hoje()
	cred, ok := credencialDa(req)
	if !ok {
		return nil, errSemCredencial
	}
	if !cred.Escopo.PodeEscrever() {
		return resultadoErro(erroEscopo, hoje), nil
	}
	r, err := s.fazerRegistro(ctx, cred.Usuario.ID, req.Params.Arguments, hoje)
	if err != nil {
		return resultadoErro(s.traduzir(ctx, toolRegistrar, err, hoje), hoje), nil
	}
	return resultadoOK(r)
}

// fazerRegistro lê os argumentos, a atividade (1 consulta) e registra com
// app.RegistrarCheckin (LerTudo: 2 leituras e a gravação): 4 consultas.
func (s *Servidor) fazerRegistro(ctx context.Context, usuarioID int64, bruto json.RawMessage, hoje domain.Data) (recibo, error) {
	args, err := lerArgumentos(bruto, "atividade_id", "acao", "feito", "valor", "data")
	if err != nil {
		return recibo{}, err
	}
	id, err := args.id()
	if err != nil {
		return recibo{}, err
	}
	var acao app.Acao
	if b, ok := args["acao"]; !ok || json.Unmarshal(b, &acao) != nil ||
		(acao != app.AcaoDefinir && acao != app.AcaoSomar && acao != app.AcaoSubtrair) {
		return recibo{}, erroAcao(`Informe acao: "definir", "somar" ou "subtrair".`)
	}
	dia, err := args.dia(&hoje, hoje)
	if err != nil {
		return recibo{}, err
	}
	a, err := s.app.ObterAtividade(ctx, usuarioID, id)
	if err != nil {
		return recibo{}, err
	}
	if a.Arquivada() {
		return recibo{}, erroArquivada
	}

	var v domain.Centesimos
	if a.Tipo == domain.TipoSimNao {
		if acao != app.AcaoDefinir || args.tem("valor") {
			return recibo{}, erroAcao(fmt.Sprintf("%q é SIM_NAO: use acao definir com feito (true ou false), sem valor.", a.Nome))
		}
		if v, err = args.feito(); err != nil {
			return recibo{}, err
		}
	} else {
		if acao == app.AcaoDefinir || args.tem("feito") {
			return recibo{}, erroAcao(fmt.Sprintf("%q é %s: use somar ou subtrair com valor; para definir o total exato do dia, use corrigir_dia.", a.Nome, a.Tipo))
		}
		lit, err := args.literalNumero("valor")
		if err != nil {
			return recibo{}, err
		}
		if v, err = domain.LerValorCheckin(a.Tipo, lit); err != nil {
			return recibo{}, err
		}
	}

	res, err := s.app.RegistrarCheckin(ctx, usuarioID, a, app.Checkin{Acao: acao, Valor: v, Data: dia}, hoje, app.LerTudo)
	if err != nil {
		return recibo{}, err
	}
	card := res.Card
	if !res.TemCard { // fora das ativas lidas (arquivada no meio): sem sequência
		card = domain.CardHoje{Meta: a.Meta()}
	}
	r := novoRecibo(a, dia, hoje, res.TotalAnterior, res.TotalNovo, card, res.Estado, res.Eventos)
	r.Acao = string(acao)
	return r, nil
}

// ---------- corrigir_dia ----------

func (s *Servidor) corrigirDia(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
	ctx, cancelar := desacoplar(ctx)
	defer cancelar()
	hoje := s.app.Hoje()
	cred, ok := credencialDa(req)
	if !ok {
		return nil, errSemCredencial
	}
	if !cred.Escopo.PodeEscrever() {
		return resultadoErro(erroEscopo, hoje), nil
	}
	r, err := s.fazerCorrecao(ctx, cred.Usuario.ID, req.Params.Arguments, hoje)
	if err != nil {
		return resultadoErro(s.traduzir(ctx, toolCorrigir, err, hoje), hoje), nil
	}
	return resultadoOK(r)
}

// fazerCorrecao lê os argumentos, a atividade e define o total do dia com
// app.DefinirTotalDia.
func (s *Servidor) fazerCorrecao(ctx context.Context, usuarioID int64, bruto json.RawMessage, hoje domain.Data) (recibo, error) {
	args, err := lerArgumentos(bruto, "atividade_id", "data", "feito", "total")
	if err != nil {
		return recibo{}, err
	}
	id, err := args.id()
	if err != nil {
		return recibo{}, err
	}
	dia, err := args.dia(nil, hoje)
	if err != nil {
		return recibo{}, err
	}
	a, err := s.app.ObterAtividade(ctx, usuarioID, id)
	if err != nil {
		return recibo{}, err
	}
	if a.Arquivada() {
		return recibo{}, erroArquivada
	}

	var v domain.Centesimos
	if a.Tipo == domain.TipoSimNao {
		if args.tem("total") {
			return recibo{}, erroAcao(fmt.Sprintf("%q é SIM_NAO: envie feito (true ou false), sem total.", a.Nome))
		}
		if v, err = args.feito(); err != nil {
			return recibo{}, err
		}
	} else {
		if args.tem("feito") {
			return recibo{}, erroAcao(fmt.Sprintf("%q é %s: envie total (o total exato do dia), sem feito.", a.Nome, a.Tipo))
		}
		lit, err := args.literalNumero("total")
		if err != nil {
			return recibo{}, err
		}
		if v, err = domain.LerTotalDia(a.Tipo, lit); err != nil {
			return recibo{}, err
		}
	}

	res, err := s.app.DefinirTotalDia(ctx, usuarioID, a, dia, v, hoje)
	if err != nil {
		return recibo{}, err
	}
	return novoRecibo(a, dia, hoje, res.TotalAnterior, res.TotalNovo, res.Card, res.Estado, res.Eventos), nil
}
