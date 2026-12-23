package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"checkin/internal/store"
)

// dumpDeTeste monta um dump no formato do SQLite: schema das migrações, dados e
// só no fim índices e triggers.
func dumpDeTeste(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	banco, err := store.Abrir(ctx, store.Memoria, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = banco.Close() }()
	if _, err := store.Migrar(ctx, banco); err != nil {
		t.Fatal(err)
	}
	ler := func(q string) string {
		linhas, err := banco.QueryContext(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = linhas.Close() }()
		var b strings.Builder
		for linhas.Next() {
			var s string
			if err := linhas.Scan(&s); err != nil {
				t.Fatal(err)
			}
			b.WriteString(s + ";\n")
		}
		if err := linhas.Err(); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	return "PRAGMA foreign_keys=OFF;\nBEGIN TRANSACTION;\n" +
		ler("SELECT sql FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite%'") +
		ler("SELECT 'INSERT INTO goose_db_version VALUES(' || id || ',' || version_id || ',1,' || quote(tstamp) || ')' FROM goose_db_version") + `
INSERT INTO usuarios VALUES(1,'ana@exemplo.com','Ana; "a" d''água',0,0,NULL);
INSERT INTO emails_autorizados VALUES(1,'ana@exemplo.com','dono@exemplo.com',0);
INSERT INTO atividades VALUES(1,1,'Ler','ler','','SIM_NAO','','','DIARIA',100,NULL,NULL,'2026-12-01',NULL,NULL,0,0,'agua');
INSERT INTO checkins_dia VALUES(1,'2026-12-01',100,0);
INSERT INTO checkins_dia VALUES(1,'2026-12-02',100,0);
INSERT INTO tokens_api VALUES(1,1,'Muse','` + strings.Repeat("a", 64) + `','AAAA','LEITURA',NULL,NULL,0);
` + ler("SELECT sql FROM sqlite_master WHERE type IN ('index', 'trigger') AND sql IS NOT NULL") + "COMMIT;\n"
}

func rodar(t *testing.T, dump string) (copia, saida string, err error) {
	t.Helper()
	dir := t.TempDir()
	arq := filepath.Join(dir, "backup.sql")
	if err := os.WriteFile(arq, []byte(dump), 0o600); err != nil {
		t.Fatal(err)
	}
	copia = filepath.Join(dir, "copia.db")
	var out bytes.Buffer
	err = conferir(context.Background(), arq, copia, &out)
	return copia, out.String(), err
}

func TestConferir(t *testing.T) {
	copia, saida, err := rodar(t, dumpDeTeste(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, quero := range []string{"7 tabelas, 4 índices, 2 triggers", "checkins_dia         2\n", "tokens_api           1\n"} {
		if !strings.Contains(saida, quero) {
			t.Errorf("saída sem %q:\n%s", quero, saida)
		}
	}
	if strings.Contains(saida, "Ana") || strings.Contains(saida, "exemplo.com") {
		t.Errorf("a saída mostra dados:\n%s", saida)
	}
	if info, err := os.Stat(copia); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("permissão da cópia: %v (%v)", info.Mode(), err)
	}

	// Um arquivo só: nada depende de um -wal ao lado.
	for _, sufixo := range auxiliares {
		if _, err := os.Stat(copia + sufixo); !os.IsNotExist(err) {
			t.Errorf("sobrou %s (%v)", copia+sufixo, err)
		}
	}

	// Nunca sobrescreve uma cópia existente.
	if err := conferir(context.Background(), filepath.Join(filepath.Dir(copia), "backup.sql"), copia, &bytes.Buffer{}); !os.IsExist(err) {
		t.Errorf("cópia existente: err = %v", err)
	}

	// Os triggers funcionam na cópia, não só existem.
	ctx := context.Background()
	banco, err := store.Abrir(ctx, copia, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = banco.Close() }()
	for _, q := range []string{"UPDATE atividades SET meta_desde = '2026-12-03'", "DELETE FROM emails_autorizados"} {
		if _, err := banco.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	var metas, chaves int
	if err := banco.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM metas_anteriores), (SELECT count(*) FROM tokens_api)").Scan(&metas, &chaves); err != nil {
		t.Fatal(err)
	}
	if metas != 1 || chaves != 0 {
		t.Errorf("triggers na cópia: metas_anteriores = %d (quero 1), tokens_api = %d (quero 0)", metas, chaves)
	}
}

// semTokens tira do dump a migração inteira de tokens_api, como num backup de
// antes dela.
func semTokens(t *testing.T, dump string) string {
	t.Helper()
	antes, resto, ok1 := strings.Cut(dump, "CREATE TABLE tokens_api")
	_, depois, ok2 := strings.Cut(resto, "\n);\n")
	if !ok1 || !ok2 {
		t.Fatal("dump sem CREATE TABLE tokens_api")
	}
	dump = antes + depois
	i := strings.Index(dump, "CREATE TRIGGER apaga_tokens_ao_remover_email")
	fim := strings.Index(dump[i:], "END;\n") + len("END;\n")
	dump = dump[:i] + dump[i+fim:]
	var linhas []string
	for l := range strings.Lines(dump) {
		if !strings.Contains(l, "20261218120000") && !strings.Contains(l, "INTO tokens_api") && !strings.Contains(l, "INDEX tokens_api") {
			linhas = append(linhas, l)
		}
	}
	return strings.Join(linhas, "")
}

// Todo dump recusado sai com erro e sem deixar nada no disco, nem a cópia.
func TestConferir_Recusa(t *testing.T) {
	bom := dumpDeTeste(t)
	trocar := func(de, para string) string {
		if !strings.Contains(bom, de) {
			t.Fatalf("dump sem %q", de)
		}
		return strings.Replace(bom, de, para, 1)
	}
	casos := map[string]struct{ dump, erro string }{
		"arquivo vazio":                      {"", "incompleto"},
		"dump sem nada":                      {"BEGIN TRANSACTION;\nCOMMIT;\n", "falta table usuarios"},
		"cortado":                            {strings.TrimSuffix(bom, "COMMIT;\n"), "incompleto"},
		"COMMIT só no comentário":            {"ROLLBACK;\n-- COMMIT;", "incompleto"},
		"desfeito no fim":                    {strings.TrimSuffix(bom, "COMMIT;\n") + "ROLLBACK;\n/*\nCOMMIT;", "falta table usuarios"},
		"sem uma migração":                   {semTokens(t, bom), "falta table tokens_api"},
		"migração sem registro":              {trocar("COMMIT;", "DELETE FROM goose_db_version WHERE version_id = 20261218120000;\nCOMMIT;"), "migrações diferentes"},
		"trigger trocado":                    {trocar("CREATE TRIGGER apaga_tokens_ao_remover_email", "CREATE TRIGGER outro"), "a mais: trigger outro; falta trigger apaga_tokens_ao_remover_email"},
		"índice ausente":                     {trocar("CREATE INDEX tokens_api_usuario ON tokens_api (usuario_id);", ""), "falta index tokens_api_usuario"},
		"tabela a mais":                      {trocar("COMMIT;", "CREATE TABLE extra (x);\nCOMMIT;"), "a mais: table extra"},
		"linha órfã":                         {trocar("INSERT INTO checkins_dia VALUES(1,", "INSERT INTO checkins_dia VALUES(99,"), "órfãs"},
		"COMMIT dentro de comentário aberto": {strings.TrimSuffix(bom, "COMMIT;\n") + "/*\nCOMMIT;\n", "transação aberta"},
		"CHECK desligado":                    {trocar("BEGIN TRANSACTION;", "PRAGMA ignore_check_constraints=ON;\nBEGIN TRANSACTION;") + "UPDATE atividades SET tipo = 'XPTO';\nBEGIN;\nCOMMIT;\n", "CHECK constraint failed"},
		"SQL inválido depois do fim":         {bom + "XPTO;\nCOMMIT;\n", "restaurar"},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			copia, _, err := rodar(t, c.dump)
			if err == nil || !strings.Contains(err.Error(), c.erro) {
				t.Errorf("err = %v, quero %q", err, c.erro)
			}
			soODump(t, filepath.Dir(copia))
		})
	}
}

