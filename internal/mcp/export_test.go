package mcp

import (
	"context"
	"encoding/json"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"checkin/internal/auth"
)

// ChamarEscrita chama uma tool de escrita direto no handler, com a
// credencial e o contexto dados (o teste de cancelamento passa um contexto
// já cancelado, como o de um cliente que desistiu no meio).
func (s *Servidor) ChamarEscrita(ctx context.Context, cred auth.Credencial, tool string, args json.RawMessage) (*sdk.CallToolResult, error) {
	h := map[string]sdk.ToolHandler{toolRegistrar: s.registrarCheckin, toolCorrigir: s.corrigirDia}[tool]
	ti, err := tokenInfo(comCredencial(context.Background(), cred), "", nil)
	if err != nil {
		return nil, err
	}
	return h(ctx, &sdk.CallToolRequest{
		Params: &sdk.CallToolParamsRaw{Name: tool, Arguments: args},
		Extra:  &sdk.RequestExtra{TokenInfo: ti},
	})
}

// ComTempoUso troca o limite da gravação do último uso (teste de banco
// lento).
func (s *Servidor) ComTempoUso(d time.Duration) *Servidor {
	s.tempoUso = d
	return s
}
