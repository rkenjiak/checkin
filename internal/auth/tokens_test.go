package auth_test

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"checkin/internal/auth"
	"checkin/internal/domain"
)

// fonteTokensFalsa guarda as chaves em memória e conta as idas ao "banco".
type fonteTokensFalsa struct {
	mu       sync.Mutex
	proximo  int64
	chaves   map[string]chaveFalsa // hash → chave
	usuarios map[int64]domain.Usuario
	consultas,
	marcacoes int
	falhar error
}

type chaveFalsa struct {
	c    domain.ChaveConexao
	hash string
}

func novaFonteFalsa() *fonteTokensFalsa {
	return &fonteTokensFalsa{
		chaves: map[string]chaveFalsa{},
		usuarios: map[int64]domain.Usuario{
			1: {ID: 1, Email: "ana@exemplo.com", Nome: "Ana"},
			2: {ID: 2, Email: "bia@exemplo.com", Nome: "Bia"},
		},
	}
}

func (f *fonteTokensFalsa) CriarChave(_ context.Context, usuarioID int64, nova domain.NovaChave, hash, sufixo string, agora time.Time) (domain.ChaveConexao, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ativas := 0
	for _, k := range f.chaves {
		if k.c.UsuarioID == usuarioID && !k.c.Vencida(agora) {
			ativas++
		}
	}
	if ativas >= domain.MaxChavesAtivas {
		return domain.ChaveConexao{}, domain.ErrLimiteChaves
	}
	f.proximo++
	c := domain.ChaveConexao{ID: f.proximo, UsuarioID: usuarioID, Nome: nova.Nome, Sufixo: sufixo, Escopo: nova.Escopo, ExpiraEm: nova.Validade.ExpiraEm(agora), CriadaEm: agora}
	f.chaves[hash] = chaveFalsa{c: c, hash: hash}
	return c, nil
}

func (f *fonteTokensFalsa) ChavePorHash(_ context.Context, hash string) (domain.ChaveConexao, domain.Usuario, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.consultas++
	if f.falhar != nil {
		return domain.ChaveConexao{}, domain.Usuario{}, f.falhar
	}
	k, ok := f.chaves[hash]
	if !ok {
		return domain.ChaveConexao{}, domain.Usuario{}, domain.ErrNaoEncontrado
	}
	return k.c, f.usuarios[k.c.UsuarioID], nil
}

func (f *fonteTokensFalsa) RemoverChave(_ context.Context, usuarioID, id int64) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for h, k := range f.chaves {
		if k.c.ID == id && k.c.UsuarioID == usuarioID {
			delete(f.chaves, h)
			return h, nil
		}
	}
	return "", domain.ErrNaoEncontrado
}

func (f *fonteTokensFalsa) MarcarUsoChave(_ context.Context, id int64, agora time.Time, _ time.Duration) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.falhar != nil {
		return false, f.falhar
	}
	f.marcacoes++
	for h, k := range f.chaves {
		if k.c.ID == id {
			k.c.UltimoUso = agora
			f.chaves[h] = k
		}
	}
	return true, nil
}

func (f *fonteTokensFalsa) apagarDoUsuario(usuarioID int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for h, k := range f.chaves {
		if k.c.UsuarioID == usuarioID {
			delete(f.chaves, h)
		}
	}
}

func (f *fonteTokensFalsa) contarConsultas() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.consultas
}

// acessoFalso libera os e-mails do mapa (e pode falhar).
type acessoFalso struct {
	mu        sync.Mutex
	liberados map[string]bool
	falhar    error
}

func (a *acessoFalso) PodeEntrar(_ context.Context, email string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.falhar != nil {
		return false, a.falhar
	}
	return a.liberados[email], nil
}

func (a *acessoFalso) definir(email string, pode bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.liberados[email] = pode
}

type cenarioTokens struct {
	fonte  *fonteTokensFalsa
	acesso *acessoFalso
	tokens *auth.Tokens
	agora  *time.Time
}

func novoCenarioTokens() *cenarioTokens {
	agora := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	c := &cenarioTokens{
		fonte:  novaFonteFalsa(),
		acesso: &acessoFalso{liberados: map[string]bool{"ana@exemplo.com": true, "bia@exemplo.com": true}},
		agora:  &agora,
	}
	c.tokens = auth.NovosTokens(c.fonte, c.acesso).ComRelogio(func() time.Time { return *c.agora })
	return c
}

func (c *cenarioTokens) avancar(d time.Duration) { *c.agora = c.agora.Add(d) }

