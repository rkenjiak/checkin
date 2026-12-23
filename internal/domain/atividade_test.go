package domain_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"checkin/internal/domain"
)

func TestValidarAtividade_Validas(t *testing.T) {
	casos := []struct {
		nome    string
		entrada domain.EntradaAtividade
		want    domain.DadosAtividade
	}{
		{
			"sim/não diária normaliza nome e ignora campos que não se aplicam",
			domain.EntradaAtividade{
				Nome: "  Beber   água ", Descricao: "  antes do café  ", Tipo: " sim_nao ",
				Unidade: "ml", ValoresRapidos: []string{"5"}, ModoMeta: "diaria",
				AlvoDia: "999", VezesSemana: "3", DiasSemana: []string{"0"},
			},
			domain.DadosAtividade{
				Nome: "Beber água", NomeChave: "beber agua", Descricao: "antes do café",
				Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria, AlvoDia: 100,
			},
		},
		{
			"quantidade com vírgula",
			domain.EntradaAtividade{Nome: "Corrida", Tipo: "QUANTIDADE", Unidade: " km ", ModoMeta: "DIARIA", AlvoDia: "5,2"},
			domain.DadosAtividade{
				Nome: "Corrida", NomeChave: "corrida", Tipo: domain.TipoQuantidade, Unidade: "km",
				ModoMeta: domain.MetaDiaria, AlvoDia: 520,
			},
		},
		{
			"quantidade com ponto",
			domain.EntradaAtividade{Nome: "Corrida", Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "DIARIA", AlvoDia: "5.2"},
			domain.DadosAtividade{
				Nome: "Corrida", NomeChave: "corrida", Tipo: domain.TipoQuantidade, Unidade: "km",
				ModoMeta: domain.MetaDiaria, AlvoDia: 520,
			},
		},
		{
			"quantidade com valores rápidos",
			domain.EntradaAtividade{
				Nome: "Água", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA", AlvoDia: "2000",
				ValoresRapidos: []string{"250", "500", "1000"},
			},
			domain.DadosAtividade{
				Nome: "Água", NomeChave: "agua", Tipo: domain.TipoQuantidade, Unidade: "ml",
				ValoresRapidos: domain.ValoresRapidos{25000, 50000, 100000},
				ModoMeta:       domain.MetaDiaria, AlvoDia: 200000,
			},
		},
		{
			"contagem sem unidade, X por semana",
			domain.EntradaAtividade{Nome: "Questões", Tipo: "CONTAGEM", ModoMeta: "SEMANAL", AlvoDia: "10", VezesSemana: "3"},
			domain.DadosAtividade{
				Nome: "Questões", NomeChave: "questoes", Tipo: domain.TipoContagem,
				ModoMeta: domain.MetaSemanal, AlvoDia: 1000, VezesSemana: 3,
			},
		},
		{
			"dias fixos seg/qua/sex",
			domain.EntradaAtividade{Nome: "Academia", Tipo: "SIM_NAO", ModoMeta: "DIAS_FIXOS", DiasSemana: []string{"0", "2", "4"}},
			domain.DadosAtividade{
				Nome: "Academia", NomeChave: "academia", Tipo: domain.TipoSimNao,
				ModoMeta: domain.MetaDiasFixos, AlvoDia: 100, DiasSemana: 0b0010101,
			},
		},
		{
			"sem meta não tem alvo",
			domain.EntradaAtividade{Nome: "Ler", Tipo: "QUANTIDADE", Unidade: "páginas", ModoMeta: "SEM_META", AlvoDia: "abc"},
			domain.DadosAtividade{
				Nome: "Ler", NomeChave: "ler", Tipo: domain.TipoQuantidade, Unidade: "páginas",
				ModoMeta: domain.MetaSemMeta,
			},
		},
		{
			"nome com 60 caracteres acentuados",
			domain.EntradaAtividade{Nome: strings.Repeat("ç", domain.TamanhoMaxNome), Tipo: "SIM_NAO", ModoMeta: "SEM_META"},
			domain.DadosAtividade{
				Nome: strings.Repeat("ç", domain.TamanhoMaxNome), NomeChave: strings.Repeat("c", domain.TamanhoMaxNome),
				Tipo: domain.TipoSimNao, ModoMeta: domain.MetaSemMeta,
			},
		},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			d, erros := domain.ValidarAtividade(c.entrada)
			if erros != nil {
				t.Fatalf("esperava sem erros, veio %v", erros)
			}
			c.want.Cor = domain.CorPadrao // nenhuma entrada escolhe a cor (ver cor_test.go)
			if !reflect.DeepEqual(d, c.want) {
				t.Errorf("dados = %+v\nquero    %+v", d, c.want)
			}
		})
	}
}

