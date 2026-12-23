// Comando backup: restaura um dump SQL do banco (Turso ou SQLite) num arquivo
// SQLite novo e confere a cópia: integridade, chaves estrangeiras, tabelas,
// índices, triggers e migrações, que têm de ser os desta versão do código.
// Mostra só contagens, nunca o conteúdo das linhas.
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
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"checkin/internal/store"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "uso: backup <dump.sql> <copia.db>")
		os.Exit(2)
	}
	// Ctrl+C também passa pela limpeza da cópia.
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := conferir(ctx, os.Args[1], os.Args[2], os.Stdout)
	parar()
	if err != nil {
		fmt.Fprintln(os.Stderr, "backup:", err)
		os.Exit(1)
	}
}

// conferir restaura dump em copia e devolve erro se algo não bater. A cópia só
// fica no disco se tudo passar.
func conferir(ctx context.Context, dump, copia string, out io.Writer) (err error) {
	script, err := os.ReadFile(dump) //nolint:gosec // caminho dado por quem roda o comando
	if err != nil {
		return err
	}
	if !terminaEmCommit(string(script)) {
		return errors.New("dump incompleto: não termina em COMMIT")
	}
	if copia, err = destinoLocal(copia); err != nil {
		return err
	}

	// Criado antes, com 0600: a cópia tem dados pessoais.
	f, err := os.OpenFile(copia, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // idem
	if err != nil {
		return err
	}
	defer func() { // roda depois de fechar o banco
		if err != nil {
			for _, sufixo := range append([]string{""}, auxiliares...) {
				if e := os.Remove(copia + sufixo); e != nil && !errors.Is(e, os.ErrNotExist) { //nolint:gosec // só o que esta execução criou
					err = errors.Join(err, e)
				}
			}
		}
	}()
	if err := f.Close(); err != nil {
		return err
	}

	if err := restaurar(ctx, string(script), copia); err != nil {
		return err
	}

	// Outro banco, não outra conexão do mesmo pool: a conferência não herda os
	// PRAGMAs do dump e só vê o que ficou gravado no arquivo.
	banco, err := sql.Open("sqlite", copia)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, banco.Close()) }()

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

	if err := conferirSchema(ctx, banco, out); err != nil {
		return err
	}
	return contar(ctx, banco, out)
}

// restaurar executa o dump em copia e fecha o banco. Sem erro, tudo está gravado
// só no arquivo da cópia, sem transação aberta nem auxiliares ao lado.
func restaurar(ctx context.Context, script, copia string) (err error) {
	banco, err := sql.Open("sqlite", copia)
	if err != nil {
		return err
	}
	defer func() {
		if err = errors.Join(err, banco.Close()); err == nil {
			err = semAuxiliares(copia)
		}
	}()
	// Uma conexão só: o limite abaixo e os PRAGMAs do dump valem por conexão.
	con, err := banco.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, con.Close()) }()
	if _, err := con.ExecContext(ctx, "PRAGMA journal_mode = WAL"); err != nil {
		return err
	}
	// Sem ATTACH (nem VACUUM INTO, que o usa), o dump só escreve na cópia.
	if _, err := sqlite.Limit(con, sqlite3.SQLITE_LIMIT_ATTACHED, 0); err != nil {
		return err
	}
	if _, err := con.ExecContext(ctx, script); err != nil {
		return fmt.Errorf("restaurar: %w", err)
	}
	// O COMMIT do fim pode não ter rodado (dentro de um /* sem fechamento, por
	// exemplo). O SQLite recusa BEGIN se já houver transação aberta.
	if _, err := con.ExecContext(ctx, "BEGIN; COMMIT"); err != nil {
		return fmt.Errorf("conferir se o dump deixou transação aberta: %w", err)
	}
	return nil
}

// terminaEmCommit: um dump cortado no meio não chega ao COMMIT, e o do sqlite3
// com erro acaba em ROLLBACK. Linhas vazias e de comentário no fim não contam.
func terminaEmCommit(script string) bool {
	for _, l := range slices.Backward(strings.Split(script, "\n")) {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "--") {
			return l == "COMMIT;"
		}
	}
	return false
}

// auxiliares são os sufixos dos arquivos que o SQLite cria ao lado do banco.
var auxiliares = []string{"-wal", "-shm", "-journal"}

// destinoLocal devolve o caminho absoluto da cópia. Recusa o que o driver não
// leria como um caminho simples e sobras de outro banco com o mesmo nome.
func destinoLocal(copia string) (string, error) {
	if copia == "" || strings.HasPrefix(copia, ":") || strings.HasPrefix(copia, "file:") ||
		strings.Contains(copia, "://") || strings.ContainsAny(copia, "?#") {
		return "", fmt.Errorf("destino %q: use o caminho de um arquivo local, sem ? nem #", copia)
	}
	abs, err := filepath.Abs(copia)
	if err != nil {
		return "", err
	}
	if strings.ContainsAny(abs, "?#") {
		return "", fmt.Errorf("destino %q: use uma pasta sem ? nem # no caminho", abs)
	}
	if err := semAuxiliares(abs); err != nil {
		return "", err
	}
	return abs, nil
}

// semAuxiliares falha se houver um -wal, -shm ou -journal ao lado de copia.
func semAuxiliares(copia string) error {
	for _, sufixo := range auxiliares {
		if _, err := os.Lstat(copia + sufixo); !errors.Is(err, os.ErrNotExist) { //nolint:gosec // caminho dado por quem roda o comando
			return fmt.Errorf("existe %s ao lado da cópia", copia+sufixo)
		}
	}
	return nil
}

// conferirSchema exige na cópia os mesmos objetos e migrações de um banco novo,
// criado por esta versão. A cópia não é migrada: isso esconderia o que falta.
func conferirSchema(ctx context.Context, copia *sql.DB, out io.Writer) error {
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
	tenho, err := objetos(ctx, copia)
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
	for nome := range tenho {
		if _, existe := quero[nome]; !existe {
			falhas = append(falhas, "a mais: "+nome)
		}
	}
	if len(falhas) > 0 {
		slices.Sort(falhas)
		return fmt.Errorf("schema diferente do desta versão: %s", strings.Join(falhas, "; "))
	}

	const versoes = "SELECT coalesce(group_concat(v), '') FROM (SELECT version_id AS v FROM goose_db_version WHERE is_applied ORDER BY version_id)"
	var migQuero, migTenho string
	if err := novo.QueryRowContext(ctx, versoes).Scan(&migQuero); err != nil {
		return err
	}
	if err := copia.QueryRowContext(ctx, versoes).Scan(&migTenho); err != nil {
		return err
	}
	if migQuero != migTenho {
		return fmt.Errorf("migrações diferentes das desta versão: %s; esperava %s", migTenho, migQuero)
	}
	fmt.Fprintf(out, "schema e migrações iguais aos desta versão: %d tabelas, %d índices, %d triggers\n",
		porTipo["table"], porTipo["index"], porTipo["trigger"])
	return nil
}

// objetos devolve "tipo nome" → DDL sem diferenças de espaço. Ficam de fora os
// internos do SQLite (sqlite_*), inclusive os índices automáticos de UNIQUE e
// PRIMARY KEY.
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