// Ctrl+C no meio do dump também não deixa nada no disco.
func TestConferir_Interrompido(t *testing.T) {
	dir := t.TempDir()
	arq := filepath.Join(dir, "backup.sql")
	semFim := "CREATE TABLE t (x);\nINSERT INTO t WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n) SELECT x FROM n;\nCOMMIT;\n"
	if err := os.WriteFile(arq, []byte(semFim), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, parar := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer parar()
	if err := conferir(ctx, arq, filepath.Join(dir, "copia.db"), &bytes.Buffer{}); err == nil || ctx.Err() == nil {
		t.Errorf("err = %v, ctx = %v", err, ctx.Err())
	}
	soODump(t, dir)
}

func soODump(t *testing.T, dir string) {
	t.Helper()
	itens, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range itens {
		if i.Name() != "backup.sql" {
			t.Errorf("sobrou %s", i.Name())
		}
	}
}

func TestConferir_NaoEscreveFora(t *testing.T) {
	bom := dumpDeTeste(t)
	for nome, comando := range map[string]string{
		"ATTACH":      "ATTACH '%s' AS fora; CREATE TABLE fora.t (x);",
		"VACUUM INTO": "VACUUM INTO '%s';",
	} {
		t.Run(nome, func(t *testing.T) {
			fora := filepath.Join(t.TempDir(), "fora.db")
			copia, _, err := rodar(t, bom+strings.Replace(comando, "%s", fora, 1)+"\nBEGIN;\nCOMMIT;\n")
			if err == nil || !strings.Contains(err.Error(), "too many attached databases") {
				t.Errorf("err = %v", err)
			}
			if _, err := os.Stat(fora); !os.IsNotExist(err) {
				t.Errorf("o dump criou %s (%v)", fora, err)
			}
			soODump(t, filepath.Dir(copia))
		})
	}
}

func TestConferir_Destino(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("backup.sql", []byte(dumpDeTeste(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, destino := range []string{"", ":memory:", "file:x.db", "libsql://x.turso.io", "http://127.0.0.1:1", "x.db?mode=ro", "x#1.db"} {
		if err := conferir(context.Background(), "backup.sql", destino, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "destino") {
			t.Errorf("destino %q: err = %v", destino, err)
		}
	}
	soODump(t, dir)

	// O que já existia fica intacto, também quando é só um auxiliar.
	for _, nome := range []string{"a.db", "b.db-wal"} {
		if err := os.WriteFile(nome, []byte("meu"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := conferir(context.Background(), "backup.sql", strings.TrimSuffix(nome, "-wal"), &bytes.Buffer{}); err == nil {
			t.Errorf("%s: aceitou o destino", nome)
		}
		if b, err := os.ReadFile(nome); err != nil || string(b) != "meu" {
			t.Errorf("%s mudou: %q (%v)", nome, b, err)
		}
	}
	if _, err := os.Stat("b.db"); !os.IsNotExist(err) {
		t.Errorf("criou b.db (%v)", err)
	}
}
