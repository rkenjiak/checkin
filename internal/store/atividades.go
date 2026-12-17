package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"checkin/internal/domain"
	"checkin/internal/store/db"
)

func paraAtividade(a db.Atividade) (domain.Atividade, error) {
	valores, err := domain.LerValoresRapidos(a.ValoresRapidos)
	if err != nil {
		return domain.Atividade{}, fmt.Errorf("atividade %d: %w", a.ID, err)
	}
	metaDesde, err := domain.ParseData(a.MetaDesde)
	if err != nil {
		return domain.Atividade{}, fmt.Errorf("atividade %d: meta_desde: %w", a.ID, err)
	}
	var sequenciaDesde domain.Data
	if a.SequenciaDesde.Valid {
		if sequenciaDesde, err = domain.ParseData(a.SequenciaDesde.String); err != nil {
			return domain.Atividade{}, fmt.Errorf("atividade %d: sequencia_desde: %w", a.ID, err)
		}
	}
	var arquivadaEm time.Time
	if a.ArquivadaEm.Valid {
		arquivadaEm = deMs(a.ArquivadaEm.Int64)
	}
	return domain.Atividade{
		ID:             a.ID,
		UsuarioID:      a.UsuarioID,
		Nome:           a.Nome,
		Descricao:      a.Descricao,
		Tipo:           domain.TipoRegistro(a.Tipo),
		Unidade:        a.Unidade,
		ValoresRapidos: valores,
		ModoMeta:       domain.ModoMeta(a.ModoMeta),
		AlvoDia:        domain.Centesimos(a.AlvoDia.Int64),
		VezesSemana:    int(a.VezesSemana.Int64),
		DiasSemana:     domain.DiasSemana(a.DiasSemana.Int64), //nolint:gosec // CHECK garante 1..127
		MetaDesde:      metaDesde,
		SequenciaDesde: sequenciaDesde,
		ArquivadaEm:    arquivadaEm,
		CriadoEm:       deMs(a.CriadoEm),
		AtualizadoEm:   deMs(a.AtualizadoEm),
	}, nil
}

// nulo converte zero em NULL (colunas que só valem para alguns tipos/modos).
func nulo[T ~int | ~int64 | ~uint8](v T) sql.NullInt64 {
	return sql.NullInt64{Int64: int64(v), Valid: v != 0}
}

