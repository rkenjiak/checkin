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
    checagem defensiva na borda das tools de escrita. Uma chave `LEITURA` que
    chama `registrar_checkin` ou `corrigir_dia` mesmo assim recebe o erro de
    domínio `ESCOPO_INSUFICIENTE` (middleware do servidor `LEITURA`), e nada é
    gravado; uma tool que não existe continua com o erro de protocolo do SDK.
- **Validade (RN-29):** escolhida na criação entre **90 dias**, **1 ano**
  (padrão) ou **Sem vencimento** (`expira_em IS NULL`). Chave vencida recebe 401
  com mensagem legível em pt-BR.
- **Limite por conta (RN-28):** até **5 chaves ativas** por usuário (inserção
  atômica em 1 comando SQL).
- **Rate limit (RN-34):** limite por chave em memória, por instância
  (`golang.org/x/time/rate`): **30 requisições por minuto sustentadas, rajada
  de 20** (conectar já gasta 3: `initialize`, `notifications/initialized` e
  `tools/list`; e uma frase como "bebi água, li, corri…" dispara vários
  check-ins juntos).
  Conta toda requisição autenticada (`initialize`, `tools/list` e
  `tools/call`) e é aplicado logo depois de conferir a chave, **antes** de
  qualquer trabalho e do registro de último uso (a requisição recusada não vai
  ao banco). Acima do limite: `429 Too Many Requests` em JSON com
  `Retry-After` (segundos inteiros, arredondados para cima) e corpo
  `{ "erro": "LIMITE_DE_USO", "mensagem": "<pt-BR>" }`. A recusa não consome
  a cota. Limitadores parados pelo tempo de encher a rajada (40 s) são
  apagados numa varredura feita no máximo 1× por minuto, então a memória não
  cresce com chaves que deixaram de ser usadas.
- **Último uso (`ultimo_uso_em`):** gravado no máximo **1× por hora** (guarda
  em memória + `WHERE` condicional no SQL), em paralelo com a requisição
  (`sync.WaitGroup.Go`) e aguardado antes de responder: o primeiro byte da
  resposta espera a gravação terminar — nunca goroutine solta após a resposta
  (serverless congela o processo). A gravação tem limite próprio de **5 s**:
  um banco pendurado atrasa a resposta só até esse limite. Uma falha aqui só
  vai para o log (Warn); o cancelamento do cliente não a interrompe.

## 4. Instruções do servidor (`InitializeResult.instructions`)

O campo `instructions` enviado no handshake carrega o contexto mínimo de domínio
e o princípio P2. As duas últimas frases (sobre `registrar_checkin` e
`corrigir_dia`) só vão no servidor `ESCRITA`; no `LEITURA`, elas dão lugar a
"Esta conexão só consulta: para registrar, use o app." O texto também lembra que o campo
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
tipo). O `tools/list` de cada escopo está travado por um teste golden
(`internal/mcp/testdata/tools_list_leitura.golden.json` e
`tools_list_escrita.golden.json`; regravar com
`go test ./internal/mcp -run Golden -atualizar`).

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
    `float64`) e valida com `domain.LerValorCheckin` (sobre
    `domain.ParseCentesimos`; RN-05, RN-06): `CONTAGEM`, inteiro de 1 a 999;
    `QUANTIDADE`, de 0,01 a 99.999,99.
  - `data` (`string`, opcional, `YYYY-MM-DD`): padrão = `hoje`. Aceita
    `2000-01-01 ≤ data ≤ hoje` (RN-07).
- **Leitura dos números (`valor` e `total` de `corrigir_dia`):** o literal
  JSON vai direto para o domínio, sem `float64` (`0.29` é 29 centésimos, nunca
  `0.28999…`). Zeros à direita na fração são descartados (`5.250` = `5.25`,
  `2.0` = `2`); mais de 2 casas significativas (`5.255`) é recusado com
  `VALOR_INVALIDO` (sem arredondar). Também dão `VALOR_INVALIDO`: número
  negativo, notação científica (`1e3`), número em texto (`"250"`), decimal em
  `CONTAGEM`, `0` em `somar`/`subtrair` e valores acima do teto. Campo fora
  do schema (inclusive `usuario_id`), campo repetido no objeto
  (`{"valor":100,"valor":200}` → "Campo repetido: valor.", em vez de valer o
  último), argumento obrigatório ausente ou argumentos que não são um único
  objeto JSON também são `VALOR_INVALIDO`, com a mensagem dizendo qual.
