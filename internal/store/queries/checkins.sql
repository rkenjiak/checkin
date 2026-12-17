-- name: DefinirCheckin :one
-- Define o total do dia (sim/nao: 0 ou 100; editor de dia: o total). Dono e
-- "nao arquivada" conferidos no proprio comando: nenhuma linha devolvida =
-- atividade inexistente, de outro usuario ou arquivada. O WHERE do SELECT
-- tambem desfaz a ambiguidade do ON CONFLICT depois de um INSERT ... SELECT.
-- (Comentarios sem acento: o sqlc se perde com UTF-8 aqui dentro.)
INSERT INTO checkins_dia (atividade_id, data, valor, atualizado_em)
SELECT a.id, CAST(@data AS TEXT), CAST(@valor AS INTEGER), CAST(@agora AS INTEGER)
FROM atividades AS a
WHERE a.id = @atividade_id AND a.usuario_id = @usuario_id AND a.arquivada_em IS NULL
ON CONFLICT (atividade_id, data) DO UPDATE
    SET valor = excluded.valor,
        atualizado_em = excluded.atualizado_em
RETURNING valor;

-- name: ListarCheckinsDesde :many
-- Registros (valor > 0) das atividades ativas do usuario a partir de uma
-- data: UMA consulta para a Hoje inteira (RNF-04, sem N+1).
SELECT c.atividade_id, c.data, c.valor
FROM checkins_dia AS c
JOIN atividades AS a ON a.id = c.atividade_id
WHERE a.usuario_id = @usuario_id
  AND a.arquivada_em IS NULL
  AND c.data >= @desde
  AND c.valor > 0
ORDER BY c.atividade_id, c.data;