// ListarAtividades devolve as atividades ativas (não arquivadas) do usuário,
// em ordem alfabética (sem diferenciar maiúsculas nem acentos).
func (s *Store) ListarAtividades(ctx context.Context, usuarioID int64) ([]domain.Atividade, error) {
	linhas, err := s.q.ListarAtividades(ctx, usuarioID)
	if err != nil {
		return nil, fmt.Errorf("listar atividades: %w", err)
	}
	out := make([]domain.Atividade, len(linhas))
	for i, l := range linhas {
		if out[i], err = paraAtividade(l); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ListarArquivadas devolve as atividades arquivadas do usuário, em ordem
// alfabética (como ListarAtividades).
func (s *Store) ListarArquivadas(ctx context.Context, usuarioID int64) ([]domain.Atividade, error) {
	linhas, err := s.q.ListarArquivadas(ctx, usuarioID)
	if err != nil {
		return nil, fmt.Errorf("listar arquivadas: %w", err)
	}
	out := make([]domain.Atividade, len(linhas))
	for i, l := range linhas {
		if out[i], err = paraAtividade(l); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ContarArquivadas é o n do link "Arquivadas (n)" em /atividades.
func (s *Store) ContarArquivadas(ctx context.Context, usuarioID int64) (int, error) {
	n, err := s.q.ContarArquivadas(ctx, usuarioID)
	if err != nil {
		return 0, fmt.Errorf("contar arquivadas: %w", err)
	}
	return int(n), nil
}

// ArquivarAtividade tira a atividade de uso sem apagar nada (RF-06).
// Idempotente: arquivar de novo mantém a data original.
func (s *Store) ArquivarAtividade(ctx context.Context, usuarioID, id int64) (domain.Atividade, error) {
	a, err := s.q.ArquivarAtividade(ctx, db.ArquivarAtividadeParams{ID: id, UsuarioID: usuarioID, Agora: s.agoraMs()})
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Atividade{}, domain.ErrNaoEncontrado
	}
	if err != nil {
		return domain.Atividade{}, fmt.Errorf("arquivar atividade %d: %w", id, err)
	}
	return paraAtividade(a)
}

// DesarquivarAtividade devolve a atividade ao uso. Idempotente.
func (s *Store) DesarquivarAtividade(ctx context.Context, usuarioID, id int64) (domain.Atividade, error) {
	a, err := s.q.DesarquivarAtividade(ctx, db.DesarquivarAtividadeParams{ID: id, UsuarioID: usuarioID, Agora: s.agoraMs()})
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Atividade{}, domain.ErrNaoEncontrado
	}
	if err != nil {
		return domain.Atividade{}, fmt.Errorf("desarquivar atividade %d: %w", id, err)
	}
	return paraAtividade(a)
}

// nomeDuplicado traduz a violação do UNIQUE (usuario_id, nome_chave): se o
// nome é de uma arquivada, ErrNomeArquivado (o formulário leva a Arquivadas).
func (s *Store) nomeDuplicado(ctx context.Context, usuarioID int64, chave string) error {
	n, err := s.q.NomeArquivado(ctx, db.NomeArquivadoParams{UsuarioID: usuarioID, NomeChave: chave})
	if err != nil {
		return fmt.Errorf("nome duplicado: %w", err)
	}
	if n > 0 {
		return domain.ErrNomeArquivado
	}
	return domain.ErrNomeDuplicado
}

// ObterAtividade devolve domain.ErrNaoEncontrado se a atividade não existir
// ou for de outro usuário.
func (s *Store) ObterAtividade(ctx context.Context, usuarioID, id int64) (domain.Atividade, error) {
	a, err := s.q.ObterAtividade(ctx, db.ObterAtividadeParams{ID: id, UsuarioID: usuarioID})
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Atividade{}, domain.ErrNaoEncontrado
	}
	if err != nil {
		return domain.Atividade{}, fmt.Errorf("obter atividade %d: %w", id, err)
	}
	return paraAtividade(a)
}

// ObterAtividadeComMetas é o ObterAtividade com as versões anteriores da
// meta (como ListarMetasAnteriores), numa consulta só: o check-in com htmx
// avalia a sequência da atividade com a meta da época (RN-14, RN-15) sem
// passar do orçamento de consultas (RNF-04).
func (s *Store) ObterAtividadeComMetas(ctx context.Context, usuarioID, id int64) (domain.Atividade, []domain.VersaoMeta, error) {
	l, err := s.q.ObterAtividadeComMetas(ctx, db.ObterAtividadeComMetasParams{ID: id, UsuarioID: usuarioID})
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Atividade{}, nil, domain.ErrNaoEncontrado
	}
	if err != nil {
		return domain.Atividade{}, nil, fmt.Errorf("obter atividade %d: %w", id, err)
	}
	a, err := paraAtividade(l.Atividade)
	if err != nil {
		return domain.Atividade{}, nil, err
	}
	metas, err := lerMetasJSON(id, l.MetasAnteriores)
	if err != nil {
		return domain.Atividade{}, nil, err
	}
	return a, metas, nil
}