- **`atividade_id`:** inteiro JSON; `2.0` vale `2` (como no JSON Schema
  `integer`). Texto (`"2"`), booleano, fração (`2.5`) ou expoente dão
  `VALOR_INVALIDO` ("atividade_id deve ser um número inteiro JSON…"), para a
  LLM não concluir que a atividade não existe; inteiro ≤ 0 ou inexistente dá
  `ATIVIDADE_NAO_ENCONTRADA`. Nas tools de leitura, o formato errado é
  recusado antes pela validação de schema do SDK (erro de validação em
  `isError`, sem código).
- **Comportamento:**
  - `somar` usa `SomarCheckin` (incremento atômico em 1 SQL).
  - `subtrair` usa `SubtrairCheckin` (piso 0): `total_anterior` mostra o que
    havia e `total_novo` fica em 0.
  - `definir` com `feito: false` desmarca (total 0); repetir `definir` com o
    mesmo `feito` não muda nada nem celebra.
  - Cancelamento HTTP do cliente não interrompe uma escrita já iniciada: a
    tool roda com `context.WithoutCancel` e um limite próprio de 20 s.
  - **Orçamento:** ≤ 4 consultas (a atividade, as ativas com as metas, os
    registros e a gravação) + 0 de autenticação com cache quente.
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
  mitigar duplicidade em retries. `total_anterior` é o total logo antes desta
  chamada (com outro registro no meio, o total devolvido menos o que esta
  chamada mudou).
- **Demais campos:** `unidade` como em `ver_dia` (`null` em `SIM_NAO`);
  `progresso_texto` é `Atividade.ProgressoDia` com a meta vigente no dia (o
  mesmo texto da Hoje); `situacao` é o estado do dia registrado, com o mesmo
  vocabulário de `ver_dia`; `sequencia` é a sequência **em hoje** (objeto de
  `ver_dia`, `null` em `SEM_META`); `eventos` é sempre uma lista (vazia quando
  nada fechou).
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
    lido como literal cru sem `float64` via `domain.LerTotalDia`: `CONTAGEM`,
    inteiro de 0 a 999.999; `QUANTIDADE`, de 0 a 999.999,99).
  - `feito` em `CONTAGEM`/`QUANTIDADE`, ou `total` em `SIM_NAO`:
    `ACAO_INCOMPATIVEL`.
- **Saída:** mesmo recibo de `registrar_checkin` (`total_anterior`, `total_novo`,
  `progresso_texto`, `situacao`, `sequencia`, `eventos`), sem `acao`, podendo
  emitir `SEQUENCIA_RECUPERADA` quando a correção religa a sequência (E7) e
  `TUDO_FEITO_HOJE` quando o dia corrigido é hoje.
- **Comportamento:** idempotente (a mesma correção de novo devolve
  `total_anterior == total_novo` e nenhum evento); cancelamento do cliente não
  interrompe a gravação, como em `registrar_checkin`. Orçamento: ≤ 4
  consultas (a atividade, duas leituras e a gravação).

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
| `ATIVIDADE_NAO_ENCONTRADA` | ID inteiro inexistente, ≤ 0 ou de outro usuário (formato errado é `VALOR_INVALIDO`) | Chamar `listar_atividades` para conferir o ID |
| `ATIVIDADE_ARQUIVADA` | Tentativa de escrita em atividade arquivada | Informar a pessoa; desarquivar é feito no app |
| `ACAO_INCOMPATIVEL` | Ex.: `somar` em `SIM_NAO`, ou `definir` em `QUANTIDADE` | Usar `definir` para sim/não ou `corrigir_dia` para substituir total |
| `VALOR_INVALIDO` | ≤ 0 em `somar`/`subtrair`, > 2 casas decimais, decimal em `CONTAGEM`, acima do teto, número em texto ou notação científica; também argumento ausente, malformado, repetido ou fora do schema, e `atividade_id` que não é inteiro JSON | Informar unidade/formato aceito |
| `DATA_INVALIDA` | Formato inválido, futura ou anterior a `2000-01-01` | Conferir `calendario.hoje` |
| `INTERVALO_INVALIDO` | `inicio > fim` ou janela > 31 dias em `ver_historico` | Dividir em janelas de até 31 dias |
| `ESCOPO_INSUFICIENTE` | Chave `LEITURA` tentando chamar tool de escrita | Criar nova chave com permissão "Consultar e registrar" |
| `INDISPONIVEL` | Falha de infraestrutura (banco fora do ar); a mensagem nunca leva o erro interno | Tentar de novo em instantes; nas tools de escrita, consultar `ver_dia` antes de repetir (a gravação pode ter chegado ao banco) |

## 7. Fora do escopo do MVP

Ficam para versões pós-1.0 (avaliadas após o uso real da `CI-29`):

- **CRUD de atividades no MCP** (`criar_atividade`, `atualizar_atividade`,
  `arquivar`/`desarquivar`) — configuração é rara e a UI web já resolve sem risco
  de RN-18 (zerar sequência por troca de modo).
