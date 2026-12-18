# Contrato MCP do CheckIn

> **Status: aprovado pelo conselho de design para o MVP (0.6.0).** Este
> documento é a fonte única do contrato técnico do servidor MCP do CheckIn.
> Requisitos e regras de negócio estão em [REQUISITOS.md](REQUISITOS.md)
> (`RF-16`, `RN-28`–`RN-35`), decisões de infraestrutura em
> [ARQUITETURA.md](ARQUITETURA.md), telas de gerenciamento de chaves em
> [UX.md](UX.md#392-assistentes-de-ia-contaassistentes) e plano de entrega em
> [BACKLOG.md](BACKLOG.md#060--assistentes-mcp).

## 1. Visão geral

O CheckIn expõe um servidor **Model Context Protocol (MCP)** para que
assistentes conversacionais (como Muse e Grokbot) consultem o progresso e
registrem check-ins em linguagem natural — sem substituir a simplicidade do app
nem violar o princípio **P2 (Sem culpa)**.

Princípios do contrato:

1. **Fonte de verdade no servidor.** Datas (`America/Sao_Paulo`), semana
   (seg–dom), cumprimento com a meta da época (`metas_anteriores`), sequência e
   recorde vêm sempre calculados por `internal/domain`. A LLM nunca recalcula
   regras nem depende do relógio em UTC.
2. **Sem culpa nos dados e nas instruções (P2).** Os estados usam vocabulário
   neutro (`feito`, `parcial`, `nao_cumprido`, `extra`, `nao_programado`,
   `sem_registro`). Período aberto não quebra sequência; `SEM_META` devolve
   `sequencia: null`.
3. **Sem centésimos na interface.** O armazenamento interno em centésimos
   (`INTEGER`) nunca vaza para o JSON. A entrada aceita números humanos
   (`250`, `5.2`) lidos como texto literal sem passar por `float64`; a saída
   devolve o número humano **e** o texto formatado em pt-BR (`"1.250 de 2.000 ml"`).
4. **Superfície segura para agentes.** Nenhuma operação destrutiva irreversível
   (`excluir_atividade`) nem administrativa (`/admin`) entra no MCP.

## 2. Protocolo e transporte

| Aspecto | Decisão |
|---|---|
| Biblioteca | `github.com/modelcontextprotocol/go-sdk` (versão fixada, isolada em `internal/mcp`) |
| Transporte | **Streamable HTTP stateless** em `POST /mcp` |
| Resposta | `application/json` (`JSONResponse: true`, sem SSE e sem `Mcp-Session-Id`) |
| Métodos HTTP | `POST` aceito; `GET`, `DELETE` e `OPTIONS` respondem **405** (`Allow: POST`) |
| Limite de corpo | 64 KiB (`MaxRequestBodyBytes: 64 << 10`) |
| Proteção de Host | `DisableLocalhostProtection: true` (a proteção contra DNS rebinding do SDK bloqueia túneis de dev, Caddy e container atrás de proxy com 403; a autenticação por Bearer elimina o vetor) |
| CORS / CSRF | Sem CORS. `mw.CSRF` permanece ativo (clientes servidor-a-servidor não enviam `Origin`/`Sec-Fetch-Site`). Cookies de sessão são **sempre ignorados** em `/mcp`. |
| Primitivas no MVP | **Tools** e `InitializeResult.instructions`. **Sem** Resources, **sem** Prompts, **sem** `stdio`, **sem** sampling/elicitation/notificações. |

> **Nota sobre compatibilidade (Q12 / CI-33):** autenticação por
> `Authorization: Bearer` estático confirmada no Muse em 17/12/2026 (servidor MCP
> remoto configurado só com URL e chave). Q12 fechada: **sem OAuth 2.1 no MVP**
> (`CI-38` descartada). O transporte stateless com resposta JSON é confirmado na
> validação ponta a ponta (`CI-37`).

## 3. Autenticação, escopos e limites

- **Credencial:** `Authorization: Bearer checkin_<26 chars base32>` (entropia
  ≥ 128 bits via `crypto/rand.Text()`).
- **Armazenamento:** apenas o hash SHA-256 e os 4 últimos caracteres (`sufixo`),
  na tabela `tokens_api`. Nunca vai em URL nem em log.
- **Falha de autenticação:** `401 Unauthorized` em JSON (nunca redirect 303 para
  `/entrar`, nunca HTML), com `WWW-Authenticate: Bearer realm="checkin"`
  (mais `error="invalid_token"` quando veio uma chave) e corpo
  `{ "erro": "CHAVE_AUSENTE" | "CHAVE_INVALIDA", "mensagem": "<pt-BR>" }`.
  Chave vencida, desconectada ou de e-mail fora da allow list dão
  `CHAVE_INVALIDA` (a vencida com mensagem própria: "Esta chave de conexão
  venceu..."). Enquanto houver apenas chave de conexão (PAT), o 401 **não**
  anuncia `resource_metadata` (evita descoberta OAuth quebrada no cliente).
  Sem conseguir conferir a chave (banco ou allow list fora do ar): `503` em
  JSON (`"erro": "INDISPONIVEL"`) com `Retry-After`.
- **Cookie de sessão ignorado:** uma requisição com `checkin_sessao` válido e
  sem `Authorization: Bearer` recebe **401**.
- **Modo sem auth (`ALLOW_NO_AUTH`):** **não** abre `/mcp`. Em dev/preview, o
  usuário local cria uma chave normalmente em `/conta/assistentes`.
- **Allow list e revogação (RN-25, RN-30):** cada requisição valida a chave
  (cache em memória de 60 s) **e** chama `auth.Acesso.PodeEntrar(email)`.
  Desconectar uma chave apaga o registro e invalida o cache local na hora
  (demais instâncias em ≤ 60 s). Remover o e-mail em `/admin` apaga as chaves do
  usuário via trigger e derruba o acesso em ≤ 60 s.
- **Escopos (`ESCRITA` / `LEITURA`):**
  - `LEITURA` ("Só consultar"): enxerga e executa apenas as 3 tools de leitura.
  - `ESCRITA` ("Consultar e registrar", padrão): enxerga e executa todas as 5
    tools.
  - Implementados como dois `*mcp.Server` montados na subida (`getServer(r)`
    escolhe pelo escopo do token, então `tools/list` já vem filtrado), mais
    checagem defensiva na borda das tools de escrita.
- **Validade (RN-29):** escolhida na criação entre **90 dias**, **1 ano**
  (padrão) ou **Sem vencimento** (`expira_em IS NULL`). Chave vencida recebe 401
  com mensagem legível em pt-BR.
- **Limite por conta (RN-28):** até **5 chaves ativas** por usuário (inserção
  atômica em 1 comando SQL).
- **Rate limit (RN-34):** limite por chave em memória (ex.: 30 req/min, rajada
  de 10); acima disso, `429 Too Many Requests` com `Retry-After`.
- **Último uso (`ultimo_uso_em`):** gravado no máximo **1× por hora** (guarda
  em memória + `WHERE` condicional no SQL), em paralelo com a tool
  (`sync.WaitGroup.Go`) e aguardado antes de responder — nunca goroutine solta
  após a resposta (serverless congela o processo). Até a `CI-37`, a gravação
  é síncrona, logo depois de conferir a chave (com a guarda de 1×/hora, só a
  primeira requisição da hora vai ao banco).

## 4. Instruções do servidor (`InitializeResult.instructions`)

O campo `instructions` enviado no handshake carrega o contexto mínimo de domínio
e o princípio P2. As duas últimas frases (sobre `registrar_checkin` e
`corrigir_dia`) só vão no servidor `ESCRITA` quando ele tiver essas tools
(`CI-37`); até lá, e sempre no `LEITURA`, elas dão lugar a "Esta conexão só
consulta: para registrar, use o app." O texto também lembra que o campo
`calendario` de cada resposta traz hoje, ontem e o início da semana:

> O CheckIn registra hábitos pessoais no fuso horário de Brasília
> (`America/Sao_Paulo`), com semana de segunda a domingo. Use sempre as datas,
> os totais, a sequência e os estados devolvidos pelo servidor — nunca calcule
> datas em UTC nem deduza sequência por conta própria. Atividades com modo
> `SEM_META` não têm sequência. Um período em aberto (dia de hoje ou semana
> atual) ainda pode ser cumprido e não quebra sequência. Mantenha tom sereno e
> sem culpa: diga "sem registro" quando não houver dado, nunca cobre ou trate
> dias perdidos como fracasso. Em `registrar_checkin` com `somar` ou `subtrair`,
> se houver falha de rede ou timeout, consulte `ver_dia` antes de repetir para
> evitar duplicidade; use `corrigir_dia` para acertar o total exato de um dia.
> Não altere metas nem preencha dias que a pessoa não mencionou.

## 5. Catálogo de tools (MVP — 5 tools)

Nomes de tools e chaves JSON usam ASCII `snake_case` sem acentos. Nenhuma tool
recebe `usuario_id` (sempre derivado da chave); os `inputSchema` têm
`additionalProperties: false`. O servidor retorna `structuredContent` **e**
representação textual equivalente em `content` (o mesmo JSON, como texto).
As tools não declaram `outputSchema` (`total` é boolean ou number conforme o
tipo). O `tools/list` está travado por um teste golden
(`internal/mcp/testdata/tools_list.golden.json`).

| # | Tool | Escopo | Annotations MCP | Uso típico |
|---|---|---|---|---|
| 1 | `ver_dia` | `LEITURA` | `readOnlyHint: true`, `idempotentHint: true` | "O que falta hoje?", "como fui ontem?" |
| 2 | `listar_atividades` | `LEITURA` | `readOnlyHint: true`, `idempotentHint: true` | Descobrir IDs, unidades, valores rápidos e metas |
| 3 | `ver_historico` | `LEITURA` | `readOnlyHint: true`, `idempotentHint: true` | "Como foi minha semana?", conferir dias de um mês |
| 4 | `registrar_checkin` | `ESCRITA` | `destructiveHint: false`, `idempotentHint: false` | "Fui na academia", "bebi 500 ml", "tira 1 copo" |
| 5 | `corrigir_dia` | `ESCRITA` | `destructiveHint: true`, `idempotentHint: true` | "Ontem na verdade bebi 1.800 ml no total", "zera hoje" |

> **Por que separar `registrar_checkin` de `corrigir_dia`?** Clientes MCP podem
> pedir confirmação antes de tools com `destructiveHint: true`. Manter
> `corrigir_dia` (que sobrescreve/zera um total) separado de `registrar_checkin`
> garante que um "+250 ml" cotidiano não quebre o princípio P1.

### 5.1 `ver_dia`

Espelha a visão da tela Hoje ([REQUISITOS.md](REQUISITOS.md#rf-07-tela-hoje)),
aceitando qualquer data válida para leitura.

- **Entrada:**
  - `data` (`string`, opcional, `YYYY-MM-DD`): padrão = `hoje` em
    `America/Sao_Paulo`. Intervalo: `2000-01-01 ≤ data ≤ hoje`.
- **Saída (`structuredContent`):**
  - `calendario`: `{ fuso: "America/Sao_Paulo", hoje, dia_semana_hoje, ontem, inicio_semana_atual }`
  - `data_consultada`: `YYYY-MM-DD`
  - `resumo`: `{ feitas, total_esperadas, tudo_feito, texto }` (RN-22; exclui `SEM_META`)
  - `para_hoje` e `fora_de_hoje`: listas em ordem alfabética (RN-16), cada item
    com: `atividade_id`, `nome`, `tipo`, `unidade`, `valores_rapidos` (números),
    `meta_vigente` (objeto discriminado), `tem_registro` (bool), `total`
    (bool em `SIM_NAO`; number em `CONTAGEM`/`QUANTIDADE`), `progresso_texto`
    (pt-BR do domínio, `Atividade.ProgressoDia`, o mesmo da Hoje:
    `"1.250 de 2.000 ml"`, `"5,2 km"`, `"Feito"`, `"Sem registro"`),
    `situacao` (`feito` | `parcial` | `nao_cumprido` | `pendente` | `extra` |
    `nao_programado` | `sem_registro`),
    `progresso_semana` (só em `SEMANAL`: `{ dias_cumpridos, vezes_semana, cumprida }`),
    `sequencia` (`{ valor, unidade, em_risco, recorde }` ou `null` em `SEM_META`;
    `unidade`: `dias` em `DIARIA`, `semanas` em `SEMANAL`, `dias_programados`
    em `DIAS_FIXOS`), `dias_no_mes` (em `SEM_META`).
  - `unidade` é a unidade exibida (`"vezes"` em `CONTAGEM` sem unidade) e
    `null` em `SIM_NAO`. `situacao` vem do estado do dia do calendário, com a
    meta da época: o neutro vira `nao_programado` num dia que os `DIAS_FIXOS`
    não pedem e `sem_registro` nos demais. `resumo.texto`: `"2 de 3 feitas."`,
    `"Tudo feito hoje."`, `"Tudo feito neste dia."` (data diferente de hoje)
    ou `"Nenhuma atividade com meta para este dia."`.
- **Orçamento de consultas:** ≤ 3 consultas ao banco (mesmo orçamento da tela
  Hoje, RNF-04) + 0 de autenticação com cache quente.

### 5.2 `listar_atividades`

- **Entrada:**
  - `incluir_arquivadas` (`boolean`, opcional, padrão `false`).
- **Saída:**
  - `calendario` (igual a `ver_dia`).
  - `atividades[]`: `atividade_id`, `nome`, `descricao`, `tipo`, `unidade`,
    `valores_rapidos`, `meta_atual` (objeto discriminado), `meta_desde`,
    `arquivada` (bool), `arquivada_em` (ISO/data ou `null`).
- **Sem paginação:** limite de 100 atividades por usuário (RN-10).

### 5.3 `ver_historico`

Cobre retrospectivas semanais/mensais e conferência de dias sem N+1.

- **Entrada:**
  - `inicio` (`string`, opcional, `YYYY-MM-DD`): padrão = `fim - 6 dias` (últimos
    7 dias; sem `fim`, `hoje - 6 dias`).
  - `fim` (`string`, opcional, `YYYY-MM-DD`): padrão = `hoje`.
  - `atividade_id` (`integer`, opcional): quando omitido, retorna todas as
    atividades ativas (e arquivadas que possuam registro no intervalo).
  - **Limites:** `2000-01-01 ≤ inicio ≤ fim ≤ hoje` e intervalo máximo de
    **31 dias** (inclusivo).
- **Saída:**
  - `calendario`, `inicio`, `fim`.
  - `atividades[]` (ativas em ordem alfabética, depois as arquivadas com
    registro no intervalo): `atividade_id`, `nome`, `tipo`, `unidade`,
    `arquivada`, `sequencia` (inteiro em hoje, ou `null` em `SEM_META`),
    `recorde` (idem), `cumpridos_no_periodo`, `metas_no_periodo[]` (versões
    vigentes no intervalo, em ordem: `{ desde, ate, meta }`, `ate` exclusivo e
    `null` na atual), `dias[]` com
    `{ data, tem_registro, total, alvo_vigente, situacao, meta_modo }`
    (`alvo_vigente` é `null` em `SIM_NAO` e em `SEM_META`).
- **Consultas:** três (atividades ativas com metas, registros delas e
  arquivadas com registro no intervalo, já com metas e registros); com
  `atividade_id`, três (a atividade, as metas e os registros).
- **Sem rótulo punitivo:** o servidor devolve os fatos avaliados com a meta da
  época (RN-15); não retorna contagem de "falhas" nem percentual de culpa.

### 5.4 `registrar_checkin`

Registra **uma** atividade em **um** dia (sem lote no MVP).

- **Entrada:**
  - `atividade_id` (`integer`, obrigatório).
  - `acao` (`"definir" | "somar" | "subtrair"`, obrigatório):
    - Em `SIM_NAO`: apenas `definir` com `feito` (`boolean`, obrigatório).
    - Em `CONTAGEM` e `QUANTIDADE`: apenas `somar` ou `subtrair` com `valor`
      (`number > 0`, obrigatório). Para substituir o total exato nesses tipos,
      o servidor orienta usar `corrigir_dia`.
  - `feito` (`boolean`, opcional; só com `SIM_NAO` + `definir`).
  - `valor` (`number`, opcional; só com `somar`/`subtrair`). Schema declara
    `type: number` sem `multipleOf`; o handler lê o literal JSON cru (sem
    `float64`) e valida com `domain.ParseCentesimos` (RN-05, RN-06).
  - `data` (`string`, opcional, `YYYY-MM-DD`): padrão = `hoje`. Aceita
    `2000-01-01 ≤ data ≤ hoje` (RN-07).
- **Comportamento:**
  - `somar` usa `SomarCheckin` (incremento atômico em 1 SQL).
  - `subtrair` usa `SubtrairCheckin` (piso 0).
  - Cancelamento HTTP do cliente não interrompe uma escrita já iniciada.
- **Saída (`structuredContent`):**
  ```json
  {
    "ok": true,
    "calendario": { "fuso": "America/Sao_Paulo", "hoje": "2026-12-18", "dia_semana_hoje": "sexta-feira", "ontem": "2026-12-17", "inicio_semana_atual": "2026-12-14" },
    "atividade_id": 17,
    "nome": "Beber água",
    "data": "2026-12-18",
    "acao": "somar",
    "unidade": "ml",
    "total_anterior": 1500,
    "total_novo": 2000,
    "progresso_texto": "2.000 de 2.000 ml",
    "situacao": "feito",
    "sequencia": { "valor": 13, "unidade": "dias", "em_risco": false, "recorde": 15 },
    "eventos": ["META_DIA_FECHADA"]
  }
  ```
- **Invariante obrigatória:** `total_anterior` e `total_novo` são sempre devolvidos
  (boolean em `SIM_NAO`, number nos demais) para permitir conferência e
  mitigar duplicidade em retries.
- **Eventos de celebração serena** (somente transições causadas por esta
  chamada): `META_DIA_FECHADA`, `SEMANA_CUMPRIDA`, `NOVO_RECORDE`,
  `TUDO_FEITO_HOJE` (apenas quando `data == hoje`).

### 5.5 `corrigir_dia`

Espelha o Editor de Dia ([REQUISITOS.md](REQUISITOS.md#rf-12-correção-retroativa))
para definir o total exato de um dia (inclusive zerar).

- **Entrada:**
  - `atividade_id` (`integer`, obrigatório).
  - `data` (`string`, obrigatório, `YYYY-MM-DD`): `2000-01-01 ≤ data ≤ hoje`.
  - `feito` (`boolean`, obrigatório em `SIM_NAO`).
  - `total` (`number ≥ 0`, obrigatório em `CONTAGEM`/`QUANTIDADE`; `0` zera o dia;
    lido como literal cru sem `float64` via `domain.LerTotalDia`).
- **Saída:** mesmo recibo de `registrar_checkin` (`total_anterior`, `total_novo`,
  `progresso_texto`, `situacao`, `sequencia`, `eventos`), podendo emitir
  `SEQUENCIA_RECUPERADA` quando a correção religa a sequência (E7).

## 6. Representação de metas e erros

### Objeto discriminado de meta

Para evitar campos irrelevantes com `null` ou bitmasks expostos à LLM:

- `{ "modo": "SEM_META" }`
- `{ "modo": "DIARIA", "alvo_dia": 2000 }` (em `SIM_NAO`, `alvo_dia` é omitido)
- `{ "modo": "SEMANAL", "alvo_dia": 5, "vezes_semana": 3 }`
- `{ "modo": "DIAS_FIXOS", "alvo_dia": 5, "dias_semana": ["seg", "qua", "sex"] }`

### Erros de domínio (`isError: true`)

Erros HTTP/protocolo (401, 405, 429, 503, JSON-RPC inválido) ficam na camada
HTTP/MCP. Erros de domínio voltam no resultado da tool com `isError: true`,
código estável e mensagem em pt-BR (sem vazar existência de atividade de outro
usuário). O `structuredContent` do erro é
`{ "erro": { "codigo", "mensagem", "sugestao" }, "calendario": {...} }` e o
texto é `"<CODIGO>: <mensagem> <sugestão>"`:

| Código | Quando ocorre | Sugestão ao cliente |
|---|---|---|
| `ATIVIDADE_NAO_ENCONTRADA` | ID inexistente ou de outro usuário | Chamar `listar_atividades` para conferir o ID |
| `ATIVIDADE_ARQUIVADA` | Tentativa de escrita em atividade arquivada | Informar a pessoa; desarquivar é feito no app |
| `ACAO_INCOMPATIVEL` | Ex.: `somar` em `SIM_NAO`, ou `definir` em `QUANTIDADE` | Usar `definir` para sim/não ou `corrigir_dia` para substituir total |
| `VALOR_INVALIDO` | ≤ 0 em `somar`/`subtrair`, > 2 casas decimais, decimal em `CONTAGEM`, ou acima do teto | Informar unidade/formato aceito |
| `DATA_INVALIDA` | Formato inválido, futura ou anterior a `2000-01-01` | Conferir `calendario.hoje` |
| `INTERVALO_INVALIDO` | `inicio > fim` ou janela > 31 dias em `ver_historico` | Dividir em janelas de até 31 dias |
| `ESCOPO_INSUFICIENTE` | Chave `LEITURA` tentando chamar tool de escrita | Criar nova chave com permissão "Consultar e registrar" |
| `INDISPONIVEL` | Falha de infraestrutura (banco fora do ar); a mensagem nunca leva o erro interno | Tentar de novo em instantes |

## 7. Fora do escopo do MVP

Ficam para versões pós-1.0 (avaliadas após o uso real da `CI-29`):

- **CRUD de atividades no MCP** (`criar_atividade`, `atualizar_atividade`,
  `arquivar`/`desarquivar`) — configuração é rara e a UI web já resolve sem risco
  de RN-18 (zerar sequência por troca de modo).
- **Check-in em lote** — clientes já disparam chamadas em paralelo; evita
  semântica de falha parcial.
- **Chave de idempotência (`chave_operacao`) e tabela de recibos** — adiada para
  1.1, salvo se o spike `CI-33` mostrar que o cliente-alvo repete tool calls
  automaticamente após timeout.
- **Transporte `stdio` (`checkin mcp`)**, **Resources** e **Prompts** MCP.
- **OAuth 2.1 para conectores** — fora do MVP (Q12 fechada, `CI-38`
  descartada); só volta se um cliente futuro exigir.
- **Exclusão definitiva (`excluir_atividade`) e administração (`/admin`)** —
  nunca entram no MCP.

## 8. Clientes verificados

*(Preenchido ao concluir o spike `CI-33` e a validação ponta a ponta `CI-37`.)*

| Cliente | Versão / Canal | Transporte JSON | Bearer fixo | `destructiveHint` | Retry em timeout | `instructions` |
|---|---|---|---|---|---|---|
| Muse | conector MCP remoto (17/12/2026) | *(a confirmar na CI-37)* | ✅ | — | — | — |
| Grokbot | *(a validar na CI-33)* | — | — | — | — | — |
