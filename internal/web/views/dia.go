package views

import (
	"fmt"

	"github.com/a-h/templ"

	"checkin/internal/domain"
)

// Editor de dia (RF-12, docs/UX.md §3.5): /atividades/{id}/dias/{data}
// define o total do dia. Com htmx, na folha (o calendário abre o dia com
// AlvoFolha); sem JS, a mesma tela como página, que volta para o calendário
// no mês do dia.

// Campos e ações do editor de dia.
const (
	// AcaoZerar ([Zerar dia], Quantidade) grava 0 sem ler o campo.
	AcaoZerar = "zerar"
	// IDTotalDia é o campo "Total do dia" (Contagem e Quantidade).
	IDTotalDia = "total-dia"
	// idFormZerar é o formulário do [Zerar dia]: separado, para o Enter no
	// campo enviar o [Salvar] (o primeiro submit do formulário principal).
	idFormZerar = "zerar-dia"
)

// OpDia é o que o editor de dia mostra.
type OpDia struct {
	Atividade domain.Atividade
	Dia, Hoje domain.Data
	Meta      domain.Meta       // a meta vigente no dia (RN-14)
	Valor     domain.Centesimos // o total salvo do dia
	// Digitado e Erro: o "Total do dia" recusado (422).
	Digitado, Erro string
	// Voltar é a página de onde o editor sem JS foi aberto, já validada;
	// vazio = o calendário no mês do dia.
	Voltar string
}

// URLCalendarioDia é a página da atividade no mês de d (o mês de hoje sem
// ?mes=): para onde o editor de dia sem JS volta.
func URLCalendarioDia(id int64, d, hoje domain.Data) string {
	if domain.InicioMes(d) == domain.InicioMes(hoje) {
		return urlAtividade(id)
	}
	return URLMes(id, d)
}

// idDia é o id do link do dia no calendário: a folha devolve o foco a ele
// mesmo depois de o calendário ser trocado (OOB) pelo salvar.
func idDia(d domain.Data) string { return "dia-" + d.String() }

// diaComSemana: "qua, 10 dez"; fora do ano de hoje, "qua, 10 dez 2025".
func diaComSemana(d, hoje domain.Data) string {
	s := fmt.Sprintf("%s, %d %s", domain.NomeCurtoDia(d.DiaSemana()), d.Dia(), nomesMes[d.Mes()-1][:3])
	if d.Ano() != hoje.Ano() {
		s += fmt.Sprintf(" %d", d.Ano())
	}
	return s
}

func (o OpDia) url() string { return URLDia(o.Atividade.ID, o.Dia) }

// titulo: "Beber água · qua, 10 dez".
func (o OpDia) titulo() string { return o.Atividade.Nome + " · " + diaComSemana(o.Dia, o.Hoje) }

// descricao: a meta do dia ("Meta: 2.000 ml por dia", "Sem meta").
func (o OpDia) descricao() string {
	if o.Meta.Modo == domain.MetaSemMeta {
		return "Sem meta"
	}
	return "Meta: " + o.Atividade.DescricaoDe(o.Meta)
}

// destino é o ✕ da página sem JS: o voltar ou o calendário no mês do dia.
func (o OpDia) destino() string {
	if o.Voltar != "" {
		return o.Voltar
	}
	return URLCalendarioDia(o.Atividade.ID, o.Dia, o.Hoje)
}

// rotuloInterruptor: "Feito em qua, 10 dez" (estável; o estado fica no
// aria-checked).
func (o OpDia) rotuloInterruptor() string { return "Feito em " + diaComSemana(o.Dia, o.Hoje) }

// feitoDesejado é o estado que o toque no interruptor pede.
func (o OpDia) feitoDesejado() string {
	if o.Valor > 0 {
		return "0"
	}
	return "1"
}

// valorCampo: o digitado (com erro) ou o total salvo; vazio na Quantidade
// sem registro (o placeholder mostra 0).
func (o OpDia) valorCampo() string {
	if o.Erro != "" {
		return o.Digitado
	}
	if o.Valor == 0 && o.Atividade.Tipo == domain.TipoQuantidade {
		return ""
	}
	return o.Valor.Entrada()
}

func (o OpDia) contagem() bool { return o.Atividade.Tipo == domain.TipoContagem }

// maximoContagem: o teto inteiro da Contagem (max do campo numérico).
func (o OpDia) maximoContagem() string {
	return fmt.Sprint(int64(domain.TetoDia(domain.TipoContagem)) / 100)
}

// atributosForm: na folha, o salvar não troca nada (hx-swap="none"): a
// resposta atualiza a página por OOB e o app.js fecha a folha. Um envio em
// voo de qualquer formulário da folha descarta o segundo. Na página sem
// JS, POST normal e 303.
func (o OpDia) atributosForm(emFolha bool) templ.Attributes {
	if !emFolha {
		return templ.Attributes{}
	}
	return templ.Attributes{
		"hx-post": o.url(),
		"hx-swap": "none",
		"hx-sync": "#" + IDFolhaConteudo + ":drop",
	}
}

// atributosTotal liga o campo ao erro e o foca ao abrir.
func (o OpDia) atributosTotal() templ.Attributes {
	attrs := templ.Attributes{"id": IDTotalDia, "name": domain.CampoTotalDia, "autofocus": true}
	if o.Erro != "" {
		attrs["aria-invalid"] = "true"
		attrs["aria-describedby"] = IDTotalDia + "-erro"
	}
	return attrs
}

// rotuloSomar: "+250 ml" no chip; o rótulo acessível diz o que ele faz.
func (o OpDia) rotuloSomar(v domain.Centesimos) string {
	return "+" + v.ComUnidade(o.Atividade.Unidade)
}

func (o OpDia) rotuloAcessivelSomar(v domain.Centesimos) string {
	return "Somar " + quantoValor(o.Atividade, v) + " ao total do dia"
}

// atributosSomas: o grupo dos valores rápidos; nasce hidden e o app.js o
// mostra (sem JS, digita-se o total). As mensagens de erro vão junto, para o
// chip recusar um total ilegível como o [Salvar] recusaria.
func (o OpDia) atributosSomas() templ.Attributes {
	teto := domain.TetoDia(o.Atividade.Tipo)
	return templ.Attributes{
		"data-somas":          IDTotalDia,
		"data-maximo":         fmt.Sprint(int64(teto)),
		"data-unidade":        o.Atividade.UnidadeExibida(),
		"data-erro-numero":    o.erroDoTotal("x"),
		"data-erro-casas":     o.erroDoTotal("0,001"),
		"data-erro-intervalo": o.erroDoTotal((teto + 1).Entrada()),
		"hidden":              true,
	}
}

// erroDoTotal é a mensagem com que o servidor recusa entrada no "Total do
// dia": sai de domain.LerTotalDia, para o texto não ter cópia no JS.
func (o OpDia) erroDoTotal(entrada string) string {
	_, err := domain.LerTotalDia(o.Atividade.Tipo, entrada)
	if err == nil {
		return ""
	}
	return err.Error()
}

// MensagemSequenciaRecuperada: "Sequência recuperada: 6 dias" (RF-12).
func MensagemSequenciaRecuperada(s domain.EstadoSequencia) string {
	return fmt.Sprintf("Sequência recuperada: %d %s", s.Atual, unidadeSequencia(s.Modo, s.Atual))
}
