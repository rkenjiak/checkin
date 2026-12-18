// Package mcp é o servidor MCP do CheckIn (docs/MCP.md): Streamable HTTP
// stateless em POST /mcp, autenticado por chave de conexão (Authorization:
// Bearer, RN-28 a RN-34), com as tools sobre os casos de uso de internal/app.
// Só este pacote importa o go-sdk; ele não acessa o store nem as views
// (depguard).
//
// Há um *sdk.Server por escopo de chave, montados na subida: o de LEITURA
// só tem as tools de leitura e o de ESCRITA tem também as de escrita, então
// o tools/list já vem filtrado pelo escopo.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"checkin/internal/app"
	"checkin/internal/auth"
	"checkin/internal/domain"
)

const (
	// tempoMaxUso limita a gravação do último uso da chave.
	tempoMaxUso = 5 * time.Second
	// Caminho é onde o servidor MCP é montado.
	Caminho = "/mcp"
	// MaxCorpo é o maior corpo de requisição aceito (docs/MCP.md §2).
	MaxCorpo = 64 << 10
	// chaveCredencial é onde a credencial verificada viaja no TokenInfo do
	// SDK até as tools (RequestExtra.TokenInfo.Extra).
	chaveCredencial = "checkin.credencial"
)

// Deps são as dependências do servidor MCP.
type Deps struct {
	// App são os casos de uso (o mesmo *app.Servico da web).
	App *app.Servico
	// Tokens verifica as chaves de conexão (cache de 60 s e allow list).
	Tokens *auth.Tokens
	Log    *slog.Logger
	// Versao vai no serverInfo do initialize.
	Versao string
	// Agora é o relógio do limite de uso; nil = time.Now.
	Agora func() time.Time
}

// Servidor é o handler de /mcp.
type Servidor struct {
	app    *app.Servico
	tokens *auth.Tokens
	log    *slog.Logger
	logSDK *slog.Logger // só Warn ou acima (ver logDoSDK)
	limite *limitador   // limite de uso por chave (RN-34)
	// tempoUso limita a gravação do último uso, que a resposta espera.
	tempoUso time.Duration

	leitura, escrita *sdk.Server
	sdk              http.Handler // transporte do SDK, atrás do Bearer
}

// Novo monta os dois servidores (um por escopo) e o transporte. App e
// Tokens são obrigatórios (falha na montagem, não na primeira requisição).
func Novo(d Deps) *Servidor {
	if d.App == nil || d.Tokens == nil {
		panic("mcp.Novo: App e Tokens são obrigatórios")
	}
	log := d.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	agora := d.Agora
	if agora == nil {
		agora = time.Now
	}
	s := &Servidor{
		app: d.App, tokens: d.Tokens, log: log, logSDK: logDoSDK(log),
		limite:   novoLimitador(requisicoesPorMinuto, rajadaPorChave, agora),
		tempoUso: tempoMaxUso,
	}
	s.leitura = s.novoServidor(d.Versao, domain.EscopoLeitura)
	s.escrita = s.novoServidor(d.Versao, domain.EscopoEscrita)

	transporte := sdk.NewStreamableHTTPHandler(s.servidorDa, &sdk.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		// A proteção contra DNS rebinding do SDK recusa com 403 túneis de
		// dev, Caddy e containers atrás de proxy; com Bearer obrigatório,
		// o vetor não se aplica (docs/MCP.md §2).
		DisableLocalhostProtection: true,
		MaxRequestBodyBytes:        MaxCorpo,
		Logger:                     s.logSDK,
	})
	// O SDK só leva o TokenInfo às tools (RequestExtra) quando o
	// RequireBearerToken dele o põe no contexto. A chave já foi conferida em
	// ServeHTTP; aqui ela só vira TokenInfo. Sem vencimento: expira_em NULL.
	s.sdk = sdkauth.RequireBearerToken(tokenInfo, &sdkauth.RequireBearerTokenOptions{
		AllowMissingExpiration: true,
	})(transporte)
	return s
}

// novoServidor cria o servidor MCP de um escopo: instruções, só a
// capacidade de tools (sem logging, resources, prompts nem notificações) e
// as tools do escopo.
func (s *Servidor) novoServidor(versao string, escopo domain.EscopoChave) *sdk.Server {
	if versao == "" {
		versao = "dev"
	}
	srv := sdk.NewServer(&sdk.Implementation{Name: "checkin", Title: "CheckIn", Version: versao}, &sdk.ServerOptions{
		Instructions: Instrucoes(escopo),
		Logger:       s.logSDK,
		Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{}},
	})
	s.registrarLeitura(srv)
	if escopo.PodeEscrever() {
		s.registrarEscrita(srv)
	} else {
		srv.AddReceivingMiddleware(s.bloquearEscrita)
	}
	return srv
}

