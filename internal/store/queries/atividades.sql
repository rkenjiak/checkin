-- name: ListarAtividades :many
SELECT * FROM atividades
WHERE usuario_id = @usuario_id
ORDER BY nome COLLATE NOCASE;

-- name: ObterAtividade :one
SELECT * FROM atividades
WHERE id = @id AND usuario_id = @usuario_id;

-- name: CriarAtividade :one
INSERT INTO atividades (usuario_id, nome, descricao, frequencia, meta, criado_em, atualizado_em)
SELECT @usuario_id, @nome, @descricao, @frequencia, @meta, @agora, @agora
WHERE (SELECT count(*) FROM atividades AS a WHERE a.usuario_id = @usuario_id) < @limite
RETURNING *;

-- name: AtualizarAtividade :one
UPDATE atividades
SET nome = @nome,
    descricao = @descricao,
    frequencia = @frequencia,
    meta = @meta,
    atualizado_em = @agora
WHERE id = @id AND usuario_id = @usuario_id
RETURNING *;

-- name: ExcluirAtividade :execrows
DELETE FROM atividades
WHERE id = @id AND usuario_id = @usuario_id;
