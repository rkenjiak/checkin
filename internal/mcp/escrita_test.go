package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"checkin/internal/app"
	"checkin/internal/auth"
	"checkin/internal/domain"
	"checkin/internal/mcp"
	"checkin/internal/store"
)

// escrever chama uma tool de escrita com os argumentos (um map ou o JSON
// cru, para mandar o literal exato) e devolve o resultado e o
// structuredContent com os números como json.Number (o literal recebido).
func escrever(t *testing.T, s *sdk.ClientSession, tool string, args any) (*sdk.CallToolResult, map[string]any) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	bruto, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(bruto))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("%s: structuredContent %s: %v", tool, bruto, err)
	}
	// O texto é o mesmo JSON.
	if len(res.Content) != 1 {
		t.Fatalf("%s: content = %v", tool, res.Content)
	}
	if txt := res.Content[0].(*sdk.TextContent).Text; !res.IsError {
		var m2 map[string]any
		dec := json.NewDecoder(strings.NewReader(txt))
		dec.UseNumber()
		if err := dec.Decode(&m2); err != nil || !reflect.DeepEqual(m, m2) {
			t.Errorf("%s: texto ≠ structuredContent:\n%s\n%s", tool, txt, bruto)
		}
	}
	return res, m
}

func codigoErro(res *sdk.CallToolResult, out map[string]any) string {
	if !res.IsError {
		return ""
	}
	return out["erro"].(map[string]any)["codigo"].(string)
}

func eventosDe(out map[string]any) []string {
	ev := []string{}
	for _, e := range out["eventos"].([]any) {
		ev = append(ev, e.(string))
	}
	return ev
}

// num é o literal do número JSON devolvido ("" se não é número).
func num(v any) string {
	n, _ := v.(json.Number)
	return string(n)
}

func TestRegistrarCheckin_SimNao(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	ler := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Ler", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	a.definir(a.ana, ler, domain.ValorFeito, ontem, hoje.SomarDias(-2))
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	s := a.sessao(chave)

	res, out := escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": ler.ID, "acao": "definir", "feito": true})
	if res.IsError {
		t.Fatal(out)
	}
	if out["ok"] != true || out["total_anterior"] != false || out["total_novo"] != true || out["progresso_texto"] != "Feito" ||
		out["situacao"] != "feito" || out["acao"] != "definir" || out["data"] != "2026-12-18" || out["nome"] != "Ler" || out["unidade"] != nil {
		t.Errorf("recibo = %v", out)
	}
	if cal := out["calendario"].(map[string]any); cal["hoje"] != "2026-12-18" || cal["fuso"] != "America/Sao_Paulo" {
		t.Errorf("calendario = %v", cal)
	}
	seq := out["sequencia"].(map[string]any)
	if num(seq["valor"]) != "3" || seq["unidade"] != "dias" || num(seq["recorde"]) != "3" {
		t.Errorf("sequencia = %v", seq)
	}
	if ev := eventosDe(out); !slices.Equal(ev, []string{"META_DIA_FECHADA", "NOVO_RECORDE", "TUDO_FEITO_HOJE"}) {
		t.Errorf("eventos = %v", ev)
	}

	// De novo: idempotente, sem eventos (só transições desta chamada).
	_, out = escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": ler.ID, "acao": "definir", "feito": true})
	if out["total_anterior"] != true || out["total_novo"] != true || len(eventosDe(out)) != 0 {
		t.Errorf("repetido: %v", out)
	}
	// Desmarcar.
	_, out = escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": ler.ID, "acao": "definir", "feito": false})
	if out["total_anterior"] != true || out["total_novo"] != false || out["situacao"] != "pendente" || out["progresso_texto"] != "Sem registro" {
		t.Errorf("desmarcar: %v", out)
	}
}