func (c *cenarioTokens) criar(t *testing.T, usuarioID int64, validade domain.ValidadeChave) (string, domain.ChaveConexao) {
	t.Helper()
	chave, ch, err := c.tokens.Criar(context.Background(), usuarioID, domain.NovaChave{Nome: "Muse", Escopo: domain.EscopoEscrita, Validade: validade})
	if err != nil {
		t.Fatal(err)
	}
	return chave, ch
}

var formatoChave = regexp.MustCompile(`^checkin_[A-Z2-7]{26}$`)

// A chave tem prefixo identificável + 26 caracteres base32 (130 bits); a
// fonte recebe só o hash SHA-256 (hex, sem pepper) e o sufixo.
func TestTokens_CriarGeraChaveEGuardaSoHash(t *testing.T) {
	c := novoCenarioTokens()
	vistas := map[string]bool{}
	for range 3 {
		chave, ch := c.criar(t, 1, domain.Validade1Ano)
		if !formatoChave.MatchString(chave) {
			t.Fatalf("chave %q fora do formato", chave)
		}
		if vistas[chave] {
			t.Fatal("chave repetida")
		}
		vistas[chave] = true
		if ch.Sufixo != chave[len(chave)-4:] {
			t.Errorf("sufixo = %q, quero os 4 últimos de %q", ch.Sufixo, chave)
		}
		k, ok := c.fonte.chaves[auth.HashChave(chave)]
		if !ok || len(k.hash) != 64 {
			t.Fatalf("fonte não recebeu o hash hex da chave: %+v", k)
		}
		for h := range c.fonte.chaves {
			if strings.Contains(h, chave) || strings.Contains(chave, h) {
				t.Fatal("a fonte recebeu a chave em claro")
			}
		}
	}
	// SHA-256 puro (sem pepper do AUTH_SECRET): vetor conhecido de "abc".
	if got := auth.HashChave("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("HashChave(abc) = %s", got)
	}
}

func TestTokens_Verificar(t *testing.T) {
	ctx := context.Background()
	c := novoCenarioTokens()
	chave, ch := c.criar(t, 1, domain.Validade1Ano)

	cred, err := c.tokens.Verificar(ctx, "  "+chave+" ")
	if err != nil {
		t.Fatal(err)
	}
	if cred.ChaveID != ch.ID || cred.Usuario.ID != 1 || cred.Usuario.Email != "ana@exemplo.com" || cred.Escopo != domain.EscopoEscrita || cred.Usuario.Admin {
		t.Errorf("credencial = %+v", cred)
	}
	if !cred.ExpiraEm.Equal(c.agora.AddDate(1, 0, 0)) {
		t.Errorf("expira = %v", cred.ExpiraEm)
	}

	// Formato errado: recusado sem ir ao banco.
	antes := c.fonte.contarConsultas()
	for _, lixo := range []string{"", "Bearer " + chave, "checkin_", "checkin_abc", strings.ToLower(chave), "outro_" + chave[8:], chave + "A", chave[:len(chave)-1] + "1"} {
		if _, err := c.tokens.Verificar(ctx, lixo); !errors.Is(err, auth.ErrChaveInvalida) {
			t.Errorf("Verificar(%q) = %v, quero ErrChaveInvalida", lixo, err)
		}
	}
	if c.fonte.contarConsultas() != antes {
		t.Error("chave mal formada foi ao banco")
	}

	// Bem formada mas inexistente: inválida, e a recusa fica no cache.
	inexistente := "checkin_" + strings.Repeat("A", 26)
	for range 3 {
		if _, err := c.tokens.Verificar(ctx, inexistente); !errors.Is(err, auth.ErrChaveInvalida) {
			t.Fatalf("inexistente: %v", err)
		}
	}
	if n := c.fonte.contarConsultas() - antes; n != 1 {
		t.Errorf("inexistente consultou o banco %d vezes, quero 1 (cache)", n)
	}
}

