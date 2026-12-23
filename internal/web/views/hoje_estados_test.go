package views

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"checkin/internal/domain"
)

func TestSaudacao(t *testing.T) {
	casos := []struct {
		u        *domain.Usuario
		podeSair bool
		quero    string
	}{
		{nil, true, "Olá!"},
		{&domain.Usuario{Nome: "  Ana Souza "}, true, "Olá, Ana!"},
		{&domain.Usuario{Nome: "Bia"}, true, "Olá, Bia!"},
		{&domain.Usuario{Nome: "\u00A0Caio\tLima"}, true, "Olá, Caio!"},
		{&domain.Usuario{}, true, "Olá!"},
		{&domain.Usuario{Nome: "\u00A0"}, true, "Olá!"},
		{&domain.Usuario{Nome: "   "}, true, "Olá!"},
		{&domain.Usuario{Nome: "\t\n"}, true, "Olá!"},
		// Modo sem autenticação: o usuário local se chama "Você".
		{&domain.Usuario{Nome: "Você"}, false, "Olá!"},
	}
	for _, c := range casos {
		if got := saudacao(Pagina{Usuario: c.u, PodeSair: c.podeSair}); got != c.quero {
			t.Errorf("saudacao(%+v, podeSair=%v) = %q, quero %q", c.u, c.podeSair, got, c.quero)
		}
	}
}

// A dica fala do círculo quando a primeira atividade visível é Sim/não; das
// outras, do botão de valor e do Desfazer.
func TestTextoDica(t *testing.T) {
	dia := domain.NovaData(2026, 12, 16)
	simNao := domain.Atividade{ID: 1, Nome: "Academia", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria, AlvoDia: 100}
	agua := domain.Atividade{ID: 2, Nome: "Água", Tipo: domain.TipoQuantidade, Unidade: "ml", ModoMeta: domain.MetaDiaria, AlvoDia: 2000_00, ValoresRapidos: domain.ValoresRapidos{250_00}}
	if got := textoDica(domain.MontarHoje([]domain.Atividade{simNao, agua}, nil, nil, dia, dia)); !strings.Contains(got, "círculo") {
		t.Errorf("Sim/não primeiro: %q", got)
	}
	if got := textoDica(domain.MontarHoje([]domain.Atividade{agua}, nil, nil, dia, dia)); !strings.Contains(got, "Toque no valor") || !strings.Contains(got, "Desfazer") {
		t.Errorf("Quantidade com valores rápidos: %q", got)
	}
	agua.ValoresRapidos = nil
	if got := textoDica(domain.MontarHoje([]domain.Atividade{agua}, nil, nil, dia, dia)); !strings.Contains(got, "Adicionar") || strings.Contains(got, "Toque no valor") {
		t.Errorf("Quantidade sem valores rápidos: %q", got)
	}
	// Dia livre (16/12 é quarta; só às sextas): a dica vem de Fora de hoje.
	corrida := domain.Atividade{ID: 3, Nome: "Corrida", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiasFixos, DiasSemana: domain.DiasSemana(1 << 4)}
	livre := domain.MontarHoje([]domain.Atividade{corrida}, nil, nil, dia, dia)
	if len(livre.ParaHoje) != 0 || len(livre.ForaDeHoje) != 1 {
		t.Fatalf("dia livre: ParaHoje=%d ForaDeHoje=%d", len(livre.ParaHoje), len(livre.ForaDeHoje))
	}
	if got := textoDica(livre); !strings.Contains(got, "círculo") {
		t.Errorf("dia livre: %q", got)
	}
}