// Números lidos pelo literal JSON, sem float64: 0.29 + 1.25 = 1.54 exato
// (em float64, 0.29 é 0.28999…); 5.255 é recusado (3 casas, RN-06); 0 não
// soma; 5.250 é 5.25.
func TestRegistrarCheckin_NumerosSemFloat(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	corrida := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Corrida", Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "DIARIA", AlvoDia: "5"})
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	s := a.sessao(chave)
	somar := func(literal string) (*sdk.CallToolResult, map[string]any) {
		t.Helper()
		bruto := `{"atividade_id":` + jsonInt(corrida.ID) + `,"acao":"somar","valor":` + literal + `}`
		return escrever(t, s, "registrar_checkin", json.RawMessage(bruto))
	}

	for _, c := range []struct {
		literal, anterior, novo, progresso string
	}{
		{"0.29", "0", "0.29", "0,29 de 5 km"},
		{"1.25", "0.29", "1.54", "1,54 de 5 km"},
		{"5.250", "1.54", "6.79", "6,79 de 5 km ✓"},
	} {
		res, out := somar(c.literal)
		if res.IsError {
			t.Fatalf("%s: %v", c.literal, out)
		}
		if num(out["total_anterior"]) != c.anterior || num(out["total_novo"]) != c.novo || out["progresso_texto"] != c.progresso {
			t.Errorf("somar %s: anterior %v, novo %v, %q; quero %s, %s, %q", c.literal, out["total_anterior"], out["total_novo"], out["progresso_texto"], c.anterior, c.novo, c.progresso)
		}
	}
	regs, err := a.store.ListarCheckinsAtividade(a.ctx, a.ana.ID, corrida.ID)
	if err != nil {
		t.Fatal(err)
	}
	if regs[hoje] != 679 {
		t.Errorf("gravado = %d centésimos, quero 679", regs[hoje])
	}

	for _, literal := range []string{"5.255", "0", "0.00", "-1", "1e3", `"250"`, "true", "100000"} {
		res, out := somar(literal)
		if codigoErro(res, out) != "VALOR_INVALIDO" {
			t.Errorf("valor %s: %v, quero VALOR_INVALIDO", literal, out)
		}
	}
	if regs, _ := a.store.ListarCheckinsAtividade(a.ctx, a.ana.ID, corrida.ID); regs[hoje] != 679 {
		t.Errorf("recusa gravou: %d", regs[hoje])
	}
	// 5.255 com a mensagem das casas decimais.
	if _, out := somar("5.255"); !strings.Contains(out["erro"].(map[string]any)["mensagem"].(string), "2 casas") {
		t.Errorf("5.255: %v", out)
	}

	// Subtrair até o piso: total_anterior é o que havia, total_novo 0.
	_, out := escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": corrida.ID, "acao": "subtrair", "valor": 10})
	if num(out["total_anterior"]) != "6.79" || num(out["total_novo"]) != "0" || out["situacao"] != "pendente" {
		t.Errorf("subtrair até 0: %v", out)
	}
}

func TestRegistrarCheckin_Contagem(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	copos := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "3"})
	ler := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Ler", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	s := a.sessao(chave)

	_, out := escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": copos.ID, "acao": "somar", "valor": 2, "data": "2026-12-17"})
	if num(out["total_novo"]) != "2" || out["data"] != "2026-12-17" || out["unidade"] != "vezes" || out["progresso_texto"] != "2 de 3 vezes" || out["situacao"] != "parcial" {
		t.Errorf("somar 2 ontem: %v", out)
	}
	_, out = escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": copos.ID, "acao": "somar", "valor": 1, "data": "2026-12-17"})
	if ev := eventosDe(out); !slices.Equal(ev, []string{"META_DIA_FECHADA"}) || out["situacao"] != "feito" {
		// Ontem fechado: a sequência é 1 (hoje em aberto não quebra; recorde
		// de 1 não celebra), sem TUDO_FEITO_HOJE (não é hoje).
		t.Errorf("fechar ontem: eventos %v, %v", ev, out)
	}
	res, out := escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": copos.ID, "acao": "somar", "valor": 1.5})
	if codigoErro(res, out) != "VALOR_INVALIDO" {
		t.Errorf("1.5 copo: %v", out)
	}

	for _, c := range []struct {
		args   map[string]any
		codigo string
	}{
		{map[string]any{"atividade_id": copos.ID, "acao": "definir", "feito": true}, "ACAO_INCOMPATIVEL"},
		{map[string]any{"atividade_id": copos.ID, "acao": "somar", "valor": 1, "feito": true}, "ACAO_INCOMPATIVEL"},
		{map[string]any{"atividade_id": ler.ID, "acao": "somar", "valor": 1}, "ACAO_INCOMPATIVEL"},
		{map[string]any{"atividade_id": ler.ID, "acao": "definir"}, "VALOR_INVALIDO"},
		{map[string]any{"atividade_id": ler.ID, "acao": "zerar"}, "ACAO_INCOMPATIVEL"},
		{map[string]any{"atividade_id": copos.ID, "acao": "somar"}, "VALOR_INVALIDO"},
		{map[string]any{"atividade_id": copos.ID, "acao": "somar", "valor": 1, "data": "2026-12-19"}, "DATA_INVALIDA"},
		{map[string]any{"atividade_id": copos.ID, "acao": "somar", "valor": 1, "data": "1999-12-31"}, "DATA_INVALIDA"},
		{map[string]any{"atividade_id": copos.ID, "acao": "somar", "valor": 1, "data": "18/12/2026"}, "DATA_INVALIDA"},
		{map[string]any{"atividade_id": copos.ID, "acao": "somar", "valor": 1, "usuario_id": a.bia.ID}, "VALOR_INVALIDO"},
	} {
		res, out := escrever(t, s, "registrar_checkin", c.args)
		if got := codigoErro(res, out); got != c.codigo {
			t.Errorf("%v: %q, quero %q (%v)", c.args, got, c.codigo, out)
		}
		if res.IsError && out["calendario"] == nil {
			t.Errorf("%v: erro sem calendario", c.args)
		}
	}
	// 2000-01-01 é aceito.
	if res, out := escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": copos.ID, "acao": "somar", "valor": 1, "data": "2000-01-01"}); res.IsError {
		t.Errorf("2000-01-01: %v", out)
	}
}

