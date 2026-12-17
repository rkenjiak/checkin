-- +goose Up
-- 0.2.0: atividades ganham tipo, unidade, valores rápidos e meta configurável.
-- Os dados da 0.1.0 são de teste, então a tabela é recriada sem conversão
-- (o SQLite não altera CHECK). Datas de calendário em AAAA-MM-DD, fuso fixo
-- America/Sao_Paulo: nenhuma coluna de fuso.
DROP TABLE atividades;

CREATE TABLE atividades (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    usuario_id      INTEGER NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    nome            TEXT    NOT NULL,
    nome_chave      TEXT    NOT NULL,              -- minúsculas sem acento (domain.ChaveNome)
    descricao       TEXT    NOT NULL DEFAULT '',
    tipo            TEXT    NOT NULL CHECK (tipo IN ('SIM_NAO', 'CONTAGEM', 'QUANTIDADE')),
    unidade         TEXT    NOT NULL DEFAULT '',   -- rótulo livre, ≤ 12
    valores_rapidos TEXT    NOT NULL DEFAULT '',   -- até 3, centésimos: '25000,50000,100000'
    modo_meta       TEXT    NOT NULL CHECK (modo_meta IN ('DIARIA', 'SEMANAL', 'DIAS_FIXOS', 'SEM_META')),
    alvo_dia        INTEGER CHECK (alvo_dia > 0),                 -- centésimos; NULL só em SEM_META
    vezes_semana    INTEGER CHECK (vezes_semana BETWEEN 1 AND 7),
    dias_semana     INTEGER CHECK (dias_semana BETWEEN 1 AND 127), -- bit0 = seg … bit6 = dom
    meta_desde      TEXT    NOT NULL,              -- AAAA-MM-DD: desde quando vale a meta atual
    sequencia_desde TEXT,                          -- AAAA-MM-DD da última troca de modo
    arquivada_em    INTEGER,                       -- epoch ms; NULL = ativa
    criado_em       INTEGER NOT NULL,              -- epoch ms, UTC
    atualizado_em   INTEGER NOT NULL,              -- epoch ms, UTC
    CHECK ((modo_meta = 'SEM_META')   = (alvo_dia IS NULL)),
    CHECK ((modo_meta = 'SEMANAL')    = (vezes_semana IS NOT NULL)),
    CHECK ((modo_meta = 'DIAS_FIXOS') = (dias_semana IS NOT NULL)),
    CHECK (tipo <> 'SIM_NAO' OR alvo_dia IS NULL OR alvo_dia = 100),
    CHECK (tipo <> 'SIM_NAO' OR valores_rapidos = '')
);

CREATE UNIQUE INDEX atividades_usuario_nome ON atividades (usuario_id, nome_chave);

-- +goose Down
-- Volta ao schema da 0.1.0 (sem converter: os dados também são descartados).
DROP TABLE atividades;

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
