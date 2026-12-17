// Package checkin expõe arquivos da raiz do repositório que o app embute.
package checkin

import _ "embed"

// Changelog é o CHANGELOG.md, mostrado em /novidades (link "Novidades" da
// Conta). Embutido no binário: o repositório é privado e o app não depende
// de rede para mostrá-lo.
//
//go:embed CHANGELOG.md
var Changelog string
