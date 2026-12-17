-- +goose Up
-- 0.3.0 (CI-14): uma linha por atividade por dia com o TOTAL do dia (RN-03),
-- em centésimos. Assim o Sim/não é idempotente (definir 0 ou 100) e cada
-- check-in é um comando SQL só (INSERT … SELECT … ON CONFLICT), sem
-- transação. Linhas com valor 0 ficam e contam como "sem registro".
CREATE TABLE checkins_dia (
    atividade_id  INTEGER NOT NULL REFERENCES atividades (id) ON DELETE CASCADE,
    data          TEXT    NOT NULL, -- AAAA-MM-DD (São Paulo)
    valor         INTEGER NOT NULL CHECK (valor BETWEEN 0 AND 99999999), -- centésimos
    atualizado_em INTEGER NOT NULL,
    PRIMARY KEY (atividade_id, data)
);

-- +goose Down
DROP TABLE checkins_dia;
