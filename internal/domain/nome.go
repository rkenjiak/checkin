package domain

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// NormalizarNome tira espaços nas pontas e junta espaços repetidos
// ("  Beber   água " → "Beber água").
func NormalizarNome(nome string) string {
	return strings.Join(strings.Fields(nome), " ")
}

// ChaveNome é a forma usada para comparar nomes (RN-09): espaços normalizados,
// minúsculas e sem acentos ("ÁGUA" e "água" → "agua"). É gravada em
// atividades.nome_chave, que tem índice único por usuário.
func ChaveNome(nome string) string {
	decomposto := norm.NFD.String(NormalizarNome(nome))
	var b strings.Builder
	b.Grow(len(decomposto))
	for _, r := range decomposto {
		if unicode.Is(unicode.Mn, r) { // marcas combinantes: acentos, til, cedilha
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return norm.NFC.String(b.String())
}
