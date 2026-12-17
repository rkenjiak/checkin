-- name: AdicionarEmailAutorizado :one
-- Contagem do limite e insercao num comando so (sem transacao; funciona no Turso).
INSERT INTO emails_autorizados (email, adicionado_por, criado_em)
SELECT @email, @adicionado_por, @agora
WHERE (SELECT count(*) FROM emails_autorizados) < @limite
RETURNING *;

-- name: ObterEmailAutorizado :one
-- Para a confirmacao de remover na tela de administracao.
SELECT id, email, adicionado_por, criado_em
FROM emails_autorizados
WHERE id = @id;

-- name: ListarEmailsAutorizados :many
-- Para a tela de administracao: com o primeiro e o ultimo login de quem ja entrou.
SELECT e.id, e.email, e.adicionado_por, e.criado_em,
       u.criado_em AS primeiro_login_em, u.ultimo_login_em
FROM emails_autorizados AS e
LEFT JOIN usuarios AS u ON u.email = e.email
ORDER BY e.email;

-- name: ListarEmailsLiberados :many
-- So os e-mails, para o cache de acesso do middleware.
SELECT email FROM emails_autorizados;

-- name: RemoverEmailAutorizado :execrows
DELETE FROM emails_autorizados WHERE id = @id;
