# Backlog do MVP

> Ordem de execução das issues até a 1.0 (e a primeira da 1.1). Cada issue é
> **um PR vertical** (banco → domínio → handler → tela), tamanho **P** (≤ 1 dia)
> ou **M** (2–3 dias), com id estável `CI-NN` e título em Conventional Commit
> ([FLUXO_GIT.md](FLUXO_GIT.md)). O que construir está em
> [REQUISITOS.md](REQUISITOS.md); como, em [ARQUITETURA.md](ARQUITETURA.md),
> [MCP.md](MCP.md), [UX.md](UX.md) e [IDENTIDADE_VISUAL.md](IDENTIDADE_VISUAL.md).
>
> As issues do GitHub ([#6–#37, #73–#77, #97–#99](https://github.com/rkenjiak/checkin/issues?q=is%3Aissue+CI-), marcos por versão e etiquetas por épico/tamanho) foram abertas a partir desta lista, com o mesmo id, título,
> critérios e ordem. Ao mudar uma issue, mude aqui e lá.

## Épicos

| Épico | Nome | Issues | Versões |
|---|---|---|---|
| E0 | Requisitos e contratos | — (concluído: estes documentos) | 0.2.0 |
| E1 | Design system e navegação | CI-01, CI-02, CI-03, CI-10, CI-25, #85, #111, #139 | 0.2.0, 0.3.0, 0.7.0, 1.1.0, 1.3.0 |
| E2 | Atividades configuráveis | CI-04, CI-05, CI-06, CI-07, CI-08, CI-09, CI-18, CI-30 | 0.2.0, 0.3.0, 1.1.0 |
| E3 | Hoje e check-in rápido | CI-14, CI-15, CI-16, CI-17, #118, #119, #122, #127, #128 | 0.3.0, 1.1.0, 1.2.0 |
| E4 | Sequência e recorde | CI-19, CI-20, CI-21 | 0.4.0 |
| E5 | Histórico e correção retroativa | CI-22, CI-23, CI-24, CI-40, #142, #144, #147 | 0.5.0, 1.0.0, 1.3.0 |
| E6 | PWA, conta, acesso e administração | CI-11, CI-12, CI-13, CI-31, CI-32, CI-26, CI-39, #86 | 0.3.0, 0.7.0, 1.0.0, 1.2.0 |
| E7 | Qualidade e lançamento | CI-27, CI-28, CI-41, CI-29, #120 | 0.7.0, 1.0.0, 1.1.0 |
| E8 | Assistentes de IA (MCP) | CI-33, CI-34, CI-35, CI-36, CI-37 | 0.6.0 |

O antigo item "docs: consolida decisões Q1–Q11, regras e modelo de dados" (M-01)
foi entregue por este conjunto de documentos (REQUISITOS, UX,
IDENTIDADE_VISUAL, ARQUITETURA e este BACKLOG) e não vira issue.

## Roadmap

| Versão | Marco | Issues | P | M |
|---|---|---|---:|---:|
| 0.2.0 | Base visual e atividades configuráveis | CI-01, CI-02, CI-03, CI-04, CI-05, CI-06, CI-07, CI-08, CI-09 | 4 | 5 |
| 0.3.0 | Usável no celular | CI-10, CI-11, CI-12, CI-13, CI-31, CI-32, CI-14, CI-15, CI-16, CI-17, CI-18 | 6 | 5 |
| 0.4.0 | Sequência e recorde | CI-19, CI-20, CI-21 | 1 | 2 |
| 0.5.0 | Histórico e correção | CI-22, CI-23, CI-24 | 1 | 2 |
| 0.6.0 | Assistentes (MCP) | CI-33, CI-34, CI-35, CI-36, CI-37 | 1 | 4 |
| 0.7.0 | Polimento | CI-25, CI-26, CI-27, CI-28, #85 | 3 | 2 |
| 1.0.0 | Lançamento | CI-39, CI-40, CI-41, CI-29 | 4 | 0 |
| 1.1.0 | Depois do MVP | #111, #119, #120, #122, #118, CI-30 | 6 | 0 |
| 1.2.0 | Seus dados | #86, #127, #128 | 2 | 1 |
| 1.3.0 | Entender a evolução | #139, #142, #144, #147 | 0 | 4 |
| **Total** | | **53** | **28** | **25** |

Depois da 1.3.0 (sem marco fixo ainda): issues de avaliação/evolução já abertas no GitHub ([#131](https://github.com/rkenjiak/checkin/issues/131) baixar os check-ins em CSV, [#87](https://github.com/rkenjiak/checkin/issues/87) melhorias MCP + `idempotency_key`, [#88](https://github.com/rkenjiak/checkin/issues/88) PIN no `/admin`, [#100](https://github.com/rkenjiak/checkin/issues/100) leituras em paralelo, [#101](https://github.com/rkenjiak/checkin/issues/101) resumo materializado, [#102](https://github.com/rkenjiak/checkin/issues/102) `checkin migrate`, [#103](https://github.com/rkenjiak/checkin/issues/103) revogação seletiva de sessões, [#104](https://github.com/rkenjiak/checkin/issues/104) cache negativo de tokens MCP, [#132](https://github.com/rkenjiak/checkin/issues/132) proteger a criação de chave de assistente, [#138](https://github.com/rkenjiak/checkin/issues/138) cabeçalho fixo ao rolar, [#145](https://github.com/rkenjiak/checkin/issues/145) ordem manual das atividades e [#143](https://github.com/rkenjiak/checkin/issues/143) pausa planejada, que pode não ser feita); além de itens sem issue ainda: excluir a conta pela interface, meta de soma semanal e demais melhorias do MCP (CRUD de atividades, lote de check-ins, `stdio`, Resources e Prompts).

## Grafo de dependências

Resumo (as setas apontam para quem depende):

```
0.2.0  CI-01 ┐
       CI-02 ┴→ CI-03 ┐
       CI-04 ─────────┴→ CI-05 ─┬→ CI-06 → CI-08
                                ├→ CI-07
                                └→ CI-09
0.3.0  CI-03 → CI-10 ─┬→ CI-11
                      ├→ CI-12 → CI-13 → CI-31 → CI-32 (+ CI-11)
       CI-09 ─────────┴→ CI-14 ─┬→ CI-15 → CI-16 → CI-17 (+ CI-08)
                                └→ CI-18
0.4.0  CI-16 → CI-19 → CI-20 (+ CI-07) → CI-21
0.5.0  CI-20 → CI-22 → CI-23          CI-17 → CI-24
0.6.0  CI-33 ────────→ CI-35 ┐
       CI-23 → CI-34 ────────┴→ CI-36 → CI-37
0.7.0  CI-03 → CI-25    CI-12 + CI-16 + CI-35 → CI-26    CI-24 + CI-26 + CI-35 → CI-27    CI-22 + CI-37 → CI-28
1.0.0  CI-39 → CI-41    CI-27 + CI-28 + CI-37 + CI-39 + CI-40 + CI-41 → CI-29
1.1.0  CI-29 → CI-30    #119 → #122    #111 (entregue na 1.0.0), #118 e #120, independentes
1.2.0  #86, independente    #127 e #128, independentes (em sequência: as duas mexem em hoje.templ)
1.3.0  #144 → #142 → #147 (em sequência: mexem na página da atividade)    #139, independente
```

Completo (o GitHub desenha o Mermaid):

```mermaid
flowchart LR
  subgraph v0_2_0["0.2.0"]
    CI01["CI-01"]
    CI02["CI-02"]
    CI03["CI-03"]
    CI04["CI-04"]
    CI05["CI-05"]
    CI06["CI-06"]
    CI07["CI-07"]
    CI08["CI-08"]
    CI09["CI-09"]
  end
  subgraph v0_3_0["0.3.0"]
    CI10["CI-10"]
    CI11["CI-11"]
    CI12["CI-12"]
    CI13["CI-13"]
    CI31["CI-31"]
    CI32["CI-32"]
    CI14["CI-14"]
    CI15["CI-15"]
    CI16["CI-16"]
    CI17["CI-17"]
    CI18["CI-18"]
  end
  subgraph v0_4_0["0.4.0"]
    CI19["CI-19"]
    CI20["CI-20"]
    CI21["CI-21"]
  end
  subgraph v0_5_0["0.5.0"]
    CI22["CI-22"]
    CI23["CI-23"]
    CI24["CI-24"]
  end
  subgraph v0_6_0["0.6.0"]
    CI33["CI-33"]
    CI34["CI-34"]
    CI35["CI-35"]
    CI36["CI-36"]
    CI37["CI-37"]
  end
  subgraph v0_7_0["0.7.0"]
    CI25["CI-25"]
    CI26["CI-26"]
    CI27["CI-27"]
    CI28["CI-28"]
    I85["#85"]
  end
  subgraph v1_0_0["1.0.0"]
    CI39["CI-39"]
    CI40["CI-40"]
    CI41["CI-41"]
    CI29["CI-29"]
  end
  subgraph v1_1_0["1.1.0"]
    I111["#111"]
    I118["#118"]
    I119["#119"]
    CI30["CI-30"]
    I120["#120"]
    I122["#122"]
  end
  subgraph v1_2_0["1.2.0"]
    I86["#86"]
    I127["#127"]
    I128["#128"]
  end
  subgraph v1_3_0["1.3.0"]
    I139["#139"]
    I142["#142"]
    I144["#144"]
    I147["#147"]
  end
  CI01 --> CI03
  CI02 --> CI03
  CI03 --> CI05
  CI04 --> CI05
  CI05 --> CI06
  CI05 --> CI07
  CI06 --> CI08
  CI05 --> CI09
  CI03 --> CI10
  CI10 --> CI11
  CI10 --> CI12
  CI12 --> CI13
  CI13 --> CI31
  CI31 --> CI32
  CI11 --> CI32
  CI09 --> CI14
  CI10 --> CI14
  CI14 --> CI15
  CI15 --> CI16
  CI16 --> CI17
  CI08 --> CI17
  CI14 --> CI18
  CI16 --> CI19
  CI19 --> CI20
  CI07 --> CI20
  CI20 --> CI21
  CI20 --> CI22
  CI22 --> CI23
  CI17 --> CI24
  CI23 --> CI34
  CI33 --> CI35
  CI11 --> CI35
  CI31 --> CI35
  CI34 --> CI36
  CI35 --> CI36
  CI36 --> CI37
  CI03 --> CI25
  CI12 --> CI26
  CI16 --> CI26
  CI35 --> CI26
  CI24 --> CI27
  CI26 --> CI27
  CI35 --> CI27
  CI22 --> CI28
  CI37 --> CI28
  CI27 --> CI29
  CI28 --> CI29
  CI37 --> CI29
  CI39 --> CI41
  CI39 --> CI29
  CI40 --> CI29
  CI41 --> CI29
  CI29 --> CI30
  I119 --> I122
```

## Definição de pronto

Vale para toda issue, além dos critérios próprios:

- Testes automatizados (domínio em tabela; handlers com `httptest`; store nos dois drivers quando mexe em SQL).
- Funciona sem JavaScript (formulário + 303) e com htmx.
- Nenhum `style=""`, `<script>` inline ou recurso do htmx que dependa de `eval` (CSP `'self'`, `allowEval: false`).
- Linha no `CHANGELOG.md` em [Não lançado] quando muda o que o usuário vê.
- `make lint`, `make test` e `make verificar-gerado` verdes.
- Um PR vertical (do banco à tela), título em Conventional Commit igual ao da issue.

## Issues

### 0.2.0 — Base visual e atividades configuráveis

#### CI-01 · `style(ui): tokens "Caderno Vivo", escuro automático e teste de contraste`

**E1 · 0.2.0 · P · depende de: —** · issue [#6](https://github.com/rkenjiak/checkin/issues/6)

A 0.1.0 usa `stone` + âmbar `#d97706` com texto branco (3,19:1, reprova AA). A identidade "Caderno Vivo" e os tokens finais estão fechados. Trocar `static/css/tailwind.css` pelos tokens finais (claro e escuro automático), ajustar o `<head>` e trocar as classes da paleta padrão nas telas atuais pelos tokens. A fonte própria fica para a CI-25 (sem `@font-face` aqui).

- [ ] `static/css/tailwind.css` com os tokens e o `@theme inline` de IDENTIDADE_VISUAL §11 (sem o `@font-face`): `--color-*: initial`, `color-scheme: light dark`, escuro **só** por `prefers-color-scheme` (sem `data-tema`, sem cookie).
- [ ] Teste Go lê os `--cor-*` OKLCH do `tailwind.css`, converte para sRGB e verifica todos os pares da tabela de contrastes nos dois modos (texto ≥ 4,5:1; não-texto ≥ 3:1). Mudar um token e quebrar o contraste faz o teste falhar.
- [ ] Nenhuma classe da paleta padrão (`stone-*`, `amber-*`, `white`, `black`) nos `.templ` (checagem automatizada em `make verificar-gerado` ou teste).
- [ ] `<head>` com os dois `<meta name="theme-color">` (`#FAF7F1` / `#15120F`) e `viewport-fit=cover`; `body` em `bg-fundo text-texto`.
- [ ] Telas atuais (lista, formulário, entrar, erro) legíveis no claro e no escuro.

Referências: [IDENTIDADE_VISUAL › 3. Paleta](IDENTIDADE_VISUAL.md#3-paleta) · [IDENTIDADE_VISUAL › 3.3 Contrastes verificados](IDENTIDADE_VISUAL.md#33-contrastes-verificados) · [IDENTIDADE_VISUAL › 11. Tailwind v4](IDENTIDADE_VISUAL.md#11-tailwind-v4)

#### CI-02 · `feat(ui): ícones Lucide como componentes Templ`

**E1 · 0.2.0 · P · depende de: —** · issue [#7](https://github.com/rkenjiak/checkin/issues/7)

A interface usa ícones Lucide (licença ISC, que exige manter o aviso de copyright) e nenhum emoji como ícone. Criar `internal/web/views/icones.templ` com só os ícones usados no MVP e commitar a licença.

- [ ] `icones.templ` com os ícones da lista de IDENTIDADE_VISUAL §5, cada um como componente (`templ IconeCheck(classe string)`), versão do Lucide fixada em comentário.
- [ ] SVG com `stroke="currentColor"`, `stroke-width="2"`, `aria-hidden="true"` e `focusable="false"`; sem `style=`, sem `id`/`<defs>` (teste renderiza cada ícone e confere).
- [ ] `internal/web/views/icones/LICENSE-lucide.txt` (ISC + MIT do Feather) commitado.

Referências: [IDENTIDADE_VISUAL › 5. Iconografia](IDENTIDADE_VISUAL.md#5-iconografia)

#### CI-03 · `feat(ui): componentes Templ base e telas da 0.1.0 migradas`

**E1 · 0.2.0 · M · depende de: CI-01, CI-02** · issue [#8](https://github.com/rkenjiak/checkin/issues/8)

As próximas telas (formulário, Hoje, calendário) dependem de componentes acessíveis e compatíveis com a CSP `'self'`. Criar os componentes Templ base sobre as classes de componente do `tailwind.css`, migrar as telas existentes e endurecer a config do htmx.

- [ ] Componentes `Botao` (primário, secundário, perigo, fantasma), `Campo` (erro com `aria-invalid` + `aria-describedby`), `Cartao`, `Selo`, `ChipRapido` (rótulo livre, ≥ 44 px), `BotaoCheckin` (`aria-pressed`, rótulo estável, 56/48 px), `BarraProgresso` (`<progress aria-hidden="true">`), `Aviso` e `EstadoVazio`.
- [ ] Telas da 0.1.0 migradas para os componentes. Teste renderiza as páginas e falha se houver `style=` ou `<script>` inline.
- [ ] `views.htmxConfig` com `allowEval: false` (mantendo `includeIndicatorStyles: false` e o 422 liberado); nenhum `hx-on`.
- [ ] Região de avisos única no layout: `#avisos` com `role="status"` e filho `role="alert"` para erros.
- [ ] Foco visível em todos os interativos; alvos ≥ 44 × 44 px; nenhum texto < 12 px; campos com 16 px em qualquer largura (sem zoom no iOS).
- [ ] Barra de progresso "feita" verde no Chrome **e** no Firefox (regras `-webkit-`/`-moz-` separadas), conferido no PR.
- [ ] `prefers-reduced-motion` anula escalas e animações.

Referências: [IDENTIDADE_VISUAL › 11. Tailwind v4](IDENTIDADE_VISUAL.md#11-tailwind-v4) · [IDENTIDADE_VISUAL › 12. Regras de CSP](IDENTIDADE_VISUAL.md#12-regras-de-csp) · [UX › 6. Componentes e estados](UX.md#6-componentes-e-estados)

#### CI-04 · `feat(atividades): recria atividades com tipo, meta e valores rápidos`

**E2 · 0.2.0 · M · depende de: —** · issue [#9](https://github.com/rkenjiak/checkin/issues/9)

A 0.1.0 só tem `frequencia` + `meta` em vezes. Os dados de produção são de teste (✅), então a tabela é recriada sem conversão. Fuso fixo (✅ Q10): nenhuma coluna de fuso. Migração nova (a inicial não se reescreve) que recria `atividades` com todas as colunas da 1.0, e o domínio genérico: tipos, modos de meta, centésimos, valores rápidos, `nome_chave`. O formulário atual ganha os campos novos de forma crua (tudo visível); a página própria vem na CI-05.

- [ ] Migração goose nova faz `DROP` + `CREATE` de `atividades` conforme ARQUITETURA (inclui `valores_rapidos`, `meta_desde`, `sequencia_desde`, `arquivada_em`, `nome_chave` e os `CHECK`), sem converter dados; `usuarios` não muda; o `down` volta ao schema da 0.1.0.
- [ ] `internal/domain`: `Data`, `Centesimos` (aceita "," e ".", até 2 casas; formata pt-BR, E11), `TipoRegistro`, `ModoMeta`, normalização de `nome_chave` (minúsculas sem acento) e `ValidarAtividade` com tabela de casos ("5,2", "5.2", "5,255", "0", unidade obrigatória em Quantidade, alvo por tipo).
- [ ] Valores rápidos no domínio: parse, validação e serialização em centésimos (RN-12), cobrindo a tabela E13.
- [ ] Nome duplicado com acento ("ÁGUA" × "água") → 422, nos dois drivers (`make test` e `make test-turso`).
- [ ] O domínio não conhece nenhuma atividade específica (princípio P3); nenhuma função de `internal/domain` lê o relógio.
- [ ] O CRUD atual continua funcionando com os campos novos, com e sem JS.

Referências: [REQUISITOS › RF-02 Atividades](REQUISITOS.md#rf-02-atividades) · [REQUISITOS › RF-03 Tipo, unidade e valores rápidos](REQUISITOS.md#rf-03-tipo-unidade-e-valores-rápidos) · [REQUISITOS › 8.1 Gerais](REQUISITOS.md#81-gerais) · [REQUISITOS › 9. Exemplos para testes de domínio](REQUISITOS.md#9-exemplos-para-testes-de-domínio) · [ARQUITETURA › Modelo de dados](ARQUITETURA.md#modelo-de-dados-alvo-do-mvp)

#### CI-05 · `feat(atividades): formulário configurável em página própria`

**E2 · 0.2.0 · M · depende de: CI-03, CI-04** · issue [#10](https://github.com/rkenjiak/checkin/issues/10)

O formulário inline da 0.1.0 não comporta tipo, unidade, valores rápidos e meta. O formulário precisa funcionar sem JS e servir a qualquer atividade (P3). Páginas de criar/editar com campos condicionais por CSS `:has()`, valores rápidos configuráveis por atividade e a lista de atividades com o resumo da meta.

- [ ] `GET/POST /atividades/nova` e `GET/POST /atividades/{id}/editar` substituem a edição inline; `GET /atividades/{id}` vira a página da atividade (nome, resumo da meta, [Editar]); rotas antigas removidas conforme ARQUITETURA.
- [ ] `/atividades` lista as ativas em ordem alfabética com o resumo ("Quantidade · 2.000 ml por dia").
- [ ] Cartões-opção de tipo, chips de unidade (+ "outra"), controle segmentado de meta e stepper de X; campos condicionais por `:has()`. Sem suporte (ou sem JS), tudo aparece e o servidor ignora o que não se aplica.
- [ ] Valores rápidos: até 3 campos opcionais em Contagem e Quantidade. O `app.js` sugere valores pela unidade (`data-sugestoes` nos chips) **só se os campos estiverem vazios**; sem JS ficam vazios. O que vale é o salvo (E13). Nenhum mapa por unidade fora do formulário.
- [ ] `inputmode` correto; na edição, aviso "Trocar a unidade não converte os valores já registrados."
- [ ] Erro de validação: 422 com mensagem por campo (`aria-invalid` + `aria-describedby`) e foco no primeiro erro, com e sem JS; sucesso: 303.

Referências: [UX › 3.6 Nova / editar atividade](UX.md#36-nova--editar-atividade-atividadesnova-atividadesideditar) · [REQUISITOS › RF-02 Atividades](REQUISITOS.md#rf-02-atividades) · [REQUISITOS › RF-03 Tipo, unidade e valores rápidos](REQUISITOS.md#rf-03-tipo-unidade-e-valores-rápidos) · [ARQUITETURA › Rotas](ARQUITETURA.md#rotas-alvo-do-mvp)

#### CI-06 · `feat(atividades): meta em dias fixos da semana`

**E2 · 0.2.0 · P · depende de: CI-05** · issue [#11](https://github.com/rkenjiak/checkin/issues/11)

O modo "Dias fixos" cobra só os dias escolhidos (ex.: corrida seg/qua/sex). Bitmask de dias no domínio, chips no formulário e resumo textual.

- [ ] `domain.DiasSemana` (bit0 = seg … bit6 = dom) com resumo ("seg, qua, sex", "dias úteis", "fim de semana", "todos os dias") testado para os 127 valores.
- [ ] Chips S T Q Q S S D em `<fieldset>` + `<legend>`, com rótulos acessíveis por extenso ("segunda-feira"…).
- [ ] "Dias fixos" sem nenhum dia → 422 "Escolha pelo menos um dia."

Referências: [REQUISITOS › RF-04 Meta](REQUISITOS.md#rf-04-meta) · [UX › 3.6 Nova / editar atividade](UX.md#36-nova--editar-atividade-atividadesnova-atividadesideditar)

#### CI-07 · `feat(atividades): mudar a meta não reescreve o passado`

**E2 · 0.2.0 · M · depende de: CI-05** · issue [#12](https://github.com/rkenjiak/checkin/issues/12)

Q7 ✅: o passado é avaliado com a meta da época. O versionamento entra já na 0.2.0 para que toda mudança de meta feita a partir do uso real (0.3.0) fique guardada; o cálculo com a meta da época vem na CI-20. Tabela `metas_anteriores` + trigger, `UPDATE` único com `CASE` para `meta_desde`/`sequencia_desde` e a função pura `MetaVigente`.

- [ ] Migração cria `metas_anteriores` e o trigger `guarda_meta_anterior` (ARQUITETURA); criados pelo goose em lote também no libSQL (teste remoto).
- [ ] `AtualizarAtividade` é um único `UPDATE` com `CASE` para `meta_desde` e `sequencia_desde` (RN-13, RN-18).
- [ ] Mudar a meta duas vezes no mesmo dia gera **uma** versão anterior (E6); mudar só nome, descrição, unidade ou valores rápidos não mexe em `meta_desde`; trocar o modo preenche `sequencia_desde`.
- [ ] `domain.MetaVigente` (RN-14) com casos: antes da primeira versão, na fronteira `ate`, versão atual.
- [ ] Após salvar uma meta nova: "A nova meta vale a partir de hoje." Ao escolher outro modo: aviso de que a sequência recomeça (por `:has()`, sem JS).
- [ ] Testes do store nos dois drivers.

Referências: [REQUISITOS › RF-04 Meta](REQUISITOS.md#rf-04-meta) · [REQUISITOS › 8.2 Meta vigente](REQUISITOS.md#82-meta-vigente-versionamento-q7) · [REQUISITOS › 9. Exemplos para testes de domínio](REQUISITOS.md#9-exemplos-para-testes-de-domínio) · [ARQUITETURA › Modelo de dados](ARQUITETURA.md#modelo-de-dados-alvo-do-mvp)

#### CI-08 · `feat(atividades): modelos prontos na criação`

**E2 · 0.2.0 · P · depende de: CI-06** · issue [#13](https://github.com/rkenjiak/checkin/issues/13)

Modelos poupam configuração no primeiro uso, mas são só atalhos (P3): o domínio não sabe o que é "água". Lista fixa de 6 modelos na camada web que pré-preenche o formulário de nova atividade.

- [ ] Os 6 modelos de RF-05 (com unidade, meta e valores rápidos) ficam na camada web (ex.: `internal/web/handlers`), **não** em `internal/domain`.
- [ ] Atalhos em `/atividades/nova` usam `?modelo=<slug>` e só pré-preenchem o formulário; nada é gravado até salvar.
- [ ] Slug desconhecido abre o formulário vazio, sem erro; teste garante que todo modelo passa em `ValidarAtividade`.
- [ ] Modelo com nome já existente → erro normal de nome duplicado ao salvar.

Referências: [REQUISITOS › RF-05 Modelos prontos](REQUISITOS.md#rf-05-modelos-prontos) · [REQUISITOS › 2. Princípios de produto](REQUISITOS.md#2-princípios-de-produto)

#### CI-09 · `feat(atividades): arquivar, desarquivar e página Arquivadas`

**E2 · 0.2.0 · M · depende de: CI-05** · issue [#14](https://github.com/rkenjiak/checkin/issues/14)

Arquivar tira a atividade de uso sem perder o histórico (Q4). Ações de arquivar/desarquivar na zona de perigo da edição, página de arquivadas e regras de unicidade e limite contando arquivadas.

- [ ] `POST /atividades/{id}/arquivar` e `/desarquivar` (404 para atividade de outro usuário), disponíveis na zona de perigo de Editar e em Arquivadas, nunca na lista principal.
- [ ] `/atividades/arquivadas` lista com a data de arquivamento, [Desarquivar] e o estado vazio "Nada arquivado."; link "Arquivadas (n)" em `/atividades` quando n > 0.
- [ ] Arquivada some de `/atividades`; a página da atividade fica somente leitura com a faixa "Atividade arquivada · Desarquivar".
- [ ] Limite de 100 e unicidade de `nome_chave` contam arquivadas; criar com nome de uma arquivada → 422 dizendo que ela está arquivada, com link para Arquivadas.

Referências: [REQUISITOS › RF-06 Arquivar, desarquivar e excluir](REQUISITOS.md#rf-06-arquivar-desarquivar-e-excluir) · [UX › 3.7 Atividades](UX.md#37-atividades-atividades-e-arquivadas-atividadesarquivadas)

### 0.3.0 — Usável no celular

#### CI-10 · `feat(ui): navegação Hoje · Atividades · Conta no celular e no PC`

**E1 · 0.3.0 · M · depende de: CI-03** · issue [#15](https://github.com/rkenjiak/checkin/issues/15)

No PWA em tela cheia não há controles do navegador; a navegação precisa estar no polegar. No PC, coluna única com navegação no topo (sem mestre-detalhe). Shell responsivo do layout: barra inferior no celular, barra no topo no PC, cabeçalho de tela com safe areas.

- [ ] Celular (< 768 px): barra inferior com 3 abas (`circle-check` Hoje, `list` Atividades, `circle-user` Conta), ícone + rótulo, 56 px + `env(safe-area-inset-bottom)`; aba ativa em `text-marca-texto` com `aria-current="page"`.
- [ ] PC (≥ 768 px): barra no topo com logo, as 3 abas e [+ Nova atividade]; conteúdo em `max-w-3xl`; sem barra lateral, painel ou aba Histórico.
- [ ] Cabeçalho em `bg-fundo` (mesma cor do `theme-color`) com safe area no topo; link "Pular para o conteúdo"; "Sair" sai do cabeçalho (vai para a Conta, CI-11).
- [ ] Barra inferior escondida em formulários e confirmações, que mostram "✕ Cancelar" / "← Voltar".
- [ ] Sem rolagem horizontal a partir de 320 px; tudo funciona sem JS.

Referências: [UX › 2. Navegação](UX.md#2-navegação) · [REQUISITOS › 4. Decisões](REQUISITOS.md#4-decisões)

#### CI-11 · `feat(conta): página Conta com versão, Sobre e como instalar`

**E6 · 0.3.0 · P · depende de: CI-10** · issue [#16](https://github.com/rkenjiak/checkin/issues/16)

A aba Conta concentra o que não é uso diário. Fuso fixo (✅ Q10) e escuro automático: nada para configurar. Página `/conta` informativa com sair.

- [ ] `GET /conta` mostra nome, e-mail, [Sair] (`POST /sair`), versão + commit (mesma fonte do `/health`), link "Novidades" (changelog) e "Para apagar sua conta e seus dados, fale com o administrador."
- [ ] Textos informativos "Semana de segunda a domingo" e "Horário de Brasília" (sem seletor de fuso nem de tema).
- [ ] Bloco "Instale o CheckIn" com instruções curtas para Android e iOS, escondido em `@media (display-mode: standalone)`.

Referências: [REQUISITOS › RF-14 Conta e Sobre](REQUISITOS.md#rf-14-conta-e-sobre) · [UX › 3.9 Conta](UX.md#39-conta-conta)

#### CI-12 · `feat(pwa): ícones do app e manifest instalável`

**E6 · 0.3.0 · P · depende de: CI-10** · issue [#17](https://github.com/rkenjiak/checkin/issues/17)

A família precisa instalar o app já na 0.3.0 para acumular histórico. O "C+✓" vira borrão a 16 px, e o gradiente com `id` colide entre SVGs. Ícones finais (favicon simplificado, "C+✓" sólido, maskable em escala maior), manifest na raiz e metas iOS.

- [ ] `favicon.svg` só com o ✓ (traço 9/64) legível a 16 px, mais `favicon-32.png` de reserva.
- [ ] "C+✓" com fundo **sólido** `#BD4919`, sem gradiente, `id` ou opacidade, em `icon.svg` (e `assets/icon.svg`), `apple-touch-icon` 180, `icon-192`, `icon-512` e `icon-maskable-512` (`translate(32 32) scale(7)`, dentro do círculo de raio 40 %, conferido com a máscara circular do DevTools).
- [ ] `GET /manifest.webmanifest` na raiz com `Content-Type: application/manifest+json`, `id`/`scope`/`start_url` = `/`, `display: standalone`, `lang: pt-BR`, `background_color`/`theme_color` `#FAF7F1` e atalho "Nova atividade". Tipos `.webmanifest` (e `.woff2`, para a CI-25) registrados no `mime`.
- [ ] Metas iOS: `apple-mobile-web-app-capable`, `apple-mobile-web-app-title`, `apple-mobile-web-app-status-bar-style: default`.
- [ ] Lighthouse aprova a instalação sem erros; abre em tela cheia no Android e no iOS.

Referências: [IDENTIDADE_VISUAL › 6. Ícone do app](IDENTIDADE_VISUAL.md#6-ícone-do-app) · [UX › 8. PWA](UX.md#8-pwa) · [REQUISITOS › RF-13 PWA e mobile](REQUISITOS.md#rf-13-pwa-e-mobile)

#### CI-13 · `feat(auth): sessão deslizante e login dentro do PWA`

**E6 · 0.3.0 · P · depende de: CI-12** · issue [#18](https://github.com/rkenjiak/checkin/issues/18)

Login do Google dentro do PWA instalado no iOS é o maior risco técnico do MVP e precisa ser validado cedo. Hoje a sessão vence em 30 dias fixos. Renovar a sessão, completar o contrato de sessão expirada com `volta` e validar o OAuth no app instalado.

- [ ] Middleware renova o cookie (30 dias) quando faltam < 15 dias; teste: sessão com 20 dias de uso renova, com 5 não.
- [ ] Sessão expirada: com htmx, 401 + `HX-Redirect: /entrar?volta=<caminho>`; sem htmx, 303 com `volta`. Depois do login, volta ao caminho. `volta` só aceita caminho local (teste com `//exemplo.com` e `https://…`).
- [ ] `/entrar` com mensagens para e-mail não autorizado, falha/cancelamento e sessão expirada, e "Usamos só seu nome e e-mail."
- [ ] Checklist manual do OAuth no PWA instalado (iOS Safari standalone e Android Chrome) executado e registrado no PR; o que for preciso ajustar fica documentado em ARQUITETURA.

Referências: [REQUISITOS › RF-01 Conta e acesso](REQUISITOS.md#rf-01-conta-e-acesso) · [ARQUITETURA › Segurança](ARQUITETURA.md#segurança) · [UX › 5.6 Sessão expirada](UX.md#56-sessão-expirada)

#### CI-31 · `feat(admin): ADMIN_EMAILS e e-mails autorizados no banco`

**E6 · 0.3.0 · M · depende de: CI-13** · issue [#19](https://github.com/rkenjiak/checkin/issues/19)

O dono quer, já no MVP, liberar pessoas sem mexer em variável na Vercel. Hoje a allow list é só `ALLOWED_EMAILS` e a sessão é um cookie sem estado: tirar alguém da variável só vale quando a sessão vencer. Admins por `ADMIN_EMAILS`, tabela `emails_autorizados`, checagem de acesso no login **e a cada requisição** (cache de 60 s) e `ALLOWED_EMAILS` como legado.

- [ ] `ADMIN_EMAILS` (vírgulas) lido em `internal/config`; em produção, sem `ADMIN_EMAILS` nem `ALLOWED_EMAILS` o app recusa subir (exceto `ALLOW_NO_AUTH=true`); `ALLOWED_EMAILS` gera aviso de descontinuada no log. Teste de config cobre as combinações.
- [ ] Migração cria `emails_autorizados` (e-mail único sem diferenciar maiúsculas, `adicionado_por`, `criado_em`) e `usuarios.ultimo_login_em` (gravado no callback); queries passam nos dois drivers; inserir respeita o limite de 500 num comando só.
- [ ] Login e middleware aplicam RN-23: admin, tabela ou `ALLOWED_EMAILS`. E-mail removido perde o acesso na requisição seguinte após o cache de 60 s (teste com relógio injetável), com o mesmo tratamento de sessão expirada (htmx: `HX-Redirect`; sem htmx: 303) e mensagem "Esta conta não tem acesso ao CheckIn."
- [ ] Função pura de domínio `PodeEntrar(email, admins, autorizados, legado)` com tabela de casos (maiúsculas, espaços, lista vazia).
- [ ] Modo sem auth (dev): o usuário local é admin.

Referências: [REQUISITOS › 8.6 Acesso e administração](REQUISITOS.md#86-acesso-e-administração) · [REQUISITOS › RF-15 Administração](REQUISITOS.md#rf-15-administração-e-mails-autorizados) · [ARQUITETURA › Segurança](ARQUITETURA.md#segurança) · [ARQUITETURA › Modelo de dados](ARQUITETURA.md#modelo-de-dados-alvo-do-mvp)

#### CI-32 · `feat(admin): tela de e-mails autorizados`

**E6 · 0.3.0 · P · depende de: CI-31, CI-11** · issue [#20](https://github.com/rkenjiak/checkin/issues/20)

Com a allow list no banco (CI-31), o admin precisa de uma tela simples, acessível pela Conta, para liberar e bloquear pessoas. Página `/admin` com adicionar, listar e remover, só para admins.

- [ ] `GET /admin` lista admins ("Administrador", sem Remover), e-mails de `ALLOWED_EMAILS` ("Da variável", sem Remover) e os da tabela em ordem alfabética com "Ainda não entrou" ou "Entrou em DD/MM · último login DD/MM"; não mostra nada de atividades.
- [ ] `POST /admin` adiciona (normaliza minúsculas/espaços); inválido ou repetido = 422 no campo; com htmx troca só a lista e limpa o campo; sem JS, 303.
- [ ] `POST /admin/emails/{id}/remover` com confirmação (`<dialog>` com htmx, página sem JS) dizendo "perde o acesso em até 1 minuto; os dados não são apagados".
- [ ] Não admin recebe 404 em todas as rotas `/admin` (teste de handler); a Conta mostra "Administração ›" só para admin.

Referências: [UX › 3.9.1 Administração](UX.md#391-administração-admin-só-admin) · [REQUISITOS › RF-15 Administração](REQUISITOS.md#rf-15-administração-e-mails-autorizados)

#### CI-14 · `feat(checkin): tela Hoje e check-in sim/não`

**E3 · 0.3.0 · M · depende de: CI-09, CI-10** · issue [#21](https://github.com/rkenjiak/checkin/issues/21)

O coração do produto: fechar o dia em 3 segundos. O modelo guarda o total do dia (uma linha por atividade por dia), o que torna o sim/não idempotente e cada check-in um comando SQL. Tabela `checkins_dia`, a tela Hoje em `/` e o card de sim/não.

- [ ] Migração cria `checkins_dia`; `DefinirCheckin`; guarda do tipo no `WHERE` de `AtualizarAtividade` (RN-11): POST forjado que muda o tipo com registros → 422 e nada muda.
- [ ] `GET /` (Hoje) com data por extenso, "Para hoje" em ordem alfabética e "Fora de hoje" em `<details>` (RN-16; `domain.SecaoHoje` com tabela de casos) e resumo "X de Y feitas" (RN-22).
- [ ] `POST /atividades/{id}/checkin` com `acao=definir`, `feito=1|0` e `data`: idempotente; futuro → 422; arquivada → 422; outro usuário → 404; `data ≠ hoje` → "Registrado em 15/12 (ontem)".
- [ ] O handler calcula `hoje` uma vez (relógio injetado): registro às 23h59 em São Paulo grava a data de São Paulo (E2).
- [ ] Com htmx, troca só o card (`hx-sync="this:drop"`, ids estáveis, foco volta ao botão); o card não muda de posição nem de seção. Sem JS, 303 para `/` (ou `voltar`).
- [ ] Botão de check com rótulo estável ("Academia feita hoje") e `aria-pressed`; progresso de sim/não conforme RF-09.
- [ ] Testes do store nos dois drivers (upsert `INSERT … SELECT … ON CONFLICT` no libSQL).

Referências: [REQUISITOS › RF-07 Tela Hoje](REQUISITOS.md#rf-07-tela-hoje) · [REQUISITOS › RF-08 Check-in e desfazer](REQUISITOS.md#rf-08-check-in-e-desfazer) · [REQUISITOS › 8.3 Seções da Hoje](REQUISITOS.md#83-seções-da-hoje) · [UX › 3.1 Hoje](UX.md#31-hoje-) · [ARQUITETURA › Modelo de dados](ARQUITETURA.md#modelo-de-dados-alvo-do-mvp)

#### CI-15 · `feat(checkin): contagem e quantidade com valores rápidos`

**E3 · 0.3.0 · M · depende de: CI-14** · issue [#22](https://github.com/rkenjiak/checkin/issues/22)

Digitar "250" oito vezes por dia mata o hábito. ✅ Valores rápidos são configurados por atividade (até 3); o 1º vai no card, os demais e um campo livre em [⋯]. Cards de Contagem e Quantidade, a folha `[⋯]` e os comandos de somar/subtrair.

- [ ] `SomarCheckin` e `SubtrairCheckin` (piso 0, teto 99.999.999 centésimos) testados nos dois drivers.
- [ ] Contagem: `[−]` (só com total > 0) + `[+1]` ou `[+1º valor rápido]` + `[⋯]` quando houver valores rápidos; `hx-sync="closest article:queue all"` (toques rápidos somam todos).
- [ ] Quantidade: 1º valor rápido como chip primário + `[⋯]`; sem valores rápidos, campo `inputmode="decimal"` + [Adicionar].
- [ ] Rótulos dos chips vêm da atividade (nunca de um mapa por unidade); rótulo longo leva a área de ação para a linha de baixo sem cortar.
- [ ] `GET /atividades/{id}/registrar`: `<dialog>` com htmx e página sem JS, com os valores rápidos (cada um é um submit), o chip "faltam X" (quando faltar menos que o maior valor rápido) e campo livre.
- [ ] Entrada inválida → 422 com a mensagem no card ou na folha; progresso em pt-BR ("1.250 de 2.000 ml", E11) com `<progress aria-hidden>`; rótulos acessíveis ("Adicionar 250 ml a Beber água").

Referências: [REQUISITOS › RF-03 Tipo, unidade e valores rápidos](REQUISITOS.md#rf-03-tipo-unidade-e-valores-rápidos) · [REQUISITOS › RF-08 Check-in e desfazer](REQUISITOS.md#rf-08-check-in-e-desfazer) · [REQUISITOS › RF-09 Progresso do período](REQUISITOS.md#rf-09-progresso-do-período) · [UX › 3.3 Folha "registrar"](UX.md#33-folha-registrar-atividadesidregistrar-botão-) · [UX › 5.1 Check-in](UX.md#51-check-in)

#### CI-16 · `feat(checkin): aviso com desfazer, resumo do dia e celebração serena`

**E3 · 0.3.0 · M · depende de: CI-15** · issue [#23](https://github.com/rkenjiak/checkin/issues/23)

Toque acidental acontece todo dia; desfazer precisa ser 1 toque. A recompensa é serena e não pode deslocar os botões sob o dedo. Aviso (toast) por OOB com Desfazer, resumo do dia atualizado no mesmo POST e celebração só no fragmento que fechou o período.

- [ ] Aviso em `#avisos` por OOB; `app.js` o esconde em 5 s (3 s sem ação; erro não some), pausa em `:hover`/`:focus-within`, um por vez.
- [ ] Desfazer sem id de registro: sim/não → `definir feito=0`; contagem/quantidade → `subtrair` o mesmo valor; `hx-disabled-elt="this"` + `hx-sync="this:drop"` (duplo toque não subtrai duas vezes).
- [ ] Resumo "X de Y feitas" / "Tudo feito hoje ✓" atualizado por OOB na mesma resposta.
- [ ] `data-celebrar` só no fragmento que fechou o dia ou a semana; nenhum elemento inserido acima dos cards (sem deslocamento de layout); `prefers-reduced-motion` deixa só a cor e o aviso.
- [ ] Sem JS: 303 com `?aviso=` (mensagem fixa no topo, sem Desfazer e sem celebração).
- [ ] Nenhum chip "Desfazer" ou "−N" no card de Quantidade.

Referências: [REQUISITOS › RF-08 Check-in e desfazer](REQUISITOS.md#rf-08-check-in-e-desfazer) · [UX › 5.2 Aviso](UX.md#52-aviso-toast) · [UX › 5.3 Celebração serena](UX.md#53-celebração-serena) · [IDENTIDADE_VISUAL › 9. Movimento](IDENTIDADE_VISUAL.md#9-movimento)

#### CI-17 · `feat(hoje): primeiro uso, estados vazios e virada do dia`

**E3 · 0.3.0 · P · depende de: CI-16, CI-08** · issue [#24](https://github.com/rkenjiak/checkin/issues/24)

A Hoje vazia é o onboarding (sem tour). PWA aberto de ontem não pode registrar no dia errado. Estados vazios da Hoje, dica inline e recarga quando o dia vira.

- [ ] Sem atividades: saudação + os 6 modelos (`/atividades/nova?modelo=…`) + "Criar do zero" (1ª atividade em 2 toques).
- [ ] Dica inline enquanto o usuário tem 0 check-ins; some depois do 1º (sem cookie nem rota).
- [ ] Estados próprios para "só arquivadas" (com link) e "nada programado hoje" ("Fora de hoje" aberto).
- [ ] `<body data-hoje>`; no `visibilitychange`, se a data em `America/Sao_Paulo` mudou ou a página tem mais de 30 min, o `app.js` navega para `/`.

Referências: [REQUISITOS › RF-07 Tela Hoje](REQUISITOS.md#rf-07-tela-hoje) · [UX › 3.2 Primeiro uso](UX.md#32-primeiro-uso-hoje-vazia) · [UX › 5.5 Virada do dia](UX.md#55-virada-do-dia)

#### CI-18 · `feat(atividades): excluir com confirmação do que será perdido`

**E2 · 0.3.0 · P · depende de: CI-14** · issue [#25](https://github.com/rkenjiak/checkin/issues/25)

Excluir é definitivo e apaga o histórico; a confirmação diz quanto se perde (Q4). Confirmação com o número de dias com registro e exclusão em cascata.

- [ ] "Excluir…" só na zona de perigo de Editar e em Arquivadas.
- [ ] `GET /atividades/{id}/excluir` (folha com htmx, página sem JS): "Excluir “X”? Isso apaga N dias de registro. Não dá para desfazer." (N = 0 → texto simples) e o botão perigo "Excluir de vez"; sem `hx-confirm`/`window.confirm`.
- [ ] `POST /atividades/{id}/excluir` apaga a atividade, `checkins_dia` e `metas_anteriores` em cascata (testado nos dois drivers) e volta para `/atividades`; outro usuário → 404.

Referências: [REQUISITOS › RF-06 Arquivar, desarquivar e excluir](REQUISITOS.md#rf-06-arquivar-desarquivar-e-excluir) · [UX › 3.8 Excluir](UX.md#38-excluir-atividadesidexcluir)

### 0.4.0 — Sequência e recorde

#### CI-19 · `feat(sequencia): sequência e recorde por modo de meta`

**E4 · 0.4.0 · M · depende de: CI-16** · issue [#26](https://github.com/rkenjiak/checkin/issues/26)

Sequência motiva, mas sem culpa: período em aberto não quebra e "Sem meta" não tem sequência. Motor de períodos no domínio (funções puras) e o selo de sequência no card, ainda com a meta atual.

- [ ] `internal/domain`: `AvaliarPeriodos`, `Sequencia` e `Recorde` para Diária, X por semana (seg–dom) e Dias fixos (RN-17, RN-19, RN-20); período aberto não quebra; dia não programado não conta nem quebra.
- [ ] Sem meta: sem sequência nem recorde; mostra "N dias neste mês" (RN-21).
- [ ] Card: ícone `flame` + "12 dias" / "3 semanas" / "5 seguidos"; "em risco" neutro ("faça hoje para manter" / "faltam 2 até domingo"); indicador quando sequência = recorde > 1; oculto em 0 ("Comece hoje").
- [ ] E1–E5, E7, E10, E11 e E12 como testes de tabela.
- [ ] A Hoje continua com ≤ 3 consultas.

Referências: [REQUISITOS › RF-10 Sequência e recorde](REQUISITOS.md#rf-10-sequência-e-recorde) · [REQUISITOS › 8.4 Cumprimento por modo](REQUISITOS.md#84-cumprimento-por-modo) · [REQUISITOS › 8.5 Sequência e recorde](REQUISITOS.md#85-sequência-e-recorde) · [REQUISITOS › 9. Exemplos para testes de domínio](REQUISITOS.md#9-exemplos-para-testes-de-domínio)

#### CI-20 · `feat(sequencia): avalia o passado com a meta da época`

**E4 · 0.4.0 · M · depende de: CI-19, CI-07** · issue [#27](https://github.com/rkenjiak/checkin/issues/27)

Q7 ✅: aumentar a meta não pode apagar uma sequência nem pintar o passado de cinza. As versões já são guardadas desde a CI-07. Ligar `MetaVigente` ao motor de períodos e à leitura da Hoje.

- [ ] Cada dia é avaliado com a meta vigente nele; a semana com a meta vigente em `min(domingo, hoje)`; dias programados da versão vigente (RN-15).
- [ ] Trocar o modo recomeça sequência e recorde a partir do período de `sequencia_desde` (RN-18).
- [ ] E6, E8 e E9 como testes de tabela.
- [ ] `metas_anteriores` lidas na Hoje numa única consulta (3ª), sem N+1.

Referências: [REQUISITOS › 8.2 Meta vigente](REQUISITOS.md#82-meta-vigente-versionamento-q7) · [REQUISITOS › 8.5 Sequência e recorde](REQUISITOS.md#85-sequência-e-recorde) · [REQUISITOS › 9. Exemplos para testes de domínio](REQUISITOS.md#9-exemplos-para-testes-de-domínio)

#### CI-21 · `test(domain): bordas de datas e invariantes de sequência`

**E4 · 0.4.0 · P · depende de: CI-20** · issue [#28](https://github.com/rkenjiak/checkin/issues/28)

Erros de data e de sequência são os bugs que mais desmotivam. Fuso fixo (✅ Q10): não há outros fusos a testar. Casos de borda e testes de propriedade no domínio.

- [ ] Virada do dia UTC × `America/Sao_Paulo` (E2), semana que atravessa o ano (E4), 29/02/2028 e meses de 28 a 31 dias.
- [ ] Teste de propriedade (datas, valores e trocas de meta aleatórios): `recorde ≥ sequência ≥ 0` em todos os modos.
- [ ] Verificação automática: nenhum arquivo de `internal/domain` chama `time.Now`.

Referências: [REQUISITOS › 8.1 Gerais](REQUISITOS.md#81-gerais) · [REQUISITOS › 9. Exemplos para testes de domínio](REQUISITOS.md#9-exemplos-para-testes-de-domínio)

### 0.5.0 — Histórico e correção

#### CI-22 · `feat(historico): página da atividade com calendário mensal`

**E5 · 0.5.0 · M · depende de: CI-20** · issue [#29](https://github.com/rkenjiak/checkin/issues/29)

O histórico é por atividade. Os estados do dia precisam ser distinguíveis sem cor. Página da atividade com bloco Hoje, números do mês e calendário mensal navegável.

- [ ] `GET /atividades/{id}?mes=AAAA-MM`: bloco Hoje (mesmo controle do card), 3 números (Sequência, Recorde — ou Dias no mês em Sem meta — e Cumpridos no mês), calendário em `<table>`, legenda, "Meta: … desde …" e metas anteriores.
- [ ] `domain.StatusDia` por modo com tabela de casos; estados feito, parcial, não cumprido, extra, não programado e futuro, mais hoje (`aria-current="date"`) e semana cumprida, cada um com forma e ícone próprios; a legenda usa os mesmos ícones.
- [ ] Captura em escala de cinza, no claro e no escuro, anexada ao PR mostrando os estados distinguíveis.
- [ ] Dia futuro sem link e sem `opacity`; cada `<a class="dia">` com `aria-label` completo.
- [ ] `‹ mês ›` com htmx (só o calendário + `hx-push-url`) e sem JS; sem "próximo" além do mês atual; mês inválido ou futuro → 404; meses antes da criação permitidos.
- [ ] PC: calendário e números lado a lado (`lg:grid-cols-[2fr_1fr]`), células de 64 px com o total; arquivada somente leitura.

Referências: [REQUISITOS › RF-11 Histórico](REQUISITOS.md#rf-11-histórico-página-da-atividade) · [UX › 3.4 Atividade: detalhe e calendário](UX.md#34-atividade-detalhe-e-calendário-atividadesid) · [IDENTIDADE_VISUAL › 8. Estados do calendário](IDENTIDADE_VISUAL.md#8-estados-do-calendário)

#### CI-23 · `feat(historico): editor de dia para correção retroativa`

**E5 · 0.5.0 · M · depende de: CI-22** · issue [#30](https://github.com/rkenjiak/checkin/issues/30)

Sem registro offline (Q8), corrigir depois precisa ser fácil. Corrigir = dizer o total do dia. Editor do dia em folha/página, gravando o total com `DefinirCheckin`.

- [ ] `GET/POST /atividades/{id}/dias/{data}` em `<dialog>` com htmx (folha no celular, modal no PC) e página cheia sem JS.
- [ ] Sim/não: interruptor (1 toque); Contagem: `[−] n [+]`; Quantidade: "Total do dia" + valores rápidos (somam no campo) + [Zerar dia].
- [ ] Aceita `2000-01-01 ≤ data ≤ hoje`, inclusive antes da criação (o início da avaliação recua, E12); futuro ou data inválida → 404; arquivada → 422.
- [ ] Salvar atualiza célula, números e sequência na mesma resposta (OOB) e mostra "Sequência recuperada" quando a correção religa a sequência (E7 de ponta a ponta).

Referências: [REQUISITOS › RF-12 Correção retroativa](REQUISITOS.md#rf-12-correção-retroativa) · [UX › 3.5 Editor de dia](UX.md#35-editor-de-dia-atividadesiddiasdata)

#### CI-24 · `feat(hoje): navegar pelos últimos 7 dias`

**E5 · 0.5.0 · P · depende de: CI-17** · issue [#31](https://github.com/rkenjiak/checkin/issues/31)

A maioria das correções acontece na manhã seguinte; ir ao calendário de cada atividade dá atrito. `‹ ›` no cabeçalho da Hoje para os últimos 7 dias, com faixa de "editando".

- [ ] `‹ ›` navegam por `/?data=AAAA-MM-DD` de hoje−7 a hoje (`›` desabilitado em hoje, `‹` em hoje−7).
- [ ] Fora de hoje: faixa fixa "Editando seg, 15 dez · Voltar para hoje"; seções, resumo e check-ins usam aquela data.
- [ ] Data futura ou além de 7 dias na URL → redireciona para `/`.
- [ ] Virada do dia estando em `/?data=…` leva para `/` (hoje).

Referências: [REQUISITOS › RF-12 Correção retroativa](REQUISITOS.md#rf-12-correção-retroativa) · [UX › 3.1 Hoje](UX.md#31-hoje-)

### 0.6.0 — Assistentes (MCP)

> A ordem foi invertida em relação ao plano original (MCP na `0.6.0` e Polimento
> na `0.7.0`) para que o service worker (`CI-26`), a auditoria de acessibilidade
> (`CI-27`) e o orçamento de consultas/latência no Turso (`CI-28`) já cubram
> `/mcp` e `/conta/assistentes` uma única vez, e para que a janela de uso real da
> `1.0.0` (`CI-29`) inclua o assistente.

#### CI-33 · `chore(mcp): spike de compatibilidade com cliente real e contrato inicial`

**E8 · 0.6.0 · P · depende de: —** · issue [#73](https://github.com/rkenjiak/checkin/issues/73)

Antes de construir o fluxo de chaves e o servidor MCP, validar em meio dia contra o cliente-alvo real (Muse / Grokbot) as premissas de protocolo e autenticação (Q12). Código descartável; entrega decisão registrada em `docs/MCP.md` e `docs/REQUISITOS.md`.

- [ ] Confirmar com o cliente-alvo real se aceita `POST /mcp` stateless com `application/json` (sem SSE) e `Authorization: Bearer` estático.
- [ ] Registrar no quadro de [MCP.md](MCP.md#8-clientes-verificados): suporte a `destructiveHint` na confirmação, se o cliente repete tool calls automaticamente após timeout (gatilho para antecipar chave de idempotência) e se consome `InitializeResult.instructions`.
- [x] Confirmar se a versão fixada do `github.com/modelcontextprotocol/go-sdk` suporta `AllowMissingExpiration` (ou adotar plano B de data sentinela para chaves "Sem vencimento"). *(Suportado: `auth.RequireBearerTokenOptions.AllowMissingExpiration` na v1.9.1.)*
- [x] Fechar Q12: seguir só com PAT na `0.6.0` ou acionar a issue condicional `CI-38` (OAuth 2.1). *(17/12/2026: só PAT; `CI-38` descartada — o Muse funcionou com MCP remoto e `Authorization: Bearer` fixo.)*

Referências: [MCP.md](MCP.md) · [REQUISITOS › 4. Decisões (Q12)](REQUISITOS.md#4-decisões)

#### CI-34 · `refactor(app): extrai casos de uso de Hoje, check-in, correção e histórico`

**E8 · 0.6.0 · M · depende de: CI-23** *(pode rodar em paralelo à CI-33)* · issue [#74](https://github.com/rkenjiak/checkin/issues/74)

A orquestração de Hoje, check-in, correção retroativa e histórico hoje vive em `internal/web/handlers`. Para que `web` e `mcp` compartilhem as mesmas regras (meta da época, delta no piso/teto, sequência recuperada, zero N+1) sem duplicação, extrair `internal/app`.

- [ ] Criar `internal/app` (`Servico{store, agora}`) com casos de uso puros (sem HTTP): `LerDia` (Hoje e qualquer data), `ListarAtividades`, `HistoricoPeriodo` (até 31 dias, sem N+1), `RegistrarCheckin` (retornando `total_anterior`, `total_novo`, progresso e eventos de transição) e `DefinirTotalDia`.
- [ ] `internal/web/handlers` passa a delegar para `internal/app`, mantendo comportamento idêntico (htmx, OOB, 303, mensagens e celebração).
- [ ] Regra no `depguard` (`golangci-lint`) garantindo o grafo de [ARQUITETURA.md](ARQUITETURA.md#camadas): `mcp` não importa `store` nem `views`; só `internal/mcp` importa `go-sdk`; `app` não importa `web`.
- [ ] Testes de handler e contagem de consultas (`store.ComContador`) continuam verdes (Hoje ≤ 3 consultas).

Referências: [ARQUITETURA › Camadas](ARQUITETURA.md#camadas) · [REQUISITOS › RNF-04](REQUISITOS.md#10-requisitos-não-funcionais)

#### CI-35 · `feat(conta): chaves de conexão para assistentes de IA`

**E8 · 0.6.0 · M · depende de: CI-33, CI-11, CI-31** · issue [#75](https://github.com/rkenjiak/checkin/issues/75)

Permitir que cada usuário crie, copie uma única vez e desconecte chaves pessoais para assistentes de IA em `/conta/assistentes`, respeitando a allow list (RN-25, RN-30), sem JS obrigatório e sem vazar o segredo.

- [ ] Migração goose cria `tokens_api` e o trigger `apaga_tokens_ao_remover_email` conforme [ARQUITETURA.md](ARQUITETURA.md#modelo-de-dados-alvo-do-mvp), testada nos dois drivers (`make test` e `make test-turso`).
- [ ] `internal/auth/tokens.go` (`auth.Tokens`, via interface para `auth` não importar `store`): geração `checkin_<rand.Text()>`, hash SHA-256 sem pepper do `AUTH_SECRET`, limite atômico de 5 chaves ativas (RN-28), cache em memória de 60 s, conferência obrigatória em `auth.Acesso.PodeEntrar` (RN-30) e gravação de `ultimo_uso_em` no máx. 1×/h (RN-34).
- [ ] Link discreto `Assistentes de IA ›` em `/conta` para todos os usuários; tela `/conta/assistentes` (criar com nome 1–40, permissão "Consultar e registrar" / "Só consultar" e validade 90 dias / 1 ano padrão / Sem vencimento; listar sem segredo; desconectar com confirmação em `<dialog>` com htmx / página sem JS).
- [ ] PRG com exibição única: `POST /conta/assistentes` grava hash, envia a chave em cookie flash (`HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/conta/assistentes`, `Max-Age=60`) e responde 303; GET exibe com `Cache-Control: no-store` e apaga o cookie.
- [ ] Botão `[Copiar]` como melhoria progressiva (`hidden` sem JS, ativado por `static/js/app.js` via `data-*`, sem `onclick`, anúncio em `#avisos`), respeitando CSP `'self'` e WCAG AA.

Referências: [REQUISITOS › RF-16](REQUISITOS.md#rf-16-assistentes-de-ia-mcp) · [REQUISITOS › 8.7 Assistentes de IA](REQUISITOS.md#87-assistentes-de-ia-e-chaves-de-conexão-mcp) · [UX › 3.9.2 Assistentes de IA](UX.md#392-assistentes-de-ia-contaassistentes) · [ARQUITETURA › Modelo de dados](ARQUITETURA.md#modelo-de-dados-alvo-do-mvp)

#### CI-36 · `feat(mcp): endpoint /mcp com leitura (ver_dia, listar_atividades, ver_historico)`

**E8 · 0.6.0 · M · depende de: CI-34, CI-35** · issue [#76](https://github.com/rkenjiak/checkin/issues/76)

Montar o servidor MCP stateless em `POST /mcp` com o `go-sdk` e entregar as 3 tools de leitura, a autenticação por Bearer, as instruções de P2 e os testes de contrato e segurança.

- [ ] `internal/mcp` com `github.com/modelcontextprotocol/go-sdk` em Streamable HTTP stateless (`JSONResponse: true`, `DisableLocalhostProtection: true`, `MaxRequestBodyBytes: 64 << 10`), dois `*mcp.Server` por escopo (`LEITURA` e `ESCRITA`), e `GET`/`DELETE`/`OPTIONS` → 405 `Allow: POST`.
- [ ] `InitializeResult.instructions` embutindo fuso `America/Sao_Paulo`, semana seg–dom, `SEM_META` sem sequência e tom P2 ("sem culpa").
- [ ] Tools `ver_dia(data?)`, `listar_atividades(incluir_arquivadas?)` e `ver_historico(inicio?, fim?, atividade_id?)` (máx. 31 dias, padrão últimos 7) retornando `structuredContent` + texto equivalente, `calendario` do servidor e números humanos (sem centésimos).
- [ ] Testes `httptest` com cliente do SDK: cookie `checkin_sessao` sem Bearer → 401 (sem redirect 303 e sem `resource_metadata`); `ALLOW_NO_AUTH` ainda exige Bearer; chave expirada, desconectada ou de e-mail removido → 401; `atividade_id` de outro usuário → `ATIVIDADE_NAO_ENCONTRADA`; `ver_dia` ≤ 3 consultas (`store.ComContador`); teste golden do `tools/list`.

Referências: [MCP.md](MCP.md) · [ARQUITETURA › Segurança](ARQUITETURA.md#segurança)

#### CI-37 · `feat(mcp): check-in, correção de dia, limite de uso e validação ponta a ponta`

**E8 · 0.6.0 · M · depende de: CI-36** · issue [#77](https://github.com/rkenjiak/checkin/issues/77)

Entregar as 2 tools de escrita (`registrar_checkin` e `corrigir_dia`), a proteção de rate limit e a validação ponta a ponta com o assistente real.

- [ ] Tools `registrar_checkin` (`destructiveHint: false`, `definir` em `SIM_NAO` e `somar`/`subtrair` em `CONTAGEM`/`QUANTIDADE`, unitário) e `corrigir_dia` (`destructiveHint: true, idempotentHint: true`, janela `2000-01-01 ≤ data ≤ hoje`).
- [ ] Leitura de números JSON sem `float64` (handler cru passando o literal para `domain.ParseCentesimos` / `domain.LerTotalDia`; testes de ida e volta com `0.29`, `1.25`, `5.255`, `0`); chave `LEITURA` bloqueada nas tools de escrita.
- [ ] Retorno obrigatório com `total_anterior`, `total_novo`, progresso formatado em pt-BR, sequência e eventos de celebração serena; cancelamento HTTP do cliente não interrompe escrita já iniciada.
- [ ] Rate limit em memória por chave (`x/time/rate`, 429 com `Retry-After`) e atualização paralela de `ultimo_uso_em` (`sync.WaitGroup.Go`) aguardada antes da resposta.
- [ ] Roteiro manual executado e registrado no PR com o cliente real (Muse/Grokbot) em produção/preview: conectar, consultar, registrar, corrigir dia passado, desconectar chave e remover e-mail em `/admin` (corte em ≤ 1 min); atualizar seção 8 de [MCP.md](MCP.md#8-clientes-verificados) e copy de ajuda em `/conta/assistentes`.

Referências: [MCP.md](MCP.md#5-catálogo-de-tools-mvp--5-tools) · [REQUISITOS › RF-16](REQUISITOS.md#rf-16-assistentes-de-ia-mcp)

#### CI-38 *(descartada)* · `feat(auth): OAuth 2.1 para conectores MCP`

**Descartada em 17/12/2026 (Q12 fechada).** O dono validou no Muse um servidor MCP remoto configurado só com a URL e `Authorization: Bearer` fixo, e funcionou. O MVP segue apenas com chave de conexão pessoal (PAT). OAuth 2.1 volta à mesa só se um cliente futuro exigir; nesse caso, reaproveita `auth.TokenVerifier` e a tabela `tokens_api` sem alterar as tools.

### 0.7.0 — Polimento

#### CI-25 · `feat(ui): fonte Plus Jakarta Sans auto-hospedada`

**E1 · 0.7.0 · P · depende de: CI-03** · issue [#32](https://github.com/rkenjiak/checkin/issues/32)

Opcional: a pilha do sistema já funciona e tudo aponta para `--font-sans`. Só vale se a fonte tiver números tabulares. Subset `woff2` embutido, `@font-face` e preload, sem reflow.

- [ ] Antes de tudo, confirmar `tnum` no GSUB (`ttx -t GSUB`); se não houver, fechar a issue mantendo a fonte do sistema.
- [ ] `static/fonts/plus-jakarta-sans.woff2` (subset com o `unicode-range` de IDENTIDADE_VISUAL §11, `wght` 400–700, ≤ 40 KB) e `OFL.txt` commitados; `fonts` no `//go:embed`.
- [ ] Mesma URL literal `?v=N` no `@font-face` e no `preload` (`crossorigin`); teste garante que o `app.css` contém a URL do preload; resposta com `Content-Type: font/woff2` e `Cache-Control: immutable`.
- [ ] `font-display: optional`; sem reflow ao recarregar a Hoje com cache.

Referências: [IDENTIDADE_VISUAL › 4. Tipografia](IDENTIDADE_VISUAL.md#4-tipografia)

#### CI-26 · `feat(pwa): service worker, página offline e faixa sem conexão`

**E6 · 0.7.0 · M · depende de: CI-12, CI-16, CI-35** · issue [#33](https://github.com/rkenjiak/checkin/issues/33)

Sem registro offline (Q8), mas o app instalado precisa abrir algo útil sem rede e avisar quando um check-in não foi salvo. Service worker mínimo na raiz, página `/offline` e faixa de status.

- [ ] `GET /sw.js` na raiz (registrado pelo `app.js`); cache só de `/static/*?v=` e `/offline`; navegação rede primeiro com fallback `/offline`; nunca guarda HTML autenticado, `/mcp`, `/conta/assistentes` nem POST.
- [ ] Nome do cache com a versão do app; `activate` apaga caches antigos; sair não deixa dados do usuário em cache.
- [ ] `app.js` escuta `online`/`offline` e mostra a faixa `role="status"`; falha de envio mostra "Sem conexão. Tente de novo." sem mudar o card.
- [ ] Teste manual em modo avião registrado no PR.

Referências: [REQUISITOS › RF-13 PWA e mobile](REQUISITOS.md#rf-13-pwa-e-mobile) · [UX › 8. PWA](UX.md#8-pwa) · [UX › 3.11 Erro e offline](UX.md#311-erro-e-offline)

#### CI-27 · `chore(a11y): auditoria de acessibilidade do MVP`

**E7 · 0.7.0 · M · depende de: CI-24, CI-26, CI-35** · issue [#34](https://github.com/rkenjiak/checkin/issues/34)

RNF-08: WCAG AA, teclado e leitor de tela, nos dois temas. Navegação por setas no calendário e auditoria completa das telas e fluxos (incluindo `/conta/assistentes`).

- [ ] Setas movem entre os dias do calendário (roving tabindex no `app.js`; sem JS, Tab passa por todos).
- [ ] axe/Lighthouse sem violações sérias em todas as telas (inclusive `/conta/assistentes`), no claro e no escuro.
- [ ] Fluxos criar, check-in, desfazer, corrigir dia e gerenciar chaves MCP feitos só com teclado e com TalkBack/VoiceOver.
- [ ] Zoom 200 %, texto grande do sistema e 320 px sem texto cortado ou sobreposto.

Referências: [UX › 7. Acessibilidade](UX.md#7-acessibilidade) · [REQUISITOS › 10. Requisitos não funcionais](REQUISITOS.md#10-requisitos-não-funcionais)

#### CI-28 · `perf(hoje): orçamento de consultas e latência contra o Turso`

**E7 · 0.7.0 · P · depende de: CI-22, CI-37** · issue [#35](https://github.com/rkenjiak/checkin/issues/35)

Cada consulta ao Turso por HTTP custa uma ida e volta de rede; N+1 estoura o RNF-04. Medir e travar o orçamento de consultas da Hoje, da página da atividade e das tools do MCP.

- [ ] `GET /` com 15 atividades e 1 ano de `checkins_dia`: ≤ 3 consultas, zero N+1, < 200 ms em warm start contra o Turso.
- [ ] `GET /atividades/{id}` e tools MCP (`ver_dia` ≤ 3 consultas; `registrar_checkin` ≤ 4 consultas; 0 de auth com cache quente; < 1 s em instância quente) dentro do orçamento.
- [ ] `POST /atividades/{id}/checkin` completo em < 1 s em 4G simulado.
- [ ] Teste automatizado conta as consultas de `GET /` e das tools MCP e impede regressão.

Referências: [REQUISITOS › 10. Requisitos não funcionais](REQUISITOS.md#10-requisitos-não-funcionais) · [ARQUITETURA › Modelo de dados](ARQUITETURA.md#modelo-de-dados-alvo-do-mvp)

#### #85 · `feat(novidades): exibir apenas a última versão por padrão com expansão para versões anteriores`

**E1 · 0.7.0 · P · depende de: —** · issue [#85](https://github.com/rkenjiak/checkin/issues/85)

A cada release `/novidades` cresce e tira o foco do que acabou de chegar. Mostrar aberta só a versão mais recente e guardar as anteriores numa seção recolhível.

- [ ] `/novidades` mostra aberta só a versão mais recente do CHANGELOG.
- [ ] Versões anteriores num `<details>` nativo ("Ver versões anteriores (N)"), recolhido, sem JS; sem o controle quando há uma versão só.
- [ ] Teclado (Tab até o `<summary>`, Enter/Espaço abre e fecha) e os dois temas conferidos.
- [ ] Testes de view cobrindo várias versões e versão única.

Referências: [UX › 6. Componentes e estados](UX.md#6-componentes-e-estados)

### 1.0.0 — Lançamento

#### CI-39 · `fix(auth): adia discovery OIDC para o login e aplica timeouts de boot e rede`

**E6 · 1.0.0 · P · depende de: —** · issue [#97](https://github.com/rkenjiak/checkin/issues/97)

Na subida ([cmd/app/main.go](../cmd/app/main.go)), `store.Abrir`, `store.Migrar`, `auth.NovoGoogle` e `st.SalvarUsuario` usam `signal.NotifyContext` sem deadline, e `NovoGoogle` chama `oidc.NewProvider` na rede antes de o servidor subir — uma falha do Google impede o app inteiro de iniciar (`/`, `/health`, `/mcp`). Além disso, `txRemota.Commit()` descarta `ctx` usando `context.Background()`, e o `RemoteKeySet` do `go-oidc` cai no `http.DefaultClient` sem timeout sem `oidc.ClientContext`. Complementa a [#96](https://github.com/rkenjiak/checkin/issues/96) (retry do ping inicial em `abrirRemoto`).

- [ ] `auth.NovoGoogle` não faz rede na subida; discovery (`oidc.NewProvider`) passa a rodar sob demanda em `Entrar`/`Callback` (*lazy discovery* com `sync.Mutex`, tentando de novo após erro — nunca `sync.Once`) e `&http.Client{Timeout: 10 * time.Second}` via `oidc.ClientContext` (inclusive para `RemoteKeySet`).
- [ ] `Google.Callback` roda `Exchange`, `Verify` e eventual discovery sob timeout próprio (10 s) e `oidc.ClientContext`, redirecionando limpo para `/entrar?erro=falhou`.
- [ ] `cmd/app/main.go` aplica deadline único de boot (ex.: 20 s) em `Abrir`, `Migrar` e `SalvarUsuario`.
- [ ] `internal/store/remoto.go` propaga o `ctx` de `BeginTx` para `txRemota.Commit()` e aplica timeout defensivo (ex.: 15 s) em `comConexao` quando `ctx` não tem deadline, preservando prazos menores (`/health`, `RegistrarUso`, `#96`, boot/escrita MCP).
- [ ] Testes sem rede cobrindo `NovoGoogle` offline, retry após erro no lazy discovery, timeout no `Callback` e cancelamento/expiração de `ctx` em `txRemota.Commit()`; atualizar [ARQUITETURA.md](ARQUITETURA.md).

Referências: [ARQUITETURA › Segurança](ARQUITETURA.md#segurança) · [ARQUITETURA › Banco](ARQUITETURA.md#banco)

#### CI-40 · `fix(ui): valores rápidos do editor de dia seguem o parser do servidor`

**E5 · 1.0.0 · P · depende de: —** · issue [#98](https://github.com/rkenjiak/checkin/issues/98)

Em [static/js/app.js](../static/js/app.js), `lerCentesimos` usa `Number()`/`Math.round` e diverge de `domain.ParseCentesimos`: digitar `"1.000"` e clicar `+250 ml` converte para `"251"` em silêncio, e entradas inválidas são zeradas em vez de avisar.

- [ ] `lerCentesimos` em `static/js/app.js` reescrita em aritmética inteira espelhando `domain.ParseCentesimos` (rejeita `"1.000"`, `"5,255"`, sinal, `1e2`, `0x10`, `".5"`, > 12 dígitos inteiros; comentário de `app.js` corrigido).
- [ ] Ao clicar num chip `[data-somar]`: campo vazio conta como `0`; valor válido `≤ maximo` soma até o teto e limpa erro; valor inválido (ou `> maximo`) **preserva `campo.value`**, mostra a mensagem de `domain.LerTotalDia` em `#total-dia-erro`, aplica `aria-invalid="true"` + `aria-describedby="total-dia-erro"` e foca `#total-dia` (limpa no evento `input`).
- [ ] `internal/web/views/dia.templ` renderiza `#total-dia-erro` com `role="alert"` e `hidden?={ o.Erro == "" }` (sem HTML em JS); testes em `dia_test.go`, conferência manual no navegador e linha no `CHANGELOG.md`.

Referências: [UX › 3.5 Editor de dia](UX.md#35-editor-de-dia-atividadesiddiasdata) · [REQUISITOS › 9. Exemplos para testes de domínio](REQUISITOS.md#9-exemplos-para-testes-de-domínio)

#### CI-41 · `chore(arquitetura): trava camadas no depguard, fixa libsql-server e alinha docs`

**E7 · 1.0.0 · P · depende de: CI-39** · issue [#99](https://github.com/rkenjiak/checkin/issues/99)

Fechar pequenos desvios entre arquitetura documentada, lint, CI e código antes da `1.0.0`.

- [ ] Remover `checkin/internal/config` de `internal/store/store.go` com `ehURLRemota` privada em `store.go` (preservando `store.Abrir`) e desexportar `ehURLRemota` em `internal/config/config.go`.
- [ ] Ampliar `depguard` em `.golangci.yml` travando `internal/domain` (sem `checkin/*`, `net/http`, `database/sql`) e `internal/store` (sem `app`, `auth`, `config`, `mcp`, `web`, `net/http`).
- [ ] Consolidar `valorDoTipo` duplicada (`handlers/hoje.go` e `app/checkin.go`) em `internal/domain` sem colidir com `domain.ValorDoTipo` (ex.: `domain.ValorCheckinValido`), com testes.
- [ ] Trocar o separador de lote em `internal/store/remoto.go` para `"\n;\n"` (e `"\n;\nCOMMIT"`), com teste cobrindo `--` no fim de comando.
- [ ] Fixar a mesma versão/digest de `ghcr.io/tursodatabase/libsql-server` em `.github/workflows/ci.yml` e `Makefile`, e atualizar [ARQUITETURA.md](ARQUITETURA.md) (§Camadas, §Banco, §Modelo de dados e §Ferramentas).

Referências: [ARQUITETURA › Camadas](ARQUITETURA.md#camadas) · [ARQUITETURA › Banco](ARQUITETURA.md#banco)

#### CI-29 · `chore(release): critérios de aceite e lançamento da 1.0.0`

**E7 · 1.0.0 · P · depende de: CI-27, CI-28, CI-37, CI-39, CI-40, CI-41** · issue [#36](https://github.com/rkenjiak/checkin/issues/36)

**Encerrada em 22/12/2026** por decisão do dono, com a v1.0.0 em produção. Os critérios parciais abaixo continuam não cumpridos; as pendências estão registradas na [issue #36](https://github.com/rkenjiak/checkin/issues/36).

Validar o MVP com uso real, latência/região em produção e segurança operacional antes de lançar.

- [x] Uso real (≥ 2 semanas por ≥ 2 pessoas, com o MCP) sem perda de dados, duplicação, acesso indevido nem cálculo errado. **Aceito pelo dono em 22/12/2026**, pelo uso até aqui; não houve 2 semanas medidas. Linhas lidas no Turso, web + assistente: 9.218 de 16/12 a 22/12. Duplicidade por retry no cliente MCP ([MCP.md](MCP.md#8-clientes-verificados), passo 6) ou por reenvio web: não medida.
- [ ] Mesma região na Vercel e no Turso, e **p50/p95 real** de `GET /`, `POST /atividades/{id}/checkin` e `/mcp` contra o RNF-04 (< 200 ms servidor; < 1 s 4G e tool MCP). *Parcial:* região confirmada (`iad1` nos dois); p50/p95 com amostra insuficiente, e um check-in de 554 ms sem causa confirmada ([ARQUITETURA › Desempenho](ARQUITETURA.md#desempenho-rnf-04-ci-28)).
- [x] "Teste da mesa de jantar": 1 pessoa sem ajuda entra, instala, cria 2 atividades e registra hoje e ontem; o dono conecta um assistente em < 2 min. **Aceito pelo dono em 22/12/2026.**
- [ ] Backup e restauração do Turso validados num banco descartável (incluindo `tokens_api` e triggers). *Parcial:* ensaio completo com dados sintéticos num `libsql-server` local e `make conferir-backup`; falta repetir com um dump do Turso de produção, ensaio que o dono dispensou em 22/12/2026 para lançar a 1.0.0: o critério continua parcial, não cumprido ([ARQUITETURA › Backup](ARQUITETURA.md#backup-e-restauração)).
- [ ] **Deployment Protection** ativa no Preview da Vercel e roteiro manual de OAuth no PWA instalado ([ARQUITETURA.md](ARQUITETURA.md#segurança)). *Parcial:* proteção conferida em 22/12/2026; o dono testou o login num Android e funcionou; iPhone não testado por falta de aparelho (limitação conhecida).
- [x] `docs/REQUISITOS.md` sem decisões pendentes (inclusive Q12): todas confirmadas pelo dono em 22/12/2026. CHANGELOG da 1.0.0 publicado.

Referências: [REQUISITOS › 4. Decisões](REQUISITOS.md#4-decisões) · [REQUISITOS › 12. Roadmap](REQUISITOS.md#12-roadmap)

### 1.1.0 — Depois do MVP

Ordem: #119 → #120 → #122, #118 e CI-30 (#37), em paralelo. Os critérios das issues sem `CI-NN` ficam no GitHub.

- [#111](https://github.com/rkenjiak/checkin/issues/111) · `feat(ui): resposta imediata e transição ao trocar de aba` (E1, P): entregue no #115 e publicada já na 1.0.0; iPhone sem teste.
- [#118](https://github.com/rkenjiak/checkin/issues/118) · `fix(hoje): título da data quebra em duas linhas e desloca as setas no celular` (E3, P): entregue no #124.
- [#119](https://github.com/rkenjiak/checkin/issues/119) · `fix(hoje): textos dizem "hoje" ao editar um dia passado` (E3, P): entregue no #121.
- [#120](https://github.com/rkenjiak/checkin/issues/120) · `fix(backup): conferir a cópia numa conexão nova, depois do COMMIT` (E7, P): entregue no #123; pendência da CI-29.
- [#122](https://github.com/rkenjiak/checkin/issues/122) · `fix(hoje): "nesta semana" e "neste mês" em dia de semana ou mês anterior` (E3, P): entregue no #126, depois da #119.

#### CI-30 · `feat(atividades): cor por atividade`

**E2 · 1.1.0 · P · depende de: CI-29** · issue [#37](https://github.com/rkenjiak/checkin/issues/37)

Fora da 1.0. Ajuda a escanear a Hoje; as 9 cores já foram validadas nos dois modos. Coluna `cor`, escolha no formulário e `data-cor` sobrescrevendo `--destaque*`.

- [x] Coluna `cor` (slugs, padrão `terracota`), escolha por radio no formulário e `data-cor` no card e na página da atividade.
- [x] Bloco CSS claro **e** escuro para cada slug; `esmeralda` com matiz trocado para não colidir com `--cor-sucesso`.
- [x] O teste de contraste da CI-01 passa a cobrir os 9 slugs nos dois modos.

Referências: [IDENTIDADE_VISUAL › 10. Cores por atividade](IDENTIDADE_VISUAL.md#10-cores-por-atividade-v11)

### 1.2.0 — Seus dados

Inclui os ajustes da Hoje (#127 e #128), planejados para a 1.1.1, que não foi lançada à parte.

- [#86](https://github.com/rkenjiak/checkin/issues/86) · `feat(conta): baixar meus dados em JSON` (E6, M). Requisito: [RF-17](REQUISITOS.md#rf-17-baixar-meus-dados-120). O CSV ficou na [#131](https://github.com/rkenjiak/checkin/issues/131), sem marco.
- [#127](https://github.com/rkenjiak/checkin/issues/127) · `fix(hoje): card cresce e empurra os de baixo quando a sequência começa` (E3, P): entregue no #134.
- [#128](https://github.com/rkenjiak/checkin/issues/128) · `style(hoje): alinhar as setas aos cards e rever o título no PC` (E3, P): entregue no #135.

### 1.3.0 — Entender a evolução

Ordem: #144 → #142 → #147; #139 à parte. A investigação [#146](https://github.com/rkenjiak/checkin/issues/146) decidiu o que mostrar e não é contada no roadmap, por não ter código. Os critérios ficam no GitHub.

- [#139](https://github.com/rkenjiak/checkin/issues/139) · `fix(ui): voltar nativo reabre o formulário depois de cancelar ou salvar` (E1, M): entregue no #140 e no #141.
- [#144](https://github.com/rkenjiak/checkin/issues/144) · `feat(historico): resumo da semana com todas as atividades` (E5, M). Requisito: [RF-18](REQUISITOS.md#rf-18-resumo-da-semana-144-130). Entregue no #148.
- [#142](https://github.com/rkenjiak/checkin/issues/142) · `feat(historico): ir direto a um mês/ano e voltar ao mês atual no calendário` (E5, M): entregue no #149.
- [#147](https://github.com/rkenjiak/checkin/issues/147) · `feat(historico): página "Últimas semanas" da atividade` (E5, M): entregue no #150. O padrão por dia da semana foi adiado até haver pelo menos 20 semanas de dados.