// Cache de 60 s: dentro dele, uma consulta só; depois, relê o banco.
func TestTokens_Cache60s(t *testing.T) {
	ctx := context.Background()
	c := novoCenarioTokens()
	chave, _ := c.criar(t, 1, domain.ValidadeSemVencimento)
	for range 5 {
		if _, err := c.tokens.Verificar(ctx, chave); err != nil {
			t.Fatal(err)
		}
		c.avancar(10 * time.Second)
	}
	if n := c.fonte.contarConsultas(); n != 1 {
		t.Fatalf("consultas em 50 s = %d, quero 1", n)
	}
	c.avancar(15 * time.Second) // 65 s desde a carga
	if _, err := c.tokens.Verificar(ctx, chave); err != nil {
		t.Fatal(err)
	}
	if n := c.fonte.contarConsultas(); n != 2 {
		t.Fatalf("consultas depois de 60 s = %d, quero 2", n)
	}
	// Relógio que volta não usa o cache.
	c.avancar(-time.Hour)
	if _, err := c.tokens.Verificar(ctx, chave); err != nil {
		t.Fatal(err)
	}
	if n := c.fonte.contarConsultas(); n != 3 {
		t.Fatalf("relógio para trás: consultas = %d, quero 3", n)
	}
	// Falha do banco não vai para o cache e não é confundida com inválida.
	c.avancar(2 * time.Hour)
	c.fonte.falhar = errors.New("banco fora")
	if _, err := c.tokens.Verificar(ctx, chave); err == nil || errors.Is(err, auth.ErrChaveInvalida) {
		t.Fatalf("falha do banco: %v", err)
	}
	c.fonte.falhar = nil
	if _, err := c.tokens.Verificar(ctx, chave); err != nil {
		t.Fatalf("depois da falha: %v", err)
	}
}