- **Check-in em lote** — clientes já disparam chamadas em paralelo; evita
  semântica de falha parcial.
- **Chave de idempotência (`chave_operacao`) e tabela de recibos** — adiada para
  1.1, salvo se a validação com o cliente real (`CI-37`, passo 6 do
  [roteiro](#81-roteiro-de-validação-com-o-cliente-real)) mostrar que o
  cliente-alvo repete tool calls automaticamente após timeout.
- **Transporte `stdio` (`checkin mcp`)**, **Resources** e **Prompts** MCP.
- **OAuth 2.1 para conectores** — fora do MVP (Q12 fechada, `CI-38`
  descartada); só volta se um cliente futuro exigir.
- **Exclusão definitiva (`excluir_atividade`) e administração (`/admin`)** —
  nunca entram no MCP.

## 8. Clientes verificados

*(Preenchido ao concluir o spike `CI-33` e a validação ponta a ponta `CI-37`.
Legenda: ✅ confirmado · ❌ não funciona/não faz · — não verificado. Cada
coluna corresponde a um passo do [roteiro](#81-roteiro-de-validação-com-o-cliente-real).)*

| Cliente | Versão / Canal | Transporte JSON | Bearer fixo | `destructiveHint` | Retry em timeout | `instructions` |
|---|---|---|---|---|---|---|
| Muse | conector MCP remoto, preview da `CI-37` (18/12/2026) | ✅ | ✅ | ❌ (corrigiu sem pedir confirmação) | — (não observado) | ✅ (usou "sem registro", datas do servidor e tom neutro) |
| Grokbot | *(não validado; fora do texto do app)* | — | — | — | — | — |

**Resultado da validação com o Muse (18/12/2026, preview da `CI-37`):**
passos 1 (conectar), 2 (`ver_dia`), 4 (`registrar_checkin` hoje, sem pedir
confirmação, e com `data` de ontem), 5 (`corrigir_dia` de ontem para 1.500 ml,
**sem** pedir confirmação apesar de `destructiveHint: true`) e 8 (desconectar:
recusa com 401 na consulta seguinte, sem fluxo de OAuth; o Muse oferece
reconectar por uma página segura própria para colar o token novo) ✅. Passos
6 (timeout) e 7 (limite) não observados; o passo 9 (remover e-mail em
`/admin`) não foi executado à mão — o corte fica coberto pelos testes
automatizados (trigger `apaga_tokens_ao_remover_email`, `PodeEntrar` em toda
verificação e invalidação do cache ao mudar a allow list). Como o Muse não
pede confirmação em tools destrutivas, a proteção do `corrigir_dia` continua
sendo a idempotência e o recibo com `total_anterior`.

### 8.1 Roteiro de validação com o cliente real

Executado pelo dono, com o cliente real (Muse; Grokbot se disponível), num
deploy de **preview da Vercel** ou de **produção**. Anote o resultado de cada
passo na tabela acima (colunas indicadas) e o resumo no PR da `CI-37`, com
data, ambiente (URL do deploy, sem a chave) e versão do app (rodapé de
`/conta` ou `GET /health`). Nunca cole a chave em issue, PR, print ou log.

**Preparação**

1. Abra o deploy e entre com uma conta da allow list. Crie (ou confira)
   pelo menos uma atividade de cada tipo: uma `SIM_NAO` diária (ex.: "Ler"),
   uma `QUANTIDADE` com meta diária (ex.: "Beber água", 2.000 ml) e,
   opcional, uma `CONTAGEM`. Deixe um dia passado recente sem registro ou
   parcial em alguma delas (para o passo 5).
2. Em **Conta › Assistentes de IA**, crie a chave "Muse validação" com
   **Consultar e registrar** e validade 90 dias. Copie o endereço e a chave
   (aparecem uma única vez).
3. **Só no preview da Vercel** (Deployment Protection ligada): o cliente
   precisa mandar o cabeçalho `x-vercel-protection-bypass: <segredo>` (o
   segredo de "Protection Bypass for Automation" do projeto). Se o cliente não
   aceita cabeçalhos extras, use produção ou um deploy sem proteção. Sem o
   bypass, a Vercel responde 401 com HTML antes de chegar no app — não é o 401
   JSON do CheckIn.
4. Opcional, para comparar depois: confirme com `curl` que o endereço responde
   (sem colar a chave no histórico do shell, por exemplo com `read -s CHAVE`):

   ```sh
   curl -s -X POST "$URL/mcp" -H "Authorization: Bearer $CHAVE" \
     -H "Content-Type: application/json" -H "Accept: application/json, text/event-stream" \
     -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
   ```

   Deve vir `200` com as 5 tools; sem a chave, `401` em JSON.

**Passos com o cliente**

| # | Passo | O que fazer | O que observar (anotar) |
|---|---|---|---|
| 1 | Conectar | No Muse, adicione um servidor MCP remoto com o endereço `…/mcp` e a chave como Bearer (mais o bypass, no preview). | Conectou? Lista as 5 tools (`ver_dia`, `listar_atividades`, `ver_historico`, `registrar_checkin`, `corrigir_dia`)? Em **Conta › Assistentes de IA**, a conexão mostra "último uso" de agora. → coluna **Bearer fixo**. |
| 2 | Consultar | "O que falta hoje no CheckIn?" e "Como foi minha semana?". | Chamou `ver_dia` e `ver_historico`? Respondeu com os dados certos (datas de Brasília, totais, sequência)? Nenhum erro de transporte (sessão, SSE, `Mcp-Session-Id`)? → coluna **Transporte JSON**. |
| 3 | Instruções | Na mesma conversa, pergunte de um dia sem registro ("e anteontem?") e peça "como está minha sequência?". | Usa "sem registro" e tom sem culpa? Usa as datas e a sequência do servidor, sem recalcular nem citar UTC? Se o cliente mostra o contexto do servidor, as `instructions` aparecem? → coluna **`instructions`** (✅ se segue, ❌ se ignora). |
| 4 | Registrar | "Bebi 250 ml de água" e depois "li hoje". | Chamou `registrar_checkin` com `somar` 250 e `definir` `feito: true`? Pediu confirmação antes? (o esperado é **não** pedir: `destructiveHint: false`). A resposta cita o total novo ("… de 2.000 ml") e celebra só quando há evento (`META_DIA_FECHADA`, `TUDO_FEITO_HOJE`)? Confira na Hoje do app que os totais batem. |
| 5 | Corrigir dia passado | "Na verdade, anteontem eu bebi 1.800 ml no total" (ou "zera a água de ontem"). | Chamou `corrigir_dia` (não `registrar_checkin`)? **Pediu confirmação antes de executar?** (`destructiveHint: true`). Respondeu com o total anterior e o novo? Se religou a sequência, falou em sequência recuperada? Confira no calendário da atividade. → coluna **`destructiveHint`** (✅ se pediu confirmação; ❌ se executou direto — não é bug do CheckIn, só registra o comportamento). |
| 6 | Timeout e repetição | Se o cliente tiver como simular (rede ruim, modo avião logo depois de pedir "soma mais 250 ml") ou se um timeout acontecer naturalmente, observe; não force duplicidade em dados reais além de 1 tentativa. | O cliente **repetiu sozinho** a mesma tool call após o timeout? Consultou `ver_dia` antes de repetir (como pedem as `instructions`)? O total final ficou duplicado? → coluna **Retry em timeout** (❌ = não repete; ✅ = repete sozinho, e então reavaliar a chave de idempotência da §7). Se não der para observar, deixe "—" e anote por quê. |
| 7 | Limite de uso (opcional) | Peça várias consultas seguidas rapidamente (mais de 20 em poucos segundos). Antes, num pedido normal com vários check-ins ("bebi água, li e corri 5 km"), confira que **não** bate no limite. | O cliente mostra um erro legível e se recupera depois de ~2 s (`429` com `Retry-After`)? Anote como ele exibe. |
| 8 | Desconectar | Em **Conta › Assistentes de IA**, [Desconectar] a chave e, logo em seguida, peça uma consulta ao Muse. | Recusa em até **1 minuto** (outras instâncias da Vercel expiram o cache em ≤ 60 s)? O cliente mostra erro de autenticação (401), sem cair num fluxo de OAuth? Anote o tempo até a recusa. |
| 9 | Remover o e-mail em `/admin` | Crie outra chave (para uma conta de teste da allow list, não a do admin), conecte, confira que consulta, e então remova o e-mail dessa conta em `/admin`. Peça outra consulta. | Recusa em até **1 minuto**? A chave some da lista da conta (trigger apaga as chaves)? Reponha o e-mail depois, se precisar. |

**Depois**

- Desfaça no app os registros de teste que não forem reais (calendário da
  atividade › editor do dia).
- Apague as chaves de teste que sobrarem.
- Revise a copy de ajuda de `/conta/assistentes`
  (`internal/web/views/assistentes.templ`: a introdução, que cita "Muse ou
  Grokbot", e a instrução "No assistente, adicione um servidor MCP…") com o
  que foi observado: nome exato da opção no Muse, se o Bearer vai num campo
  próprio, se o assistente pede confirmação antes de corrigir um dia. Tire o
  Grokbot do texto se não for validado.
- Preencha a tabela acima e cole no PR o resumo por passo (✅/❌ e
  observações). Se algum passo falhar, abra uma issue com o passo, o
  comportamento visto e o esperado.
