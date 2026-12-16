// Package migrations embute os arquivos SQL do goose no binário.
package migrations

import "embed"

// FS contém as migrações, aplicadas em ordem de versão (prefixo do arquivo).
//
//go:embed *.sql
var FS embed.FS
