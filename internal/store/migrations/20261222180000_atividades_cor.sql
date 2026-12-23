-- +goose Up
-- 1.1.0 (CI-30): cor de destaque da atividade, um slug de domain.Cores. So
-- acrescenta a coluna, com padrao: as linhas existentes ficam em terracota e a
-- 1.0.0, que lista as colunas em todo comando, segue lendo e gravando durante
-- o deploy. Sem CHECK: trocar a paleta exigiria recriar a tabela; quem valida
-- e o dominio, e um slug desconhecido e lido como terracota.
ALTER TABLE atividades ADD COLUMN cor TEXT NOT NULL DEFAULT 'terracota';

-- +goose Down
ALTER TABLE atividades DROP COLUMN cor;
