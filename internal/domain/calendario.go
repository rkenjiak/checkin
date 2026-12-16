package domain

import (
	"time"
	_ "time/tzdata" // garante o fuso mesmo em imagens sem /usr/share/zoneinfo
)

// FormatoData é o formato das datas de calendário gravadas no banco (TEXT).
const FormatoData = "2006-01-02"

// Fuso de referência para datas de calendário: um check-in às 23h em São Paulo
// conta para aquele dia, mesmo que em UTC já seja o dia seguinte.
var Fuso = carregarFuso()

func carregarFuso() *time.Location {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		panic("domain: fuso America/Sao_Paulo indisponível: " + err.Error())
	}
	return loc
}

// DataCalendario converte um instante na data (YYYY-MM-DD) em America/Sao_Paulo.
func DataCalendario(t time.Time) string {
	return t.In(Fuso).Format(FormatoData)
}

// FormatarDataBR formata um instante como dd/mm/aaaa em America/Sao_Paulo.
func FormatarDataBR(t time.Time) string {
	return t.In(Fuso).Format("02/01/2006")
}
