package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"time"

	"checkin/internal/domain"
	"checkin/internal/formato"
	"checkin/internal/store"
)

// Baixar meus dados: o arquivo JSON com tudo o que o app guarda de uma pessoa.
// O formato está em docs/ARQUITETURA.md › Baixar meus dados. Mudança que
// quebre quem lê o arquivo sobe versaoFormatoDados.
const (
	formatoDados       = "checkin-dados"
	versaoFormatoDados = 1
)

// ExportarDados escreve em w o arquivo do usuário e devolve o instante de
// exportado_em, capturado depois de ler o banco. São 3 consultas, qualquer que
// seja o histórico. Com erro, o que já foi para w está incompleto: quem chama
// descarta. O erro não traz o conteúdo lido (store.LerDadosUsuario).
func (s *Servico) ExportarDados(ctx context.Context, usuarioID int64, w io.Writer) (time.Time, error) {
	d, err := s.store.LerDadosUsuario(ctx, usuarioID)
	if err != nil {
		return time.Time{}, err
	}
	agora := s.agora()

	e := escritorDados{w: bufio.NewWriterSize(w, 32<<10)}
	e.texto("{")
	e.campo("\n  ", "formato", formatoDados)
	e.campo(",\n  ", "versao_formato", versaoFormatoDados)
	e.campo(",\n  ", "exportado_em", instante(agora))
	e.campo(",\n  ", "fuso", domain.Fuso.String())
	e.texto(",\n  \"conta\": {")
	e.campo("\n    ", "nome", d.Conta.Nome)
	e.campo(",\n    ", "email", d.Conta.Email)
	e.campo(",\n    ", "criada_em", instante(d.Conta.CriadaEm))
	e.campo(",\n    ", "atualizada_em", instante(d.Conta.AtualizadaEm))
	e.campo(",\n    ", "ultimo_login_em", instante(d.Conta.UltimoLogin))
	e.texto("\n  },\n  \"atividades\": [")
	sep := "\n    "
	for a, err := range d.Atividades() {
		if err != nil {
			return time.Time{}, err
		}
		if err := ctx.Err(); err != nil {
			return time.Time{}, err
		}
		e.texto(sep)
		e.atividade(a)
		sep = ",\n    "
	}
	e.fecharLista(sep != "\n    ", "\n  ")
	e.texto(",\n  \"chaves_assistentes\": [")
	for i, c := range d.Chaves {
		e.item(i, "\n    ", chaveJSON{
			Nome: c.Nome, Permissao: c.Escopo, CriadaEm: instante(c.CriadaEm),
			ExpiraEm: instante(c.ExpiraEm), UltimoUsoEm: instante(c.UltimoUso),
		})
	}
	e.fecharLista(len(d.Chaves) > 0, "\n  ")
	e.texto("\n}\n")
	if e.err != nil {
		return time.Time{}, e.err
	}
	return agora, e.w.Flush()
}

type chaveJSON struct {
	Nome        string             `json:"nome"`
	Permissao   domain.EscopoChave `json:"permissao"`
	CriadaEm    instante           `json:"criada_em"`
	ExpiraEm    instante           `json:"expira_em"`
	UltimoUsoEm instante           `json:"ultimo_uso_em"`
}

// metaAnteriorJSON é uma meta que já valeu. Ate é o ÚLTIMO dia em que ela
// valeu, como na tela; no banco e no MCP, é o dia em que a seguinte começou.
type metaAnteriorJSON struct {
	Desde dia          `json:"desde"`
	Ate   dia          `json:"ate"`
	Meta  formato.Meta `json:"meta"`
}

// instante vai para o JSON em RFC 3339, em segundos, no fuso de São Paulo; o
// zero é null.
type instante time.Time

func (i instante) MarshalJSON() ([]byte, error) { return i.anexar(nil), nil }

func (i instante) anexar(b []byte) []byte {
	t := time.Time(i)
	if t.IsZero() {
		return append(b, "null"...)
	}
	b = append(b, '"')
	b = t.In(domain.Fuso).AppendFormat(b, time.RFC3339)
	return append(b, '"')
}

// dia vai para o JSON em AAAA-MM-DD; o zero é null.
type dia domain.Data

func (d dia) MarshalJSON() ([]byte, error) { return d.anexar(nil), nil }

func (d dia) anexar(b []byte) []byte {
	if domain.Data(d).Zero() {
		return append(b, "null"...)
	}
	b = append(b, '"')
	b = append(b, domain.Data(d).String()...)
	return append(b, '"')
}

