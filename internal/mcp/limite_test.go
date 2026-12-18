package mcp

import (
	"testing"
	"time"
)

func TestLimitador(t *testing.T) {
	agora := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
	l := novoLimitador(30, 10, func() time.Time { return agora })
	if l.ocioso != 20*time.Second {
		t.Fatalf("ocioso = %v, quero 20s (rajada de 10 a 1 req/2 s)", l.ocioso)
	}
	for i := range 10 {
		if ok, _ := l.permitir(1); !ok {
			t.Fatalf("requisição %d da rajada recusada", i+1)
		}
	}
	ok, espera := l.permitir(1)
	if ok || espera != 2*time.Second || segundosRetry(espera) != 2 {
		t.Fatalf("11ª: ok=%v espera=%v, quero recusa com 2 s", ok, espera)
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
	for i := range 10 {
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
