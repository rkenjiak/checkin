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
-- data: UMA consulta para a Hoje inteira (RNF-04, sem N+1). Sem ORDER BY de
-- proposito: o store poe tudo num mapa, e ordenar dobraria as linhas lidas
-- que o Turso cobra (a TEMP B-TREE conta cada linha de novo).
SELECT c.atividade_id, c.data, c.valor
FROM checkins_dia AS c
JOIN atividades AS a ON a.id = c.atividade_id
WHERE a.usuario_id = @usuario_id
  AND a.arquivada_em IS NULL
  AND c.data >= @desde
  AND c.valor > 0;

-- name: ListarCheckinsAtividade :many
-- Registros (valor > 0) de UMA atividade do usuario, ativa ou arquivada
-- (a pagina da atividade abre arquivada somente leitura): todo o historico,
-- para o calendario, a sequencia e o recorde.
SELECT c.data, c.valor
FROM checkins_dia AS c
JOIN atividades AS a ON a.id = c.atividade_id
WHERE c.atividade_id = @atividade_id
  AND a.usuario_id = @usuario_id
  AND c.valor > 0
ORDER BY c.data;

-- name: SomarCheckin :one
-- Soma ao total do dia (contagem e quantidade), com o teto do tipo (o
-- mesmo de domain.TetoDia): contagem 99999900 (inteiro), quantidade
-- 99999999 centesimos. Mesma guarda de dono e "nao arquivada" do
-- DefinirCheckin.
INSERT INTO checkins_dia (atividade_id, data, valor, atualizado_em)
SELECT a.id, CAST(@data AS TEXT),
       min(CAST(@delta AS INTEGER), CASE a.tipo WHEN 'CONTAGEM' THEN 99999900 ELSE 99999999 END),
       CAST(@agora AS INTEGER)
FROM atividades AS a
WHERE a.id = @atividade_id AND a.usuario_id = @usuario_id AND a.arquivada_em IS NULL
ON CONFLICT (atividade_id, data) DO UPDATE
    SET valor = min(checkins_dia.valor + excluded.valor,
                    (SELECT CASE t.tipo WHEN 'CONTAGEM' THEN 99999900 ELSE 99999999 END
                     FROM atividades AS t WHERE t.id = checkins_dia.atividade_id)),
        atualizado_em = excluded.atualizado_em
RETURNING valor;

-- name: SubtrairCheckin :one
-- Subtrai do total do dia (o "-" e o desfazer), com piso 0. Mesma forma do
-- SomarCheckin, para o comando SEMPRE devolver o total quando a atividade
-- aceita registro: dia sem linha ganha uma com valor 0 (que conta como "sem
-- registro"); com linha, a candidata leva o delta (no teto do CHECK, como
-- no SomarCheckin: subtrair mais que o teto ja zera) e o DO UPDATE o subtrai
-- (o sqlc nao enxerga parametros no DO UPDATE; o comando e atomico, entao o
-- EXISTS e o conflito veem o mesmo estado). Nenhuma linha devolvida =
-- atividade inexistente, de outro usuario ou arquivada: o caminho comum nao
-- precisa de uma consulta a mais (RNF-04).
INSERT INTO checkins_dia (atividade_id, data, valor, atualizado_em)
SELECT a.id, CAST(@data AS TEXT),
       CASE WHEN EXISTS (SELECT 1 FROM checkins_dia AS c
                         WHERE c.atividade_id = a.id AND c.data = CAST(@data AS TEXT))
            THEN min(CAST(@delta AS INTEGER), 99999999) ELSE 0 END,
       CAST(@agora AS INTEGER)
FROM atividades AS a
WHERE a.id = @atividade_id AND a.usuario_id = @usuario_id AND a.arquivada_em IS NULL
ON CONFLICT (atividade_id, data) DO UPDATE
    SET valor = max(checkins_dia.valor - excluded.valor, 0),
        atualizado_em = excluded.atualizado_em
RETURNING valor;

-- name: TemCheckin :one
-- Diz se o usuario ja registrou algo (valor > 0) em qualquer atividade dele,
-- ativa ou arquivada: a dica inline da Hoje so aparece enquanto nao (RF-07).
-- EXISTS para no primeiro registro achado.
SELECT EXISTS (
    SELECT 1
    FROM checkins_dia AS c
    JOIN atividades AS a ON a.id = c.atividade_id
    WHERE a.usuario_id = @usuario_id AND c.valor > 0
) AS tem;
