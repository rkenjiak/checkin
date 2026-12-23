package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"slices"
	"strings"
	"time"

	"checkin/internal/domain"
	"checkin/internal/store/db"
)

// Baixar meus dados (/conta/dados): tudo o que o banco guarda de um usuário,
// em 3 consultas e sem transação (o Turso não tem a interativa).

// erroExportacao diz em que etapa a leitura falhou, sem o texto da causa: um
// erro de leitura ou de conversão pode citar o próprio dado, e o que é
// exportado nunca vai para o log. A causa continua acessível por errors.Is/As.
type erroExportacao struct {
	Etapa string
	causa error
}

func (e *erroExportacao) Error() string {
	s := "exportar dados: " + e.Etapa
	switch {
	case e.causa == nil:
		return s
	case errors.Is(e.causa, context.DeadlineExceeded):
		return s + ": prazo esgotado"
	case errors.Is(e.causa, context.Canceled):
		return s + ": pedido cancelado"
	case errors.Is(e.causa, domain.ErrNaoEncontrado):
		return s + ": não encontrada"
	case strings.Contains(e.causa.Error(), "Response is too large"):
		return s + ": resposta acima do limite do servidor libSQL"
	}
	return fmt.Sprintf("%s (%T)", s, e.causa)
}

func (e *erroExportacao) Unwrap() error { return e.causa }

func erroExportar(etapa string, causa error) error {
	return &erroExportacao{Etapa: etapa, causa: causa}
}

// ContaExportada é a linha de usuarios, sem o id.
type ContaExportada struct {
	Nome         string
	Email        string
	CriadaEm     time.Time
	AtualizadaEm time.Time
	UltimoLogin  time.Time // zero = nunca entrou com Google
}

// CheckinExportado é uma linha de checkins_dia; valor 0 = sem registro.
type CheckinExportado struct {
	Data         domain.Data
	Valor        domain.Centesimos
	AtualizadoEm time.Time // em segundos
}

// AtividadeExportada é uma atividade com todo o histórico dela.
type AtividadeExportada struct {
	domain.Atividade
	MetasAnteriores []domain.VersaoMeta // por desde, id
	Checkins        []CheckinExportado  // por data
}

// DadosExportados é o que LerDadosUsuario leu do banco.
type DadosExportados struct {
	Conta      ContaExportada
	Chaves     []domain.ChaveConexao // só nome, escopo e datas; mais novas primeiro
	atividades []db.ExportarAtividadesRow
}

// LerDadosUsuario lê tudo de um usuário: a conta, as atividades (com metas
// anteriores e check-ins) e as chaves de conexão. Conta inexistente é erro
// (domain.ErrNaoEncontrado). Os erros são
// *erroExportacao: não citam o conteúdo lido.
func (s *Store) LerDadosUsuario(ctx context.Context, usuarioID int64) (*DadosExportados, error) {
	c, err := s.q.ExportarConta(ctx, usuarioID)
	if errors.Is(err, sql.ErrNoRows) {
		err = domain.ErrNaoEncontrado
	}
	if err != nil {
		return nil, erroExportar("ler a conta", err)
	}
	atividades, err := s.q.ExportarAtividades(ctx, usuarioID)
	if err != nil {
		return nil, erroExportar("ler as atividades", err)
	}
	tokens, err := s.q.ExportarTokensAPI(ctx, usuarioID)
	if err != nil {
		return nil, erroExportar("ler as chaves", err)
	}

	d := &DadosExportados{
		Conta: ContaExportada{
			Nome: c.Nome, Email: c.Email,
			CriadaEm: deMs(c.CriadoEm), AtualizadaEm: deMs(c.AtualizadoEm),
		},
		Chaves:     make([]domain.ChaveConexao, len(tokens)),
		atividades: atividades,
	}
	if c.UltimoLoginEm.Valid {
		d.Conta.UltimoLogin = deMs(c.UltimoLoginEm.Int64)
	}
	for i, t := range tokens {
		d.Chaves[i] = chaveDe(0, usuarioID, t.Nome, "", t.Escopo, t.ExpiraEm, t.UltimoUsoEm, t.CriadoEm)
	}
	return d, nil
}

