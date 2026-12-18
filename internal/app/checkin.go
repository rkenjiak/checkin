package app

import (
	"context"
	"errors"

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

// ErrValorInvalido: valor de somar/subtrair fora das regras do tipo
// (RF-03): Contagem, inteiro de 1 a 999; Quantidade, de 0,01 a 99.999,99.
// Quem lê o texto (domain.LerValorCheckin) já dá a mensagem do campo; este
// erro protege quem chama o caso de uso direto.
var ErrValorInvalido = &domain.ErroRegra{
	Campo:    domain.CampoValorCheckin,
	Mensagem: "Valor inválido: Contagem aceita inteiros de 1 a 999; Quantidade, de 0,01 a 99.999,99.",
}

// Leitura é o quanto RegistrarCheckin lê antes de gravar. Quem não mostra o
// card depois lê menos (RNF-04).
type Leitura int

const (
	// LerTudo lê as atividades ativas e todo o histórico de registros: o
	// card, o estado do dia e o resumo antes e depois, a sequência, a
	// celebração e os eventos (web com htmx e MCP). Quatro consultas com a
	// atividade.
	LerTudo Leitura = iota
	// LerJanela lê só a janela do dia: o total anterior e o delta efetivo no
	// teto ou no piso (web sem JS, somar e subtrair).
	LerJanela
	// LerNada só grava (web sem JS, Sim/não): TotalAnterior fica 0.
	LerNada
)

// Checkin é um registro já lido no formato por quem chama: valor é o
// estado do Sim/não (domain.LerFeito) ou o valor a somar ou subtrair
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

	// Os campos abaixo só são preenchidos com LerTudo; com LerJanela e
	// LerNada ficam no valor zero (sem histórico lido, o estado do dia,
	// a sequência e os eventos não são avaliados).

	// PrimeiroCheckin: nenhuma atividade ativa tinha registro antes e o
	// total ficou > 0 (pode ser o 1º check-in: a web limpa a dica).
	PrimeiroCheckin bool
	// Antes e Depois são a Hoje do dia do registro (sem a sequência)
	// antes deste comando e depois dele; Depois tem a sequência em hoje da
	// atividade registrada.
	Antes, Depois domain.Hoje
	// CardAntes e Card são o card da atividade antes e depois; TemCard =
	// false se ela não está entre as ativas lidas (arquivada no meio).
	CardAntes, Card domain.CardHoje
	TemCard         bool
	// EstadoAntes e Estado são o estado do dia do registro (feito,
	// parcial, não cumprido, pendente, extra ou neutro) antes e depois,
	// com a meta da época e o início da avaliação (RN-19), como no
	// calendário.
	EstadoAntes, Estado domain.EstadoDia
	// SequenciaAntes é a sequência em hoje antes deste comando.
	SequenciaAntes domain.EstadoSequencia
	// Fechou é o período que este comando fechou: a celebração da web, que
	// olha o card do dia (domain.Fechou).
	Fechou domain.Fechamento
	// ResumoMudou: o "X de Y feitas" do dia mudou.
	ResumoMudou bool
	Eventos     []Evento
}