func TestValidarAtividade_Erros(t *testing.T) {
	quantidade := domain.EntradaAtividade{Nome: "Corrida", Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "DIARIA", AlvoDia: "5"}
	contagem := domain.EntradaAtividade{Nome: "Questões", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "10"}

	casos := []struct {
		nome   string
		base   domain.EntradaAtividade
		mudar  func(*domain.EntradaAtividade)
		campo  string
		contem string
	}{
		{"nome vazio", quantidade, func(e *domain.EntradaAtividade) { e.Nome = "   " }, "nome", "Informe"},
		{"nome longo", quantidade, func(e *domain.EntradaAtividade) { e.Nome = strings.Repeat("á", domain.TamanhoMaxNome+1) }, "nome", "60"},
		{"descrição longa", quantidade, func(e *domain.EntradaAtividade) { e.Descricao = strings.Repeat("x", domain.TamanhoMaxDescricao+1) }, "descricao", "280"},
		{"tipo inválido", quantidade, func(e *domain.EntradaAtividade) { e.Tipo = "NUMERO" }, "tipo", "tipo"},
		{"tipo vazio", quantidade, func(e *domain.EntradaAtividade) { e.Tipo = "" }, "tipo", "tipo"},
		{"modo inválido", quantidade, func(e *domain.EntradaAtividade) { e.ModoMeta = "MENSAL" }, "modo_meta", "meta"},
		{"unidade obrigatória em Quantidade", quantidade, func(e *domain.EntradaAtividade) { e.Unidade = "  " }, "unidade", "Informe a unidade"},
		{"unidade longa", quantidade, func(e *domain.EntradaAtividade) { e.Unidade = strings.Repeat("u", domain.TamanhoMaxUnidade+1) }, "unidade", "12"},
		{"quantidade 5,255", quantidade, func(e *domain.EntradaAtividade) { e.AlvoDia = "5,255" }, "alvo_dia", "Use no máximo 2 casas decimais."},
		{"quantidade 1.000", quantidade, func(e *domain.EntradaAtividade) { e.AlvoDia = "1.000" }, "alvo_dia", "Use no máximo 2 casas decimais."},
		{"quantidade 0", quantidade, func(e *domain.EntradaAtividade) { e.AlvoDia = "0" }, "alvo_dia", "0,01 a 99.999,99"},
		{"quantidade acima do teto", quantidade, func(e *domain.EntradaAtividade) { e.AlvoDia = "100000" }, "alvo_dia", "0,01 a 99.999,99"},
		{"quantidade vazia", quantidade, func(e *domain.EntradaAtividade) { e.AlvoDia = "" }, "alvo_dia", "Informe um valor"},
		{"quantidade texto", quantidade, func(e *domain.EntradaAtividade) { e.AlvoDia = "cinco" }, "alvo_dia", "Informe um número"},
		{"contagem decimal", contagem, func(e *domain.EntradaAtividade) { e.AlvoDia = "2,5" }, "alvo_dia", "Use um número inteiro."},
		{"contagem 0", contagem, func(e *domain.EntradaAtividade) { e.AlvoDia = "0" }, "alvo_dia", "1 a 999"},
		{"contagem 1000", contagem, func(e *domain.EntradaAtividade) { e.AlvoDia = "1000" }, "alvo_dia", "1 a 999"},
		{"contagem gigante", contagem, func(e *domain.EntradaAtividade) { e.AlvoDia = "99999999999999999999" }, "alvo_dia", "1 a 999"},
		{"semanal sem X", contagem, func(e *domain.EntradaAtividade) { e.ModoMeta = "SEMANAL" }, "vezes_semana", "1 a 7"},
		{"semanal com 8", contagem, func(e *domain.EntradaAtividade) { e.ModoMeta, e.VezesSemana = "SEMANAL", "8" }, "vezes_semana", "1 a 7"},
		{"dias fixos sem dia", contagem, func(e *domain.EntradaAtividade) { e.ModoMeta = "DIAS_FIXOS" }, "dias_semana", "Escolha pelo menos um dia."},
		{"dia inválido", contagem, func(e *domain.EntradaAtividade) { e.ModoMeta, e.DiasSemana = "DIAS_FIXOS", []string{"7"} }, "dias_semana", "inválido"},
		{"valor rápido inválido", contagem, func(e *domain.EntradaAtividade) { e.ValoresRapidos = []string{"2,5"} }, "valores_rapidos", "inteiro"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			e := c.base
			c.mudar(&e)
			_, erros := domain.ValidarAtividade(e)
			if len(erros) != 1 {
				t.Fatalf("esperava 1 erro, veio %v", erros)
			}
			if msg := erros[c.campo]; !strings.Contains(msg, c.contem) {
				t.Errorf("erros[%q] = %q, deveria conter %q", c.campo, msg, c.contem)
			}
		})
	}
}

