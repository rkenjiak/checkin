-- name: SalvarUsuario :one
-- Cria o usuario no primeiro login ou atualiza o nome nos seguintes (sem acentos nos comentarios: bug do sqlc com UTF-8).
INSERT INTO usuarios (email, nome, criado_em, atualizado_em)
VALUES (@email, @nome, @agora, @agora)
ON CONFLICT (email) DO UPDATE
    SET nome = excluded.nome,
        atualizado_em = excluded.atualizado_em
RETURNING *;

-- name: RegistrarLogin :one
-- Como SalvarUsuario, mas tambem grava ultimo_login_em (callback do Google).
INSERT INTO usuarios (email, nome, criado_em, atualizado_em, ultimo_login_em)
VALUES (@email, @nome, @agora, @agora, @agora)
ON CONFLICT (email) DO UPDATE
    SET nome = excluded.nome,
        atualizado_em = excluded.atualizado_em,
        ultimo_login_em = excluded.ultimo_login_em
RETURNING *;
