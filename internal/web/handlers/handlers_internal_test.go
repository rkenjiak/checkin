package handlers

import "testing"

func TestComAviso(t *testing.T) {
	casos := []struct{ destino, quero string }{
		{"/atividades/1", "/atividades/1?aviso=meta-nova"},
		{"/atividades?filtro=x", "/atividades?filtro=x&aviso=meta-nova"},
	}
	for _, c := range casos {
		if got := comAviso(c.destino, avisoMetaNova); got != c.quero {
			t.Errorf("comAviso(%q) = %q, quero %q", c.destino, got, c.quero)
		}
	}
}