func TestRegistrarCheckin_ArquivadaEOutroUsuario(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	livro := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Livro", Tipo: "SIM_NAO", ModoMeta: "SEM_META"})
	if _, err := a.store.ArquivarAtividade(a.ctx, a.ana.ID, livro.ID); err != nil {
		t.Fatal(err)
	}
	daBia := a.atividade(a.bia, domain.EntradaAtividade{Nome: "Da Bia", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	s := a.sessao(chave)

	res, out := escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": livro.ID, "acao": "definir", "feito": true})
	if codigoErro(res, out) != "ATIVIDADE_ARQUIVADA" {
		t.Errorf("arquivada: %v", out)
	}
	res, out = escrever(t, s, "corrigir_dia", map[string]any{"atividade_id": livro.ID, "data": "2026-12-17", "feito": true})
	if codigoErro(res, out) != "ATIVIDADE_ARQUIVADA" {
		t.Errorf("corrigir arquivada: %v", out)
	}
	for _, tool := range []string{"registrar_checkin", "corrigir_dia"} {
		res, out := escrever(t, s, tool, map[string]any{"atividade_id": daBia.ID, "acao": "definir", "feito": true, "data": "2026-12-18"})
		if tool == "corrigir_dia" {
			res, out = escrever(t, s, tool, map[string]any{"atividade_id": daBia.ID, "feito": true, "data": "2026-12-18"})
		}
		if codigoErro(res, out) != "ATIVIDADE_NAO_ENCONTRADA" || strings.Contains(res.Content[0].(*sdk.TextContent).Text, "Da Bia") {
			t.Errorf("%s de outro usuário: %v", tool, out)
		}
	}
	if regs, _ := a.store.ListarCheckinsAtividade(a.ctx, a.bia.ID, daBia.ID); len(regs) != 0 {
		t.Errorf("gravou na atividade da Bia: %v", regs)
	}
}

func TestCorrigirDia(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	agua := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Água", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA", AlvoDia: "2000"})
	a.definir(a.ana, agua, 2000_00, hoje.SomarDias(-4), hoje.SomarDias(-3), ontem)
	a.definir(a.ana, agua, 500_00, hoje.SomarDias(-2))
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	s := a.sessao(chave)

	// Corrigir o buraco de 16/12 religa a sequência: 1 → 4.
	res, out := escrever(t, s, "corrigir_dia", map[string]any{"atividade_id": agua.ID, "data": "2026-12-16", "total": 2000})
	if res.IsError {
		t.Fatal(out)
	}
	if num(out["total_anterior"]) != "500" || num(out["total_novo"]) != "2000" || out["progresso_texto"] != "2.000 de 2.000 ml" ||
		out["situacao"] != "feito" || out["data"] != "2026-12-16" || out["acao"] != nil || out["unidade"] != "ml" {
		t.Errorf("recibo = %v", out)
	}
	if seq := out["sequencia"].(map[string]any); num(seq["valor"]) != "4" {
		t.Errorf("sequencia = %v", seq)
	}
	if ev := eventosDe(out); !slices.Contains(ev, "SEQUENCIA_RECUPERADA") || !slices.Contains(ev, "META_DIA_FECHADA") || slices.Contains(ev, "TUDO_FEITO_HOJE") {
		t.Errorf("eventos = %v", ev)
	}
	// Idempotente: a mesma correção de novo não muda nada nem celebra.
	_, out = escrever(t, s, "corrigir_dia", map[string]any{"atividade_id": agua.ID, "data": "2026-12-16", "total": 2000})
	if num(out["total_anterior"]) != "2000" || len(eventosDe(out)) != 0 {
		t.Errorf("repetida: %v", out)
	}
	// Zerar com 0; literal 1800.50 é 1800.5.
	_, out = escrever(t, s, "corrigir_dia", json.RawMessage(`{"atividade_id":`+jsonInt(agua.ID)+`,"data":"2026-12-17","total":0}`))
	if num(out["total_anterior"]) != "2000" || num(out["total_novo"]) != "0" || out["situacao"] != "nao_cumprido" {
		t.Errorf("zerar ontem: %v", out)
	}
	_, out = escrever(t, s, "corrigir_dia", json.RawMessage(`{"atividade_id":`+jsonInt(agua.ID)+`,"data":"2026-12-18","total":1800.50}`))
	if num(out["total_novo"]) != "1800.5" || out["progresso_texto"] != "1.800,5 de 2.000 ml" || out["situacao"] != "parcial" {
		t.Errorf("hoje 1800.50: %v", out)
	}

	for _, c := range []struct {
		args   string
		codigo string
	}{
		{`"data":"2026-12-17","total":5.255`, "VALOR_INVALIDO"},
		{`"data":"2026-12-17","total":-1`, "VALOR_INVALIDO"},
		{`"data":"2026-12-17","total":1000000`, "VALOR_INVALIDO"},
		{`"data":"2026-12-17"`, "VALOR_INVALIDO"},
		{`"data":"2026-12-17","total":1,"feito":true`, "ACAO_INCOMPATIVEL"},
		{`"total":1`, "DATA_INVALIDA"},
		{`"data":"2026-12-19","total":1`, "DATA_INVALIDA"},
		{`"data":"1999-12-31","total":1`, "DATA_INVALIDA"},
		{`"data":"2000-01-01","total":0.29`, ""},
	} {
		res, out := escrever(t, s, "corrigir_dia", json.RawMessage(`{"atividade_id":`+jsonInt(agua.ID)+`,`+c.args+`}`))
		if got := codigoErro(res, out); got != c.codigo {
			t.Errorf("%s: %q, quero %q (%v)", c.args, got, c.codigo, out)
		}
		if c.codigo == "" && num(out["total_novo"]) != "0.29" {
			t.Errorf("%s: total_novo %v", c.args, out["total_novo"])
		}
	}
}

