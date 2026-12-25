package domain

import (
	"errors"
	"fmt"
	"time"
)

// Histórico da atividade (RF-11): o estado de cada dia do calendário mensal,
// a semana cumprida (X por semana) e os números do mês. Funções puras: quem
// chama passa hoje (RN-01) e a meta vigente em cada data (MetaDaEpoca,
// RN-14), então o passado é pintado com a meta da época (Q7).

// EstadoDia é o estado de um dia no calendário (docs/IDENTIDADE_VISUAL.md
// §8). Cada um tem forma e ícone próprios na view.
type EstadoDia int

const (
	// DiaNeutro: não programado, sem registro num dia que nada exige ou
	// antes do início da avaliação (RN-19). Só o número.
	DiaNeutro EstadoDia = iota
	// DiaFeito: o total cumpre o alvo do dia (Sem meta: tem registro).
	DiaFeito
	// DiaParcial: 0 < total < alvo (Contagem e Quantidade).
	DiaParcial
	// DiaNaoCumprido: dia exigido já passado sem registro.
	DiaNaoCumprido
	// DiaExtra: total > 0 num dia que a meta não exige (Dias fixos).
	DiaExtra
	// DiaPendente: hoje, exigido e ainda sem registro (o período em aberto
	// não quebra nada, P2): neutro como DiaNeutro, com o rótulo "pendente".
	DiaPendente
	// DiaFuturo: depois de hoje (sem link).
	DiaFuturo
)

// String é o nome do estado no data-estado da célula.
func (e EstadoDia) String() string {
	switch e {
	case DiaFeito:
		return "feito"
	case DiaParcial:
		return "parcial"
	case DiaNaoCumprido:
		return "nao-cumprido"
	case DiaExtra:
		return "extra"
	case DiaPendente:
		return "pendente"
	case DiaFuturo:
		return "futuro"
	}
	return "neutro"
}

// StatusDia é o estado do dia d no calendário, com a meta com que o dia é
// exibido (MetaDoCard: a vigente em d, com o X da semana) e o total r[d].
// inicio é o início da avaliação (o primeiro dia com registro, RN-19): antes
// dele nada é cobrado (hoje exigido sem registro é sempre pendente). Por modo:
//
//   - Diária: feito (v ≥ A), parcial (0 < v < A), não cumprido (passado sem
//     registro) ou pendente (hoje sem registro);
//   - Dias fixos: nos dias programados, como Diária; nos outros, extra com
//     registro, senão neutro;
//   - X por semana: nenhum dia é exigido sozinho (a semana é que conta,
//     SemanaCumprida): feito, parcial ou neutro;
//   - Sem meta: feito com registro, senão neutro.
//
// Depois de hoje, sempre futuro.
func StatusDia(metaEm MetaNoDia, r Registros, inicio, d, hoje Data) EstadoDia {
	if d.Depois(hoje) {
		return DiaFuturo
	}
	m := MetaDoCard(metaEm, d, hoje)
	v := r[d]
	exigido := false
	switch m.Modo {
	case MetaSemMeta:
		if v > 0 {
			return DiaFeito
		}
		return DiaNeutro
	case MetaDiasFixos:
		if !m.DiasSemana.Tem(d.DiaSemana()) {
			if v > 0 {
				return DiaExtra
			}
			return DiaNeutro
		}
		exigido = true
	case MetaDiaria:
		exigido = true
	}
	switch {
	case m.CumpridoNoDia(v):
		return DiaFeito
	case v > 0:
		return DiaParcial
	case !exigido:
		return DiaNeutro
	case d == hoje:
		// Hoje exigido e sem registro, mesmo sem nenhum registro ainda.
		return DiaPendente
	case inicio.Zero() || d.Antes(inicio):
		return DiaNeutro
	}
	return DiaNaoCumprido
}

// SemanaCumprida informa se a semana que começa na segunda seg é de X por
// semana e já foi cumprida (RN-15), como em AvaliarPeriodos: o X da meta
// vigente em min(domingo, hoje) e os dias cumpridos até lá, cada um com o
// alvo vigente nele. Semana futura ou de outro modo: false.
func SemanaCumprida(metaEm MetaNoDia, r Registros, seg, hoje Data) bool {
	if seg.Depois(hoje) {
		return false
	}
	ref := seg.SomarDias(6)
	if hoje.Antes(ref) {
		ref = hoje
	}
	m := metaEm(ref)
	if m.Modo != MetaSemanal {
		return false
	}
	return diasCumpridos(metaEm, m, r, seg, ref.SomarDias(1)) >= max(m.VezesSemana, 1)
}

// DiaCalendario é uma célula do calendário. Data zero = fora do mês.
type DiaCalendario struct {
	Data   Data
	Estado EstadoDia
	Valor  Centesimos
	// Meta é a meta com que o dia é exibido (MetaDoCard): o alvo do rótulo
	// ("1.250 de 2.000 ml") é o da época.
	Meta Meta
	Hoje bool
}

// Vazio: a célula não é do mês (preenche a primeira e a última semana).
func (d DiaCalendario) Vazio() bool { return d.Data.Zero() }

// SemanaCalendario é uma linha do calendário, de segunda a domingo.
type SemanaCalendario struct {
	Dias [7]DiaCalendario
	// Semanal: a semana é avaliada como X por semana (tem a 8ª coluna).
	Semanal bool
	// Cumprida: X por semana cumprida (✓ na 8ª coluna).
	Cumprida bool
}