// lerMetasJSON lê a coluna metas_anteriores de ObterAtividadeComMetas:
// [[desde, ate, modo_meta, alvo_dia, vezes_semana, dias_semana], ...], com
// null nas colunas que não valem no modo.
func lerMetasJSON(id int64, s string) ([]domain.VersaoMeta, error) {
	var linhas [][6]json.RawMessage
	if err := json.Unmarshal([]byte(s), &linhas); err != nil {
		return nil, fmt.Errorf("metas anteriores da atividade %d: %w", id, err)
	}
	out := make([]domain.VersaoMeta, len(linhas))
	for i, l := range linhas {
		m := db.MetaAnterior{AtividadeID: id}
		var alvo, vezes, dias *int64
		if err := errors.Join(
			json.Unmarshal(l[0], &m.Desde), json.Unmarshal(l[1], &m.Ate), json.Unmarshal(l[2], &m.ModoMeta),
			json.Unmarshal(l[3], &alvo), json.Unmarshal(l[4], &vezes), json.Unmarshal(l[5], &dias),
		); err != nil {
			return nil, fmt.Errorf("metas anteriores da atividade %d: %w", id, err)
		}
		m.AlvoDia, m.VezesSemana, m.DiasSemana = deNulo(alvo), deNulo(vezes), deNulo(dias)
		var err error
		if out[i], err = paraVersaoMeta(m); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func deNulo(v *int64) sql.NullInt64 {
	if v == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *v, Valid: true}
}

// CriarAtividade grava uma atividade já validada. A contagem do limite e a
// inserção são um comando só (INSERT ... SELECT ... WHERE), atômico sem
// transação: requisições simultâneas não furam o limite, e funciona no Turso
// por HTTP, que não tem transação interativa. A meta passa a valer em hoje
// (data de São Paulo, calculada pelo handler).
func (s *Store) CriarAtividade(ctx context.Context, usuarioID int64, d domain.DadosAtividade, hoje domain.Data) (domain.Atividade, error) {
	criada, err := s.q.CriarAtividade(ctx, db.CriarAtividadeParams{
		UsuarioID:      usuarioID,
		Nome:           d.Nome,
		NomeChave:      d.NomeChave,
		Descricao:      d.Descricao,
		Tipo:           string(d.Tipo),
		Unidade:        d.Unidade,
		ValoresRapidos: d.ValoresRapidos.Serializar(),
		ModoMeta:       string(d.ModoMeta),
		AlvoDia:        nulo(d.AlvoDia),
		VezesSemana:    nulo(d.VezesSemana),
		DiasSemana:     nulo(d.DiasSemana),
		MetaDesde:      hoje.String(),
		Agora:          s.agoraMs(),
		Limite:         domain.MaxAtividadesPorUsuario,
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return domain.Atividade{}, domain.ErrLimiteAtividades
	case violaUnicidade(err):
		return domain.Atividade{}, s.nomeDuplicado(ctx, usuarioID, d.NomeChave)
	case err != nil:
		return domain.Atividade{}, fmt.Errorf("criar atividade: %w", err)
	}
	return paraAtividade(criada)
}

// AtualizarAtividade substitui os dados de uma atividade do usuário num
// UPDATE só, sem transação (funciona no Turso por HTTP). O próprio SQL compara
// com os valores antigos (RN-13, RN-18):
//   - se modo, alvo, X ou dias mudaram, meta_desde = hoje e o trigger
//     guarda_meta_anterior grava a meta anterior em metas_anteriores (se
//     meta_desde já era hoje, só sobrescreve: nenhuma versão nova);
//   - se o modo mudou, sequencia_desde = hoje (a sequência recomeça);
//   - nome, descrição, tipo, unidade e valores rápidos não mexem em nenhuma das
//     duas;
//   - o tipo só muda se nenhum dia tiver valor > 0 (RN-11): a guarda fica no
//     WHERE, então com registros nada muda (domain.ErrTipoComRegistros).
//
// hoje é a data de São Paulo, calculada pelo handler. Arquivada é somente
// leitura: domain.ErrAtividadeArquivada.
func (s *Store) AtualizarAtividade(ctx context.Context, usuarioID, id int64, d domain.DadosAtividade, hoje domain.Data) (domain.Atividade, error) {
	a, err := s.q.AtualizarAtividade(ctx, db.AtualizarAtividadeParams{
		ID:             id,
		UsuarioID:      usuarioID,
		Nome:           d.Nome,
		NomeChave:      d.NomeChave,
		Descricao:      d.Descricao,
		Tipo:           string(d.Tipo),
		Unidade:        d.Unidade,
		ValoresRapidos: d.ValoresRapidos.Serializar(),
		ModoMeta:       string(d.ModoMeta),
		AlvoDia:        nulo(d.AlvoDia),
		VezesSemana:    nulo(d.VezesSemana),
		DiasSemana:     nulo(d.DiasSemana),
		Hoje:           hoje.String(),
		Agora:          s.agoraMs(),
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return domain.Atividade{}, s.porQueNaoAtualizou(ctx, usuarioID, id, d.Tipo)
	case violaUnicidade(err):
		return domain.Atividade{}, s.nomeDuplicado(ctx, usuarioID, d.NomeChave)
	case err != nil:
		return domain.Atividade{}, fmt.Errorf("atualizar atividade %d: %w", id, err)
	}
	return paraAtividade(a)
}

// ListarMetasAnteriores devolve as versões anteriores da meta de uma
// atividade do usuário (vazio se nunca mudou ou se for de outro usuário), da
// mais antiga à mais recente, no formato que domain.MetaVigente espera.
func (s *Store) ListarMetasAnteriores(ctx context.Context, usuarioID, atividadeID int64) ([]domain.VersaoMeta, error) {
	linhas, err := s.q.ListarMetasAnteriores(ctx, db.ListarMetasAnterioresParams{AtividadeID: atividadeID, UsuarioID: usuarioID})
	if err != nil {
		return nil, fmt.Errorf("listar metas anteriores da atividade %d: %w", atividadeID, err)
	}
	out := make([]domain.VersaoMeta, len(linhas))
	for i, l := range linhas {
		if out[i], err = paraVersaoMeta(l); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ListarMetasAnterioresAtivas devolve as versões anteriores da meta de todas
// as atividades ativas do usuário, por atividade (só as que já mudaram de
// meta), da mais antiga à mais recente: a 3ª consulta da Hoje, sem N+1
// (RNF-04).
func (s *Store) ListarMetasAnterioresAtivas(ctx context.Context, usuarioID int64) (map[int64][]domain.VersaoMeta, error) {
	linhas, err := s.q.ListarMetasAnterioresAtivas(ctx, usuarioID)
	if err != nil {
		return nil, fmt.Errorf("listar metas anteriores do usuário %d: %w", usuarioID, err)
	}
	out := make(map[int64][]domain.VersaoMeta)
	for _, l := range linhas {
		v, err := paraVersaoMeta(l)
		if err != nil {
			return nil, err
		}
		out[l.AtividadeID] = append(out[l.AtividadeID], v)
	}
	return out, nil
}

func paraVersaoMeta(m db.MetaAnterior) (domain.VersaoMeta, error) {
	desde, err := domain.ParseData(m.Desde)
	if err != nil {
		return domain.VersaoMeta{}, fmt.Errorf("meta anterior %d: desde: %w", m.ID, err)
	}
	ate, err := domain.ParseData(m.Ate)
	if err != nil {
		return domain.VersaoMeta{}, fmt.Errorf("meta anterior %d: ate: %w", m.ID, err)
	}
	return domain.VersaoMeta{
		Meta: domain.Meta{
			Modo:        domain.ModoMeta(m.ModoMeta),
			AlvoDia:     domain.Centesimos(m.AlvoDia.Int64),
			VezesSemana: int(m.VezesSemana.Int64),
			DiasSemana:  domain.DiasSemana(m.DiasSemana.Int64), //nolint:gosec // CHECK da atividade garante 1..127
		},
		Desde: desde,
		Ate:   ate,
	}, nil
}

// porQueNaoAtualizou distingue, depois de um UPDATE sem linhas, a atividade
// inexistente (ou de outro usuário), a arquivada e a troca de tipo com
// registros (RN-11).
func (s *Store) porQueNaoAtualizou(ctx context.Context, usuarioID, id int64, tipo domain.TipoRegistro) error {
	a, err := s.ObterAtividade(ctx, usuarioID, id)
	if err != nil {
		return err
	}
	if a.Arquivada() {
		return domain.ErrAtividadeArquivada
	}
	if a.Tipo != tipo {
		return domain.ErrTipoComRegistros
	}
	return fmt.Errorf("atualizar atividade %d: nenhuma linha alterada", id)
}

// ExcluirAtividade remove a atividade; domain.ErrNaoEncontrado se não existir.
func (s *Store) ExcluirAtividade(ctx context.Context, usuarioID, id int64) error {
	n, err := s.q.ExcluirAtividade(ctx, db.ExcluirAtividadeParams{ID: id, UsuarioID: usuarioID})
	if err != nil {
		return fmt.Errorf("excluir atividade %d: %w", id, err)
	}
	if n == 0 {
		return domain.ErrNaoEncontrado
	}
	return nil
}

// ContarDiasComRegistro é quantos dias com registro (valor > 0) a atividade
// tem: o que a confirmação de excluir diz que se perde (RF-06). Linhas com
// valor 0 não contam. Atividade de outro usuário (ou inexistente) conta 0.
func (s *Store) ContarDiasComRegistro(ctx context.Context, usuarioID, id int64) (int, error) {
	n, err := s.q.ContarDiasComRegistro(ctx, db.ContarDiasComRegistroParams{AtividadeID: id, UsuarioID: usuarioID})
	if err != nil {
		return 0, fmt.Errorf("contar dias com registro da atividade %d: %w", id, err)
	}
	return int(n), nil
}