func TestCorrigirDia_SimNao(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	ler := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Ler", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	s := a.sessao(chave)
	_, out := escrever(t, s, "corrigir_dia", map[string]any{"atividade_id": ler.ID, "data": "2026-12-18", "feito": true})
	if out["total_anterior"] != false || out["total_novo"] != true || !slices.Contains(eventosDe(out), "TUDO_FEITO_HOJE") {
		t.Errorf("corrigir hoje: %v", out)
	}
	res, out := escrever(t, s, "corrigir_dia", map[string]any{"atividade_id": ler.ID, "data": "2026-12-18", "total": 1})
	if codigoErro(res, out) != "ACAO_INCOMPATIVEL" {
		t.Errorf("total em SIM_NAO: %v", out)
	}
}

// Chave "Só consultar": as tools de escrita não aparecem no tools/list e
// chamá-las dá ESCOPO_INSUFICIENTE, sem gravar.
func TestEscritaComChaveLeitura(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	ler := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Ler", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	chave, _ := a.chave(a.ana, domain.EscopoLeitura, domain.Validade1Ano)
	s := a.sessao(chave)
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"registrar_checkin", map[string]any{"atividade_id": ler.ID, "acao": "definir", "feito": true}},
		{"corrigir_dia", map[string]any{"atividade_id": ler.ID, "data": "2026-12-17", "feito": true}},
	} {
		res, out := escrever(t, s, c.tool, c.args)
		if codigoErro(res, out) != "ESCOPO_INSUFICIENTE" || out["calendario"] == nil {
			t.Errorf("%s com chave LEITURA: %v", c.tool, out)
		}
	}
	if regs, _ := a.store.ListarCheckinsAtividade(a.ctx, a.ana.ID, ler.ID); len(regs) != 0 {
		t.Errorf("chave LEITURA gravou: %v", regs)
	}
	// Uma tool que não existe continua o erro do protocolo.
	if _, err := s.CallTool(a.ctx, &sdk.CallToolParams{Name: "excluir_atividade"}); err == nil {
		t.Error("tool inexistente sem erro")
	}
}

