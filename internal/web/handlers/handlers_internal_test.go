package handlers

import "testing"

func TestComAviso(t *testing.T) {
	casos := []struct{ destino, quero string }{
		{"/atividades/1", "/atividades/1?aviso=meta-nova"},
		{"/atividades?filtro=x", "/atividades?aviso=meta-nova&filtro=x"},
		// Um aviso anterior é substituído, não duplicado.
		{"/?aviso=registrado-2026-12-14", "/?aviso=meta-nova"},
	}
	for _, c := range casos {
		if got := comAviso(c.destino, avisoMetaNova); got != c.quero {
			t.Errorf("comAviso(%q) = %q, quero %q", c.destino, got, c.quero)
		}
	}
}
