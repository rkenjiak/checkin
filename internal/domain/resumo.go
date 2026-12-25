package domain

import (
	"errors"
	"fmt"
)

// Resumo da semana (#144) e linha do mês exibido na página da atividade.
// Funções puras: quem chama passa hoje (RN-01), a meta vigente em cada data
// (MetaDaEpoca, RN-14) e o início da avaliação (o primeiro dia com registro,
// RN-19). Os registros podem ser só os da semana (ou do mês): nada aqui olha
// fora do período. Sem porcentagem, nota nem veredito (P2, P4, #146).

// ResumoSemana é uma atividade numa semana de segunda a domingo (RN-02).
type ResumoSemana struct {
	// Segunda é o primeiro dia da semana.
	Segunda Data
	// Meta é a meta da semana: a vigente em min(domingo, hoje) (RN-15). O
	// modo dela decide o texto, também em semana antiga depois de uma troca
	// de modo (nunca o modo atual da atividade).
	Meta Meta
	// EmAndamento: hoje está na semana; os dias depois de hoje não contam e
	// hoje exigido ainda não cumprido não conta como perdido.
	EmAndamento bool
	// Iniciada: a avaliação começou até o fim da semana (ou até hoje), RN-19.
	// Antes disso nada é exigido: nenhum dia perdido.
	Iniciada bool
	// Feitos e Exigidos, por modo da semana:
	//   - Diária e Dias fixos: dias exigidos e cumpridos (v ≥ A, cada dia com
	//     a meta dele) de dias exigidos até agora. Um dia é exigido se a meta
	//     vigente nele é Diária, ou Dias fixos com o dia programado; dia
	//     antes do início (RN-19) e hoje sem cumprir não entram;
	//   - X por semana: dias cumpridos na semana (até hoje) de X (RN-15),
	//     como AvaliarPeriodos;
	//   - Sem meta: dias com registro; Exigidos = 0.
	Feitos, Exigidos int
	// Cumprida: X por semana com Feitos ≥ X.
	Cumprida bool
	// Extras são os dias com registro que a meta do dia não exige, em Dias
	// fixos (os mesmos que o calendário marca como extra).
	Extras int
	// DiasComRegistro e Total: os dias com v > 0 e a soma dos totais na
	// semana até hoje, na unidade cadastrada (RF-09).
	DiasComRegistro int
	Total           Centesimos
}

// ResumirSemana resume a semana que contém seg (qualquer dia dela) com a
// meta da época (RN-14, RN-15). inicio é o início da avaliação (RN-19: o
// primeiro dia com registro; zero = nenhum). Reaproveitada por janelas de
// semanas (#147): não depende de nada fora da semana além de metaEm e inicio.
//
// Diferença conhecida para o calendário: na troca de Sem meta ou de X por
// semana para Diária ou Dias fixos no meio da semana, o calendário pinta
// como feitos os dias do modo antigo com registro; aqui eles não são
// exigidos (nenhum dia de Sem meta ou de X por semana é exigido sozinho) e
// não entram em Feitos. Na troca para Sem meta ou para X por semana, a
// semana inteira é contada no modo novo.
func ResumirSemana(metaEm MetaNoDia, r Registros, inicio, seg, hoje Data) ResumoSemana {
	seg = InicioSemana(seg)
	dom := seg.SomarDias(6)
	ref := dom
	if hoje.Antes(dom) {
		ref = hoje
	}
	s := ResumoSemana{Segunda: seg, Meta: metaEm(ref), EmAndamento: !seg.Depois(hoje) && !hoje.Depois(dom)}
	if seg.Depois(hoje) {
		return s
	}
	for d := seg; !d.Depois(ref); d = d.SomarDias(1) {
		if v := r[d]; v > 0 {
			s.DiasComRegistro++
			s.Total += v
		}
	}
	s.Iniciada = !inicio.Zero() && !inicio.Depois(ref)
	switch s.Meta.Modo {
	case MetaSemMeta:
		s.Feitos = s.DiasComRegistro
	case MetaSemanal:
		s.Exigidos = max(s.Meta.VezesSemana, 1)
		s.Feitos = diasCumpridos(metaEm, s.Meta, r, seg, ref.SomarDias(1))
		s.Cumprida = s.Feitos >= s.Exigidos
	default:
		for d := seg; !d.Depois(ref); d = d.SomarDias(1) {
			m, v := metaEm(d), r[d]
			exigido := m.Modo == MetaDiaria || (m.Modo == MetaDiasFixos && m.DiasSemana.Tem(d.DiaSemana()))
			cumprido := m.CumpridoNoDia(v)
			switch {
			case !exigido:
				if m.Modo == MetaDiasFixos && v > 0 {
					s.Extras++
				}
			case cumprido:
				s.Feitos++
				s.Exigidos++
			case d == hoje, !s.Iniciada, d.Antes(inicio):
				// Hoje ainda pendente, ou antes do início: não é dia perdido.
			default:
				s.Exigidos++
			}
		}
	}
	return s
}

// ResumoMes é a linha do mês exibido na página da atividade (Contagem e
// Quantidade): o total e os dias com registro do mês até hoje.
type ResumoMes struct {
	Total Centesimos
	Dias  int
}

// ResumirMes soma os registros do mês que contém mes, até hoje.
func ResumirMes(r Registros, mes, hoje Data) ResumoMes {
	var s ResumoMes
	ini := InicioMes(mes)
	fim := mesVizinho(ini, 1).SomarDias(-1)
	if hoje.Antes(fim) {
		fim = hoje
	}
	for d := ini; !d.Depois(fim); d = d.SomarDias(1) {
		if v := r[d]; v > 0 {
			s.Dias++
			s.Total += v
		}
	}
	return s
}

// Media é o total ÷ dias com registro (dia sem registro fica fora, RN-03),
// só a partir de 2 dias (#146; com menos, ok = false). Arredondamento, meio
// para cima, com a precisão que faz sentido para o tamanho: a partir de 100,
// inteiro ("média de 1.833 ml"); abaixo, uma casa ("4,3 km"); se uma casa
// der 0, duas ("0,04"). Reaproveitada pela #147.
func (m ResumoMes) Media() (media Centesimos, ok bool) {
	if m.Dias < 2 {
		return 0, false
	}
	return MediaPorDia(m.Total, m.Dias), true
}

// MediaPorDia arredonda total ÷ dias (dias > 0) como em ResumoMes.Media.
func MediaPorDia(total Centesimos, dias int) Centesimos {
	t, d := int64(total), int64(dias)
	arred := func(passo int64) Centesimos { return Centesimos((t+d*passo/2)/(d*passo)) * Centesimos(passo) }
	if t >= 100_00*d {
		return arred(100)
	}
	if v := arred(10); v > 0 {
		return v
	}
	return arred(1)
}

// ErrSemanaInvalida: ?semana= que não é AAAA-MM-DD, futuro ou antes de
// DataMinimaCheckin (a página responde 404).
var ErrSemanaInvalida = errors.New("semana inválida")

// ParseSemana lê o ?semana=AAAA-MM-DD do resumo da semana: qualquer dia da
// semana, devolvido como a segunda dela. Dia depois de hoje, antes de
// DataMinimaCheckin ou formato inválido → ErrSemanaInvalida.
func ParseSemana(s string, hoje Data) (Data, error) {
	d, err := ParseData(s)
	if err != nil || d.Depois(hoje) || d.Antes(DataMinimaCheckin) {
		return Data{}, fmt.Errorf("%w %q", ErrSemanaInvalida, s)
	}
	return InicioSemana(d), nil
}
