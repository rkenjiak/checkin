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
    modo_meta, alvo_dia, vezes_semana, dias_semana, meta_desde, criado_em, atualizado_em, cor
)
SELECT @usuario_id, @nome, @nome_chave, @descricao, @tipo, @unidade, @valores_rapidos,
       @modo_meta, sqlc.narg(alvo_dia), sqlc.narg(vezes_semana), sqlc.narg(dias_semana),
       @meta_desde, @agora, @agora, @cor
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
    cor = @cor,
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

-- name: ListarAtividadesComMetas :many
-- As atividades ativas (como ListarAtividades) e, numa coluna JSON, as
-- versoes anteriores da meta de cada uma
-- ([[id, desde, ate, modo_meta, alvo_dia, vezes_semana, dias_semana], ...];
-- a ordem e feita em Go): a Hoje e o check-in com htmx avaliam cada dia com
-- a meta da epoca sem uma consulta a mais nem N+1 (RNF-04).
SELECT sqlc.embed(a),
       CAST(coalesce((
           SELECT json_group_array(json_array(m.id, m.desde, m.ate, m.modo_meta, m.alvo_dia, m.vezes_semana, m.dias_semana))
           FROM metas_anteriores AS m
           WHERE m.atividade_id = a.id
       ), '[]') AS TEXT) AS metas_anteriores
FROM atividades AS a
WHERE a.usuario_id = @usuario_id AND a.arquivada_em IS NULL
ORDER BY a.nome_chave, a.id;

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

-- name: ListarArquivadasComRegistro :many
-- As atividades arquivadas que tem registro (valor > 0) entre inicio e fim,
-- com as versoes anteriores da meta (como ListarAtividadesComMetas) e, numa
-- segunda coluna JSON, todos os registros delas ([[data, valor], ...]): o
-- historico de um periodo sem atividade_id inclui as arquivadas com registro
-- no intervalo (docs/MCP.md 5.3) em UMA consulta a mais, sem N+1 (RNF-04).
SELECT sqlc.embed(a),
       CAST(coalesce((
           SELECT json_group_array(json_array(m.id, m.desde, m.ate, m.modo_meta, m.alvo_dia, m.vezes_semana, m.dias_semana))
           FROM metas_anteriores AS m
           WHERE m.atividade_id = a.id
       ), '[]') AS TEXT) AS metas_anteriores,
       CAST(coalesce((
           SELECT json_group_array(json_array(c.data, c.valor))
           FROM checkins_dia AS c
           WHERE c.atividade_id = a.id AND c.valor > 0
       ), '[]') AS TEXT) AS checkins
FROM atividades AS a
WHERE a.usuario_id = @usuario_id
  AND a.arquivada_em IS NOT NULL
  AND EXISTS (
      SELECT 1 FROM checkins_dia AS p
      WHERE p.atividade_id = a.id AND p.valor > 0
        AND p.data >= CAST(@inicio AS TEXT) AND p.data <= CAST(@fim AS TEXT))
ORDER BY a.nome_chave, a.id;

-- name: ExportarAtividades :many
-- Baixar meus dados: todas as atividades (ativas e arquivadas) com as metas
-- anteriores (como ListarAtividadesComMetas) e todos os check-ins, inclusive
-- os de valor 0, num comando so: sem N+1 e sem transacao (Turso). A ordem das
-- duas listas e feita em Go.
-- Cada check-in vai compacto, porque o servidor libSQL recusa resposta acima
-- de 10 MB: [dias desde 2000-01-01, valor, segundos de atualizado_em desde a
-- meia-noite UTC do dia]. 10957 = dias de 1970-01-01 a 2000-01-01; 2451544.5 =
-- julianday('2000-01-01').
SELECT sqlc.embed(a),
       CAST(coalesce((
           SELECT json_group_array(json_array(m.id, m.desde, m.ate, m.modo_meta, m.alvo_dia, m.vezes_semana, m.dias_semana))
           FROM metas_anteriores AS m
           WHERE m.atividade_id = a.id
       ), '[]') AS TEXT) AS metas_anteriores,
       CAST(coalesce((
           SELECT json_group_array(json_array(
               CAST(julianday(c.data) - 2451544.5 AS INTEGER),
               c.valor,
               c.atualizado_em / 1000 - CAST(julianday(c.data) - 2451544.5 + 10957 AS INTEGER) * 86400))
           FROM checkins_dia AS c
           WHERE c.atividade_id = a.id
       ), '[]') AS TEXT) AS checkins
FROM atividades AS a
WHERE a.usuario_id = @usuario_id
ORDER BY a.nome_chave, a.id;

-- name: ListarResumoSemana :many
-- Resumo da semana (#144): as atividades ativas e as arquivadas com registro
-- (valor > 0) entre inicio e fim, ativas primeiro, cada grupo em ordem
-- alfabetica; com as versoes anteriores da meta (como
-- ListarAtividadesComMetas), os registros SO do intervalo ([[data, valor],
-- ...]) e o primeiro dia com registro (RN-19; '' = nenhum). Uma consulta,
-- sem N+1 (RNF-04), e as linhas lidas nao crescem com os anos de historico:
-- a semana e o primeiro registro saem da chave (atividade_id, data).
SELECT sqlc.embed(a),
       CAST(coalesce((
           SELECT json_group_array(json_array(m.id, m.desde, m.ate, m.modo_meta, m.alvo_dia, m.vezes_semana, m.dias_semana))
           FROM metas_anteriores AS m
           WHERE m.atividade_id = a.id
       ), '[]') AS TEXT) AS metas_anteriores,
       CAST(coalesce((
           SELECT json_group_array(json_array(c.data, c.valor))
           FROM checkins_dia AS c
           WHERE c.atividade_id = a.id AND c.valor > 0
             AND c.data >= CAST(@inicio AS TEXT) AND c.data <= CAST(@fim AS TEXT)
       ), '[]') AS TEXT) AS checkins,
       CAST(coalesce((
           SELECT p.data FROM checkins_dia AS p
           WHERE p.atividade_id = a.id AND p.valor > 0
           ORDER BY p.data
           LIMIT 1
       ), '') AS TEXT) AS primeiro_registro
FROM atividades AS a
WHERE a.usuario_id = @usuario_id
  AND (a.arquivada_em IS NULL OR EXISTS (
      SELECT 1 FROM checkins_dia AS e
      WHERE e.atividade_id = a.id AND e.valor > 0
        AND e.data >= CAST(@inicio AS TEXT) AND e.data <= CAST(@fim AS TEXT)))
ORDER BY a.arquivada_em IS NOT NULL, a.nome_chave, a.id;