// Desconectar vale na hora nesta instância (sem esperar o cache); em outra
// instância (outro *Tokens sobre o mesmo banco), em até 60 s.
func TestTokens_RevogarInvalidaNaHora(t *testing.T) {
	ctx := context.Background()
	c := novoCenarioTokens()
	outra := auth.NovosTokens(c.fonte, c.acesso).ComRelogio(func() time.Time { return *c.agora })
	chave, ch := c.criar(t, 1, domain.Validade1Ano)
	for _, tk := range []*auth.Tokens{c.tokens, outra} {
		if _, err := tk.Verificar(ctx, chave); err != nil {
			t.Fatal(err)
		}
	}
	// Outro usuário não desconecta a chave de Ana.
	if err := c.tokens.Revogar(ctx, 2, ch.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Fatalf("revogar de outro usuário = %v", err)
	}
	if err := c.tokens.Revogar(ctx, 1, ch.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.tokens.Verificar(ctx, chave); !errors.Is(err, auth.ErrChaveInvalida) {
		t.Fatalf("depois de desconectar, nesta instância: %v", err)
	}
	if _, err := outra.Verificar(ctx, chave); err != nil {
		t.Fatalf("outra instância ainda no cache deveria aceitar: %v", err)
	}
	c.avancar(61 * time.Second)
	if _, err := outra.Verificar(ctx, chave); !errors.Is(err, auth.ErrChaveInvalida) {
		t.Fatalf("outra instância depois de 60 s: %v", err)
	}
	if err := c.tokens.Revogar(ctx, 1, ch.ID); !errors.Is(err, domain.ErrNaoEncontrado) {
		t.Fatalf("revogar de novo = %v", err)
	}
}

// Validade (RN-29): vencida recusa mesmo com a entrada no cache.
func TestTokens_Vencida(t *testing.T) {
	ctx := context.Background()
	c := novoCenarioTokens()
	chave, _ := c.criar(t, 1, domain.Validade90Dias)
	if _, err := c.tokens.Verificar(ctx, chave); err != nil {
		t.Fatal(err)
	}
	c.avancar(90*24*time.Hour - time.Second)
	if _, err := c.tokens.Verificar(ctx, chave); err != nil {
		t.Fatalf("1 s antes de vencer: %v", err)
	}
	c.avancar(time.Second)
	if _, err := c.tokens.Verificar(ctx, chave); !errors.Is(err, auth.ErrChaveVencida) {
		t.Fatalf("no vencimento: %v", err)
	}
	sem, _ := c.criar(t, 1, domain.ValidadeSemVencimento)
	c.avancar(100 * 365 * 24 * time.Hour)
	if _, err := c.tokens.Verificar(ctx, sem); err != nil {
		t.Fatalf("sem vencimento: %v", err)
	}
}

// Allow list (RN-30): conferida a cada verificação, inclusive com a chave no
// cache; falha ao conferir não libera.
func TestTokens_ConfereAllowList(t *testing.T) {
	ctx := context.Background()
	c := novoCenarioTokens()
	chave, _ := c.criar(t, 2, domain.Validade1Ano)
	if _, err := c.tokens.Verificar(ctx, chave); err != nil {
		t.Fatal(err)
	}
	c.acesso.definir("bia@exemplo.com", false)
	if _, err := c.tokens.Verificar(ctx, chave); !errors.Is(err, auth.ErrChaveSemAcesso) {
		t.Fatalf("e-mail fora da lista: %v", err)
	}
	c.acesso.definir("bia@exemplo.com", true)
	c.acesso.falhar = errors.New("lista indisponível")
	if _, err := c.tokens.Verificar(ctx, chave); err == nil || errors.Is(err, auth.ErrChaveSemAcesso) {
		t.Fatalf("falha ao conferir a lista deveria ser erro de infraestrutura: %v", err)
	}
	c.acesso.falhar = nil

	// O trigger apagou as chaves e o e-mail volta à lista logo depois:
	// Invalidar (chamado ao mexer na lista) impede a chave em cache de reviver.
	c.fonte.apagarDoUsuario(2)
	c.tokens.Invalidar()
	if _, err := c.tokens.Verificar(ctx, chave); !errors.Is(err, auth.ErrChaveInvalida) {
		t.Fatalf("chave apagada pelo trigger: %v", err)
	}
}

// Modo sem autenticação: só o usuário local passa (a chave segue obrigatória).
func TestAcessoLocal(t *testing.T) {
	a := auth.AcessoLocal("Local@CheckIn.local")
	for email, quer := range map[string]bool{"local@checkin.local": true, " LOCAL@checkin.local ": true, "outro@exemplo.com": false, "": false} {
		if pode, err := a.PodeEntrar(context.Background(), email); err != nil || pode != quer {
			t.Errorf("PodeEntrar(%q) = %v, %v; quero %v", email, pode, err, quer)
		}
	}
}

// ultimo_uso_em no máximo 1× por hora (RN-34), mesmo com várias requisições
// simultâneas; uma falha ao gravar deixa tentar de novo.
func TestTokens_RegistrarUso1xPorHora(t *testing.T) {
	ctx := context.Background()
	c := novoCenarioTokens()
	chave, _ := c.criar(t, 1, domain.Validade1Ano)
	cred, err := c.tokens.Verificar(ctx, chave)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if err := c.tokens.RegistrarUso(ctx, cred); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if c.fonte.marcacoes != 1 {
		t.Fatalf("marcações = %d, quero 1", c.fonte.marcacoes)
	}
	c.avancar(59 * time.Minute)
	_ = c.tokens.RegistrarUso(ctx, cred)
	if c.fonte.marcacoes != 1 {
		t.Fatalf("antes de 1 h: marcações = %d", c.fonte.marcacoes)
	}
	c.avancar(time.Minute)
	_ = c.tokens.RegistrarUso(ctx, cred)
	if c.fonte.marcacoes != 2 {
		t.Fatalf("depois de 1 h: marcações = %d", c.fonte.marcacoes)
	}

	// Outra instância que carregou a chave com ultimo_uso recente não grava.
	outra := auth.NovosTokens(c.fonte, c.acesso).ComRelogio(func() time.Time { return *c.agora })
	c.avancar(time.Minute)
	credOutra, err := outra.Verificar(ctx, chave)
	if err != nil {
		t.Fatal(err)
	}
	_ = outra.RegistrarUso(ctx, credOutra)
	if c.fonte.marcacoes != 2 {
		t.Fatalf("outra instância com uso recente gravou: %d", c.fonte.marcacoes)
	}

	// Falha ao gravar: a guarda é desfeita e a próxima tenta de novo.
	c.avancar(2 * time.Hour)
	c.fonte.falhar = errors.New("banco fora")
	if err := c.tokens.RegistrarUso(ctx, cred); err == nil {
		t.Fatal("falha deveria voltar")
	}
	c.fonte.falhar = nil
	if err := c.tokens.RegistrarUso(ctx, cred); err != nil || c.fonte.marcacoes != 3 {
		t.Fatalf("depois da falha: %v, marcações = %d", err, c.fonte.marcacoes)
	}
}

// O limite de chaves ativas vem da fonte (atômico no banco) e chega intacto.
func TestTokens_Limite(t *testing.T) {
	c := novoCenarioTokens()
	for range domain.MaxChavesAtivas {
		c.criar(t, 1, domain.Validade1Ano)
	}
	if _, _, err := c.tokens.Criar(context.Background(), 1, domain.NovaChave{Nome: "6ª", Escopo: domain.EscopoLeitura, Validade: domain.Validade1Ano}); !errors.Is(err, domain.ErrLimiteChaves) {
		t.Fatalf("6ª chave = %v", err)
	}
}

func TestNovosTokens_ExigeDependencias(t *testing.T) {
	for nome, f := range map[string]func(){
		"sem fonte":  func() { auth.NovosTokens(nil, &acessoFalso{}) },
		"sem acesso": func() { auth.NovosTokens(novaFonteFalsa(), nil) },
	} {
		t.Run(nome, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("deveria entrar em pânico")
				}
			}()
			f()
		})
	}
}
