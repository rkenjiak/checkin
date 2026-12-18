package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"checkin/internal/domain"
)

// Chaves de conexão para assistentes de IA (MCP, RN-28 a RN-34; contrato em
// docs/MCP.md §3). Uma chave é "checkin_" + crypto/rand.Text() (26
// caracteres base32, 130 bits). O banco guarda só hex(sha256(chave)) e os 4
// últimos caracteres. O hash não usa o AUTH_SECRET como pepper: trocar o
// AUTH_SECRET derruba as sessões, mas não as integrações.

const (
	// PrefixoChave identifica uma chave do CheckIn (RN-28): ajuda a reconhecê-la
	// num vazamento e permite recusar lixo sem ir ao banco.
	PrefixoChave = "checkin_"
	// ValidadeCacheChaves é quanto uma chave verificada fica em memória
	// (RN-30): desconectar em outra instância vale em até 1 minuto.
	ValidadeCacheChaves = 60 * time.Second
	// IntervaloUltimoUso é o mínimo entre duas gravações de ultimo_uso_em da
	// mesma chave (RN-34).
	IntervaloUltimoUso = time.Hour

	// tamanhoAleatorio é o tamanho de rand.Text() (26 caracteres base32).
	tamanhoAleatorio = 26
	// maxCacheChaves limita o cache (chaves válidas e tentativas
	// inexistentes): cheio, ele é esvaziado, sem crescer sem fim com lixo.
	maxCacheChaves = 1024
)

// Erros de Verificar. Nenhum deles carrega a chave nem o hash. O /mcp
// (CI-36) responde 401 para os três e 503 para qualquer outro erro (banco
// fora do ar, falha ao ler a allow list).
var (
	// ErrChaveInvalida: formato errado, inexistente ou desconectada.
	ErrChaveInvalida = errors.New("chave de conexão inválida")
	// ErrChaveVencida: passou de expira_em (RN-29).
	ErrChaveVencida = errors.New("chave de conexão vencida")
	// ErrChaveSemAcesso: o e-mail do dono saiu da allow list (RN-30).
	ErrChaveSemAcesso = errors.New("a conta dona da chave não tem acesso")
)

// FonteTokens é onde as chaves ficam (o store). Recebe e devolve só hashes,
// nunca a chave. Inexistente ou de outro usuário: domain.ErrNaoEncontrado.
type FonteTokens interface {
	CriarChave(ctx context.Context, usuarioID int64, nova domain.NovaChave, hash, sufixo string, agora time.Time) (domain.ChaveConexao, error)
	ChavePorHash(ctx context.Context, hash string) (domain.ChaveConexao, domain.Usuario, error)
	RemoverChave(ctx context.Context, usuarioID, id int64) (hash string, err error)
	MarcarUsoChave(ctx context.Context, id int64, agora time.Time, intervalo time.Duration) (bool, error)
}

// ConferenciaAcesso diz se um e-mail ainda pode entrar (*Acesso, RN-23/RN-25;
// AcessoLocal no modo sem autenticação).
type ConferenciaAcesso interface {
	PodeEntrar(ctx context.Context, email string) (bool, error)
}

// AcessoLocal libera só o usuário local do modo sem autenticação (dev e
// preview): lá não há allow list, mas uma chave continua sendo obrigatória
// no /mcp (RN-31).
type AcessoLocal string

// PodeEntrar libera só o e-mail do usuário local.
func (a AcessoLocal) PodeEntrar(_ context.Context, email string) (bool, error) {
	e := domain.NormalizarEmail(email)
	return e != "" && e == domain.NormalizarEmail(string(a)), nil
}

// Credencial é quem uma chave válida representa: o dono (nunca admin pela
// chave, RN-30), o escopo e a validade. É o que o /mcp põe no contexto.
type Credencial struct {
	ChaveID   int64
	Usuario   domain.Usuario
	Escopo    domain.EscopoChave
	ExpiraEm  time.Time // zero = sem vencimento
	UltimoUso time.Time // como estava no banco ao carregar no cache
}