// Atividades converte uma atividade por vez, por nome_chave e id, e solta a
// linha lida em seguida: com 100 atividades e 10 anos, só um histórico fica
// aberto na memória. Só dá para percorrer uma vez. Para no primeiro erro.
func (d *DadosExportados) Atividades() iter.Seq2[AtividadeExportada, error] {
	return func(yield func(AtividadeExportada, error) bool) {
		linhas := d.atividades
		d.atividades = nil
		for i := range linhas {
			a, err := paraAtividadeExportada(linhas[i])
			linhas[i] = db.ExportarAtividadesRow{}
			if !yield(a, err) || err != nil {
				return
			}
		}
	}
}

func paraAtividadeExportada(l db.ExportarAtividadesRow) (AtividadeExportada, error) {
	a, err := paraAtividade(l.Atividade)
	if err != nil {
		return AtividadeExportada{}, erroExportar("converter uma atividade", err)
	}
	metas, err := lerMetasJSON(a.ID, l.MetasAnteriores)
	if err != nil {
		return AtividadeExportada{}, erroExportar("converter as metas anteriores", err)
	}
	checkins, err := lerCheckinsExportados(l.Checkins)
	if err != nil {
		return AtividadeExportada{}, erroExportar("converter os check-ins", err)
	}
	return AtividadeExportada{Atividade: a, MetasAnteriores: metas, Checkins: checkins}, nil
}

var errFormatoCheckins = errors.New("check-ins fora do formato")

// inicioCheckins é o dia 0 da coluna checkins de ExportarAtividades.
var inicioCheckins = domain.NovaData(2000, time.January, 1)

// lerCheckinsExportados lê a coluna checkins de ExportarAtividades: [[dias
// desde inicioCheckins, valor, segundos desde a meia-noite UTC do dia], ...].
// Vai token a token: uma cópia por célula (como em lerRegistrosJSON) custaria
// centenas de MB num histórico grande.
func lerCheckinsExportados(s string) ([]CheckinExportado, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var erro error
	token := func() json.Token {
		if erro != nil {
			return nil
		}
		var t json.Token
		t, erro = dec.Token()
		return t
	}
	delim := func(quero json.Delim) {
		if t := token(); erro == nil && t != quero {
			erro = errFormatoCheckins
		}
	}
	inteiro := func() int64 {
		n, ok := token().(json.Number)
		if erro != nil {
			return 0
		}
		if !ok {
			erro = errFormatoCheckins
			return 0
		}
		var v int64
		v, erro = n.Int64()
		return v
	}

	// "],[" aparece uma vez entre cada par de linhas.
	out := make([]CheckinExportado, 0, strings.Count(s, "],[")+1)
	delim('[')
	for erro == nil && dec.More() {
		delim('[')
		dias, valor, segundos := inteiro(), inteiro(), inteiro()
		delim(']')
		if erro != nil {
			break
		}
		data := inicioCheckins.SomarDias(int(dias))
		out = append(out, CheckinExportado{
			Data:         data,
			Valor:        domain.Centesimos(valor),
			AtualizadoEm: time.Date(data.Ano(), data.Mes(), data.Dia(), 0, 0, int(segundos), 0, time.UTC),
		})
	}
	delim(']')
	if erro != nil {
		return nil, erro
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errFormatoCheckins
	}
	// json_group_array não garante a ordem.
	slices.SortFunc(out, func(a, b CheckinExportado) int {
		switch {
		case a.Data.Antes(b.Data):
			return -1
		case b.Data.Antes(a.Data):
			return 1
		}
		return 0
	})
	return out, nil
}