// registrar_checkin em até 4 consultas (a atividade, as ativas com as metas,
// os registros e a gravação) e nenhuma de autenticação com o cache quente.
func TestRegistrarCheckinOrcamentoDeConsultas(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	var agua domain.Atividade
	for _, n := range []string{"Água", "Ler", "Yoga"} {
		at := a.atividade(a.ana, domain.EntradaAtividade{Nome: n, Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA", AlvoDia: "2000"})
		a.definir(a.ana, at, 1000_00, ontem, hoje)
		agua = at
	}
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	s := a.sessao(chave)
	escrever(t, s, "ver_dia", nil) // esquenta o cache e grava o último uso

	for _, c := range []struct {
		tool string
		args map[string]any
		max  int64
	}{
		{"registrar_checkin", map[string]any{"atividade_id": agua.ID, "acao": "somar", "valor": 250}, 4},
		{"registrar_checkin", map[string]any{"atividade_id": agua.ID, "acao": "subtrair", "valor": 250, "data": "2026-12-17"}, 4},
		{"corrigir_dia", map[string]any{"atividade_id": agua.ID, "data": "2026-12-17", "total": 2000}, 4},
	} {
		a.consultas.Store(0)
		if res, out := escrever(t, s, c.tool, c.args); res.IsError {
			t.Fatal(out)
		}
		if n := a.consultas.Load(); n > c.max {
			t.Errorf("%s %v: %d consultas, quero ≤ %d", c.tool, c.args, n, c.max)
		}
	}
}

// O cliente que desiste (timeout, conexão fechada) com a tool em andamento
// não interrompe a gravação: o handler roda com o contexto já cancelado e
// grava do mesmo jeito.
func TestEscritaIgnoraCancelamento(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	agua := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Água", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA", AlvoDia: "2000"})
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	cred, err := a.tokens.Verificar(a.ctx, chave)
	if err != nil {
		t.Fatal(err)
	}
	srv := mcp.Novo(mcp.Deps{App: app.Novo(a.store, func() time.Time { return *a.agora.Load() }), Tokens: a.tokens})
	cancelado, cancelar := context.WithCancel(a.ctx)
	cancelar()

	res, err := srv.ChamarEscrita(cancelado, cred, "registrar_checkin", json.RawMessage(`{"atividade_id":`+jsonInt(agua.ID)+`,"acao":"somar","valor":250}`))
	if err != nil || res.IsError {
		t.Fatalf("registrar com contexto cancelado: %v %+v", err, res)
	}
	res, err = srv.ChamarEscrita(cancelado, cred, "corrigir_dia", json.RawMessage(`{"atividade_id":`+jsonInt(agua.ID)+`,"data":"2026-12-17","total":1800}`))
	if err != nil || res.IsError {
		t.Fatalf("corrigir com contexto cancelado: %v %+v", err, res)
	}
	regs, err := a.store.ListarCheckinsAtividade(a.ctx, a.ana.ID, agua.ID)
	if err != nil {
		t.Fatal(err)
	}
	if regs[hoje] != 250_00 || regs[ontem] != 1800_00 {
		t.Errorf("gravado = %v, quero 250 hoje e 1800 ontem", regs)
	}
}

