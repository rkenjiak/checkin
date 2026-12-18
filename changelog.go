// Package checkin expõe arquivos da raiz do repositório que o app embute.
package checkin

import _ "embed"

// Changelog é o CHANGELOG.md, mostrado em /novidades (link "Novidades" da
// Conta). Embutido no binário para o app não depender de rede ao exibi-lo
// (inclusive offline no PWA).
//
//go:embed CHANGELOG.md
var Changelog string