// RegistrarCheckin registra c na atividade a do usuário (lida antes por
// quem chama, que já respondeu 404 a outro usuário), com hoje calculado uma
// vez na operação (RN-01). Recusa (domain.ErroRegra): data inválida, futura
// ou antiga (RN-07), arquivada (domain.ErrCheckinArquivada, RN-08, também
// quando arquivada entre a leitura e o comando), ação que não é do tipo
// (domain.ErrCheckinAcao) e valor fora do tipo (ErrValorInvalido). Do
// store: domain.ErrNaoEncontrado.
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
	case (c.Acao == AcaoSomar || c.Acao == AcaoSubtrair) && (a.Tipo == domain.TipoContagem || a.Tipo == domain.TipoQuantidade):
		if !valorDoTipo(a.Tipo, c.Valor) {
			return ResultadoCheckin{}, ErrValorInvalido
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
		return ResultadoCheckin{}, erroGravacao(err)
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
	regs, anteriores := antes.registros[a.ID], antes.anteriores[a.ID]
	metaEm := domain.MetaDaEpoca(a, anteriores)
	seg := domain.InicioSemana(c.Data)
	montar := func() domain.Hoje {
		return domain.MontarHojeSemSequencia(antes.atividades, antes.registros, antes.anteriores, c.Data, hoje)
	}
	resumoAntes := montar().Resumo
	regs[c.Data] = lido
	res.Antes = montar()
	res.Antes.AvaliarSequenciaDe(a.ID, regs, anteriores, hoje)
	res.EstadoAntes = estadoDoDia(metaEm, regs, c.Data, hoje)
	semanaAntes := domain.SemanaCumprida(metaEm, regs, seg, hoje)
	regs[c.Data] = total
	res.Depois = montar()
	res.Depois.AvaliarSequenciaDe(a.ID, regs, anteriores, hoje)
	res.Estado = estadoDoDia(metaEm, regs, c.Data, hoje)
	semanaDepois := domain.SemanaCumprida(metaEm, regs, seg, hoje)

	cAntes, ok1 := res.Antes.Card(a.ID)
	cDepois, ok2 := res.Depois.Card(a.ID)
	if ok1 && ok2 {
		res.CardAntes, res.Card, res.TemCard = cAntes, cDepois, true
		res.SequenciaAntes = cAntes.Sequencia
		res.Fechou = domain.Fechou(cAntes, cDepois)
	}
	res.ResumoMudou = resumoAntes != res.Depois.Resumo
	res.Eventos = eventos(transicao{
		diaFechado:    res.TemCard && res.Fechou == domain.FechouDia,
		semanaFechada: res.TemCard && !semanaAntes && semanaDepois,
		novoRecorde:   res.TemCard && novoRecorde(res.SequenciaAntes, res.Card.Sequencia),
		tudoFeito:     c.Data == hoje && !res.Antes.Resumo.TudoFeito() && res.Depois.Resumo.TudoFeito(),
	})
	return res, nil
}

// transicao é o que um registro mudou, para os eventos.
type transicao struct {
	diaFechado, semanaFechada, novoRecorde, tudoFeito, recuperada bool
}

// eventos são as transições causadas por um registro (docs/MCP.md §5.4 e
// §5.5), sempre na mesma ordem. A semana cumprida olha a semana inteira
// (domain.SemanaCumprida), não só os dias até o registrado: corrigir um dia
// passado da semana também a fecha.
func eventos(t transicao) []Evento {
	var ev []Evento
	if t.diaFechado {
		ev = append(ev, EventoMetaDiaFechada)
	}
	if t.semanaFechada {
		ev = append(ev, EventoSemanaCumprida)
	}
	if t.novoRecorde {
		ev = append(ev, EventoNovoRecorde)
	}
	if t.tudoFeito {
		ev = append(ev, EventoTudoFeitoHoje)
	}
	if t.recuperada {
		ev = append(ev, EventoSequenciaRecuperada)
	}
	return ev
}

// novoRecorde: o recorde subiu e a sequência atual é ele (passando de 1).
func novoRecorde(antes, depois domain.EstadoSequencia) bool {
	return depois.TemSequencia && depois.Recorde > antes.Recorde && depois.NoRecorde()
}

// estadoDoDia é o estado do dia d com todo o histórico r, como no
// calendário (domain.StatusDia): distingue "não cumprido" (dia exigido
// depois do início da avaliação, RN-19) de "sem registro" (neutro).
func estadoDoDia(metaEm domain.MetaNoDia, r domain.Registros, d, hoje domain.Data) domain.EstadoDia {
	return domain.StatusDia(metaEm, r, domain.InicioAvaliacao(domain.Data{}, r), d, hoje)
}

// valorDoTipo: o valor de um somar/subtrair cabe nas regras do tipo
// (RF-03): Contagem, inteiro de 1 a 999; Quantidade, de 0,01 a 99.999,99.
func valorDoTipo(t domain.TipoRegistro, v domain.Centesimos) bool {
	switch t {
	case domain.TipoContagem:
		return v >= domain.ContagemMin && v <= domain.ContagemMax && v.Inteiro()
	case domain.TipoQuantidade:
		return v >= domain.QuantidadeMin && v <= domain.QuantidadeMax
	}
	return false
}

// erroGravacao traduz a atividade arquivada entre a leitura e o comando
// (store) no erro de regra do check-in, como a recusa antes de gravar.
func erroGravacao(err error) error {
	if errors.Is(err, domain.ErrAtividadeArquivada) {
		return domain.ErrCheckinArquivada
	}
	return err
}
