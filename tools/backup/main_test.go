package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
INSERT INTO atividades VALUES(1,1,'Ler','ler','','SIM_NAO','','','DIARIA',100,NULL,NULL,'2026-12-01',NULL,NULL,0,0);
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
	for _, quero := range []string{"faltavam no dump: 0", "2 triggers", "checkins_dia         2\n", "tokens_api           1\n"} {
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

	// Nunca sobrescreve uma cópia existente.
	if err := conferir(ctx, filepath.Join(filepath.Dir(copia), "backup.sql"), copia, &bytes.Buffer{}); !os.IsExist(err) {
		t.Errorf("cópia existente: err = %v", err)
	}
}

func TestConferir_Recusa(t *testing.T) {
	bom := dumpDeTeste(t)
	semTrigger := strings.Replace(bom, "CREATE TRIGGER apaga_tokens_ao_remover_email", "CREATE TRIGGER outro", 1)
	casos := map[string]struct{ dump, erro string }{
		"cortado":        {strings.TrimSuffix(bom, "COMMIT;\n"), "incompleto"},
		"sem o trigger":  {semTrigger, "falta trigger apaga_tokens_ao_remover_email"},
		"índice ausente": {strings.Replace(bom, "CREATE INDEX tokens_api_usuario ON tokens_api (usuario_id);", "", 1), "falta index tokens_api_usuario"},
		"linha órfã":     {strings.Replace(bom, "INSERT INTO checkins_dia VALUES(1,", "INSERT INTO checkins_dia VALUES(99,", 1), "órfãs"},
		"SQL inválido":   {strings.Replace(bom, "COMMIT;", "XPTO;\nCOMMIT;", 1), "restaurar"},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			if _, _, err := rodar(t, c.dump); err == nil || !strings.Contains(err.Error(), c.erro) {
				t.Errorf("err = %v, quero %q", err, c.erro)
			}
		})
	}
}
