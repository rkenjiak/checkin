package mcp

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLimitador(t *testing.T) {
	agora := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	l := novoLimitador(30, 20, func() time.Time { return agora })
	if l.ocioso != 40*time.Second {
		t.Fatalf("ocioso = %v, quero 40s (rajada de 20 a 1 req/2 s)", l.ocioso)
	}
	for i := range 20 {
		if ok, _ := l.permitir(1); !ok {
			t.Fatalf("requisição %d da rajada recusada", i+1)
		}
	}
	ok, espera := l.permitir(1)
	if ok || espera != 2*time.Second || segundosRetry(espera) != 2 {
		t.Fatalf("21ª: ok=%v espera=%v, quero recusa com 2 s", ok, espera)
	}
	// A recusa não consome: depois de 2 s cabe exatamente uma.
	if ok, _ := l.permitir(2); !ok {
		t.Fatal("outra chave sofreu o limite da primeira")
	}
	agora = agora.Add(2 * time.Second)
	if ok, _ := l.permitir(1); !ok {
		t.Fatal("depois de 2 s, recusada")
	}
	if ok, _ := l.permitir(1); ok {
		t.Fatal("depois de 2 s, coube mais de uma")
	}

	// Ociosos somem na varredura seguinte (≥ 1 min depois da anterior); a
	// chave que voltou recomeça com a rajada cheia.
	agora = agora.Add(time.Minute)
	if ok, _ := l.permitir(3); !ok {
		t.Fatal("chave nova recusada")
	}
	if n := l.tamanho(); n != 1 {
		t.Errorf("limitadores depois da limpeza = %d, quero 1 (só a chave 3)", n)
	}
	for i := range 20 {
		if ok, _ := l.permitir(1); !ok {
			t.Fatalf("chave 1 depois de ociosa: requisição %d recusada", i+1)
		}
	}
}

func TestSegundosRetry(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		quer int
	}{{time.Millisecond, 1}, {time.Second, 1}, {1500 * time.Millisecond, 2}, {2 * time.Second, 2}} {
		if got := segundosRetry(c.d); got != c.quer {
			t.Errorf("segundosRetry(%v) = %d, quero %d", c.d, got, c.quer)
		}
	}
}

// Várias chaves em paralelo com o relógio avançando (rode com -race): o
// relógio é lido dentro do mutex, então a limpeza nunca vê o tempo recuar,
// e nenhuma chave passa da rajada mais o que o tempo repôs.
func TestLimitadorConcorrente(t *testing.T) {
	inicio := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	var passos atomic.Int64
	agora := func() time.Time { return inicio.Add(time.Duration(passos.Add(1)) * time.Millisecond) }
	l := novoLimitador(30, 20, agora)
	const chaves, porChave = 8, 200
	var aceitas [chaves]atomic.Int64
	var wg sync.WaitGroup
	for c := range chaves {
		for range 4 {
			wg.Go(func() {
				for range porChave / 4 {
					if ok, _ := l.permitir(int64(c)); ok {
						aceitas[c].Add(1)
					}
				}
			})
		}
	}
	wg.Wait()
	// No máximo 1600 ms se passaram (1 ms por leitura): cabem a rajada e
	// no máximo 1 reposição (1 a cada 2 s).
	for c := range chaves {
		if n := aceitas[c].Load(); n < 20 || n > 21 {
			t.Errorf("chave %d: %d aceitas, quero 20 ou 21", c, n)
		}
	}
	if l.limpeza.After(inicio.Add(time.Duration(passos.Load()) * time.Millisecond)) {
		t.Errorf("limpeza no futuro: %v", l.limpeza)
	}
}

// Com o relógio andando 1 s por leitura, a varredura de ociosos roda várias
// vezes em concorrência com permitir (rode com -race). Os limitadores podem
// ser apagados e recriados no meio, então só se confere a limpeza.
func TestLimitadorConcorrenteVarreduras(t *testing.T) {
	inicio := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	var passos atomic.Int64
	agora := func() time.Time { return inicio.Add(time.Duration(passos.Add(1)) * time.Second) }
	l := novoLimitador(30, 20, agora)
	var wg sync.WaitGroup
	for c := range 8 {
		for range 4 {
			wg.Go(func() {
				for range 50 {
					l.permitir(int64(c))
				}
			})
		}
	}
	wg.Wait()
	fim := inicio.Add(time.Duration(passos.Load()) * time.Second)
	if l.limpeza.After(fim.Add(limpezaLimites)) || !l.limpeza.After(inicio.Add(limpezaLimites)) {
		t.Errorf("limpeza = %v, quero varreduras recorrentes até %v", l.limpeza, fim)
	}
}