// Tokens gera, verifica e desconecta chaves de conexão. Seguro para uso
// concorrente.
type Tokens struct {
	fonte  FonteTokens
	acesso ConferenciaAcesso
	agora  func() time.Time
	gerar  func() string

	mu      sync.Mutex
	cache   map[string]entradaChave // hash → resultado da consulta
	usos    map[int64]time.Time     // id → último uso gravado (ou visto) no banco
	geracao uint64                  // muda a cada Revogar: consulta anterior não volta ao cache
}

type entradaChave struct {
	existe      bool
	cred        Credencial
	carregadaEm time.Time
}

// NovosTokens cria o verificador. fonte e acesso são obrigatórios (falha na
// montagem, não na primeira requisição).
func NovosTokens(fonte FonteTokens, acesso ConferenciaAcesso) *Tokens {
	if fonte == nil || acesso == nil {
		panic("auth.NovosTokens: fonte e conferência de acesso são obrigatórias")
	}
	return &Tokens{
		fonte:  fonte,
		acesso: acesso,
		agora:  time.Now,
		gerar:  rand.Text,
		cache:  map[string]entradaChave{},
		usos:   map[int64]time.Time{},
	}
}

// ComRelogio troca o relógio (testes); nil mantém o atual.
func (t *Tokens) ComRelogio(agora func() time.Time) *Tokens {
	if agora != nil {
		t.agora = agora
	}
	return t
}

// HashChave é hex(sha256(chave)), o que o banco guarda.
func HashChave(chave string) string {
	soma := sha256.Sum256([]byte(chave))
	return hex.EncodeToString(soma[:])
}

// sufixoChave são os 4 últimos caracteres, para a pessoa reconhecer a chave.
func sufixoChave(chave string) string { return chave[len(chave)-4:] }

// PareceChave informa se s tem o formato de uma chave do CheckIn (sem ir ao
// banco): para recusar lixo no cookie flash e no Bearer.
func PareceChave(s string) bool { return formatoValido(s) }

// formatoValido confere prefixo, tamanho e alfabeto base32 sem ir ao banco.
func formatoValido(chave string) bool {
	resto, ok := strings.CutPrefix(chave, PrefixoChave)
	if !ok || len(resto) != tamanhoAleatorio {
		return false
	}
	for i := range len(resto) {
		c := resto[i]
		if (c < 'A' || c > 'Z') && (c < '2' || c > '7') {
			return false
		}
	}
	return true
}

// Criar gera uma chave nova para o usuário e grava só o hash e o sufixo. A
// chave devolvida deve ser mostrada uma única vez e nunca ir para log ou
// URL. Limite de chaves ativas: domain.ErrLimiteChaves.
func (t *Tokens) Criar(ctx context.Context, usuarioID int64, nova domain.NovaChave) (string, domain.ChaveConexao, error) {
	chave := PrefixoChave + t.gerar()
	if !formatoValido(chave) {
		return "", domain.ChaveConexao{}, errors.New("gerar chave de conexão: formato inesperado")
	}
	hash := HashChave(chave)
	c, err := t.fonte.CriarChave(ctx, usuarioID, nova, hash, sufixoChave(chave), t.agora())
	if err != nil {
		return "", domain.ChaveConexao{}, err
	}
	t.mu.Lock()
	delete(t.cache, hash) // nunca deveria existir, mas não custa
	t.mu.Unlock()
	return chave, c, nil
}

// Revogar desconecta (apaga) a chave do usuário e a tira do cache desta
// instância na hora; as demais instâncias a esquecem em até 60 s (RN-30). De
// outro usuário ou inexistente: domain.ErrNaoEncontrado.
func (t *Tokens) Revogar(ctx context.Context, usuarioID, id int64) error {
	hash, err := t.fonte.RemoverChave(ctx, usuarioID, id)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.cache, hash)
	delete(t.usos, id)
	t.geracao++
	return nil
}

// Invalidar esvazia o cache desta instância. Chamado quando o próprio
// processo altera a allow list: o trigger apaga as chaves de quem saiu, e uma
// chave em cache não pode voltar a valer se o e-mail for readicionado logo
// depois.
func (t *Tokens) Invalidar() {
	t.mu.Lock()
	defer t.mu.Unlock()
	clear(t.cache)
	t.geracao++
}