// RF-10: o selo de sequência do card por modo e estado.
func TestSeloSequencia(t *testing.T) {
	seq := func(modo domain.ModoMeta, atual, recorde int, risco bool, faltam int) cardHoje {
		return cardHoje{EhHoje: true, CardHoje: domain.CardHoje{
			Atividade: domain.Atividade{Nome: "X", Tipo: domain.TipoSimNao, ModoMeta: modo},
			Sequencia: domain.EstadoSequencia{
				TemSequencia: modo != domain.MetaSemMeta, Modo: modo, Atual: atual, Recorde: recorde,
				EmRisco: risco, Faltam: faltam, AtualPendente: risco, HojeConta: true,
			},
		}}
	}
	casos := []struct {
		nome   string
		c      cardHoje
		quero  []string
		evitar []string
	}{
		{"diária ativa", seq(domain.MetaDiaria, 12, 20, false, 0), []string{"selo-marca", "12 dias"}, []string{"recorde", "manter"}},
		{"diária 1", seq(domain.MetaDiaria, 1, 1, false, 0), []string{" 1 dia <"}, []string{"recorde"}},
		{"diária em risco", seq(domain.MetaDiaria, 12, 12, true, 1), []string{"selo-pendente", "faça hoje para manter", ", recorde"}, []string{"selo-marca"}},
		{"semanal em risco", seq(domain.MetaSemanal, 3, 5, true, 2), []string{"3 semanas", "faltam 2 até domingo"}, nil},
		{"semanal falta 1", seq(domain.MetaSemanal, 1, 1, true, 1), []string{" 1 semana <", "falta 1 até domingo"}, nil},
		{"dias fixos", seq(domain.MetaDiasFixos, 5, 5, false, 0), []string{"5 seguidos", ", recorde"}, nil},
		{"zero", seq(domain.MetaDiaria, 0, 4, false, 0), []string{"Comece hoje"}, []string{"selo"}},
		{"sem meta", seq(domain.MetaSemMeta, 0, 0, false, 0), nil, []string{"selo", "Comece hoje"}},
	}
	for _, c := range casos {
		html := renderizar(t, seloSequencia(c.c)) + renderizar(t, dicaSequencia(c.c))
		for _, q := range c.quero {
			if !strings.Contains(html, q) {
				t.Errorf("%s: falta %q em %s", c.nome, q, html)
			}
		}
		for _, e := range c.evitar {
			if strings.Contains(html, e) {
				t.Errorf("%s: não deveria ter %q em %s", c.nome, e, html)
			}
		}

		// Em dia passado (#119): o mesmo selo, sem as dicas de hoje.
		passado := c.c
		passado.EhHoje = false
		html = renderizar(t, seloSequencia(passado)) + renderizar(t, dicaSequencia(passado))
		for _, e := range []string{"Comece hoje", "faça hoje", "até domingo"} {
			if strings.Contains(html, e) {
				t.Errorf("%s, dia passado: não deveria ter %q em %s", c.nome, e, html)
			}
		}
		if s := passado.selo(); s != c.c.selo() || !strings.Contains(html, s) {
			t.Errorf("%s, dia passado: quero o selo %q em %s", c.nome, c.c.selo(), html)
		}
	}
}

// O nome acessível do link do card separa o selo da dica de risco ("20
// dias, faça hoje para manter", não "20 diasfaça…").
func TestSeloSequencia_NomeAcessivel(t *testing.T) {
	hoje := domain.NovaData(2026, 12, 16)
	a := domain.Atividade{ID: 1, Nome: "Meditar", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria, AlvoDia: 100}
	r := domain.Registros{}
	for d := hoje.SomarDias(-20); d.Antes(hoje); d = d.SomarDias(1) {
		r[d] = 100
	}
	for d := hoje.SomarDias(-60); d.Antes(hoje.SomarDias(-30)); d = d.SomarDias(1) {
		r[d] = 100 // recorde de 30, antes: sem coroa no meio
	}
	c, _ := domain.MontarHoje([]domain.Atividade{a}, map[int64]domain.Registros{1: r}, nil, hoje, hoje).Card(1)
	nome := func(c cardHoje) string {
		html := renderizar(t, corpoCard(c))
		texto := strings.Join(strings.Fields(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(html, "")), " ")
		return strings.ReplaceAll(texto, " ,", ",") // o leitor de tela não lê o espaço antes da vírgula
	}
	texto := nome(novoCardHoje(c, hoje, hoje))
	if !strings.Contains(texto, "20 dias, faça hoje para manter") {
		t.Errorf("nome acessível: %q", texto)
	}
	// Em dia passado a dica some junto com o separador (#119).
	texto = nome(novoCardHoje(c, hoje.SomarDias(-1), hoje))
	if !strings.HasSuffix(texto, "Sequência: 20 dias") {
		t.Errorf("nome acessível em dia passado: %q", texto)
	}
}

