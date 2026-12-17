package handlers

import (
	"checkin/internal/domain"
	"checkin/internal/web/views"
)

// modelo é um atalho de criação (RF-05): só pré-preenche o formulário de nova
// atividade. Fica na camada web de propósito (princípio P3): o domínio não
// sabe o que é "água" ou "academia", só valida a entrada como qualquer outra.
type modelo struct {
	Slug    string // ?modelo=<slug> em /atividades/nova
	Entrada domain.EntradaAtividade
}

// Dias da semana no formato do formulário ("0" = segunda … "6" = domingo).
const (
	segunda = "0"
	quarta  = "2"
	sexta   = "4"
)

// modelos é a lista fixa de RF-05, na ordem da tela.
var modelos = []modelo{
	{"agua", domain.EntradaAtividade{
		Nome: "Beber água", Tipo: string(domain.TipoQuantidade), Unidade: "ml",
		ValoresRapidos: []string{"250", "500", "1000"},
		ModoMeta:       string(domain.MetaDiaria), AlvoDia: "2000",
	}},
	{"academia", domain.EntradaAtividade{
		Nome: "Academia", Tipo: string(domain.TipoSimNao),
		ModoMeta: string(domain.MetaSemanal), VezesSemana: "3",
	}},
	{"corrida", domain.EntradaAtividade{
		Nome: "Corrida", Tipo: string(domain.TipoQuantidade), Unidade: "km",
		ValoresRapidos: []string{"3", "5", "10"},
		ModoMeta:       string(domain.MetaDiasFixos), AlvoDia: "5",
		DiasSemana: []string{segunda, quarta, sexta},
	}},
	{"estudar", domain.EntradaAtividade{
		Nome: "Estudar", Tipo: string(domain.TipoQuantidade), Unidade: "min",
		ValoresRapidos: []string{"15", "30", "60"},
		ModoMeta:       string(domain.MetaDiaria), AlvoDia: "60",
	}},
	{"ler", domain.EntradaAtividade{
		Nome: "Ler", Tipo: string(domain.TipoQuantidade), Unidade: "páginas",
		ValoresRapidos: []string{"5", "10", "20"},
		ModoMeta:       string(domain.MetaDiaria), AlvoDia: "10",
	}},
	{"meditar", domain.EntradaAtividade{
		Nome: "Meditar", Tipo: string(domain.TipoSimNao),
		ModoMeta: string(domain.MetaDiaria),
	}},
}

// atalhosModelos são os cartões de modelo da página de nova atividade, com a
// meta descrita pelo próprio domínio. Os modelos são fixos e válidos
// (TestModelos_PassamNaValidacao), por isso o erro é ignorado.
var atalhosModelos = func() []views.AtalhoModelo {
	atalhos := make([]views.AtalhoModelo, 0, len(modelos))
	for _, m := range modelos {
		d, _ := domain.ValidarAtividade(m.Entrada)
		a := domain.Atividade{
			Nome: d.Nome, Tipo: d.Tipo, Unidade: d.Unidade, ModoMeta: d.ModoMeta,
			AlvoDia: d.AlvoDia, VezesSemana: d.VezesSemana, DiasSemana: d.DiasSemana,
		}
		atalhos = append(atalhos, views.AtalhoModelo{Slug: m.Slug, Nome: d.Nome, Meta: a.DescricaoMeta()})
	}
	return atalhos
}()

// modeloPorSlug acha o modelo; slug desconhecido (ou vazio) devolve ok=false.
func modeloPorSlug(slug string) (modelo, bool) {
	for _, m := range modelos {
		if m.Slug == slug {
			return m, true
		}
	}
	return modelo{}, false
}

// formNova é o formulário de nova atividade com os atalhos de modelo: vazio,
// ou pré-preenchido pelo modelo do slug. Nada é gravado aqui.
func formNova(slug string) views.FormAtividade {
	form := views.FormVazio()
	if m, ok := modeloPorSlug(slug); ok {
		form = views.FormDeEntrada(0, m.Entrada, false, nil)
		if form.VezesSemana == "" {
			form.VezesSemana = views.FormVazio().VezesSemana // valor inicial do stepper
		}
		form.Modelo = m.Slug
	}
	form.Atalhos = atalhosModelos
	return form
}