// Verificar confere a chave recebida em Authorization: Bearer (sem o
// "Bearer "): formato, existência (cache de 60 s, banco no miss), validade e,
// sempre, se o e-mail do dono ainda pode entrar (RN-25, RN-30). Devolve
// ErrChaveInvalida, ErrChaveVencida ou ErrChaveSemAcesso para recusar com
// 401; outro erro é falha de infraestrutura (o /mcp responde 503).
func (t *Tokens) Verificar(ctx context.Context, chave string) (Credencial, error) {
	chave = strings.TrimSpace(chave)
	if !formatoValido(chave) {
		return Credencial{}, ErrChaveInvalida
	}
	e, err := t.buscar(ctx, HashChave(chave))
	if err != nil {
		return Credencial{}, err
	}
	if !e.existe {
		return Credencial{}, ErrChaveInvalida
	}
	if exp := e.cred.ExpiraEm; !exp.IsZero() && !t.agora().Before(exp) {
		return Credencial{}, ErrChaveVencida
	}
	pode, err := t.acesso.PodeEntrar(ctx, e.cred.Usuario.Email)
	if err != nil {
		return Credencial{}, fmt.Errorf("conferir acesso do dono da chave: %w", err)
	}
	if !pode {
		return Credencial{}, ErrChaveSemAcesso
	}
	return e.cred, nil
}

// buscar devolve a entrada do cache ou consulta o banco. O mutex não fica
// preso durante a consulta: a geração impede que uma consulta iniciada antes
// de um Revogar ponha a chave desconectada de volta no cache.
func (t *Tokens) buscar(ctx context.Context, hash string) (entradaChave, error) {
	agora := t.agora()
	t.mu.Lock()
	e, ok := t.cache[hash]
	geracao := t.geracao
	t.mu.Unlock()
	if ok && agora.Sub(e.carregadaEm) < ValidadeCacheChaves && !agora.Before(e.carregadaEm) {
		return e, nil
	}

	c, u, err := t.fonte.ChavePorHash(ctx, hash)
	switch {
	case errors.Is(err, domain.ErrNaoEncontrado):
		e = entradaChave{existe: false, carregadaEm: agora}
	case err != nil:
		return entradaChave{}, err // falha não vai para o cache
	default:
		u.Admin = false // uma chave nunca dá acesso de admin (RN-30)
		e = entradaChave{existe: true, carregadaEm: agora, cred: Credencial{
			ChaveID: c.ID, Usuario: u, Escopo: c.Escopo, ExpiraEm: c.ExpiraEm, UltimoUso: c.UltimoUso,
		}}
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	if t.geracao == geracao {
		if len(t.cache) >= maxCacheChaves {
			clear(t.cache)
		}
		t.cache[hash] = e
	}
	return e, nil
}

// RegistrarUso grava ultimo_uso_em da chave no máximo 1× por hora (RN-34):
// uma guarda em memória evita ir ao banco a cada requisição, e o WHERE
// condicional do banco evita escritas repetidas entre instâncias. O /mcp
// chama em paralelo com a tool e espera terminar antes de responder.
func (t *Tokens) RegistrarUso(ctx context.Context, cred Credencial) error {
	agora := t.agora()
	t.mu.Lock()
	ultimo, ok := t.usos[cred.ChaveID]
	if !ok || cred.UltimoUso.After(ultimo) {
		ultimo = cred.UltimoUso
	}
	if !ultimo.IsZero() && agora.Sub(ultimo) < IntervaloUltimoUso && !agora.Before(ultimo) {
		t.mu.Unlock()
		return nil
	}
	anterior, tinha := t.usos[cred.ChaveID]
	if len(t.usos) >= maxCacheChaves {
		clear(t.usos)
	}
	t.usos[cred.ChaveID] = agora // reserva: requisições simultâneas não gravam de novo
	t.mu.Unlock()

	if _, err := t.fonte.MarcarUsoChave(ctx, cred.ChaveID, agora, IntervaloUltimoUso); err != nil {
		t.mu.Lock()
		if t.usos[cred.ChaveID].Equal(agora) {
			if tinha {
				t.usos[cred.ChaveID] = anterior
			} else {
				delete(t.usos, cred.ChaveID)
			}
		}
		t.mu.Unlock()
		return err
	}
	return nil
}