// #127: o card reserva a altura de tudo o que um registro pode mostrar. As
// linhas do corpo (as classes, na ordem) são as mesmas antes e depois de
// marcar, em hoje e em dia passado, em todos os tipos e modos.
func TestCorpoCard_MesmasLinhasAntesEDepois(t *testing.T) {
	hoje := domain.NovaData(2026, 12, 16) // quarta
	classes := regexp.MustCompile(`(card-hoje-corpo|block font-semibold|progresso-card|block text-sm text-texto-suave|data-maior="[^"]*"|linha-sequencia[^"]*|vaga-selo[^"]*|mt-1 block min-h-4[^"]*)`)
	forma := func(c cardHoje) string {
		return strings.Join(classes.FindAllString(renderizar(t, corpoCard(c)), -1), "\n")
	}
	tipos := []domain.Atividade{
		{Nome: "Hábito", Tipo: domain.TipoSimNao, AlvoDia: 100},
		{Nome: "Hábito", Tipo: domain.TipoContagem, Unidade: "copos", AlvoDia: 300},
		{Nome: "Hábito", Tipo: domain.TipoQuantidade, Unidade: "ml", AlvoDia: 2000_00, ValoresRapidos: domain.ValoresRapidos{250_00}},
	}
	for _, dia := range []domain.Data{hoje, hoje.SomarDias(-1)} {
		for _, a := range tipos {
			for _, modo := range []domain.ModoMeta{domain.MetaDiaria, domain.MetaSemanal, domain.MetaDiasFixos, domain.MetaSemMeta} {
				for _, noDia := range []bool{true, false} { // Dias fixos no dia e fora dele
					if !noDia && modo != domain.MetaDiasFixos {
						continue
					}
					a := a
					a.ID, a.ModoMeta = 1, modo
					switch modo {
					case domain.MetaSemanal:
						a.VezesSemana = 1
					case domain.MetaDiasFixos:
						programado := dia
						if !noDia {
							programado = dia.SomarDias(2)
						}
						a.DiasSemana = domain.DiasSemana(1 << ((int(programado.DiaSemana()) + 6) % 7))
					case domain.MetaSemMeta:
						a.AlvoDia = 0
					}
					card := func(v domain.Centesimos) cardHoje {
						r := domain.Registros{}
						if v > 0 {
							r[dia] = v
						}
						c, _ := domain.MontarHoje([]domain.Atividade{a}, map[int64]domain.Registros{1: r}, nil, dia, hoje).Card(1)
						return novoCardHoje(c, dia, hoje)
					}
					antes, depois := forma(card(0)), forma(card(max(a.AlvoDia, 100)))
					if antes != depois || antes == "" {
						t.Errorf("%s, modo %v, dia %v, no dia %v: as linhas mudam.\nantes:\n%s\ndepois:\n%s", a.Tipo, modo, dia, noDia, antes, depois)
					}
				}
			}
		}
	}
}