// escritorDados monta o arquivo aos poucos, para uma pessoa conseguir ler: um
// campo por linha e cada check-in, meta anterior e chave na sua linha. Guarda
// o primeiro erro.
type escritorDados struct {
	w     *bufio.Writer
	linha []byte // reaproveitada entre os check-ins
	err   error
}

func (e *escritorDados) texto(s string) {
	if e.err == nil {
		_, e.err = e.w.WriteString(s)
	}
}

// valor escreve v em JSON numa linha só, sem escapar < > &.
func (e *escritorDados) valor(v any) {
	if e.err != nil {
		return
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if e.err = enc.Encode(v); e.err == nil {
		_, e.err = e.w.Write(espacar(bytes.TrimSuffix(b.Bytes(), []byte("\n"))))
	}
}

func (e *escritorDados) campo(antes, nome string, v any) {
	e.texto(antes + `"` + nome + `": `)
	e.valor(v)
}

// item escreve o i-ésimo elemento de uma lista, na própria linha.
func (e *escritorDados) item(i int, recuo string, v any) {
	if i > 0 {
		e.texto(",")
	}
	e.texto(recuo)
	e.valor(v)
}

// fecharLista fecha o "[": na mesma linha se a lista é vazia.
func (e *escritorDados) fecharLista(temItens bool, recuo string) {
	if temItens {
		e.texto(recuo)
	}
	e.texto("]")
}

func (e *escritorDados) atividade(a store.AtividadeExportada) {
	const c, item = ",\n      ", "\n        "
	e.texto("{")
	e.campo("\n      ", "id", a.ID)
	e.campo(c, "nome", a.Nome)
	e.campo(c, "descricao", a.Descricao)
	e.campo(c, "tipo", a.Tipo)
	e.campo(c, "unidade", formato.Unidade(a.Atividade))
	e.campo(c, "valores_rapidos", formato.ValoresRapidos(a.Atividade))
	e.campo(c, "cor", a.Cor)
	e.campo(c, "meta", formato.MetaDe(a.Meta()))
	e.campo(c, "meta_desde", dia(a.MetaDesde))
	e.campo(c, "sequencia_desde", dia(a.SequenciaDesde))
	e.campo(c, "arquivada_em", instante(a.ArquivadaEm))
	e.campo(c, "criada_em", instante(a.CriadoEm))
	e.campo(c, "atualizada_em", instante(a.AtualizadoEm))
	e.texto(c + `"metas_anteriores": [`)
	for i, m := range a.MetasAnteriores {
		e.item(i, item, metaAnteriorJSON{Desde: dia(m.Desde), Ate: dia(m.Ate.SomarDias(-1)), Meta: formato.MetaDe(m.Meta)})
	}
	e.fecharLista(len(a.MetasAnteriores) > 0, "\n      ")
	e.texto(c + `"checkins": [`)
	for i, k := range a.Checkins {
		if i > 0 {
			e.texto(",")
		}
		e.checkin(item, a.Tipo, k)
	}
	e.fecharLista(len(a.Checkins) > 0, "\n      ")
	e.texto("\n    }")
}

// checkin é o caminho quente (centenas de milhares de linhas): sem reflexão.
func (e *escritorDados) checkin(recuo string, t domain.TipoRegistro, k store.CheckinExportado) {
	if e.err != nil {
		return
	}
	b := append(e.linha[:0], recuo...)
	b = append(b, `{"data": `...)
	b = dia(k.Data).anexar(b)
	b = append(b, `, "valor": `...)
	switch {
	case t != domain.TipoSimNao:
		b = formato.Numero(k.Valor).Anexar(b)
	case k.Valor >= domain.ValorFeito:
		b = append(b, "true"...)
	default:
		b = append(b, "false"...)
	}
	b = append(b, `, "atualizado_em": `...)
	b = instante(k.AtualizadoEm).anexar(b)
	b = append(b, '}')
	e.linha = b
	_, e.err = e.w.Write(b)
}

// espacar põe um espaço depois de cada ":" e "," fora de texto.
func espacar(b []byte) []byte {
	out := make([]byte, 0, len(b)+16)
	emTexto := false
	for i := 0; i < len(b); i++ {
		out = append(out, b[i])
		switch {
		case emTexto && b[i] == '\\': // o próximo faz parte do escape
			i++
			out = append(out, b[i])
		case b[i] == '"':
			emTexto = !emTexto
		case !emTexto && (b[i] == ':' || b[i] == ','):
			out = append(out, ' ')
		}
	}
	return out
}
