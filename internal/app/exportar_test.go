package app_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"checkin/internal/app"
	"checkin/internal/domain"
	"checkin/internal/store"
)

// agoraExportacao: 21h30 de 22/12/2026 em São Paulo, já dia 23 em UTC.
var agoraExportacao = time.Date(2026, 12, 23, 0, 30, 0, 987_000_000, time.UTC)

func bancoExportacao(t *testing.T) (*sql.DB, *app.Servico) {
	t.Helper()
	sqlDB, err := store.Abrir(t.Context(), store.Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if _, err := store.Migrar(t.Context(), sqlDB); err != nil {
		t.Fatal(err)
	}
	return sqlDB, app.Novo(store.Novo(sqlDB), func() time.Time { return agoraExportacao })
}

func executar(t *testing.T, sqlDB *sql.DB, cmds ...string) {
	t.Helper()
	for _, c := range cmds {
		if _, err := sqlDB.ExecContext(t.Context(), c); err != nil {
			t.Fatalf("%v\n%s", err, c)
		}
	}
}

func exportar(t *testing.T, svc *app.Servico, usuarioID int64) string {
	t.Helper()
	var b bytes.Buffer
	em, err := svc.ExportarDados(t.Context(), usuarioID, &b)
	if err != nil {
		t.Fatal(err)
	}
	if !em.Equal(agoraExportacao) {
		t.Errorf("exportado em %v, quero %v", em, agoraExportacao)
	}
	if !json.Valid(b.Bytes()) {
		t.Fatalf("JSON inválido:\n%s", b.String())
	}
	return b.String()
}

// ms de 2026-12-19T19:40:11-03:00 e 2026-06-01T08:00:00-03:00.
const (
	msRegistro = 1797720011000
	msCriada   = 1780311600000
)

// semearCompleto grava a Ana com os 3 tipos, os 4 modos, uma arquivada, metas
// antigas fora de ordem (e com o alvo de outro tipo), valor 0, nulos, cor
// desconhecida e textos difíceis; e a Bia, com um dado que nunca pode vazar.
func semearCompleto(t *testing.T, sqlDB *sql.DB) {
	t.Helper()
	executar(t, sqlDB,
		fmt.Sprintf(`INSERT INTO usuarios (id, email, nome, criado_em, atualizado_em, ultimo_login_em) VALUES
			(1, 'ana@example.com', 'Ana "Aninha" Souza 🏃', %[1]d, %[2]d, %[2]d), (2, 'bia@example.com', 'Bia', %[1]d, %[1]d, NULL)`, msCriada, msRegistro),
		fmt.Sprintf(`INSERT INTO atividades (id, usuario_id, nome, nome_chave, descricao, tipo, unidade, valores_rapidos,
				modo_meta, alvo_dia, vezes_semana, dias_semana, meta_desde, sequencia_desde, arquivada_em, criado_em, atualizado_em, cor) VALUES
			(12, 1, 'Corrida', 'corrida', 'linha 1
linha "2" <b>&</b> \', 'QUANTIDADE', 'km', '250,500', 'DIAS_FIXOS', 520, NULL, 21, '2026-06-01', '2026-06-01', NULL, %[1]d, %[2]d, 'agua'),
			(13, 1, 'Academia', 'academia', '', 'SIM_NAO', '', '', 'SEMANAL', 100, 3, NULL, '2026-06-01', NULL, NULL, %[1]d, %[1]d, 'inexistente'),
			(14, 1, 'Água', 'agua', '', 'CONTAGEM', '', '', 'DIARIA', 800, NULL, NULL, '2026-06-01', NULL, NULL, %[1]d, %[1]d, 'terracota'),
			(15, 1, 'Ler', 'ler', '', 'CONTAGEM', 'páginas', '1000', 'SEM_META', NULL, NULL, NULL, '2026-06-01', NULL, %[2]d, %[1]d, %[2]d, 'ocre'),
			(20, 2, 'Segredo da Bia', 'segredo da bia', '', 'SIM_NAO', '', '', 'DIARIA', 100, NULL, NULL, '2026-06-01', NULL, NULL, %[1]d, %[1]d, 'ocre')`, msCriada, msRegistro),
		`INSERT INTO metas_anteriores (atividade_id, desde, ate, modo_meta, alvo_dia, vezes_semana, dias_semana) VALUES
			(13, '2026-03-01', '2026-06-01', 'SEM_META', NULL, NULL, NULL),
			(13, '2026-01-10', '2026-03-01', 'DIAS_FIXOS', 250, NULL, 96),
			(20, '2020-02-02', '2020-02-03', 'DIARIA', 100, NULL, NULL)`,
		fmt.Sprintf(`INSERT INTO checkins_dia (atividade_id, data, valor, atualizado_em) VALUES
			(12, '2026-12-19', 520, %[1]d), (12, '2026-12-17', 0, %[1]d), (12, '2026-12-18', 1005, %[1]d),
			(13, '2026-12-18', 0, %[1]d), (13, '2026-12-17', 100, %[1]d), (15, '2026-12-01', 1200, %[1]d),
			(20, '2020-02-02', 100, %[1]d)`, msRegistro),
		fmt.Sprintf(`INSERT INTO tokens_api (id, usuario_id, nome, hash, sufixo, escopo, expira_em, ultimo_uso_em, criado_em) VALUES
			(1, 1, 'Vencida', '%[3]s', 'SUFA', 'ESCRITA', %[1]d + 1000, %[1]d, %[1]d),
			(2, 1, 'Muse', '%[4]s', 'SUFB', 'LEITURA', NULL, NULL, %[2]d),
			(3, 1, 'Mesma hora', '%[5]s', 'SUFC', 'LEITURA', NULL, NULL, %[2]d),
			(4, 2, 'Chave da Bia', '%[6]s', 'SUFD', 'LEITURA', NULL, NULL, %[2]d)`,
			msCriada, msRegistro, hash('a'), hash('b'), hash('c'), hash('d')),
		`INSERT INTO emails_autorizados (email, adicionado_por, criado_em) VALUES ('convidado@example.com', 'dono@example.com', 0)`,
	)
}

func hash(r rune) string { return strings.Repeat(string(r), 64) }

const arquivoCompleto = `{
  "formato": "checkin-dados",
  "versao_formato": 1,
  "exportado_em": "2026-12-22T21:30:00-03:00",
  "fuso": "America/Sao_Paulo",
  "conta": {
    "nome": "Ana \"Aninha\" Souza 🏃",
    "email": "ana@example.com",
    "criada_em": "2026-06-01T08:00:00-03:00",
    "atualizada_em": "2026-12-19T19:40:11-03:00",
    "ultimo_login_em": "2026-12-19T19:40:11-03:00"
  },
  "atividades": [
    {
      "id": 13,
      "nome": "Academia",
      "descricao": "",
      "tipo": "SIM_NAO",
      "unidade": null,
      "valores_rapidos": [],
      "cor": "terracota",
      "meta": {"modo": "SEMANAL", "alvo_dia": 1, "vezes_semana": 3},
      "meta_desde": "2026-06-01",
      "sequencia_desde": null,
      "arquivada_em": null,
      "criada_em": "2026-06-01T08:00:00-03:00",
      "atualizada_em": "2026-06-01T08:00:00-03:00",
      "metas_anteriores": [
        {"desde": "2026-01-10", "ate": "2026-02-28", "meta": {"modo": "DIAS_FIXOS", "alvo_dia": 2.5, "dias_semana": ["sab", "dom"]}},
        {"desde": "2026-03-01", "ate": "2026-05-31", "meta": {"modo": "SEM_META"}}
      ],
      "checkins": [
        {"data": "2026-12-17", "valor": true, "atualizado_em": "2026-12-19T19:40:11-03:00"},
        {"data": "2026-12-18", "valor": false, "atualizado_em": "2026-12-19T19:40:11-03:00"}
      ]
    },
    {
      "id": 14,
      "nome": "Água",
      "descricao": "",
      "tipo": "CONTAGEM",
      "unidade": "vezes",
      "valores_rapidos": [],
      "cor": "terracota",
      "meta": {"modo": "DIARIA", "alvo_dia": 8},
      "meta_desde": "2026-06-01",
      "sequencia_desde": null,
      "arquivada_em": null,
      "criada_em": "2026-06-01T08:00:00-03:00",
      "atualizada_em": "2026-06-01T08:00:00-03:00",
      "metas_anteriores": [],
      "checkins": []
    },
    {
      "id": 12,
      "nome": "Corrida",
      "descricao": "linha 1\nlinha \"2\" <b>&</b> \\",
      "tipo": "QUANTIDADE",
      "unidade": "km",
      "valores_rapidos": [2.5, 5],
      "cor": "agua",
      "meta": {"modo": "DIAS_FIXOS", "alvo_dia": 5.2, "dias_semana": ["seg", "qua", "sex"]},
      "meta_desde": "2026-06-01",
      "sequencia_desde": "2026-06-01",
      "arquivada_em": null,
      "criada_em": "2026-06-01T08:00:00-03:00",
      "atualizada_em": "2026-12-19T19:40:11-03:00",
      "metas_anteriores": [],
      "checkins": [
        {"data": "2026-12-17", "valor": 0, "atualizado_em": "2026-12-19T19:40:11-03:00"},
        {"data": "2026-12-18", "valor": 10.05, "atualizado_em": "2026-12-19T19:40:11-03:00"},
        {"data": "2026-12-19", "valor": 5.2, "atualizado_em": "2026-12-19T19:40:11-03:00"}
      ]
    },
    {
      "id": 15,
      "nome": "Ler",
      "descricao": "",
      "tipo": "CONTAGEM",
      "unidade": "páginas",
      "valores_rapidos": [10],
      "cor": "ocre",
      "meta": {"modo": "SEM_META"},
      "meta_desde": "2026-06-01",
      "sequencia_desde": null,
      "arquivada_em": "2026-12-19T19:40:11-03:00",
      "criada_em": "2026-06-01T08:00:00-03:00",
      "atualizada_em": "2026-12-19T19:40:11-03:00",
      "metas_anteriores": [],
      "checkins": [
        {"data": "2026-12-01", "valor": 12, "atualizado_em": "2026-12-19T19:40:11-03:00"}
      ]
    }
  ],
  "chaves_assistentes": [
    {"nome": "Mesma hora", "permissao": "LEITURA", "criada_em": "2026-12-19T19:40:11-03:00", "expira_em": null, "ultimo_uso_em": null},
    {"nome": "Muse", "permissao": "LEITURA", "criada_em": "2026-12-19T19:40:11-03:00", "expira_em": null, "ultimo_uso_em": null},
    {"nome": "Vencida", "permissao": "ESCRITA", "criada_em": "2026-06-01T08:00:00-03:00", "expira_em": "2026-06-01T08:00:01-03:00", "ultimo_uso_em": "2026-06-01T08:00:00-03:00"}
  ]
}
`

func TestExportarDados_Completo(t *testing.T) {
	sqlDB, svc := bancoExportacao(t)
	semearCompleto(t, sqlDB)
	got := exportar(t, svc, 1)
	if got == arquivoCompleto {
		return
	}
	g, q := strings.Split(got, "\n"), strings.Split(arquivoCompleto, "\n")
	for i := range min(len(g), len(q)) {
		if g[i] != q[i] {
			t.Fatalf("linha %d:\n%s\nquero:\n%s", i+1, g[i], q[i])
		}
	}
	t.Fatalf("%d linhas, quero %d", len(g), len(q))
}

func TestExportarDados_Vazio(t *testing.T) {
	sqlDB, svc := bancoExportacao(t)
	executar(t, sqlDB, `INSERT INTO usuarios (id, email, nome, criado_em, atualizado_em) VALUES (1, 'ana@example.com', 'Ana', 0, 0)`)
	got := exportar(t, svc, 1)
	for _, s := range []string{`"ultimo_login_em": null`, `"atividades": []`, `"chaves_assistentes": []`} {
		if !strings.Contains(got, s) {
			t.Errorf("sem %q:\n%s", s, got)
		}
	}
}

// Conta que não existe é erro, nunca um arquivo com a conta vazia.
func TestExportarDados_ContaInexistente(t *testing.T) {
	_, svc := bancoExportacao(t)
	var b bytes.Buffer
	_, err := svc.ExportarDados(t.Context(), 99, &b)
	if !errors.Is(err, domain.ErrNaoEncontrado) || b.Len() != 0 {
		t.Errorf("err = %v, %d bytes", err, b.Len())
	}
}

func TestExportarDados_Cancelado(t *testing.T) {
	sqlDB, svc := bancoExportacao(t)
	semearCompleto(t, sqlDB)
	ctx, cancelar := context.WithCancel(t.Context())
	cancelar()
	if _, err := svc.ExportarDados(ctx, 1, io.Discard); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

type escritaRuim struct{}

var errEscrita = errors.New("sem espaço")

func (escritaRuim) Write([]byte) (int, error) { return 0, errEscrita }

func TestExportarDados_ErroDeEscrita(t *testing.T) {
	sqlDB, svc := bancoExportacao(t)
	semearCompleto(t, sqlDB)
	if _, err := svc.ExportarDados(t.Context(), 1, escritaRuim{}); !errors.Is(err, errEscrita) {
		t.Errorf("err = %v", err)
	}
}

// inventario é a decisão sobre CADA coluna do banco: "exportada: <caminho no
// arquivo>" ou "fora: <motivo>". Tabela ou coluna nova sem decisão aqui faz
// TestInventarioDoSchema falhar: quem cria a coluna decide se ela vai para
// Baixar meus dados (docs/ARQUITETURA.md › Baixar meus dados).
var inventario = map[string]map[string]string{
	"usuarios": {
		"id":              "fora: identificador interno, sem uso para a pessoa",
		"email":           "exportada: conta.email",
		"nome":            "exportada: conta.nome",
		"criado_em":       "exportada: conta.criada_em",
		"atualizado_em":   "exportada: conta.atualizada_em",
		"ultimo_login_em": "exportada: conta.ultimo_login_em",
	},
	"atividades": {
		"id":              "exportada: atividades.id",
		"usuario_id":      "fora: ligação interna; o arquivo é de uma pessoa só",
		"nome":            "exportada: atividades.nome",
		"nome_chave":      "fora: derivada do nome",
		"descricao":       "exportada: atividades.descricao",
		"tipo":            "exportada: atividades.tipo",
		"unidade":         "exportada: atividades.unidade",
		"valores_rapidos": "exportada: atividades.valores_rapidos",
		"modo_meta":       "exportada: atividades.meta.modo",
		"alvo_dia":        "exportada: atividades.meta.alvo_dia",
		"vezes_semana":    "exportada: atividades.meta.vezes_semana",
		"dias_semana":     "exportada: atividades.meta.dias_semana",
		"meta_desde":      "exportada: atividades.meta_desde",
		"sequencia_desde": "exportada: atividades.sequencia_desde",
		"arquivada_em":    "exportada: atividades.arquivada_em",
		"criado_em":       "exportada: atividades.criada_em",
		"atualizado_em":   "exportada: atividades.atualizada_em",
		"cor":             "exportada: atividades.cor",
	},
	"metas_anteriores": {
		"id":           "fora: identificador interno; só desempata a ordem",
		"atividade_id": "fora: a meta já vem dentro da atividade",
		"desde":        "exportada: atividades.metas_anteriores.desde",
		"ate":          "exportada: atividades.metas_anteriores.ate",
		"modo_meta":    "exportada: atividades.metas_anteriores.meta.modo",
		"alvo_dia":     "exportada: atividades.metas_anteriores.meta.alvo_dia",
		"vezes_semana": "exportada: atividades.metas_anteriores.meta.vezes_semana",
		"dias_semana":  "exportada: atividades.metas_anteriores.meta.dias_semana",
	},
	"checkins_dia": {
		"atividade_id":  "fora: o check-in já vem dentro da atividade",
		"data":          "exportada: atividades.checkins.data",
		"valor":         "exportada: atividades.checkins.valor",
		"atualizado_em": "exportada: atividades.checkins.atualizado_em",
	},
	"tokens_api": {
		"id":            "fora: identificador interno",
		"usuario_id":    "fora: ligação interna; o arquivo é de uma pessoa só",
		"nome":          "exportada: chaves_assistentes.nome",
		"hash":          "fora: segredo; identifica a chave",
		"sufixo":        "fora: pedaço da chave",
		"escopo":        "exportada: chaves_assistentes.permissao",
		"expira_em":     "exportada: chaves_assistentes.expira_em",
		"ultimo_uso_em": "exportada: chaves_assistentes.ultimo_uso_em",
		"criado_em":     "exportada: chaves_assistentes.criada_em",
	},
	"emails_autorizados": {
		"id":             "fora: lista de acesso do app, não é da pessoa",
		"email":          "fora: lista de acesso do app, com e-mails de outras pessoas",
		"adicionado_por": "fora: e-mail de um administrador",
		"criado_em":      "fora: lista de acesso do app, não é da pessoa",
	},
	"goose_db_version": {
		"id":         "fora: controle de migrações",
		"version_id": "fora: controle de migrações",
		"is_applied": "fora: controle de migrações",
		"tstamp":     "fora: controle de migrações",
	},
	"sqlite_sequence": {
		"name": "fora: controle do SQLite (AUTOINCREMENT)",
		"seq":  "fora: controle do SQLite (AUTOINCREMENT)",
	},
}

// conferirInventario compara as tabelas e colunas do banco com as decisões e
// devolve o que falta, o que sobra e o que não tem destino nem motivo.
func conferirInventario(t *testing.T, sqlDB *sql.DB, decisoes map[string]map[string]string) []string {
	t.Helper()
	linhas, err := sqlDB.QueryContext(t.Context(), `SELECT m.name, c.name FROM sqlite_master AS m
		JOIN pragma_table_xinfo(m.name) AS c WHERE m.type IN ('table', 'view')`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = linhas.Close() }()
	var problemas []string
	existe := map[string]bool{}
	for linhas.Next() {
		var tabela, coluna string
		if err := linhas.Scan(&tabela, &coluna); err != nil {
			t.Fatal(err)
		}
		existe[tabela+"."+coluna] = true
		if decisoes[tabela][coluna] == "" {
			problemas = append(problemas, tabela+"."+coluna+": sem decisão")
		}
	}
	if err := linhas.Err(); err != nil {
		t.Fatal(err)
	}
	for tabela, colunas := range decisoes {
		for coluna, d := range colunas {
			if !existe[tabela+"."+coluna] {
				problemas = append(problemas, tabela+"."+coluna+": não existe mais no banco")
			}
			tipo, resto, _ := strings.Cut(d, ": ")
			if (tipo != "exportada" && tipo != "fora") || resto == "" {
				problemas = append(problemas, tabela+"."+coluna+": decisão sem destino ou motivo")
			}
		}
	}
	slices.Sort(problemas)
	return problemas
}

func TestInventarioDoSchema(t *testing.T) {
	sqlDB, svc := bancoExportacao(t)
	for _, p := range conferirInventario(t, sqlDB, inventario) {
		t.Errorf("%s: decida em `inventario` se vai para Baixar meus dados", p)
	}

	// O que se diz exportado está mesmo no arquivo, e nada além disso (fora o
	// envelope).
	semearCompleto(t, sqlDB)
	executar(t, sqlDB, `INSERT INTO metas_anteriores (atividade_id, desde, ate, modo_meta, alvo_dia, vezes_semana)
		VALUES (14, '2026-01-01', '2026-02-01', 'SEMANAL', 100, 2)`)
	var arquivo any
	if err := json.Unmarshal([]byte(exportar(t, svc, 1)), &arquivo); err != nil {
		t.Fatal(err)
	}
	caminhos := map[string]bool{}
	juntarCaminhos(arquivo, "", caminhos)
	for _, c := range []string{"formato", "versao_formato", "exportado_em", "fuso"} {
		delete(caminhos, c)
	}
	for tabela, colunas := range inventario {
		for coluna, d := range colunas {
			if c, ok := strings.CutPrefix(d, "exportada: "); ok {
				if !caminhos[c] {
					t.Errorf("%s.%s: %q não está no arquivo", tabela, coluna, c)
				}
				delete(caminhos, c)
			}
		}
	}
	for c := range caminhos {
		t.Errorf("%q está no arquivo sem coluna no inventário", c)
	}
}

// juntarCaminhos reúne os caminhos das folhas; listas não contam no caminho.
func juntarCaminhos(v any, prefixo string, out map[string]bool) {
	switch v := v.(type) {
	case map[string]any:
		for k, f := range v {
			juntarCaminhos(f, strings.TrimPrefix(prefixo+"."+k, "."), out)
		}
	case []any:
		folha := true
		for _, f := range v {
			if _, ok := f.(map[string]any); ok {
				folha = false
				juntarCaminhos(f, prefixo, out)
			}
		}
		if folha && len(v) > 0 {
			out[prefixo] = true
		}
	default:
		out[prefixo] = true
	}
}

// O inventário só protege se falhar mesmo quando o schema muda.
func TestInventarioDoSchema_FalhaComMudanca(t *testing.T) {
	casos := []struct{ nome, sql, quero string }{
		{"coluna nova", `ALTER TABLE atividades ADD COLUMN lembrete TEXT`, "atividades.lembrete: sem decisão"},
		{"tabela nova", `CREATE TABLE notas (texto TEXT)`, "notas.texto: sem decisão"},
		{"coluna que saiu", `ALTER TABLE atividades DROP COLUMN cor`, "atividades.cor: não existe mais no banco"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			sqlDB, _ := bancoExportacao(t)
			executar(t, sqlDB, c.sql)
			if got := conferirInventario(t, sqlDB, inventario); !slices.Equal(got, []string{c.quero}) {
				t.Errorf("problemas = %q, quero só %q", got, c.quero)
			}
		})
	}
	t.Run("sem motivo", func(t *testing.T) {
		sqlDB, _ := bancoExportacao(t)
		executar(t, sqlDB, `CREATE TABLE notas (texto TEXT)`)
		com := map[string]map[string]string{"notas": {"texto": "fora"}}
		for k, v := range inventario {
			com[k] = v
		}
		if got := conferirInventario(t, sqlDB, com); !slices.Equal(got, []string{"notas.texto: decisão sem destino ou motivo"}) {
			t.Errorf("problemas = %q", got)
		}
	})
}
