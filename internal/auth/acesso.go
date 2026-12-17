package auth

import (
	"context"
	"fmt"
	"sync"
	"time"

	"checkin/internal/domain"
)

// ValidadeCacheAcesso é quanto a allow list do banco fica em memória (RN-25):
// remover um e-mail vale em até 1 minuto.
const ValidadeCacheAcesso = 60 * time.Second

// FonteEmailsAutorizados é de onde vem a allow list (o store).
type FonteEmailsAutorizados interface {
	EmailsLiberados(ctx context.Context) ([]string, error)
}

// Acesso decide quem pode entrar (RN-23) e quem é admin (RN-26). Os admins e
// a lista legada vêm do ambiente; a tabela emails_autorizados fica num cache
// em memória de 60 s (RN-25). O cache guarda a lista inteira, igual para
// todas as requisições: nada dele depende de quem pergunta.
type Acesso struct {
	admins []string
	legado []string
	fonte  FonteEmailsAutorizados
	agora  func() time.Time

	mu          sync.Mutex
	cache       []string
	carregadoEm time.Time
	valido      bool
}

// NovoAcesso cria o controle de acesso. admins = ADMIN_EMAILS, legado =
// ALLOWED_EMAILS (ambos já normalizados pelo config, mas PodeEntrar normaliza
// de novo).
func NovoAcesso(admins, legado []string, fonte FonteEmailsAutorizados) *Acesso {
	return &Acesso{admins: admins, legado: legado, fonte: fonte, agora: time.Now}
}

// ComRelogio troca o relógio do cache (testes); nil mantém o atual.
func (a *Acesso) ComRelogio(agora func() time.Time) *Acesso {
	if agora != nil {
		a.agora = agora
	}
	return a
}

// EhAdmin informa se email está em ADMIN_EMAILS.
func (a *Acesso) EhAdmin(email string) bool { return domain.EhAdmin(email, a.admins) }

// Admins devolve ADMIN_EMAILS (tela de administração).
func (a *Acesso) Admins() []string { return a.admins }

// Legado devolve ALLOWED_EMAILS (tela de administração).
func (a *Acesso) Legado() []string { return a.legado }

// PodeEntrar aplica a RN-23. Admin e lista legada não dependem do banco (um
// admin entra mesmo com o banco fora do ar); para os demais, consulta a allow
// list em cache, recarregando-a se tiver mais de 60 s.
func (a *Acesso) PodeEntrar(ctx context.Context, email string) (bool, error) {
	if domain.PodeEntrar(email, a.admins, nil, a.legado) {
		return true, nil
	}
	autorizados, err := a.autorizados(ctx)
	if err != nil {
		return false, err
	}
	return domain.PodeEntrar(email, nil, autorizados, nil), nil
}

// Invalidar descarta o cache; a próxima consulta relê o banco. Chamado quando
// o próprio processo altera a lista (RN-25).
func (a *Acesso) Invalidar() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.valido = false
	a.cache = nil
}

// autorizados devolve a allow list do cache ou do banco. O mutex fica preso
// durante a leitura do banco: requisições simultâneas com o cache vencido
// fazem uma consulta só. Falha na leitura não guarda nada (a próxima tenta de
// novo) e nunca libera ninguém.
func (a *Acesso) autorizados(ctx context.Context) ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	agora := a.agora()
	if a.valido && agora.Sub(a.carregadoEm) < ValidadeCacheAcesso && !agora.Before(a.carregadoEm) {
		return a.cache, nil
	}
	lista, err := a.fonte.EmailsLiberados(ctx)
	if err != nil {
		return nil, fmt.Errorf("carregar e-mails autorizados: %w", err)
	}
	for i, e := range lista {
		lista[i] = domain.NormalizarEmail(e)
	}
	a.cache, a.carregadoEm, a.valido = lista, agora, true
	return lista, nil
}
