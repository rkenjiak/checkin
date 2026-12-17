-- +goose Up
-- 0.2.0 (CI-07): a meta é versionada (Q7). Ao mudar modo, alvo, X ou dias, o
-- UPDATE de AtualizarAtividade põe meta_desde = hoje e este trigger guarda a
-- meta anterior. Sem transação: o UPDATE e o INSERT do trigger são um comando
-- só, o que também funciona no Turso por HTTP. Se meta_desde já era hoje, o
-- WHEN não dispara: mudar duas vezes no mesmo dia gera uma versão só (E6).
CREATE TABLE metas_anteriores (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    atividade_id INTEGER NOT NULL REFERENCES atividades (id) ON DELETE CASCADE,
    desde        TEXT    NOT NULL, -- AAAA-MM-DD, inclusivo
    ate          TEXT    NOT NULL, -- AAAA-MM-DD, exclusivo (= meta_desde da versão seguinte)
    modo_meta    TEXT    NOT NULL,
    alvo_dia     INTEGER,
    vezes_semana INTEGER,
    dias_semana  INTEGER
);

CREATE INDEX metas_anteriores_atividade ON metas_anteriores (atividade_id, desde);

-- +goose StatementBegin
CREATE TRIGGER guarda_meta_anterior AFTER UPDATE OF meta_desde ON atividades
WHEN NEW.meta_desde > OLD.meta_desde
BEGIN
    INSERT INTO metas_anteriores (atividade_id, desde, ate, modo_meta, alvo_dia, vezes_semana, dias_semana)
    VALUES (OLD.id, OLD.meta_desde, NEW.meta_desde, OLD.modo_meta, OLD.alvo_dia, OLD.vezes_semana, OLD.dias_semana);
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER guarda_meta_anterior;
DROP TABLE metas_anteriores;
