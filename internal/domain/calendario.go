package domain

import (
	"fmt"
	"time"
	_ "time/tzdata" // garante o fuso mesmo em imagens sem /usr/share/zoneinfo
)

// FormatoData é o formato das datas de calendário gravadas no banco (TEXT).
const FormatoData = "2006-01-02"

// Fuso de referência para datas de calendário: um check-in às 23h em São Paulo
// conta para aquele dia, mesmo que em UTC já seja o dia seguinte. É fixo (Q10).
var Fuso = carregarFuso()

func carregarFuso() *time.Location {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		panic("domain: fuso America/Sao_Paulo indisponível: " + err.Error())
	}
	return loc
}

// Data é uma data civil (dia do calendário), sem hora nem fuso. O valor zero
// é "sem data". Datas são comparáveis com ==.
type Data struct {
	ano int
	mes time.Month
	dia int
}

// NovaData monta uma data; valores fora do intervalo são normalizados como em
// time.Date (31/04 vira 01/05).
func NovaData(ano int, mes time.Month, dia int) Data {
	return deTempo(time.Date(ano, mes, dia, 0, 0, 0, 0, time.UTC))
}

// DataDe devolve o dia do calendário de um instante em America/Sao_Paulo.
// O domínio nunca lê o relógio: quem chama passa o instante.
func DataDe(instante time.Time) Data {
	return deTempo(instante.In(Fuso))
}

func deTempo(t time.Time) Data {
	a, m, d := t.Date()
	return Data{ano: a, mes: m, dia: d}
}

// ParseData lê uma data no formato AAAA-MM-DD.
func ParseData(s string) (Data, error) {
	t, err := time.Parse(FormatoData, s)
	if err != nil {
		return Data{}, fmt.Errorf("data inválida %q: %w", s, err)
	}
	return deTempo(t), nil
}

// Zero informa se é a data vazia.
func (d Data) Zero() bool { return d == Data{} }

func (d Data) tempo() time.Time { return time.Date(d.ano, d.mes, d.dia, 0, 0, 0, 0, time.UTC) }

// String devolve AAAA-MM-DD (o formato gravado no banco).
func (d Data) String() string {
	if d.Zero() {
		return ""
	}
	return d.tempo().Format(FormatoData)
}

// FormatarBR devolve dd/mm/aaaa.
func (d Data) FormatarBR() string {
	if d.Zero() {
		return ""
	}
	return d.tempo().Format("02/01/2006")
}

// SomarDias devolve a data n dias depois (n < 0 volta).
func (d Data) SomarDias(n int) Data { return deTempo(d.tempo().AddDate(0, 0, n)) }

// Antes informa se d é anterior a o.
func (d Data) Antes(o Data) bool { return d.tempo().Before(o.tempo()) }

// Depois informa se d é posterior a o.
func (d Data) Depois(o Data) bool { return d.tempo().After(o.tempo()) }

// DiaSemana devolve o dia da semana (domingo = 0, como em time.Weekday).
func (d Data) DiaSemana() time.Weekday { return d.tempo().Weekday() }

// DataCalendario converte um instante na data (YYYY-MM-DD) em America/Sao_Paulo.
func DataCalendario(t time.Time) string {
	return DataDe(t).String()
}

// FormatarDataBR formata um instante como dd/mm/aaaa em America/Sao_Paulo.
func FormatarDataBR(t time.Time) string {
	return DataDe(t).FormatarBR()
}

// Ano, Mes e Dia são os componentes da data.
func (d Data) Ano() int        { return d.ano }
func (d Data) Mes() time.Month { return d.mes }
func (d Data) Dia() int        { return d.dia }

// InicioSemana é a segunda-feira ≤ d (RN-02: semana de segunda a domingo,
// atravessando o ano; nunca agrupar por número de semana).
func InicioSemana(d Data) Data {
	return d.SomarDias(-((int(d.DiaSemana()) + 6) % 7))
}

// InicioMes é o dia 1 do mês de d.
func InicioMes(d Data) Data { return NovaData(d.ano, d.mes, 1) }
