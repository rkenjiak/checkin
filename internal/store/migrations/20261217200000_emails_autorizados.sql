-- +goose Up
-- 0.3.0 (CI-31): allow list gerenciada pelos admins (RN-23, RN-27). O e-mail
-- e gravado normalizado (minusculas, sem espacos); COLLATE NOCASE garante a
-- unicidade mesmo assim. Adicionar e um INSERT ... SELECT ... WHERE com o
-- limite de 500 num comando so.
CREATE TABLE emails_autorizados (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    email          TEXT    NOT NULL UNIQUE COLLATE NOCASE CHECK (trim(email) <> ''),
    adicionado_por TEXT    NOT NULL CHECK (trim(adicionado_por) <> ''), -- e-mail do admin
    criado_em      INTEGER NOT NULL  -- epoch ms, UTC
);

-- Gravado no callback do Google a cada login (epoch ms, UTC); nulo = nunca
-- entrou com Google (ex.: usuario local do modo sem auth).
ALTER TABLE usuarios ADD COLUMN ultimo_login_em INTEGER;

-- +goose Down
ALTER TABLE usuarios DROP COLUMN ultimo_login_em;
DROP TABLE emails_autorizados;
