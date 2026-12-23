package domain

import "slices"

// Cor é a cor de destaque de uma atividade: um slug da paleta fechada
// (docs/IDENTIDADE_VISUAL.md §10). Só ajuda a achar a atividade na tela; não
// indica estado nem muda regra nenhuma.
type Cor string

// CorPadrao é a de quem não escolheu nenhuma: a da marca.
const CorPadrao Cor = "terracota"

// Cores lista a paleta na ordem em que aparece na tela.
var Cores = []Cor{CorPadrao, "agua", "indigo", "ameixa", "framboesa", "ocre", "turquesa", "grafite", "esmeralda"}

// Valida informa se c é uma das cores da paleta.
func (c Cor) Valida() bool { return slices.Contains(Cores, c) }

// OuPadrao é c, ou a cor padrão se c não é da paleta.
func (c Cor) OuPadrao() Cor {
	if c.Valida() {
		return c
	}
	return CorPadrao
}

// Rotulo devolve o nome da cor para exibir.
func (c Cor) Rotulo() string {
	switch c {
	case CorPadrao:
		return "Terracota"
	case "agua":
		return "Água"
	case "indigo":
		return "Índigo"
	case "ameixa":
		return "Ameixa"
	case "framboesa":
		return "Framboesa"
	case "ocre":
		return "Ocre"
	case "turquesa":
		return "Turquesa"
	case "grafite":
		return "Grafite"
	case "esmeralda":
		return "Esmeralda"
	default:
		return string(c)
	}
}
