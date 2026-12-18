package app

import (
	"context"

	"checkin/internal/domain"
)

// Acao é o que um check-in faz com o total do dia (RF-08).
type Acao string

const (
	// AcaoDefinir define o estado do Sim/não (0 ou 100): idempotente.
	AcaoDefinir Acao = "definir"
	// AcaoSomar soma ao total (Contagem e Quantidade), até o teto do tipo.
	AcaoSomar Acao = "somar"
	// AcaoSubtrair subtrai do total (Contagem e Quantidade), com piso 0.
	AcaoSubtrair Acao = "subtrair"
)

// Leitura é o quanto RegistrarCheckin lê antes de gravar. Quem não mostra o
// card depois lê menos (RNF-04).
type Leitura int

const (
	// LerTudo lê as atividades ativas e todo o histórico de registros: o
	// card e o resumo antes e depois, a sequência, a celebração e os eventos
	// (web com htmx e MCP). Quatro consultas com a atividade.
	LerTudo Leitura = iota
	// LerJanela lê só a janela do dia: o total anterior e o delta efetivo no
	// teto ou no piso (web sem JS, somar e subtrair).
	LerJanela
	// LerNada só grava (web sem JS, Sim/não): TotalAnterior fica 0.
	LerNada
)

// Checkin é um registro já lido e validado no formato por quem chama: valor
// é o estado do Sim/não (domain.LerFeito) ou o valor a somar ou subtrair
// (domain.LerValorCheckin), e data a data do registro.
type Checkin struct {
	Acao  Acao
	Valor domain.Centesimos
	Data  domain.Data
}

// Evento é uma transição causada por um registro: a celebração serena
// (docs/UX.md §5.3) e os eventos do MCP (docs/MCP.md §5.4 e §5.5).
type Evento string

const (
	EventoMetaDiaFechada      Evento = "META_DIA_FECHADA"
	EventoSemanaCumprida      Evento = "SEMANA_CUMPRIDA"
	EventoNovoRecorde         Evento = "NOVO_RECORDE"
	EventoTudoFeitoHoje       Evento = "TUDO_FEITO_HOJE"
	EventoSequenciaRecuperada Evento = "SEQUENCIA_RECUPERADA"
)

// ResultadoCheckin é o recibo de um check-in.
type ResultadoCheckin struct {
	// TotalAnterior é o total do dia logo antes deste comando (o devolvido
	// menos o que ele mudou; no Sim/não, o lido). 0 com LerNada.
	TotalAnterior domain.Centesimos
	// TotalNovo é o total do dia que o comando devolveu.
	TotalNovo domain.Centesimos
	// Delta é o que o comando de fato mudou: no somar/subtrair, o valor,
	// exceto no teto ou no piso, onde só o que cabia ou o que havia (só com
	// leitura; com LerNada, o valor pedido); no definir, o valor definido.
	Delta domain.Centesimos
	// Mudou: definir, ou somar/subtrair que mudou algo (Delta > 0).
	Mudou bool

	// Os campos abaixo só são preenchidos com LerTudo.

	// PrimeiroCheckin: nenhuma atividade ativa tinha registro antes e o
	// total ficou > 0 (pode ser o 1º check-in: a web limpa a dica).
	PrimeiroCheckin bool
	// Antes e Depois são a Hoje do dia do registro (sem a sequência)
	// antes deste comando e depois dele; Depois tem a sequência em hoje da
	// atividade registrada.
	Antes, Depois domain.Hoje
	// CardAntes e Card são o card da atividade antes e depois; ok = false se
	// ela não está entre as ativas lidas (arquivada no meio).
	CardAntes, Card domain.CardHoje
	TemCard         bool
	// SequenciaAntes é a sequência em hoje antes deste comando.
	SequenciaAntes domain.EstadoSequencia
	// Fechou é o período que este comando fechou (a celebração).
	Fechou domain.Fechamento
	// ResumoMudou: o "X de Y feitas" do dia mudou.
	ResumoMudou bool
	Eventos     []Evento
}

