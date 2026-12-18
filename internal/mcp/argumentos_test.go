package mcp

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestLerArgumentos(t *testing.T) {
	for _, c := range []struct {
		bruto string
		erro  string // mensagem esperada; "" = aceito
	}{
		{``, ""},
		{`null`, ""},
		{`{}`, ""},
		{` {"valor": 1.50 , "data": null} `, ""},
		{`{"valor":1,"valor":2}`, "Campo repetido: valor."},
		{`{"valor":1,"\u0076alor":2}`, "Campo repetido: valor."}, // escape Unicode é a mesma chave
		{`{"valor":null,"valor":1}`, "Campo repetido: valor."},   // null não abre brecha
		{`{"valor":1} {"valor":2}`, "Os argumentos precisam ser um objeto JSON."},
		{`{"valor":1} x`, "Os argumentos precisam ser um objeto JSON."},
		{`[1]`, "Os argumentos precisam ser um objeto JSON."},
		{`"x"`, "Os argumentos precisam ser um objeto JSON."},
		{`{"valor":}`, "Os argumentos precisam ser um objeto JSON."},
		{`{"outro":1}`, "Campo desconhecido: outro. Aceitos: valor, data."},
	} {
		args, err := lerArgumentos(json.RawMessage(c.bruto), "valor", "data")
		var e erroTool
		switch {
		case c.erro == "" && err != nil:
			t.Errorf("%q: %v", c.bruto, err)
		case c.erro != "" && (!errors.As(err, &e) || e.Codigo != codigoValorInvalido || e.Mensagem != c.erro):
			t.Errorf("%q: %v, quero VALOR_INVALIDO %q", c.bruto, err, c.erro)
		}
		if c.bruto == ` {"valor": 1.50 , "data": null} ` && (string(args["valor"]) != "1.50" || args.tem("data")) {
			t.Errorf("literal preservado/null como ausente: %v", args)
		}
	}
}
