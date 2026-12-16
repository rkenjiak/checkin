-- +goose Up
CREATE TABLE usuarios (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    email         TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    nome          TEXT    NOT NULL,
    criado_em     INTEGER NOT NULL, -- epoch ms, UTC
    atualizado_em INTEGER NOT NULL  -- epoch ms, UTC
);

CREATE TABLE atividades (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    usuario_id    INTEGER NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    nome          TEXT    NOT NULL,
    descricao     TEXT    NOT NULL DEFAULT '',
    frequencia    TEXT    NOT NULL CHECK (frequencia IN ('DIARIA', 'SEMANAL')),
    meta          INTEGER NOT NULL CHECK (meta > 0), -- check-ins por período
    criado_em     INTEGER NOT NULL,
    atualizado_em INTEGER NOT NULL
);

CREATE UNIQUE INDEX atividades_usuario_nome ON atividades (usuario_id, nome COLLATE NOCASE);

-- +goose Down
DROP TABLE atividades;
DROP TABLE usuarios;