func TestResumoMeta(t *testing.T) {
	casos := []struct {
		a    domain.Atividade
		want string
	}{
		{domain.Atividade{Tipo: domain.TipoQuantidade, Unidade: "ml", ModoMeta: domain.MetaDiaria, AlvoDia: 200000}, "Quantidade · 2.000 ml por dia"},
		{domain.Atividade{Tipo: domain.TipoSimNao, ModoMeta: domain.MetaSemanal, AlvoDia: 100, VezesSemana: 3}, "Sim/não · 3x por semana"},
		{domain.Atividade{Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiaria, AlvoDia: 100}, "Sim/não · todo dia"},
		{domain.Atividade{Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiasFixos, AlvoDia: 100, DiasSemana: 0b0010101}, "Sim/não · seg, qua, sex"},
		{domain.Atividade{Tipo: domain.TipoContagem, ModoMeta: domain.MetaDiaria, AlvoDia: 800}, "Contagem · 8 vezes por dia"},
		{domain.Atividade{Tipo: domain.TipoQuantidade, Unidade: "km", ModoMeta: domain.MetaDiasFixos, AlvoDia: 500, DiasSemana: 0b0010101}, "Quantidade · 5 km em seg, qua, sex"},
		{domain.Atividade{Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiasFixos, AlvoDia: 100, DiasSemana: domain.DiasUteis}, "Sim/não · dias úteis"},
		{domain.Atividade{Tipo: domain.TipoSimNao, ModoMeta: domain.MetaDiasFixos, AlvoDia: 100, DiasSemana: domain.TodosOsDias}, "Sim/não · todos os dias"},
		{domain.Atividade{Tipo: domain.TipoQuantidade, Unidade: "km", ModoMeta: domain.MetaDiasFixos, AlvoDia: 500, DiasSemana: domain.DiasUteis}, "Quantidade · 5 km nos dias úteis"},
		{domain.Atividade{Tipo: domain.TipoContagem, ModoMeta: domain.MetaDiasFixos, AlvoDia: 200, DiasSemana: domain.FimDeSemana}, "Contagem · 2 vezes no fim de semana"},
		{domain.Atividade{Tipo: domain.TipoContagem, ModoMeta: domain.MetaDiasFixos, AlvoDia: 200, DiasSemana: domain.TodosOsDias}, "Contagem · 2 vezes todos os dias"},
		{domain.Atividade{Tipo: domain.TipoContagem, Unidade: "copos", ModoMeta: domain.MetaSemanal, AlvoDia: 600, VezesSemana: 5}, "Contagem · 6 copos por dia, 5x por semana"},
		{domain.Atividade{Tipo: domain.TipoQuantidade, Unidade: "páginas", ModoMeta: domain.MetaSemMeta}, "Quantidade · sem meta"},
	}
	for _, c := range casos {
		if got := c.a.ResumoMeta(); got != c.want {
			t.Errorf("ResumoMeta(%+v) = %q, quero %q", c.a, got, c.want)
		}
	}
}

func TestRotulos(t *testing.T) {
	if got := domain.TipoSimNao.Rotulo(); got != "Sim/não" {
		t.Errorf("TipoSimNao.Rotulo = %q", got)
	}
	if got := domain.MetaSemanal.Rotulo(); got != "X por semana" {
		t.Errorf("MetaSemanal.Rotulo = %q", got)
	}
	for _, tp := range domain.TiposRegistro {
		if !tp.Valido() {
			t.Errorf("%q deveria ser válido", tp)
		}
	}
	for _, m := range domain.ModosMeta {
		if !m.Valido() {
			t.Errorf("%q deveria ser válido", m)
		}
	}
}