// #127: "Sem registro hoje" ocupa a linha do "Feito hoje", mas é só visual:
// o leitor de tela já tem o estado no botão. O mesmo vale para o progresso
// curto dos cards estreitos, que repete o texto inteiro.
func TestCorpoCard_TextosSoVisuais(t *testing.T) {
	hoje := domain.NovaData(2026, 12, 16)
	semanal := domain.Atividade{ID: 1, Nome: "Correr", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaSemanal, AlvoDia: 100, VezesSemana: 2}
	fixos := domain.Atividade{ID: 1, Nome: "Correr", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiasFixos, AlvoDia: 100, DiasSemana: 127}
	ontem := hoje.SomarDias(-1)
	casos := []struct {
		nome      string
		a         domain.Atividade
		dia       domain.Data
		feito     bool
		quero     []string
		naoQuero  []string
		semAlarde string // texto que não pode aparecer fora do aria-hidden
	}{
		{"semanal hoje", semanal, hoje, false, []string{`<span aria-hidden="true">Sem registro hoje</span>`}, []string{"Feito"}, "Sem registro"},
		{"semanal ontem", semanal, ontem, false, []string{`<span aria-hidden="true">Sem registro em 15/12</span>`}, []string{"Feito"}, "Sem registro"},
		{"semanal feito", semanal, hoje, true, []string{"Feito hoje"}, []string{`aria-hidden="true">Sem registro`}, "Sem registro"},
		{"fixos hoje", fixos, hoje, false, []string{`<span class="texto-inteiro">Hoje: pendente</span>`, `<span class="texto-curto" aria-hidden="true">Pendente</span>`}, nil, "Pendente"},
		{"fixos ontem feito", fixos, ontem, true, []string{`<span class="texto-inteiro">Feito em 15/12</span>`, `<span class="texto-curto" aria-hidden="true">Feito</span>`}, nil, ">Feito<"},
	}
	oculto := regexp.MustCompile(`<span[^>]*aria-hidden="true">[^<]*</span>`)
	atributo := regexp.MustCompile(` data-maior="[^"]*"`)
	for _, c := range casos {
		r := domain.Registros{}
		if c.feito {
			r[c.dia] = 100
		}
		card, _ := domain.MontarHoje([]domain.Atividade{c.a}, map[int64]domain.Registros{1: r}, nil, c.dia, hoje).Card(1)
		html := renderizar(t, corpoCard(novoCardHoje(card, c.dia, hoje)))
		for _, q := range c.quero {
			if !strings.Contains(html, q) {
				t.Errorf("%s: falta %q em %s", c.nome, q, html)
			}
		}
		for _, n := range c.naoQuero {
			if strings.Contains(html, n) {
				t.Errorf("%s: não deveria ter %q em %s", c.nome, n, html)
			}
		}
		if lido := atributo.ReplaceAllString(oculto.ReplaceAllString(html, ""), ""); strings.Contains(lido, c.semAlarde) {
			t.Errorf("%s: %q seria anunciado em %s", c.nome, c.semAlarde, lido)
		}
	}
}

// #127: o selo mede a largura do card (100cqi), então toda linha com selo fica
// num @container, com ou sem barra.
func TestCorpoCard_LinhaDoSeloNumContainer(t *testing.T) {
	hoje := domain.NovaData(2026, 12, 16)
	linha := regexp.MustCompile(`<span class="(mt-1 )?block @container">\s*<span class="linha-sequencia`)
	for _, modo := range []domain.ModoMeta{domain.MetaDiaria, domain.MetaSemanal, domain.MetaDiasFixos} {
		a := domain.Atividade{ID: 1, Nome: "Ler", Tipo: domain.TipoSimNao, ModoMeta: modo, AlvoDia: 100, VezesSemana: 1, DiasSemana: 127}
		c, _ := domain.MontarHoje([]domain.Atividade{a}, map[int64]domain.Registros{1: {hoje: 100}}, nil, hoje, hoje).Card(1)
		if html := renderizar(t, corpoCard(novoCardHoje(c, hoje, hoje))); !linha.MatchString(html) || !strings.Contains(html, "selo-marca") {
			t.Errorf("modo %v: linha do selo fora do @container: %s", modo, html)
		}
	}
}

