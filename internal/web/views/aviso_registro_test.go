package views

import (
	"regexp"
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

// Acessibilidade: o Desfazer não repete a mensagem no rótulo (a região
// role="status" já a anuncia); aponta para ela por aria-describedby. Ids
// únicos entre avisos. Subtrair que não tirou nada não tem aviso.
func TestAvisoRegistro_Acessivel(t *testing.T) {
	dia16 := domain.NovaData(2026, 12, 16)
	agua := domain.Atividade{ID: 2, Nome: "Beber água", Tipo: domain.TipoQuantidade, Unidade: "ml"}
	op := OpRegistro{Atividade: agua, Acao: AcaoSomar, Valor: 25000, Dia: dia16, Hoje: dia16}
	um, dois := renderizar(t, AvisoRegistroOOB(op)), renderizar(t, AvisoRegistroOOB(op))
	re := regexp.MustCompile(`<p id="(aviso-msg-\d+)" data-mensagem`)
	m1, m2 := re.FindStringSubmatch(um), re.FindStringSubmatch(dois)
	if m1 == nil || m2 == nil || m1[1] == m2[1] {
		t.Fatalf("a mensagem precisa de um id único:\n%s\n%s", um, dois)
	}
	if !strings.Contains(um, `aria-describedby="`+m1[1]+`"`) {
		t.Errorf("o Desfazer deveria apontar para a mensagem (%s):\n%s", m1[1], um)
	}
	if strings.Contains(um, `aria-label="Desfazer`) {
		t.Errorf("o rótulo do Desfazer não deve repetir a mensagem:\n%s", um)
	}

	op = OpRegistro{Atividade: agua, Acao: AcaoSubtrair, Valor: 0, Dia: dia16, Hoje: dia16}
	if html := renderizar(t, AvisoRegistroOOB(op)); strings.TrimSpace(html) != "" {
		t.Errorf("subtrair sem efeito não deveria ter aviso:\n%s", html)
	}
}

// RN-22: "Tudo feito hoje ✓" só hoje; num dia anterior, "Tudo feito ✓".
func TestTextoResumo_ForaDeHoje(t *testing.T) {
	dia16 := domain.NovaData(2026, 12, 16)
	h := domain.Hoje{Dia: dia16, Resumo: domain.ResumoHoje{Feitas: 2, Total: 2}}
	if got := textoResumo(h, dia16); got != "Tudo feito hoje ✓" {
		t.Errorf("hoje: %q", got)
	}
	if got := textoResumo(h, dia16.SomarDias(1)); got != "Tudo feito ✓" {
		t.Errorf("ontem: %q", got)
	}
}