func TestDiasSemana(t *testing.T) {
	if got := domain.BitDia(time.Monday); got != 1 {
		t.Errorf("BitDia(segunda) = %d, quero 1 (bit0)", got)
	}
	if got := domain.BitDia(time.Sunday); got != 1<<6 {
		t.Errorf("BitDia(domingo) = %d, quero 64 (bit6)", got)
	}
	if got := domain.TodosOsDias.Lista(); got != "seg, ter, qua, qui, sex, sáb, dom" {
		t.Errorf("Lista = %q", got)
	}
}

// Os 127 conjuntos não vazios: nomes especiais só nos três casos; nos demais,
// a lista de segunda a domingo com exatamente os dias marcados.
func TestDiasSemana_Resumo(t *testing.T) {
	especiais := map[domain.DiasSemana][2]string{
		domain.TodosOsDias: {"todos os dias", "todos os dias"},
		0b0011111:          {"dias úteis", "nos dias úteis"},
		0b1100000:          {"fim de semana", "no fim de semana"},
	}
	curtos := []string{"seg", "ter", "qua", "qui", "sex", "sáb", "dom"}
	for v := 1; v <= 127; v++ {
		s := domain.DiasSemana(v)
		resumo, prep := s.Resumo(), s.ResumoComPreposicao()
		if e, ok := especiais[s]; ok {
			if resumo != e[0] || prep != e[1] {
				t.Errorf("%07b: Resumo = %q, %q; quero %q, %q", v, resumo, prep, e[0], e[1])
			}
		} else {
			var quero []string
			for bit, nome := range curtos {
				if v&(1<<bit) != 0 {
					quero = append(quero, nome)
				}
			}
			if want := strings.Join(quero, ", "); resumo != want || prep != "em "+want {
				t.Errorf("%07b: Resumo = %q, %q; quero %q", v, resumo, prep, want)
			}
		}
		for i, d := range domain.DiasDaSemana {
			if s.Tem(d) != (v&(1<<i) != 0) {
				t.Errorf("%07b: Tem(%v) errado", v, d)
			}
		}
	}
	if got := domain.DiasSemana(0).Resumo(); got != "" {
		t.Errorf("Resumo(0) = %q, quero vazio", got)
	}
	if got := domain.DiasSemana(0).ResumoComPreposicao(); got != "" {
		t.Errorf("ResumoComPreposicao(0) = %q, quero vazio", got)
	}
}

func TestLetraDia(t *testing.T) {
	var letras string
	for _, d := range domain.DiasDaSemana {
		letras += domain.LetraDia(d)
	}
	if letras != "STQQSSD" {
		t.Errorf("letras = %q", letras)
	}
}

func TestPrimeiroNome(t *testing.T) {
	if got := (domain.Usuario{Nome: "Maria da Silva"}).PrimeiroNome(); got != "Maria" {
		t.Errorf("PrimeiroNome = %q", got)
	}
}

func TestProgressoDia(t *testing.T) {
	agua := domain.Atividade{Tipo: domain.TipoQuantidade, Unidade: "ml"}
	copos := domain.Atividade{Tipo: domain.TipoContagem}
	ler := domain.Atividade{Tipo: domain.TipoSimNao}
	diaria := domain.Meta{Modo: domain.MetaDiaria, AlvoDia: 2000_00}
	semMeta := domain.Meta{Modo: domain.MetaSemMeta}
	for _, c := range []struct {
		a    domain.Atividade
		m    domain.Meta
		v    domain.Centesimos
		quer string
	}{
		{agua, diaria, 1250_00, "1.250 de 2.000 ml"},
		{agua, diaria, 2000_00, "2.000 de 2.000 ml"},
		{agua, diaria, 2300_00, "2.300 de 2.000 ml ✓"},
		{agua, diaria, 0, "0 de 2.000 ml"},
		{agua, semMeta, 5_20, "5,2 ml"},
		{agua, semMeta, 0, "Sem registro"},
		{copos, domain.Meta{Modo: domain.MetaSemanal, AlvoDia: 8_00, VezesSemana: 3}, 3_00, "3 de 8 vezes"},
		{ler, diaria, domain.ValorFeito, "Feito"},
		{ler, semMeta, 0, "Sem registro"},
	} {
		if got := c.a.ProgressoDia(c.m, c.v); got != c.quer {
			t.Errorf("ProgressoDia(%s, %v, %d) = %q, quero %q", c.a.Tipo, c.m.Modo, c.v, got, c.quer)
		}
	}
}
