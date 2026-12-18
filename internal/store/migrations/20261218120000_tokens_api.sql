-- +goose Up
-- 0.6.0 (CI-35): chaves de conexao para assistentes de IA (MCP, RN-28 a RN-34).
-- So o hash SHA-256 (hex) e os 4 ultimos caracteres (sufixo) sao guardados;
-- a chave em si nunca vai para o banco. Criar e um INSERT ... SELECT ... WHERE
-- com o limite de 5 ativas num comando so (sem transacao; funciona no Turso).
CREATE TABLE tokens_api (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    usuario_id    INTEGER NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    nome          TEXT    NOT NULL CHECK (trim(nome) <> '' AND length(nome) <= 40),
    hash          TEXT    NOT NULL UNIQUE CHECK (length(hash) = 64),  -- hex(sha256(chave))
    sufixo        TEXT    NOT NULL CHECK (length(sufixo) = 4),
    escopo        TEXT    NOT NULL CHECK (escopo IN ('LEITURA', 'ESCRITA')),
    expira_em     INTEGER,           -- epoch ms, UTC; nulo = sem vencimento
    ultimo_uso_em INTEGER,           -- epoch ms, UTC; gravado no max. 1x/h
    criado_em     INTEGER NOT NULL,  -- epoch ms, UTC
    CHECK (expira_em IS NULL OR expira_em > criado_em)
);
CREATE INDEX tokens_api_usuario ON tokens_api (usuario_id);

-- Remover o e-mail da allow list apaga as chaves da pessoa (RN-30): se o
-- e-mail voltar a lista, as chaves antigas nao voltam a valer.
-- +goose StatementBegin
CREATE TRIGGER apaga_tokens_ao_remover_email AFTER DELETE ON emails_autorizados
BEGIN
    DELETE FROM tokens_api WHERE usuario_id IN (SELECT id FROM usuarios WHERE email = OLD.email);
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER apaga_tokens_ao_remover_email;
DROP TABLE tokens_api;
