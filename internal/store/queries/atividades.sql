-- name: ListarAtividades :many
SELECT * FROM atividades
WHERE usuario_id = @usuario_id AND arquivada_em IS NULL
ORDER BY nome_chave, id;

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
    modo_meta = @modo_meta,
    alvo_dia = sqlc.narg(alvo_dia),
    vezes_semana = sqlc.narg(vezes_semana),
    dias_semana = sqlc.narg(dias_semana),
    atualizado_em = @agora
WHERE id = @id AND usuario_id = @usuario_id
RETURNING *;

-- name: ExcluirAtividade :execrows
DELETE FROM atividades
WHERE id = @id AND usuario_id = @usuario_id;
