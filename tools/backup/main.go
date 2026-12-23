// Comando backup: restaura um dump SQL do banco (Turso ou SQLite) num arquivo
// SQLite novo e confere a cópia: integridade, chaves estrangeiras, migrações,
// tabelas, índices e triggers. Mostra só contagens, nunca o conteúdo das linhas.
// Passo a passo em docs/ARQUITETURA.md › Backup e restauração.
//
//	go run ./tools/backup backup.sql copia.db
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"checkin/internal/store"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "uso: backup <dump.sql> <copia.db>")
		os.Exit(2)
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancelar()
	if err := conferir(ctx, os.Args[1], os.Args[2], os.Stdout); err != nil {
		cancelar()
		fmt.Fprintln(os.Stderr, "backup:", err)
		os.Exit(1)
	}
}

// conferir restaura dump em copia (que não pode existir) e devolve erro se algo
// não bater. A cópia fica no disco, para subir o app sobre ela.
func conferir(ctx context.Context, dump, copia string, out io.Writer) error {
	script, err := os.ReadFile(dump) //nolint:gosec // caminho dado por quem roda o comando
	if err != nil {
		return err
	}
	// Um dump cortado no meio não chega ao COMMIT; o do sqlite3 com erro acaba em ROLLBACK.
	if !strings.HasSuffix(strings.TrimSpace(string(script)), "COMMIT;") {
		return errors.New("dump incompleto: não termina em COMMIT")
	}

	// Criado antes, com 0600: a cópia tem dados pessoais.
	f, err := os.OpenFile(copia, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // idem
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	banco, err := store.Abrir(ctx, copia, "")
	if err != nil {
		return err
	}
	defer func() { _ = banco.Close() }()
	banco.SetMaxOpenConns(1) // o dump muda PRAGMA e abre transação: tudo na mesma conexão

	if _, err := banco.ExecContext(ctx, string(script)); err != nil { //nolint:gosec // executar o dump é o propósito do comando
		return fmt.Errorf("restaurar: %w", err)
	}

	var integridade string
	if err := banco.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&integridade); err != nil {
		return err
	}
	if integridade != "ok" {
		return fmt.Errorf("integrity_check: %s", integridade)
	}
	var orfas int
	if err := banco.QueryRowContext(ctx, "SELECT count(*) FROM pragma_foreign_key_check").Scan(&orfas); err != nil {
		return err
	}
	if orfas > 0 {
		return fmt.Errorf("foreign_key_check: %d linhas órfãs", orfas)
	}
	fmt.Fprintln(out, "integridade e chaves estrangeiras: ok")

	aplicadas, err := store.Migrar(ctx, banco)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "migrações que faltavam no dump: %d\n", len(aplicadas))

	if err := conferirSchema(ctx, banco, out); err != nil {
		return err
	}
	return contar(ctx, banco, out)
}

// conferirSchema compara a cópia com um banco novo, criado pelas migrações.
func conferirSchema(ctx context.Context, banco *sql.DB, out io.Writer) error {
	novo, err := store.Abrir(ctx, store.Memoria, "")
	if err != nil {
		return err
	}
	defer func() { _ = novo.Close() }()
	if _, err := store.Migrar(ctx, novo); err != nil {
		return err
	}
	quero, err := objetos(ctx, novo)
	if err != nil {
		return err
	}
	tenho, err := objetos(ctx, banco)
	if err != nil {
		return err
	}
	var falhas []string
	porTipo := map[string]int{}
	for nome, ddl := range quero {
		achado, existe := tenho[nome]
		switch {
		case !existe:
			falhas = append(falhas, "falta "+nome)
		case achado != ddl:
			falhas = append(falhas, "diferente: "+nome)
		}
		tipo, _, _ := strings.Cut(nome, " ")
		porTipo[tipo]++
	}
	if len(falhas) > 0 {
		slices.Sort(falhas)
		return fmt.Errorf("schema: %s", strings.Join(falhas, "; "))
	}
	fmt.Fprintf(out, "schema igual ao das migrações: %d tabelas, %d índices, %d triggers\n",
		porTipo["table"], porTipo["index"], porTipo["trigger"])
	return nil
}

// objetos devolve "tipo nome" → DDL sem diferenças de espaço. Ficam de fora os
// internos do SQLite, inclusive os índices automáticos de UNIQUE e PRIMARY KEY.
func objetos(ctx context.Context, banco *sql.DB) (map[string]string, error) {
	linhas, err := banco.QueryContext(ctx,
		`SELECT type || ' ' || name, sql FROM sqlite_master WHERE sql IS NOT NULL AND name NOT LIKE 'sqlite\_%' ESCAPE '\'`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = linhas.Close() }()
	res := map[string]string{}
	for linhas.Next() {
		var nome, ddl string
		if err := linhas.Scan(&nome, &ddl); err != nil {
			return nil, err
		}
		res[nome] = strings.Join(strings.Fields(ddl), " ")
	}
	return res, linhas.Err()
}

func contar(ctx context.Context, banco *sql.DB, out io.Writer) error {
	todos, err := objetos(ctx, banco)
	if err != nil {
		return err
	}
	var tabelas []string
	for nome := range todos {
		if t, ok := strings.CutPrefix(nome, "table "); ok {
			tabelas = append(tabelas, t)
		}
	}
	slices.Sort(tabelas)
	fmt.Fprintln(out, "linhas por tabela (compare com a origem):")
	for _, t := range tabelas {
		var n int
		q := `SELECT count(*) FROM "` + strings.ReplaceAll(t, `"`, `""`) + `"`
		if err := banco.QueryRowContext(ctx, q).Scan(&n); err != nil {
			return err
		}
		fmt.Fprintf(out, "  %-20s %d\n", t, n)
	}
	return nil
}
