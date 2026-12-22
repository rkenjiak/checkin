package store

import (
	"errors"
	"testing"
)

func TestViolaUnicidadeReconheceErroDoLibSQL(t *testing.T) {
	// Formato devolvido pelo libsql-client-go (só texto, sem código tipado).
	err := errors.New("failed to execute SQL: INSERT ...\nerror code SQLITE_CONSTRAINT_UNIQUE: UNIQUE constraint failed: atividades.usuario_id, atividades.nome")
	if !violaUnicidade(err) {
		t.Error("deveria reconhecer a violação de UNIQUE do libSQL")
	}
	if violaUnicidade(errors.New("NOT NULL constraint failed: atividades.nome")) || violaUnicidade(nil) {
		t.Error("não deveria confundir outros erros")
	}
}

// A mesma tabela está em internal/config (TestBancoRemoto): os dois pacotes têm
// de concordar sobre o que é banco remoto.
func TestEhURLRemota(t *testing.T) {
	for banco, quero := range map[string]bool{
		"libsql://checkin-eu.turso.io": true,
		"https://checkin-eu.turso.io":  true,
		"http://127.0.0.1:8080":        true,
		"wss://checkin-eu.turso.io":    true,
		"ws://127.0.0.1:8080":          true,
		"data/checkin.db":              false,
		"/tmp/libsql://x.db":           false,
		"file:checkin.db":              false,
		"libsql:checkin.db":            false,
		":memory:":                     false,
		"":                             false,
	} {
		if got := ehURLRemota(banco); got != quero {
			t.Errorf("ehURLRemota(%q) = %v, quero %v", banco, got, quero)
		}
	}
}