// Calendario é o mês exibido na página da atividade (RF-11).
type Calendario struct {
	Mes     Data // dia 1 do mês exibido
	Semanas []SemanaCalendario
	// ColunaSemana: alguma semana do mês é de X por semana (8ª coluna).
	ColunaSemana bool
	// Anterior e Proximo são o dia 1 dos meses vizinhos; zero = sem link
	// (não há "próximo" além do mês de hoje nem "anterior" antes de
	// DataMinimaCheckin).
	Anterior, Proximo Data
}

// MontarCalendario monta o mês que contém mes, em semanas de segunda a
// domingo, com o estado de cada dia (StatusDia) e a semana cumprida.
func MontarCalendario(metaEm MetaNoDia, r Registros, mes, hoje Data) Calendario {
	mes = InicioMes(mes)
	c := Calendario{Mes: mes}
	if ant := mesVizinho(mes, -1); !ant.Antes(InicioMes(DataMinimaCheckin)) {
		c.Anterior = ant
	}
	if prox := mesVizinho(mes, 1); !prox.Depois(InicioMes(hoje)) {
		c.Proximo = prox
	}
	inicio := InicioAvaliacao(Data{}, r)
	fim := mesVizinho(mes, 1).SomarDias(-1)
	for seg := InicioSemana(mes); !seg.Depois(fim); seg = seg.SomarDias(7) {
		var s SemanaCalendario
		for i := range 7 {
			d := seg.SomarDias(i)
			if d.Antes(mes) || d.Depois(fim) {
				continue
			}
			s.Dias[i] = DiaCalendario{
				Data:   d,
				Estado: StatusDia(metaEm, r, inicio, d, hoje),
				Valor:  r[d],
				Meta:   MetaDoCard(metaEm, d, hoje),
				Hoje:   d == hoje,
			}
		}
		ref := seg.SomarDias(6)
		if hoje.Antes(ref) {
			ref = hoje
		}
		s.Semanal = metaEm(ref).Modo == MetaSemanal
		s.Cumprida = SemanaCumprida(metaEm, r, seg, hoje)
		c.ColunaSemana = c.ColunaSemana || s.Semanal
		c.Semanas = append(c.Semanas, s)
	}
	return c
}

func mesVizinho(mes Data, n int) Data { return NovaData(mes.Ano(), mes.Mes()+time.Month(n), 1) }

// ErrMesInvalido: ?mes= que não é AAAA-MM, futuro ou antes de
// DataMinimaCheckin (a página responde 404, RF-11).
var ErrMesInvalido = errors.New("mês inválido")

// ParseMes lê o ?mes=AAAA-MM da página da atividade: o dia 1 do mês. Aceita
// do mês de DataMinimaCheckin ao de hoje, inclusive meses antes da criação
// (RF-11); futuro ou formato inválido → ErrMesInvalido.
func ParseMes(s string, hoje Data) (Data, error) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return Data{}, fmt.Errorf("%w %q", ErrMesInvalido, s)
	}
	mes := deTempo(t)
	if mes.Depois(InicioMes(hoje)) || mes.Antes(InicioMes(DataMinimaCheckin)) {
		return Data{}, fmt.Errorf("%w %q", ErrMesInvalido, s)
	}
	return mes, nil
}

// ParseAnoSeletor lê o ?seletor=AAAA da página da atividade: o ano em que o
// seletor de mês abre (sem JS, o ‹ ano › dele é um link). De 2000 ao ano
// de hoje; fora disso ou fora do formato → ErrMesInvalido.
func ParseAnoSeletor(s string, hoje Data) (int, error) {
	t, err := time.Parse("2006", s)
	if err != nil || t.Year() < DataMinimaCheckin.Ano() || t.Year() > hoje.Ano() {
		return 0, fmt.Errorf("%w: ano %q", ErrMesInvalido, s)
	}
	return t.Year(), nil
}

// Historico é a página da atividade (RF-11): o card do dia de hoje (o
// mesmo controle da Hoje, com a sequência), os números e o calendário do
// mês exibido.
type Historico struct {
	Hoje CardHoje
	// DiasNoMes são os dias do mês de hoje, até hoje, com registro (Sem
	// meta, RN-21); CumpridosNoMes, os que cumpriram o alvo do dia (DiaFeito).
	DiasNoMes, CumpridosNoMes int
	Calendario                Calendario
	// Mes é o total e os dias com registro do mês exibido (a linha do mês,
	// Contagem e Quantidade, #144).
	Mes ResumoMes
	// Semanas são as últimas semanas (#147): a linha de acesso da página e
	// a página /semanas, do mesmo histórico (nenhuma consulta a mais).
	Semanas UltimasSemanas
}

// MontarHistorico calcula a página da atividade a, com todo o histórico de
// registros dela (r) e as versões anteriores da meta (anteriores), no mês
// que contém mes. Cada dia com a meta da época (RN-14, Q7).
func MontarHistorico(a Atividade, anteriores []VersaoMeta, r Registros, mes, hoje Data) Historico {
	if r == nil {
		r = Registros{}
	}
	metaEm := MetaDaEpoca(a, anteriores)
	c := novoCard(a, metaEm, r, hoje, hoje)
	c.Sequencia = AvaliarSequencia(a, metaEm, r, hoje)
	h := Historico{Hoje: c, Calendario: MontarCalendario(metaEm, r, mes, hoje), Mes: ResumirMes(r, mes, hoje),
		Semanas: MontarUltimasSemanas(a, metaEm, r, hoje)}
	inicio := InicioAvaliacao(Data{}, r)
	for d := InicioMes(hoje); !d.Depois(hoje); d = d.SomarDias(1) {
		if r[d] > 0 {
			h.DiasNoMes++
		}
		if StatusDia(metaEm, r, inicio, d, hoje) == DiaFeito {
			h.CumpridosNoMes++
		}
	}
	return h
}