// #127: a linha da dica só existe em hoje, e só onde uma dica pode surgir.
func TestDicaSequencia_ReservaSoEmHoje(t *testing.T) {
	hoje := domain.NovaData(2026, 12, 16)
	a := domain.Atividade{ID: 1, Nome: "Ler", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria, AlvoDia: 100}
	fora := a
	fora.ModoMeta, fora.DiasSemana = domain.MetaDiasFixos, 1 // só às segundas
	sem := a
	sem.ModoMeta, sem.AlvoDia = domain.MetaSemMeta, 0
	casos := []struct {
		nome  string
		a     domain.Atividade
		dia   domain.Data
		feito bool
		quer  bool
	}{
		{"hoje pendente", a, hoje, false, true},
		{"hoje feito", a, hoje, true, true},
		{"ontem", a, hoje.SomarDias(-1), true, false},
		{"fora do dia", fora, hoje, false, false},
		{"sem meta", sem, hoje, false, false},
	}
	for _, c := range casos {
		r := domain.Registros{}
		if c.feito {
			r[c.dia] = 100
		}
		card, _ := domain.MontarHoje([]domain.Atividade{c.a}, map[int64]domain.Registros{1: r}, nil, c.dia, hoje).Card(1)
		html := renderizar(t, dicaSequencia(novoCardHoje(card, c.dia, hoje)))
		if got := strings.Contains(html, "min-h-4"); got != c.quer {
			t.Errorf("%s: linha da dica = %v, quero %v: %q", c.nome, got, c.quer, html)
		}
		if texto := strings.TrimSpace(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(html, "")); c.feito && texto != "" {
			t.Errorf("%s: a reserva deveria ficar vazia, tem %q", c.nome, texto)
		}
	}
}

// X por semana (X ≥ 2) feito hoje, semana ainda não cumprida: o card não diz
// "Comece hoje" ao lado do feito.
func TestSeloSequencia_SemanalFeitoHojeSemComeceHoje(t *testing.T) {
	hoje := domain.NovaData(2026, 12, 16)
	a := domain.Atividade{ID: 1, Nome: "Correr", Tipo: domain.TipoSimNao, ModoMeta: domain.MetaSemanal, AlvoDia: 100, VezesSemana: 3}
	h := domain.MontarHoje([]domain.Atividade{a}, map[int64]domain.Registros{1: {hoje: 100}}, nil, hoje, hoje)
	c, _ := h.Card(1)
	html := renderizar(t, CardHoje(novoCardHoje(c, hoje, hoje)))
	if strings.Contains(html, "Comece hoje") || !c.Feito {
		t.Errorf("semanal feito hoje (1 de 3): %s", html)
	}
	vazio := domain.MontarHoje([]domain.Atividade{a}, nil, nil, hoje, hoje)
	c, _ = vazio.Card(1)
	if html := renderizar(t, CardHoje(novoCardHoje(c, hoje, hoje))); !strings.Contains(html, "Comece hoje") {
		t.Errorf("semanal sem nada: quero Comece hoje em %s", html)
	}
}

// Todo card nasce em novoCardHoje, que exige a data real: um literal em outro
// lugar deixaria "na semana" e "no mês" no card de hoje sem ninguém notar.
func TestCardHoje_SoNasceNoConstrutor(t *testing.T) {
	literal := regexp.MustCompile(`\bcardHoje\{`)
	var achados []string
	for _, padrao := range []string{"*.go", "*.templ"} {
		arquivos, err := filepath.Glob(padrao)
		if err != nil {
			t.Fatal(err)
		}
		for _, nome := range arquivos {
			if strings.HasSuffix(nome, "_test.go") || strings.HasSuffix(nome, "_templ.go") {
				continue
			}
			fonte, err := os.ReadFile(nome)
			if err != nil {
				t.Fatal(err)
			}
			for range literal.FindAllIndex(fonte, -1) {
				achados = append(achados, nome)
			}
		}
	}
	if len(achados) != 1 || achados[0] != "hoje.go" {
		t.Errorf("cardHoje{…} em %v: quero só o de novoCardHoje, em hoje.go", achados)
	}
}
