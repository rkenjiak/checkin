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