// RegistrarCheckin registra c na atividade a do usuário (lida antes por
// quem chama, que já respondeu 404 a outro usuário e validou o valor pelo
// tipo), com hoje calculado uma vez na operação (RN-01). Recusa
// (domain.ErroRegra): data inválida, futura ou antiga (RN-07), atividade
// arquivada (RN-08) e ação que não é do tipo. Do store: ErrNaoEncontrado e
// ErrAtividadeArquivada (arquivada entre a leitura e o comando).
//
// Lê antes de gravar (conforme leitura) e aplica o total devolvido ao que
// leu: as mesmas consultas que ler depois (RNF-04). O total lido diz quanto
// somar ou subtrair de fato mudou no teto ou no piso; o antes do card é o
// total logo antes DESTE comando, não o lido: com outro registro no meio, só
// o comando que de fato cruzou a meta celebra.
func (s *Servico) RegistrarCheckin(ctx context.Context, usuarioID int64, a domain.Atividade, c Checkin, hoje domain.Data, leitura Leitura) (ResultadoCheckin, error) {
	if err := conferirData(c.Data, hoje); err != nil {
		return ResultadoCheckin{}, err
	}
	if a.Arquivada() {
		return ResultadoCheckin{}, domain.ErrCheckinArquivada
	}
	switch {
	case c.Acao == AcaoDefinir && a.Tipo == domain.TipoSimNao:
		if c.Valor != domain.ValorFeito && c.Valor != domain.ValorNaoFeito {
			return ResultadoCheckin{}, domain.ErrCheckinAcao
		}
	case (c.Acao == AcaoSomar || c.Acao == AcaoSubtrair) && a.Tipo != domain.TipoSimNao:
		if c.Valor <= 0 {
			return ResultadoCheckin{}, domain.ErrCheckinAcao
		}
	default:
		return ResultadoCheckin{}, domain.ErrCheckinAcao
	}

	var antes dadosHoje
	if leitura != LerNada {
		// Só o total do dia: basta a janela. O card mostra a sequência:
		// todo o histórico.
		desde := domain.InicioJanelaHoje(c.Data)
		if leitura == LerTudo {
			desde = domain.DataMinimaCheckin
		}
		var err error
		if antes, err = s.lerHoje(ctx, usuarioID, desde); err != nil {
			return ResultadoCheckin{}, err
		}
	}

	var total domain.Centesimos
	var err error
	switch c.Acao {
	case AcaoDefinir:
		total, err = s.store.DefinirCheckin(ctx, usuarioID, a.ID, c.Data, c.Valor)
	case AcaoSomar:
		total, err = s.store.SomarCheckin(ctx, usuarioID, a.ID, c.Data, c.Valor)
	case AcaoSubtrair:
		total, err = s.store.SubtrairCheckin(ctx, usuarioID, a.ID, c.Data, c.Valor)
	}
	if err != nil {
		return ResultadoCheckin{}, err
	}

	// O que este comando de fato mudou: valor, exceto no teto ou no piso,
	// onde só o que cabia (somar) ou o que havia (subtrair). O total lido
	// antes é o desta data; registros de outra requisição no meio só
	// importam no teto/piso, e aí o delta nunca passa de valor nem fica
	// negativo.
	delta := c.Valor
	lido := antes.registros[a.ID][c.Data]
	switch c.Acao {
	case AcaoSomar:
		delta = domain.DeltaSomado(a.Tipo, c.Valor, lido, total)
		lido = total - delta // o total logo antes deste comando
	case AcaoSubtrair:
		delta = domain.DeltaSubtraido(a.Tipo, c.Valor, lido, total)
		lido = total + delta
	}
	res := ResultadoCheckin{
		TotalAnterior: lido,
		TotalNovo:     total,
		Delta:         delta,
		Mudou:         c.Acao == AcaoDefinir || delta > 0,
	}
	if leitura == LerNada {
		res.TotalAnterior = 0
	}
	if leitura != LerTudo {
		return res, nil
	}

	res.PrimeiroCheckin = len(antes.registros) == 0 && total > 0
	// O card é recalculado no dia do registro: fica na mesma seção e no
	// mesmo lugar. Card, celebração e resumo usam a meta da época de TODAS
	// as atividades (antes.anteriores), como a Hoje. A sequência (que olha
	// todo o histórico) é avaliada só para a atividade registrada.
	if antes.registros[a.ID] == nil {
		antes.registros[a.ID] = domain.Registros{}
	}
	regs := antes.registros[a.ID]
	montar := func() domain.Hoje {
		return domain.MontarHojeSemSequencia(antes.atividades, antes.registros, antes.anteriores, c.Data, hoje)
	}
	resumoAntes := montar().Resumo
	regs[c.Data] = lido
	res.Antes = montar()
	res.Antes.AvaliarSequenciaDe(a.ID, regs, antes.anteriores[a.ID], hoje)
	regs[c.Data] = total
	res.Depois = montar()
	res.Depois.AvaliarSequenciaDe(a.ID, regs, antes.anteriores[a.ID], hoje)

	cAntes, ok1 := res.Antes.Card(a.ID)
	cDepois, ok2 := res.Depois.Card(a.ID)
	if ok1 && ok2 {
		res.CardAntes, res.Card, res.TemCard = cAntes, cDepois, true
		res.SequenciaAntes = cAntes.Sequencia
		res.Fechou = domain.Fechou(cAntes, cDepois)
	}
	res.ResumoMudou = resumoAntes != res.Depois.Resumo
	res.Eventos = eventosCheckin(res, c.Data, hoje)
	return res, nil
}

// eventosCheckin são as transições causadas por um registro (docs/MCP.md
// §5.4): o dia ou a semana fechados (domain.Fechou), um recorde novo (a
// sequência passou do recorde de antes e é > 1, como o selo NoRecorde) e,
// só quando o registro é de hoje, o "Tudo feito hoje" que passou a valer.
func eventosCheckin(res ResultadoCheckin, data, hoje domain.Data) []Evento {
	var ev []Evento
	switch res.Fechou {
	case domain.FechouDia:
		ev = append(ev, EventoMetaDiaFechada)
	case domain.FechouSemana:
		ev = append(ev, EventoSemanaCumprida)
	}
	if res.TemCard && novoRecorde(res.SequenciaAntes, res.Card.Sequencia) {
		ev = append(ev, EventoNovoRecorde)
	}
	if data == hoje && !res.Antes.Resumo.TudoFeito() && res.Depois.Resumo.TudoFeito() {
		ev = append(ev, EventoTudoFeitoHoje)
	}
	return ev
}

// novoRecorde: o recorde subiu e a sequência atual é ele (passando de 1).
func novoRecorde(antes, depois domain.EstadoSequencia) bool {
	return depois.TemSequencia && depois.Recorde > antes.Recorde && depois.NoRecorde()
}