// logDoSDK é o log do go-sdk: só Warn ou acima. No modo stateless ele
// registra em Info, em inglês, a abertura e o fim de uma sessão temporária a
// cada POST ("server connecting", "session connected", "disconnected"),
// o que só repete a linha de requisição do mw.Log.
func logDoSDK(log *slog.Logger) *slog.Logger {
	return slog.New(apartirDe{Handler: log.Handler(), min: slog.LevelWarn})
}

// apartirDe descarta os registros abaixo de min.
type apartirDe struct {
	slog.Handler
	min slog.Level
}

func (h apartirDe) Enabled(ctx context.Context, l slog.Level) bool {
	return l >= h.min && h.Handler.Enabled(ctx, l)
}

func (h apartirDe) WithAttrs(as []slog.Attr) slog.Handler {
	return apartirDe{Handler: h.Handler.WithAttrs(as), min: h.min}
}

func (h apartirDe) WithGroup(nome string) slog.Handler {
	return apartirDe{Handler: h.Handler.WithGroup(nome), min: h.min}
}

// servidorDa escolhe o servidor pelo escopo da chave (getServer do SDK).
func (s *Servidor) servidorDa(r *http.Request) *sdk.Server {
	if c, ok := credencialDoContexto(r.Context()); ok && c.Escopo.PodeEscrever() {
		return s.escrita
	}
	return s.leitura
}

// ServeHTTP atende /mcp: só POST (405 com Allow: POST nos demais), sempre
// com Bearer válido (401 em JSON, nunca 303 nem HTML; cookies de sessão são
// ignorados, inclusive no modo sem autenticação) e 503 quando a chave não dá
// para conferir (banco ou allow list fora do ar).
func (s *Servidor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		responderJSON(w, http.StatusMethodNotAllowed, erroHTTP{
			Erro: "METODO_NAO_PERMITIDO", Mensagem: "O endereço /mcp só aceita POST.",
		})
		return
	}
	// A sessão do navegador nunca vale aqui (docs/MCP.md §3). Remove o
	// cookie numa cópia, sem mexer na requisição recebida.
	r = r.Clone(r.Context())
	r.Header.Del("Cookie")

	chave, ok := bearer(r)
	if !ok {
		naoAutorizado(w, false, "Envie a chave de conexão no cabeçalho Authorization: Bearer. Crie uma em Conta › Assistentes de IA.")
		return
	}
	cred, err := s.tokens.Verificar(r.Context(), chave)
	switch {
	case errors.Is(err, auth.ErrChaveVencida):
		naoAutorizado(w, true, "Esta chave de conexão venceu. Crie outra em Conta › Assistentes de IA.")
		return
	case errors.Is(err, auth.ErrChaveInvalida), errors.Is(err, auth.ErrChaveSemAcesso):
		naoAutorizado(w, true, "Chave de conexão inválida ou desconectada. Confira a chave ou crie outra em Conta › Assistentes de IA.")
		return
	case err != nil:
		s.log.ErrorContext(r.Context(), "mcp: conferir chave de conexão", "erro", err)
		w.Header().Set("Retry-After", "5")
		responderJSON(w, http.StatusServiceUnavailable, erroHTTP{
			Erro: "INDISPONIVEL", Mensagem: "Não deu para conferir a chave agora. Tente de novo em instantes.",
		})
		return
	}
	// Limite de uso por chave (RN-34), antes de qualquer trabalho e do
	// último uso: a requisição recusada não chega ao banco.
	if ok, espera := s.limite.permitir(cred.ChaveID); !ok {
		seg := segundosRetry(espera)
		w.Header().Set("Retry-After", strconv.Itoa(seg))
		responderJSON(w, http.StatusTooManyRequests, erroHTTP{
			Erro:     "LIMITE_DE_USO",
			Mensagem: fmt.Sprintf("Muitas requisições com esta chave de conexão. Tente de novo em %d s.", seg),
		})
		return
	}
	// Último uso: no máximo 1× por hora por chave (guarda em memória), em
	// paralelo com a requisição e aguardado antes de responder (no
	// serverless, nada roda depois da resposta). Uma falha aqui não impede
	// a consulta; o cancelamento do cliente não a interrompe.
	var uso sync.WaitGroup
	uso.Go(func() {
		// Com limite próprio: a resposta espera esta gravação, e um banco
		// pendurado não pode segurar a requisição indefinidamente.
		ctx, cancelar := context.WithTimeout(context.WithoutCancel(r.Context()), s.tempoUso)
		defer cancelar()
		if err := s.tokens.RegistrarUso(ctx, cred); err != nil {
			s.log.WarnContext(ctx, "mcp: registrar último uso da chave", "chave_id", cred.ChaveID, "erro", err)
		}
	})
	defer uso.Wait()
	s.sdk.ServeHTTP(&esperaAntes{ResponseWriter: w, wg: &uso}, r.WithContext(comCredencial(r.Context(), cred)))
}

