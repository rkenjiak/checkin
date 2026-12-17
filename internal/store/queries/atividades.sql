-- name: ListarAtividades :many
SELECT * FROM atividades
WHERE usuario_id = @usuario_id AND arquivada_em IS NULL
ORDER BY nome_chave, id;

-- name: ListarArquivadas :many
SELECT * FROM atividades
WHERE usuario_id = @usuario_id AND arquivada_em IS NOT NULL
ORDER BY nome_chave, id;

-- name: ContarArquivadas :one
SELECT count(*) FROM atividades
WHERE usuario_id = @usuario_id AND arquivada_em IS NOT NULL;

-- name: NomeArquivado :one
-- Diz se o nome_chave pertence a uma arquivada (para explicar o UNIQUE).
SELECT count(*) FROM atividades
WHERE usuario_id = @usuario_id AND nome_chave = @nome_chave AND arquivada_em IS NOT NULL;

-- name: ObterAtividade :one
SELECT * FROM atividades
WHERE id = @id AND usuario_id = @usuario_id;

-- name: CriarAtividade :one
INSERT INTO atividades (
    usuario_id, nome, nome_chave, descricao, tipo, unidade, valores_rapidos,
    modo_meta, alvo_dia, vezes_semana, dias_semana, meta_desde, criado_em, atualizado_em
)
SELECT @usuario_id, @nome, @nome_chave, @descricao, @tipo, @unidade, @valores_rapidos,
       @modo_meta, sqlc.narg(alvo_dia), sqlc.narg(vezes_semana), sqlc.narg(dias_semana),
       @meta_desde, @agora, @agora
WHERE (SELECT count(*) FROM atividades AS a WHERE a.usuario_id = @usuario_id) < @limite
RETURNING *;

-- name: AtualizarAtividade :one
UPDATE atividades
SET nome = @nome,
    nome_chave = @nome_chave,
    descricao = @descricao,
    tipo = @tipo,
    unidade = @unidade,
    valores_rapidos = @valores_rapidos,
    meta_desde = CASE
        WHEN modo_meta IS NOT @modo_meta
          OR alvo_dia IS NOT sqlc.narg(alvo_dia)
          OR vezes_semana IS NOT sqlc.narg(vezes_semana)
          OR dias_semana IS NOT sqlc.narg(dias_semana)
        THEN CAST(@hoje AS TEXT) ELSE meta_desde END,
    sequencia_desde = CASE
        WHEN modo_meta IS NOT @modo_meta THEN CAST(@hoje AS TEXT) ELSE sequencia_desde END,
    modo_meta = @modo_meta,
    alvo_dia = sqlc.narg(alvo_dia),
    vezes_semana = sqlc.narg(vezes_semana),
    dias_semana = sqlc.narg(dias_semana),
    atualizado_em = @agora
WHERE id = @id AND usuario_id = @usuario_id AND arquivada_em IS NULL
  -- RN-11: o tipo so muda sem nenhum dia com valor > 0. Verificar e gravar
  -- no mesmo comando: sem linha devolvida, nada muda.
  AND (tipo = @tipo OR NOT EXISTS (
      SELECT 1 FROM checkins_dia AS c WHERE c.atividade_id = atividades.id AND c.valor > 0))
RETURNING *;

-- name: ArquivarAtividade :one
-- Idempotente: arquivar de novo mantem a data original.
UPDATE atividades
SET arquivada_em = coalesce(arquivada_em, @agora),
    atualizado_em = @agora
WHERE id = @id AND usuario_id = @usuario_id
RETURNING *;

-- name: DesarquivarAtividade :one
UPDATE atividades
SET arquivada_em = NULL,
    atualizado_em = @agora
WHERE id = @id AND usuario_id = @usuario_id
RETURNING *;

-- name: ListarMetasAnteriores :many
SELECT m.* FROM metas_anteriores AS m
JOIN atividades AS a ON a.id = m.atividade_id
WHERE m.atividade_id = @atividade_id AND a.usuario_id = @usuario_id
ORDER BY m.desde, m.id;

-- name: ListarMetasAnterioresAtivas :many
-- Versoes anteriores da meta de TODAS as atividades ativas do usuario: UMA
-- consulta para a Hoje inteira (RNF-04, sem N+1), na ordem que
-- domain.MetaVigente espera.
SELECT m.* FROM metas_anteriores AS m
JOIN atividades AS a ON a.id = m.atividade_id
WHERE a.usuario_id = @usuario_id AND a.arquivada_em IS NULL
ORDER BY m.atividade_id, m.desde, m.id;

-- name: ObterAtividadeComMetas :one
-- A atividade e, numa coluna JSON, as versoes anteriores da meta dela
-- ([[desde, ate, modo_meta, alvo_dia, vezes_semana, dias_semana], ...], em
-- ordem de desde): o check-in com htmx avalia a sequencia com a meta da
-- epoca sem uma consulta a mais (RNF-04).
SELECT sqlc.embed(a),
       CAST(coalesce((
           SELECT json_group_array(json_array(v.desde, v.ate, v.modo_meta, v.alvo_dia, v.vezes_semana, v.dias_semana))
           FROM (SELECT * FROM metas_anteriores AS m
                 WHERE m.atividade_id = a.id ORDER BY m.desde, m.id) AS v
       ), '[]') AS TEXT) AS metas_anteriores
FROM atividades AS a
WHERE a.id = @id AND a.usuario_id = @usuario_id;

-- name: ExcluirAtividade :execrows
DELETE FROM atividades
WHERE id = @id AND usuario_id = @usuario_id;

-- name: ContarDiasComRegistro :one
-- Quantos dias com registro (valor > 0) a atividade tem: o numero da
-- confirmacao de excluir ("apaga 37 dias de registro"). Com o dono no JOIN,
-- atividade de outro usuario conta 0.
SELECT count(*) FROM checkins_dia AS c
JOIN atividades AS a ON a.id = c.atividade_id
WHERE c.atividade_id = @atividade_id AND a.usuario_id = @usuario_id AND c.valor > 0;
