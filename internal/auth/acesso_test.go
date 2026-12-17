package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

// RN-25: a allow list fica 60 s em cache; depois disso, a próxima consulta
// relê o banco e um e-mail removido perde o acesso.
func TestAcesso_Cache60s(t *testing.T) {
	ctx := context.Background()
	agora := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	fonte := &fonteFalsa{emails: []string{"bia@exemplo.com", "caio@exemplo.com"}}
	a := NovoAcesso([]string{"dono@exemplo.com"}, []string{"leo@exemplo.com"}, fonte).ComRelogio(func() time.Time { return agora })

	pode := func(email string) bool {
		t.Helper()
		ok, err := a.PodeEntrar(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	if !pode(" Bia@Exemplo.com") || !pode("caio@exemplo.com") || pode("estranho@exemplo.com") {
		t.Fatal("lista inicial")
	}
	if fonte.consultas != 1 {
		t.Errorf("consultas = %d; a 2ª e a 3ª deveriam usar o cache", fonte.consultas)
	}

	// Bia sai da tabela: dentro dos 60 s ainda entra (cache)…
	fonte.emails = []string{"caio@exemplo.com"}
	agora = agora.Add(ValidadeCacheAcesso - time.Second)
	if !pode("bia@exemplo.com") {
		t.Error("dentro dos 60 s o cache ainda libera")
	}
	// …e aos 60 s perde o acesso.
	agora = agora.Add(time.Second)
	if pode("bia@exemplo.com") || !pode("caio@exemplo.com") {
		t.Error("depois de 60 s a lista deveria ser relida")
	}
	if fonte.consultas != 2 {
		t.Errorf("consultas = %d, quero 2", fonte.consultas)
	}

	// Invalidar relê na hora (o próprio processo alterou a lista).
	fonte.emails = []string{"bia@exemplo.com"}
	a.Invalidar()
	if !pode("bia@exemplo.com") || pode("caio@exemplo.com") {
		t.Error("Invalidar deveria reler a lista na próxima consulta")
	}

	// Admin e legado não consultam o banco.
	antes := fonte.consultas
	agora = agora.Add(time.Hour)
	if !pode("DONO@exemplo.com") || !pode("leo@exemplo.com ") || fonte.consultas != antes {
		t.Errorf("admin/legado: consultas %d → %d", antes, fonte.consultas)
	}
	if !a.EhAdmin("Dono@Exemplo.com") || a.EhAdmin("bia@exemplo.com") || a.EhAdmin("leo@exemplo.com") {
		t.Error("EhAdmin: só ADMIN_EMAILS")
	}
}

// Falha ao ler o banco não libera ninguém, não fica em cache, e admin entra
// mesmo assim.
func TestAcesso_FalhaNaFonte(t *testing.T) {
	ctx := context.Background()
	fonte := &fonteFalsa{emails: []string{"bia@exemplo.com"}, err: errors.New("banco fora")}
	a := NovoAcesso([]string{"dono@exemplo.com"}, nil, fonte)

	if ok, err := a.PodeEntrar(ctx, "bia@exemplo.com"); ok || err == nil {
		t.Errorf("com o banco fora: ok=%v err=%v", ok, err)
	}
	if ok, err := a.PodeEntrar(ctx, "dono@exemplo.com"); !ok || err != nil {
		t.Errorf("admin com o banco fora: ok=%v err=%v", ok, err)
	}
	fonte.err = nil
	if ok, err := a.PodeEntrar(ctx, "bia@exemplo.com"); !ok || err != nil {
		t.Errorf("banco de volta: ok=%v err=%v", ok, err)
	}
}

// O relógio voltando (ajuste de NTP) não estende o cache.
func TestAcesso_RelogioVoltando(t *testing.T) {
	ctx := context.Background()
	agora := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	fonte := &fonteFalsa{emails: []string{"bia@exemplo.com"}}
	a := NovoAcesso(nil, nil, fonte).ComRelogio(func() time.Time { return agora })
	_, _ = a.PodeEntrar(ctx, "bia@exemplo.com")
	fonte.emails = nil
	agora = agora.Add(-time.Hour)
	if ok, _ := a.PodeEntrar(ctx, "bia@exemplo.com"); ok {
		t.Error("relógio para trás deveria reler a lista")
	}
}