// esperaAntes segura a resposta até o último uso ser gravado: o primeiro
// WriteHeader ou Write espera o WaitGroup, então nenhum byte sai antes.
type esperaAntes struct {
	http.ResponseWriter
	wg  *sync.WaitGroup
	uma sync.Once
}

func (e *esperaAntes) esperar() { e.uma.Do(e.wg.Wait) }

func (e *esperaAntes) WriteHeader(status int) {
	e.esperar()
	e.ResponseWriter.WriteHeader(status)
}

func (e *esperaAntes) Write(b []byte) (int, error) {
	e.esperar()
	return e.ResponseWriter.Write(b)
}

func (e *esperaAntes) Flush() {
	e.esperar()
	if f, ok := e.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap expõe o ResponseWriter original (http.ResponseController).
func (e *esperaAntes) Unwrap() http.ResponseWriter { return e.ResponseWriter }

// bearer lê a chave de Authorization: Bearer <chave>, como o
// RequireBearerToken do SDK (esquema sem diferenciar maiúsculas).
func bearer(r *http.Request) (string, bool) {
	campos := strings.Fields(r.Header.Get("Authorization"))
	if len(campos) != 2 || !strings.EqualFold(campos[0], "Bearer") {
		return "", false
	}
	return campos[1], true
}

// naoAutorizado responde 401 em JSON. O desafio não anuncia
// resource_metadata: sem OAuth, só chave de conexão (Q12), e anunciar levaria
// o cliente a uma descoberta OAuth quebrada.
func naoAutorizado(w http.ResponseWriter, invalida bool, mensagem string) {
	desafio := `Bearer realm="checkin"`
	codigo := "CHAVE_AUSENTE"
	if invalida {
		desafio += `, error="invalid_token"`
		codigo = "CHAVE_INVALIDA"
	}
	w.Header().Set("WWW-Authenticate", desafio)
	responderJSON(w, http.StatusUnauthorized, erroHTTP{Erro: codigo, Mensagem: mensagem})
}

// erroHTTP é o corpo JSON das recusas na camada HTTP (401, 405, 503).
type erroHTTP struct {
	Erro     string `json:"erro"`
	Mensagem string `json:"mensagem"`
}

func responderJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type chaveContexto struct{}

func comCredencial(ctx context.Context, c auth.Credencial) context.Context {
	return context.WithValue(ctx, chaveContexto{}, c)
}

func credencialDoContexto(ctx context.Context) (auth.Credencial, bool) {
	c, ok := ctx.Value(chaveContexto{}).(auth.Credencial)
	return c, ok
}

// tokenInfo é o TokenVerifier do SDK: a chave já foi verificada em
// ServeHTTP, então só converte a credencial do contexto. Sem credencial
// (nunca deveria acontecer), recusa.
func tokenInfo(ctx context.Context, _ string, _ *http.Request) (*sdkauth.TokenInfo, error) {
	c, ok := credencialDoContexto(ctx)
	if !ok {
		return nil, sdkauth.ErrInvalidToken
	}
	return &sdkauth.TokenInfo{
		Scopes: []string{string(c.Escopo)},
		UserID: strconv.FormatInt(c.Usuario.ID, 10),
		// Expiration fica zero: a validade já foi conferida com o relógio
		// do app (auth.Tokens), e o SDK compararia com time.Now.
		Extra: map[string]any{chaveCredencial: c},
	}, nil
}

// errSemCredencial: tool chamada sem a credencial no TokenInfo (bug de
// montagem: toda requisição passa por ServeHTTP).
var errSemCredencial = errors.New("mcp: chamada sem credencial")

// credencialDa devolve a credencial da chave que fez a chamada.
func credencialDa(req *sdk.CallToolRequest) (auth.Credencial, bool) {
	if req == nil || req.Extra == nil || req.Extra.TokenInfo == nil {
		return auth.Credencial{}, false
	}
	c, ok := req.Extra.TokenInfo.Extra[chaveCredencial].(auth.Credencial)
	return c, ok
}
