package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"checkin/internal/app"
	"checkin/internal/domain"
)

// Códigos estáveis dos erros de domínio (docs/MCP.md §6). Voltam no
// resultado da tool com isError: true; erros de HTTP e de protocolo ficam na
// camada de transporte.
const (
	codigoAtividadeNaoEncontrada = "ATIVIDADE_NAO_ENCONTRADA"
	codigoDataInvalida           = "DATA_INVALIDA"
	codigoIntervaloInvalido      = "INTERVALO_INVALIDO"
	codigoAtividadeArquivada     = "ATIVIDADE_ARQUIVADA"
	codigoAcaoIncompativel       = "ACAO_INCOMPATIVEL"
	codigoValorInvalido          = "VALOR_INVALIDO"
	codigoEscopoInsuficiente     = "ESCOPO_INSUFICIENTE"
	// codigoIndisponivel: falha de infraestrutura (banco fora do ar). A
	// mensagem nunca carrega o erro interno.
	codigoIndisponivel = "INDISPONIVEL"
)

// erroTool é um erro de domínio de uma tool, com a sugestão ao cliente.
type erroTool struct {
	Codigo   string `json:"codigo"`
	Mensagem string `json:"mensagem"`
	Sugestao string `json:"sugestao,omitempty"`
}

func (e erroTool) Error() string { return e.Codigo + ": " + e.Mensagem }

// saidaErro é o structuredContent de um erro: o código, a mensagem em pt-BR
// e o calendário do servidor (para conferir a data).
type saidaErro struct {
	Erro       erroTool   `json:"erro"`
	Calendario calendario `json:"calendario"`
}

func erroData(hoje domain.Data) erroTool {
	return erroTool{
		Codigo:   codigoDataInvalida,
		Mensagem: fmt.Sprintf("Data inválida: use AAAA-MM-DD, de %s até hoje (%s).", domain.DataMinimaCheckin, hoje),
		Sugestao: "Confira calendario.hoje e não use datas futuras.",
	}
}

var erroAtividadeNaoEncontrada = erroTool{
	Codigo:   codigoAtividadeNaoEncontrada,
	Mensagem: "Atividade não encontrada.",
	Sugestao: "Chame listar_atividades (com incluir_arquivadas, se for o caso) para conferir o atividade_id.",
}

var erroIntervalo = erroTool{
	Codigo:   codigoIntervaloInvalido,
	Mensagem: fmt.Sprintf("Intervalo inválido: o início vem antes do fim (ou é igual), em até %d dias.", app.MaxDiasHistorico),
	Sugestao: fmt.Sprintf("Divida o período em janelas de até %d dias.", app.MaxDiasHistorico),
}

var erroArquivada = erroTool{
	Codigo:   codigoAtividadeArquivada,
	Mensagem: "Esta atividade está arquivada e não recebe registros.",
	Sugestao: "Avise a pessoa: desarquivar é feito no app.",
}

var erroEscopo = erroTool{
	Codigo:   codigoEscopoInsuficiente,
	Mensagem: "Esta chave de conexão só consulta.",
	Sugestao: `Para registrar, crie no app (Conta › Assistentes de IA) uma chave com "Consultar e registrar", ou registre direto no app.`,
}

// erroAcao: ação que não é do tipo da atividade (docs/MCP.md §5.4).
func erroAcao(mensagem string) erroTool {
	return erroTool{
		Codigo:   codigoAcaoIncompativel,
		Mensagem: mensagem,
		Sugestao: "Em SIM_NAO use acao definir com feito; em CONTAGEM e QUANTIDADE, somar ou subtrair com valor; para substituir o total de um dia, use corrigir_dia.",
	}
}

// erroValor: valor fora das regras do tipo ou argumento malformado.
func erroValor(mensagem string) erroTool {
	return erroTool{
		Codigo:   codigoValorInvalido,
		Mensagem: mensagem,
		Sugestao: "Envie números JSON simples (250, 5.2), com no máximo 2 casas decimais; CONTAGEM só aceita inteiros. Confira o tipo e a unidade em listar_atividades.",
	}
}

// traduzir converte o erro de um caso de uso no erro da tool; o que não é
// regra de domínio vira INDISPONIVEL (e vai para o log), com mensagem e
// sugestão próprias nas tools de escrita.
func (s *Servidor) traduzir(ctx context.Context, tool string, err error, hoje domain.Data) erroTool {
	var e erroTool
	switch {
	case errors.As(err, &e):
		return e
	case errors.Is(err, domain.ErrNaoEncontrado):
		return erroAtividadeNaoEncontrada
	case errors.Is(err, domain.ErrCheckinData), errors.Is(err, domain.ErrCheckinFuturo), errors.Is(err, domain.ErrCheckinDataAntiga):
		return erroData(hoje)
	case errors.Is(err, app.ErrIntervaloInvalido):
		return erroIntervalo
	case errors.Is(err, domain.ErrCheckinArquivada), errors.Is(err, domain.ErrAtividadeArquivada):
		return erroArquivada
	case errors.Is(err, domain.ErrCheckinAcao):
		return erroAcao("Ação incompatível com o tipo da atividade.")
	}
	if er, ok := errors.AsType[*domain.ErroRegra](err); ok && (er.Campo == domain.CampoValorCheckin || er.Campo == domain.CampoTotalDia) {
		return erroValor(er.Mensagem)
	}
	s.log.ErrorContext(ctx, "mcp: tool falhou", "tool", tool, "erro", err)
	if ehEscrita(tool) {
		// A gravação pode ter chegado ao banco antes da falha: conferir
		// antes de repetir evita somar duas vezes.
		return erroTool{
			Codigo:   codigoIndisponivel,
			Mensagem: "Não deu para registrar agora.",
			Sugestao: "Em instantes, consulte ver_dia para conferir o total antes de repetir.",
		}
	}
	return erroTool{
		Codigo:   codigoIndisponivel,
		Mensagem: "Não deu para consultar agora.",
		Sugestao: "Tente de novo em instantes.",
	}
}

// resultadoErro é o resultado de uma tool que falhou por regra de domínio:
// isError, o JSON em structuredContent e o texto equivalente.
func resultadoErro(e erroTool, hoje domain.Data) *sdk.CallToolResult {
	saida := saidaErro{Erro: e, Calendario: calendarioDe(hoje)}
	texto := e.Codigo + ": " + e.Mensagem
	if e.Sugestao != "" {
		texto += " " + e.Sugestao
	}
	bruto, _ := json.Marshal(saida) // tipos fixos: não falha
	return &sdk.CallToolResult{
		IsError:           true,
		Content:           []sdk.Content{&sdk.TextContent{Text: texto}},
		StructuredContent: json.RawMessage(bruto),
	}
}
