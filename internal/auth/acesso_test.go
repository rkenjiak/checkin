package auth

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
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

// fonteLenta conta as consultas de forma segura entre goroutines e demora um
// pouco, para que as requisições simultâneas se encontrem no cache vencido.
type fonteLenta struct {
	consultas atomic.Int64
	emails    []string
}

func (f *fonteLenta) EmailsLiberados(context.Context) ([]string, error) {
	f.consultas.Add(1)
	time.Sleep(10 * time.Millisecond)
	return slices.Clone(f.emails), nil
}

// RN-25: N requisições simultâneas com o cache vencido fazem uma consulta só;
// Invalidar em paralelo não corre (rode com -race).
func TestAcesso_Concorrente(t *testing.T) {
	ctx := context.Background()
	fonte := &fonteLenta{emails: []string{"bia@exemplo.com"}}
	var mu sync.Mutex
	agora := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	relogio := func() time.Time { mu.Lock(); defer mu.Unlock(); return agora }
	a := NovoAcesso(nil, nil, fonte).ComRelogio(relogio)

	// Carrega e deixa vencer.
	if ok, err := a.PodeEntrar(ctx, "bia@exemplo.com"); !ok || err != nil {
		t.Fatalf("carga inicial: ok=%v err=%v", ok, err)
	}
	mu.Lock()
	agora = agora.Add(ValidadeCacheAcesso)
	mu.Unlock()

	const n = 32
	largada := make(chan struct{})
	var wg sync.WaitGroup
	falhas := make([]bool, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-largada
			ok, err := a.PodeEntrar(ctx, "bia@exemplo.com")
			falhas[i] = !ok || err != nil
		}()
	}
	close(largada)
	wg.Wait()
	if slices.Contains(falhas, true) {
		t.Error("alguma requisição simultânea foi recusada")
	}
	if c := fonte.consultas.Load(); c != 2 {
		t.Errorf("consultas = %d; com o cache vencido, %d requisições deveriam fazer 1 só", c, n)
	}

	// Invalidar em paralelo com consultas: só não pode correr nem recusar.
	largada = make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-largada
			if i%4 == 0 {
				a.Invalidar()
				return
			}
			if ok, err := a.PodeEntrar(ctx, "bia@exemplo.com"); !ok || err != nil {
				t.Errorf("com Invalidar em paralelo: ok=%v err=%v", ok, err)
			}
		}()
	}
	close(largada)
	wg.Wait()
}

// E-mail vazio nunca entra e nem consulta o banco.
func TestAcesso_EmailVazio(t *testing.T) {
	fonte := &fonteFalsa{emails: []string{""}}
	a := NovoAcesso(nil, nil, fonte)
	if ok, err := a.PodeEntrar(context.Background(), "   "); ok || err != nil || fonte.consultas != 0 {
		t.Errorf("vazio: ok=%v err=%v consultas=%d", ok, err, fonte.consultas)
	}
}

// Com o cache vencido e a releitura falhando, a lista velha não volta a valer
// quando o relógio recua para dentro da janela antiga.
func TestAcesso_VencidoDescartaAntesDeReler(t *testing.T) {
	ctx := context.Background()
	agora := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	fonte := &fonteFalsa{emails: []string{"bia@exemplo.com"}}
	a := NovoAcesso(nil, nil, fonte).ComRelogio(func() time.Time { return agora })
	_, _ = a.PodeEntrar(ctx, "bia@exemplo.com")
	inicio := agora
	agora = agora.Add(ValidadeCacheAcesso)
	fonte.err = errors.New("banco fora")
	if ok, err := a.PodeEntrar(ctx, "bia@exemplo.com"); ok || err == nil {
		t.Fatalf("banco fora: ok=%v err=%v", ok, err)
	}
	agora = inicio.Add(time.Second)
	if ok, err := a.PodeEntrar(ctx, "bia@exemplo.com"); ok || err == nil {
		t.Errorf("o cache vencido deveria ter sido descartado: ok=%v err=%v", ok, err)
	}
}

// As listas do ambiente são copiadas e normalizadas na entrada e na saída.
func TestAcesso_CopiaAsListas(t *testing.T) {
	admins := []string{" Dono@Exemplo.com "}
	legado := []string{"LEO@exemplo.com"}
	a := NovoAcesso(admins, legado, &fonteFalsa{})
	admins[0], legado[0] = "intruso@exemplo.com", "intruso@exemplo.com"
	if !slices.Equal(a.Admins(), []string{"dono@exemplo.com"}) || !slices.Equal(a.Legado(), []string{"leo@exemplo.com"}) {
		t.Fatalf("Admins=%q Legado=%q", a.Admins(), a.Legado())
	}
	a.Admins()[0], a.Legado()[0] = "intruso@exemplo.com", "intruso@exemplo.com"
	if a.EhAdmin("intruso@exemplo.com") || !a.EhAdmin("dono@exemplo.com") {
		t.Error("mexer no que Admins devolve alterou o controle")
	}
	if ok, _ := a.PodeEntrar(context.Background(), "intruso@exemplo.com"); ok {
		t.Error("mexer nas listas alterou quem entra")
	}
}

// Dependência faltando falha na montagem, não na primeira requisição.
func TestAcesso_DependenciasObrigatorias(t *testing.T) {
	entraEmPanico := func(nome string, f func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s deveria entrar em pânico", nome)
			}
		}()
		f()
	}
	entraEmPanico("NovoAcesso sem fonte", func() { NovoAcesso(nil, nil, nil) })
	entraEmPanico("NovoGoogle sem acesso", func() {
		_, _ = NovoGoogle(context.Background(), ConfigGoogle{}, nil, nil, nil, nil)
	})
}
