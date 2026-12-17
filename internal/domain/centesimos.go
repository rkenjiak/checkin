package domain

import (
	"errors"
	"strconv"
	"strings"
)

// Centesimos é um valor numérico guardado como inteiro em centésimos:
// 5,2 km → 520; 3 vezes → 300; "feito" (sim/não) → 100. Evita ponto
// flutuante no banco e nas somas.
type Centesimos int64

// Erros de ParseCentesimos.
var (
	ErrNumeroInvalido = errors.New("número inválido")
	ErrCasasDecimais  = errors.New("mais de 2 casas decimais")
	ErrNumeroGrande   = errors.New("número grande demais")
)

// maxDigitosInteiros limita a parte inteira para não estourar int64; todos
// os limites do app ficam bem abaixo disso.
const maxDigitosInteiros = 12

// ParseCentesimos lê um número digitado pelo usuário (RN-06). Com um só
// separador, "," ou "." é sempre decimal, com no máximo 2 casas ("5,2",
// "5.2"; "1.000" → ErrCasasDecimais). Milhar só é aceito quando é inequívoco,
// no formato pt-BR com os dois separadores ("1.250,5"), com grupos de 3.
// Não aceita sinal: os valores do app são sempre ≥ 0. O intervalo válido
// fica a cargo de quem chama.
func ParseCentesimos(s string) (Centesimos, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, ErrNumeroInvalido
	}

	inteira, fracao, temDecimal := s, "", false
	temVirgula, temPonto := strings.Contains(s, ","), strings.Contains(s, ".")
	switch {
	case temVirgula && temPonto:
		var ok bool
		inteira, fracao, ok = strings.Cut(s, ",")
		if !ok || strings.ContainsAny(fracao, ",.") || !milharValido(inteira) {
			return 0, ErrNumeroInvalido
		}
		inteira = strings.ReplaceAll(inteira, ".", "")
		temDecimal = true
	case temVirgula || temPonto:
		sep := ","
		if temPonto {
			sep = "."
		}
		inteira, fracao, _ = strings.Cut(s, sep)
		if strings.Contains(fracao, sep) {
			return 0, ErrNumeroInvalido
		}
		temDecimal = true
	}

	if !soDigitos(inteira) || (temDecimal && !soDigitos(fracao)) {
		return 0, ErrNumeroInvalido
	}
	if len(fracao) > 2 {
		return 0, ErrCasasDecimais
	}
	inteira = strings.TrimLeft(inteira, "0")
	if len(inteira) > maxDigitosInteiros {
		return 0, ErrNumeroGrande
	}

	var n int64
	if inteira != "" {
		var err error
		if n, err = strconv.ParseInt(inteira, 10, 64); err != nil {
			return 0, ErrNumeroInvalido
		}
	}
	fracao += strings.Repeat("0", 2-len(fracao))
	f, _ := strconv.ParseInt(fracao, 10, 64) // só dígitos, até 2
	return Centesimos(n*100 + f), nil
}

func soDigitos(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// milharValido: "1.000", "12.345.678" (1º grupo de 1–3 dígitos sem zero à
// esquerda, depois grupos de exatamente 3).
func milharValido(s string) bool {
	grupos := strings.Split(s, ".")
	if len(grupos) < 2 {
		return false
	}
	primeiro := grupos[0]
	if len(primeiro) < 1 || len(primeiro) > 3 || !soDigitos(primeiro) || primeiro[0] == '0' {
		return false
	}
	for _, g := range grupos[1:] {
		if len(g) != 3 || !soDigitos(g) {
			return false
		}
	}
	return true
}

// String formata em pt-BR: milhar com ".", decimal com "," e sem zeros
// desnecessários (520 → "5,2"; 500 → "5"; 125000 → "1.250"; 855 → "8,55").
func (c Centesimos) String() string {
	sinal := ""
	if c < 0 {
		sinal, c = "-", -c
	}
	inteira, fracao := int64(c)/100, int64(c)%100

	digitos := strconv.FormatInt(inteira, 10)
	var b strings.Builder
	b.WriteString(sinal)
	for i, r := range digitos {
		if i > 0 && (len(digitos)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	if fracao != 0 {
		b.WriteByte(',')
		if fracao%10 == 0 {
			b.WriteString(strconv.FormatInt(fracao/10, 10))
		} else {
			b.WriteString(strconv.FormatInt(fracao/10, 10) + strconv.FormatInt(fracao%10, 10))
		}
	}
	return b.String()
}

// Entrada formata para preencher um campo de formulário: sem separador de
// milhar e com "," decimal (200000 → "2000"; 520 → "5,2"), que
// ParseCentesimos lê de volta sem ambiguidade.
func (c Centesimos) Entrada() string {
	return strings.ReplaceAll(c.String(), ".", "")
}

// ComUnidade formata o valor seguido da unidade, se houver ("8,55 km").
func (c Centesimos) ComUnidade(unidade string) string {
	if unidade == "" {
		return c.String()
	}
	return c.String() + " " + unidade
}

// Inteiro informa se o valor não tem parte decimal.
func (c Centesimos) Inteiro() bool { return c%100 == 0 }
