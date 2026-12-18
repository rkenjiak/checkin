package mcp

import (
	"math"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Limite de uso por chave (RN-34, docs/MCP.md §3): 30 requisições por
// minuto sustentadas, com rajada de 20, em memória (por instância). Vale
// para toda requisição autenticada (initialize, tools/list e tools/call), antes de
// qualquer trabalho e do registro de último uso.
const (
	requisicoesPorMinuto = 30
	// rajadaPorChave: conectar já gasta 3 (initialize, initialized e
	// tools/list), e "bebi água, li, corri…" dispara vários check-ins juntos.
	rajadaPorChave = 20
	// limpezaLimites é o intervalo mínimo entre duas varreduras dos
	// limitadores ociosos.
	limpezaLimites = time.Minute
)

// limitador guarda um rate.Limiter por chave de conexão. Um limitador
// parado por tempo bastante para encher a rajada de novo é igual a um novo,
// então a varredura o apaga sem mudar o comportamento (o mapa não cresce
// com chaves que deixaram de ser usadas).
type limitador struct {
	taxa   rate.Limit
	rajada int
	ocioso time.Duration // tempo para encher a rajada vazia
	agora  func() time.Time

	mu       sync.Mutex
	porChave map[int64]*limiteChave
	limpeza  time.Time // última varredura
}

type limiteChave struct {
	lim   *rate.Limiter
	visto time.Time
}

func novoLimitador(porMinuto, rajada int, agora func() time.Time) *limitador {
	taxa := rate.Limit(float64(porMinuto) / 60)
	return &limitador{
		taxa:     taxa,
		rajada:   rajada,
		ocioso:   time.Duration(math.Ceil(float64(rajada) / float64(taxa) * float64(time.Second))),
		agora:    agora,
		porChave: map[int64]*limiteChave{},
	}
}

// permitir consome uma requisição da chave. Acima do limite, não consome e
// devolve quanto esperar até a próxima caber.
func (l *limitador) permitir(chaveID int64) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	agora := l.agora() // dentro do mutex: os instantes nunca recuam entre chamadas
	l.limpar(agora)
	e, ok := l.porChave[chaveID]
	if !ok {
		e = &limiteChave{lim: rate.NewLimiter(l.taxa, l.rajada)}
		l.porChave[chaveID] = e
	}
	e.visto = agora
	r := e.lim.ReserveN(agora, 1)
	if espera := r.DelayFrom(agora); espera > 0 {
		r.CancelAt(agora)
		return false, espera
	}
	return true, 0
}

// limpar apaga, no máximo uma vez por limpezaLimites, os limitadores
// parados há mais que o tempo de encher a rajada.
func (l *limitador) limpar(agora time.Time) {
	if agora.Sub(l.limpeza) < limpezaLimites && !agora.Before(l.limpeza) {
		return
	}
	l.limpeza = agora
	for id, e := range l.porChave {
		if agora.Sub(e.visto) >= l.ocioso {
			delete(l.porChave, id)
		}
	}
}

// tamanho é quantas chaves têm limitador (testes).
func (l *limitador) tamanho() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.porChave)
}

// segundosRetry é o Retry-After em segundos inteiros, arredondado para
// cima (nunca 0).
func segundosRetry(d time.Duration) int {
	return max(1, int(math.Ceil(d.Seconds())))
}
