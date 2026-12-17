package views

import (
	"strings"
	"testing"

	"checkin/internal/domain"
)

// RF-08 / IDENTIDADE_VISUAL §2: o aviso do check-in, só com dados da
// atividade e do registro.
func TestOpRegistro_Mensagem(t *testing.T) {
	dia16 := domain.NovaData(2026, 12, 16)
	academia := domain.Atividade{ID: 1, Nome: "Academia", Tipo: domain.TipoSimNao}
	agua := domain.Atividade{ID: 2, Nome: "Beber água", Tipo: domain.TipoQuantidade, Unidade: "ml"}
	questoes := domain.Atividade{ID: 3, Nome: "Questões", Tipo: domain.TipoContagem, Unidade: "questões"}
	casos := []struct {
		op    OpRegistro
		quero string
		pode  bool
	}{
		{OpRegistro{Atividade: academia, Acao: AcaoDefinir, Valor: 100, Dia: dia16}, "Academia · feito hoje", true},
		{OpRegistro{Atividade: academia, Acao: AcaoDefinir, Valor: 100, Dia: dia16, Fechou: domain.FechouDia}, "Academia · feito hoje · Meta de hoje fechada", true},
		{OpRegistro{Atividade: academia, Acao: AcaoDefinir, Valor: 0, Dia: dia16}, "Academia · desmarcado hoje", false},
		{OpRegistro{Atividade: academia, Acao: AcaoDefinir, Valor: 100, Dia: dia16.SomarDias(-1)}, "Academia · feito em 15/12 (ontem)", true},
		{OpRegistro{Atividade: agua, Acao: AcaoSomar, Valor: 25000, Dia: dia16}, "Beber água +250 ml", true},
		{OpRegistro{Atividade: agua, Acao: AcaoSomar, Valor: 25000, Dia: dia16.SomarDias(-4), Fechou: domain.FechouDia}, "Beber água +250 ml em 12/12 (sáb) · Meta do dia fechada", true},
		{OpRegistro{Atividade: questoes, Acao: AcaoSomar, Valor: 500, Dia: dia16, Fechou: domain.FechouSemana}, "Questões +5 · Semana cumprida", true},
		{OpRegistro{Atividade: questoes, Acao: AcaoSubtrair, Valor: 100, Dia: dia16}, "Questões −1", false},
	}
	for _, c := range casos {
		c.op.Hoje = dia16
		if got := c.op.Mensagem(); got != c.quero {
			t.Errorf("Mensagem = %q, quero %q", got, c.quero)
		}
		html := renderizar(t, AvisoRegistroOOB(c.op))
		if strings.Contains(html, "Desfazer") != c.pode {
			t.Errorf("%q: Desfazer = %v, quero %v:\n%s", c.quero, !c.pode, c.pode, html)
		}
	}
}