// postarTool faz um tools/call cru (sem sessão) com a chave.
func (a *ambiente) postarTool(chave string) *http.Response {
	a.t.Helper()
	corpo := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"ver_dia","arguments":{}}}`
	req, err := http.NewRequestWithContext(a.ctx, http.MethodPost, a.srv.URL+mcp.Caminho, strings.NewReader(corpo))
	if err != nil {
		a.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+chave)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

// Limite por chave: rajada de 20, depois 429 com Retry-After em JSON, sem
// tocar no banco; outra chave segue livre; 2 s depois, cabe mais uma.
func TestLimiteDeUso(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	outra, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	for i := range 20 {
		if resp := a.postarTool(chave); resp.StatusCode != http.StatusOK {
			t.Fatalf("requisição %d: %d", i+1, resp.StatusCode)
		}
	}
	a.consultas.Store(0)
	resp := a.postarTool(chave)
	corpo, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") != "2" {
		t.Fatalf("21ª: %d Retry-After=%q, quero 429 com 2", resp.StatusCode, resp.Header.Get("Retry-After"))
	}
	var e struct{ Erro, Mensagem string }
	if err := json.Unmarshal(corpo, &e); err != nil || e.Erro != "LIMITE_DE_USO" || !strings.Contains(e.Mensagem, "2 s") ||
		!strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		t.Errorf("corpo do 429 = %s", corpo)
	}
	if n := a.consultas.Load(); n != 0 {
		t.Errorf("429 fez %d consultas, quero 0 (limite antes do trabalho)", n)
	}
	if resp := a.postarTool(outra); resp.StatusCode != http.StatusOK {
		t.Errorf("outra chave: %d", resp.StatusCode)
	}
	a.avancar(2 * time.Second)
	if resp := a.postarTool(chave); resp.StatusCode != http.StatusOK {
		t.Errorf("depois de 2 s: %d", resp.StatusCode)
	}
	if resp := a.postarTool(chave); resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("logo depois: %d, quero 429", resp.StatusCode)
	}
	// Chave inválida continua 401 (o limite vem depois de conferir a chave).
	quer401(t, a.postar(http.Header{"Authorization": {"Bearer checkin_lixo"}}), "CHAVE_INVALIDA")
}

// O último uso é gravado antes de a resposta sair (em paralelo com a tool,
// aguardado): quem lê a lista logo depois da resposta já o vê.
func TestUltimoUsoAntesDaResposta(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	chave, c := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	if resp := a.postarTool(chave); resp.StatusCode != http.StatusOK {
		t.Fatal(resp.StatusCode)
	}
	chaves, err := a.store.ListarChaves(a.ctx, a.ana.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range chaves {
		if k.ID == c.ID && !k.UltimoUso.Equal(inicio) {
			t.Errorf("último uso = %v, quero %v", k.UltimoUso, inicio)
		}
	}
}

func jsonInt(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// Campo repetido no objeto de argumentos é recusado (json.Unmarshal ficaria
// com o último): nada é gravado.
func TestArgumentosRepetidos(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	agua := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Água", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA", AlvoDia: "2000"})
	outra := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Chá", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "DIARIA", AlvoDia: "500"})
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	s := a.sessao(chave)
	id := jsonInt(agua.ID)
	for _, c := range []struct{ corpo, campo string }{
		{`{"atividade_id":` + id + `,"acao":"somar","valor":100,"valor":200}`, "valor"},
		{`{"atividade_id":` + id + `,"acao":"somar","valor":5.255,"valor":1}`, "valor"},
		{`{"atividade_id":` + id + `,"atividade_id":` + jsonInt(outra.ID) + `,"acao":"somar","valor":1}`, "atividade_id"},
	} {
		res, out := escrever(t, s, "registrar_checkin", json.RawMessage(c.corpo))
		if codigoErro(res, out) != "VALOR_INVALIDO" || out["erro"].(map[string]any)["mensagem"] != "Campo repetido: "+c.campo+"." {
			t.Errorf("%s: %v", c.corpo, out)
		}
	}
	res, out := escrever(t, s, "corrigir_dia", json.RawMessage(`{"atividade_id":`+id+`,"data":"2026-12-17","total":1,"total":2}`))
	if codigoErro(res, out) != "VALOR_INVALIDO" {
		t.Errorf("corrigir_dia com total repetido: %v", out)
	}
	for _, at := range []domain.Atividade{agua, outra} {
		if regs, _ := a.store.ListarCheckinsAtividade(a.ctx, a.ana.ID, at.ID); len(regs) != 0 {
			t.Errorf("%s: gravou %v", at.Nome, regs)
		}
	}
}

// atividade_id com formato errado é VALOR_INVALIDO (não "não encontrada",
// que faria a LLM achar que a atividade não existe); 2.0 vale 2 (JSON
// Schema integer); inteiro ≤ 0 ou inexistente é ATIVIDADE_NAO_ENCONTRADA.
func TestAtividadeIDMalformado(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	ler := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Ler", Tipo: "SIM_NAO", ModoMeta: "DIARIA"})
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	s := a.sessao(chave)
	id := jsonInt(ler.ID)
	for _, c := range []struct{ id, codigo string }{
		{`"` + id + `"`, "VALOR_INVALIDO"},
		{"true", "VALOR_INVALIDO"},
		{id + ".5", "VALOR_INVALIDO"},
		{id + "e0", "VALOR_INVALIDO"},
		{"0", "ATIVIDADE_NAO_ENCONTRADA"},
		{"-1", "ATIVIDADE_NAO_ENCONTRADA"},
		{"99999", "ATIVIDADE_NAO_ENCONTRADA"},
		{"99999999999999999999", "ATIVIDADE_NAO_ENCONTRADA"},
		{id + ".0", ""},
	} {
		for _, tool := range []string{"registrar_checkin", "corrigir_dia"} {
			corpo := `{"atividade_id":` + c.id + `,"acao":"definir","feito":true}`
			if tool == "corrigir_dia" {
				corpo = `{"atividade_id":` + c.id + `,"data":"2026-12-17","feito":true}`
			}
			a.avancar(2 * time.Second) // repõe a cota: casos novos não esbarram na rajada
			res, out := escrever(t, s, tool, json.RawMessage(corpo))
			if got := codigoErro(res, out); got != c.codigo {
				t.Errorf("%s atividade_id %s: %q, quero %q (%v)", tool, c.id, got, c.codigo, out)
			}
			if c.codigo == "VALOR_INVALIDO" && !strings.Contains(out["erro"].(map[string]any)["mensagem"].(string), "inteiro JSON") {
				t.Errorf("%s atividade_id %s: mensagem %v", tool, c.id, out["erro"])
			}
		}
	}
}

// fonteLenta é um banco pendurado só na gravação do último uso.
type fonteLenta struct{ *store.Store }

func (fonteLenta) MarcarUsoChave(ctx context.Context, _ int64, _ time.Time, _ time.Duration) (bool, error) {
	<-ctx.Done()
	return false, ctx.Err()
}

// A resposta espera o último uso, mas com limite próprio: um banco
// pendurado atrasa a requisição só até o limite, e a falha vai para o log
// em Warn sem derrubar a tool.
func TestUltimoUsoLento(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	relogio := func() time.Time { return *a.agora.Load() }
	tokens := auth.NovosTokens(fonteLenta{a.store}, a.acesso).ComRelogio(relogio)
	chave, _, err := tokens.Criar(a.ctx, a.ana.ID, domain.NovaChave{Nome: "Muse", Escopo: domain.EscopoEscrita, Validade: domain.Validade1Ano})
	if err != nil {
		t.Fatal(err)
	}
	var log safeBuffer
	srv := mcp.Novo(mcp.Deps{
		App: app.Novo(a.store, relogio), Tokens: tokens,
		Log: slog.New(slog.NewTextHandler(&log, nil)),
	}).ComTempoUso(100 * time.Millisecond)
	hs := httptest.NewServer(srv)
	t.Cleanup(hs.Close)

	corpo := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	req, err := http.NewRequestWithContext(a.ctx, http.MethodPost, hs.URL, strings.NewReader(corpo))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+chave)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	antes := time.Now()
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("resposta presa no último uso: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if d := time.Since(antes); d > 2*time.Second || d < 100*time.Millisecond {
		t.Errorf("resposta em %v, quero entre o limite (100 ms) e 2 s", d)
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), "registrar_checkin") {
		t.Errorf("tools/list: %d %s", resp.StatusCode, b)
	}
	if l := log.String(); !strings.Contains(l, "level=WARN") || !strings.Contains(l, "registrar último uso") {
		t.Errorf("log sem o Warn do último uso: %s", l)
	}
}

// Recibo pela serialização MCP: SEM_META (sequencia null), SEMANA_CUMPRIDA,
// somar no teto e corrigir_dia com a meta da época.
func TestReciboCasosDeMeta(t *testing.T) {
	a := novoAmbiente(t, opcoes{})
	corrida := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Corrida", Tipo: "QUANTIDADE", Unidade: "km", ModoMeta: "SEM_META"})
	yoga := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Yoga", Tipo: "SIM_NAO", ModoMeta: "SEMANAL", VezesSemana: "3"})
	a.definir(a.ana, yoga, domain.ValorFeito, domain.NovaData(2026, 12, 14), domain.NovaData(2026, 12, 15))
	balde := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Balde", Tipo: "QUANTIDADE", Unidade: "ml", ModoMeta: "SEM_META"})
	a.definir(a.ana, balde, domain.ValorMaximoDia-50, hoje)
	pulos := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Pulos", Tipo: "CONTAGEM", ModoMeta: "SEM_META"})
	a.definir(a.ana, pulos, domain.TetoDia(domain.TipoContagem)-1_00, hoje)
	copos := a.atividade(a.ana, domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "5"})
	d, erros := domain.ValidarAtividade(domain.EntradaAtividade{Nome: "Copos", Tipo: "CONTAGEM", ModoMeta: "DIARIA", AlvoDia: "8"})
	if erros != nil {
		t.Fatal(erros)
	}
	if _, err := a.store.AtualizarAtividade(a.ctx, a.ana.ID, copos.ID, d, hoje.SomarDias(-2)); err != nil { // 8 desde 16/12
		t.Fatal(err)
	}
	chave, _ := a.chave(a.ana, domain.EscopoEscrita, domain.Validade1Ano)
	s := a.sessao(chave)

	// SEM_META: sequencia presente e null.
	_, out := escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": corrida.ID, "acao": "somar", "valor": 5.2})
	if seq, ok := out["sequencia"]; !ok || seq != nil || out["progresso_texto"] != "5,2 km" || len(eventosDe(out)) != 0 {
		t.Errorf("SEM_META: %v", out)
	}

	// 3ª vez na semana (seg 14 e ter 15 já feitos): SEMANA_CUMPRIDA.
	_, out = escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": yoga.ID, "acao": "definir", "feito": true, "data": "2026-12-16"})
	if ev := eventosDe(out); !slices.Contains(ev, "SEMANA_CUMPRIDA") {
		t.Errorf("semana cumprida: eventos %v (%v)", ev, out)
	}
	if seq := out["sequencia"].(map[string]any); seq["unidade"] != "semanas" {
		t.Errorf("sequencia do X por semana = %v", seq)
	}

	// Somar no teto: fica no teto; total_anterior é o que havia.
	_, out = escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": balde.ID, "acao": "somar", "valor": 5})
	if num(out["total_anterior"]) != "999999.49" || num(out["total_novo"]) != "999999.99" {
		t.Errorf("teto da Quantidade: %v → %v", out["total_anterior"], out["total_novo"])
	}
	_, out = escrever(t, s, "registrar_checkin", map[string]any{"atividade_id": pulos.ID, "acao": "somar", "valor": 5})
	if num(out["total_anterior"]) != "999998" || num(out["total_novo"]) != "999999" {
		t.Errorf("teto da Contagem: %v → %v", out["total_anterior"], out["total_novo"])
	}

	// Meta da época: 15/12 vale a meta 5; 17/12, a 8.
	_, out = escrever(t, s, "corrigir_dia", map[string]any{"atividade_id": copos.ID, "data": "2026-12-15", "total": 6})
	if out["situacao"] != "feito" || !strings.HasPrefix(out["progresso_texto"].(string), "6 de 5 vezes") {
		t.Errorf("15/12 (meta 5): %v %v", out["situacao"], out["progresso_texto"])
	}
	_, out = escrever(t, s, "corrigir_dia", map[string]any{"atividade_id": copos.ID, "data": "2026-12-17", "total": 6})
	if out["situacao"] != "parcial" || out["progresso_texto"] != "6 de 8 vezes" {
		t.Errorf("17/12 (meta 8): %v %v", out["situacao"], out["progresso_texto"])
	}
}
