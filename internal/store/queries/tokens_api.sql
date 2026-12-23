-- name: CriarTokenAPI :one
-- Contagem do limite (so as ativas: sem vencimento ou que ainda nao venceram)
-- e insercao num comando so (sem transacao; funciona no Turso).
INSERT INTO tokens_api (usuario_id, nome, hash, sufixo, escopo, expira_em, criado_em)
SELECT @usuario_id, @nome, @hash, @sufixo, @escopo, sqlc.narg(expira_em), @agora
WHERE (
    SELECT count(*) FROM tokens_api AS ativos
    WHERE ativos.usuario_id = @usuario_id AND (ativos.expira_em IS NULL OR ativos.expira_em > @agora)
) < @limite
RETURNING id, usuario_id, nome, sufixo, escopo, expira_em, ultimo_uso_em, criado_em;

-- name: ListarTokensAPI :many
-- Para a tela /conta/assistentes: nunca devolve o hash.
SELECT id, usuario_id, nome, sufixo, escopo, expira_em, ultimo_uso_em, criado_em
FROM tokens_api
WHERE usuario_id = @usuario_id
ORDER BY criado_em DESC, id DESC;

-- name: ObterTokenAPI :one
-- Para a confirmacao de desconectar (so do proprio usuario).
SELECT id, usuario_id, nome, sufixo, escopo, expira_em, ultimo_uso_em, criado_em
FROM tokens_api
WHERE id = @id AND usuario_id = @usuario_id;

-- name: TokenAPIPorHash :one
-- Verificacao da chave no /mcp: com o e-mail e o nome do dono (allow list).
SELECT t.id, t.usuario_id, t.escopo, t.expira_em, t.ultimo_uso_em,
       u.email, u.nome
FROM tokens_api AS t
JOIN usuarios AS u ON u.id = t.usuario_id
WHERE t.hash = @hash;

-- name: RemoverTokenAPI :one
-- Desconectar: devolve o hash para invalidar o cache desta instancia.
DELETE FROM tokens_api
WHERE id = @id AND usuario_id = @usuario_id
RETURNING hash;

-- name: MarcarUsoTokenAPI :execrows
-- gravado_ate = agora - 1 h.
-- No maximo 1x por hora (RN-34): o WHERE condicional evita escritas repetidas
-- mesmo com varias instancias.
UPDATE tokens_api SET ultimo_uso_em = @agora
WHERE id = @id AND (ultimo_uso_em IS NULL OR ultimo_uso_em <= @gravado_ate);

-- name: ExportarTokensAPI :many
-- Baixar meus dados: so os metadados das chaves, inclusive as vencidas.
-- Nem o hash nem o sufixo saem do banco.
SELECT nome, escopo, criado_em, expira_em, ultimo_uso_em
FROM tokens_api
WHERE usuario_id = @usuario_id
ORDER BY criado_em DESC, id DESC;
