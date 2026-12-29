# Requisitos do CheckIn

> **Status: aprovado para o MVP (16/12/2026; atualizado em 17/12/2026 com MCP; todas as decisões confirmadas pelo dono em 22/12/2026).** Este documento manda no que
> será construído; [ARQUITETURA.md](ARQUITETURA.md) diz *como*,
> [MCP.md](MCP.md) define o contrato do servidor MCP,
> [UX.md](UX.md) diz *como se usa*, [IDENTIDADE_VISUAL.md](IDENTIDADE_VISUAL.md)
> diz *como se parece* e [BACKLOG.md](BACKLOG.md) diz *em que ordem*. Mudanças
> aqui entram por PR, como código.

Legenda:

- ✅ **Decidido pelo dono do produto.**
Em 22/12/2026 o dono confirmou todas as recomendações que ainda estavam sem
confirmação explícita. Não há decisões pendentes nem questões em aberto. O custo
de mudar uma delas depois está na coluna "se mudar" da [seção 4](#4-decisões).

Nos requisitos não funcionais, ✅ quer dizer que o requisito foi aceito, não que
foi medido. A medição do RNF-04 está em
[ARQUITETURA › Desempenho](ARQUITETURA.md#desempenho-rnf-04-ci-28).

## 1. Visão

Um app simples para registrar **check-ins** em qualquer atividade que a pessoa
queira manter como hábito (academia, corrida, beber água, estudar para
concurso, ler, tomar remédio...) e ver se está cumprindo as metas. Uso
principal no **celular**, como app instalado (PWA); também funciona bem no
navegador do PC.

## 2. Princípios de produto

| # | Princípio | Consequência prática |
|---|---|---|
| P1 | **Fechar o dia em 3 segundos.** Da abertura do app ao check-in salvo: 1 toque por atividade, sem telas intermediárias. | A tela inicial é a **Hoje**; check-in a 1 toque em todos os tipos (sim/não, +1, 1º valor rápido). |
| P2 | **Sem culpa.** Constância vale mais que perfeição; um dia perdido não é tratado como fracasso. | Dia não cumprido em cinza neutro com traço (nunca vermelho); período em aberto não quebra a sequência; "Sem meta" não tem sequência; sem textos de cobrança. Vermelho só para erro e exclusão. |
| P3 | **Flexibilidade.** ✅ O app serve para *qualquer* atividade. | O domínio é genérico: 3 tipos × 4 modos de meta, unidade em texto livre, valores rápidos configuráveis por atividade. Nada no domínio sabe o que é "água" ou "academia"; **modelos prontos só pré-preenchem o formulário**. |
| P4 | **Simplicidade.** Princípio-guia do projeto ([ARQUITETURA.md](ARQUITETURA.md)). | Uma linha por atividade por dia; cada operação é um comando SQL; tudo funciona sem JavaScript; sem gamificação. Gráfico só quando mostra uma evolução difícil de ler em texto: feito no servidor, sem JS, com os mesmos números em texto, sem linha de tendência, porcentagem, nota ou vermelho, e nunca na Hoje. |

## 3. Usuários e contexto

| | | |
|---|---|---|
| Quem usa | Poucas pessoas (família/amigos), cada uma vê **só os próprios dados** | ✅ |
| Onde usa | Principalmente no celular, como app instalado (PWA); também no PC | ✅ |
| Fuso | Todos no horário de Brasília: fuso **fixo** `America/Sao_Paulo` | ✅ (Q10) |
| Acesso | Login com Google; só entram **e-mails autorizados**, que os **administradores** (`ADMIN_EMAILS`) cadastram na tela Administração | ✅ (Q11 e admin) |
| Idioma | Português (Brasil) | ✅ |

## 4. Decisões

| # | Questão | Decisão | Status | Se mudar |
|---|---|---|---|---|
| Q1 | Categorias | **Sem categorias no MVP.** No lugar, **modelos prontos** que só pré-preenchem o formulário de nova atividade. | ✅ | Coluna `categoria` depois, sem migrar dados. |
| Q2 | Sequência e semana | Semana de **segunda a domingo**. Regras da [seção 8.5](#85-sequência-e-recorde): período em aberto não quebra; **trocar o modo da meta recomeça sequência e recorde**; **"Sem meta" não tem sequência** (mostra dias no mês). | ✅ | Regras isoladas em funções puras do domínio. |
| Q3 | Meta mensal | **Fora do MVP.** "X por semana" e "Quantidade" cobrem os casos citados. | ✅ | Novo modo de meta depois da 1.0. |
| Q4 | Excluir vs. arquivar | **Arquivar** (reversível) e **Excluir** (definitivo) sempre disponíveis, mas só na *zona de perigo* da edição e em Arquivadas, nunca na lista. Excluir confirma dizendo o que se perde ("apaga 37 dias de registro"). | ✅ | Só UI. |
| Q5 | Ordem na Hoje | **Alfabética e estável**, em duas seções ("Para hoje" e "Fora de hoje"). Cumprir não muda a posição até recarregar. | ✅ | Ordem manual com ↑/↓ na v1.1 (coluna `ordem`). |
| Q6 | Mudar o tipo | **Livre** enquanto não há registro; **proibido** quando há algum dia com valor > 0 ("crie outra atividade"). A unidade continua editável (é só rótulo). | ✅ | — |
| Q7 | Mudar a meta | **Meta versionada:** a nova meta vale **a partir de hoje**; dias e semanas passados são avaliados com a **meta da época**. | ✅ | — |
| Q8 | Offline | **Não registra offline.** Página "Sem conexão" e aviso no check-in; corrige-se depois (Q9). | ✅ | Fila offline seria um projeto à parte. |
| Q9 | Correção retroativa | **Qualquer data passada** (piso técnico 01/01/2000), nunca no futuro. Atalho na Hoje para os **últimos 7 dias**; o resto pelo calendário da atividade. | ✅ | Limite seria uma constante. |
| Q10 | Fuso | **Fixo `America/Sao_Paulo`** no MVP, **sem** coluna de fuso por usuário. O domínio recebe `hoje` como parâmetro e nunca lê o relógio. | ✅ | Fuso por usuário depois = coluna nova + calcular `hoje` por usuário; o domínio não muda. |
| Q11 | Acesso | **Só Google** + e-mails autorizados (ver Administração), com **sessão deslizante** (o PWA quase nunca pede login). | ✅ | Link mágico por e-mail, se alguém não usar Google. |
| Q12 | Autenticação do MCP | **Chave de conexão pessoal (PAT) por `Authorization: Bearer`** no MVP, gerenciada em `/conta/assistentes`. Confirmado em 17/12/2026: o Muse aceita MCP remoto só com URL e Bearer fixo. **Sem OAuth 2.1 no MVP** (`CI-38` descartada). | ✅ | Somar OAuth 2.1 sobre o mesmo verificador (`auth.TokenVerifier`) apenas se um cliente futuro exigir. |
| — | Dados da 0.1.0 | Produção só tem dados de teste: a migração da 0.2.0 **recria `atividades` do zero**, sem conversão. | ✅ | — |
| — | Valores rápidos | **Configuráveis por atividade**: até 3, opcionais, em **Quantidade e Contagem**, com qualquer unidade. A unidade só sugere valores iniciais no formulário. O 1º vai no card (1 toque); os demais e um campo livre ficam em [⋯]. Rejeitado o "mapa fixo de presets por unidade". | ✅ | — |
| — | Beber água | Tipo **Quantidade em ml**, meta 2.000 ml/dia, valores rápidos +250/+500/+1.000 ml (modelo pronto). | ✅ | — |
| — | Administração | **Modo admin no MVP**: os e-mails em `ADMIN_EMAILS` (variável de ambiente) são administradores e gerenciam, numa tela própria, a **lista de e-mails autorizados** guardada no banco. Regras em [8.6](#86-acesso-e-administração). | ✅ | — |
| — | Tema escuro | **Só automático** (`prefers-color-scheme`), sem seletor nem cookie. | ✅ | Seletor na Conta depois. |
| — | Navegação | Abas **Hoje · Atividades · Conta**; no PC, **coluna única** com navegação no topo (sem mestre-detalhe). | ✅ | — |

## 5. Glossário

- **Atividade**: algo que a pessoa quer acompanhar. Ex.: "Beber água".
- **Tipo de registro**: como um check-in é medido: **Sim/não**, **Contagem** (inteiros) ou **Quantidade** (decimal com unidade).
- **Unidade**: rótulo livre (até 12 caracteres) mostrado junto dos números ("ml", "km", "copos", "questões"). Não converte valores.
- **Valor rápido**: valor pré-configurado na atividade (até 3) para registrar com 1 toque. Ex.: +250 ml, +5 questões.
- **Check-in**: o ato de registrar. Guarda-se o **total do dia** por atividade (uma linha por dia).
- **Meta**: o que se espera. Tem um **modo** (Diária, X por semana, Dias fixos, Sem meta) e um **alvo do dia** (sim/não: feito; contagem/quantidade: um número).
- **Meta vigente**: a meta que valia numa data (as metas são versionadas, Q7).
- **Período**: a janela em que a meta é avaliada: dia (Diária, Dias fixos) ou semana seg–dom (X por semana).
- **Dia exigido**: dia em que a meta cobra algo (todo dia na Diária; os dias programados em Dias fixos).
- **Cumprido / parcial / não cumprido / extra**: estados de um dia (ver [8.4](#84-cumprimento-por-modo)).
- **Sequência**: quantos períodos exigidos seguidos foram cumpridos até agora. **Recorde**: a maior sequência já feita.
- **Modelo pronto**: atalho que abre o formulário de nova atividade já preenchido. Não é entidade nem regra.
- **Arquivar**: tirar a atividade de uso sem apagar o histórico.
- **Administrador**: usuário cujo e-mail está em `ADMIN_EMAILS`. Gerencia quem pode entrar; não vê dados de atividades de ninguém.
- **E-mails autorizados**: lista, no banco, de quem pode entrar com Google (allow list).
- **Assistente de IA (MCP)**: cliente externo (ex.: Muse, Grokbot) que conversa com a pessoa e consulta ou registra check-ins via protocolo MCP em `/mcp`.
- **Chave de conexão**: segredo pessoal criado em `/conta/assistentes` (exibido uma única vez) que autentica um assistente de IA na conta da pessoa, com permissão de só consultar ou consultar e registrar.

## 6. Escopo

### Dentro do MVP (1.0)

| Item | RF |
|---|---|
| Login Google, e-mails autorizados, sessão deslizante, isolamento por usuário | RF-01 |
| Administração: admins por `ADMIN_EMAILS` cadastram e removem e-mails autorizados | RF-15 |
| Atividade configurável: nome, descrição, tipo, unidade, valores rápidos, modo de meta, alvo | RF-02, RF-03 |
| Meta versionada (passado com a meta da época) | RF-04 |
| Modelos prontos na criação | RF-05 |
| Arquivar, desarquivar, excluir com confirmação | RF-06 |
| Tela Hoje (inicial) com seções, resumo do dia e primeiro uso | RF-07 |
| Check-in a 1 toque por tipo, desfazer | RF-08 |
| Progresso do período no card | RF-09 |
| Sequência e recorde | RF-10 |
| Página da atividade com calendário mensal | RF-11 |
| Correção retroativa: editor de dia + últimos 7 dias na Hoje | RF-12 |
| PWA instalável, mobile-first, página offline | RF-13 |
| Conta: dados, versão, Sobre, sair | RF-14 |
| Assistentes de IA (MCP): chaves de conexão em `/conta/assistentes` e servidor MCP (`/mcp`) | RF-16 |
| Tema escuro automático, acessibilidade, funcionamento sem JS | RNF |

### Fora do MVP

| Item | Motivo / alternativa |
|---|---|
| Categorias | Q1; modelos prontos cobrem o ganho |
| Meta mensal; meta de soma semanal ("20 km/semana") | Q3; candidata pós-1.0 |
| Ordem manual na Hoje | Q5; [#145](https://github.com/rkenjiak/checkin/issues/145), sem versão marcada |
| Registro offline | Q8 |
| Fuso por usuário | Q10; domínio já preparado (`hoje` como parâmetro) |
| Cor por atividade | Feita na 1.1.0, CI-30 ([IDENTIDADE_VISUAL.md](IDENTIDADE_VISUAL.md#10-cores-por-atividade-v11)) |
| Exportar os dados em JSON | Feito na 1.2.0 (RF-17, [#86](https://github.com/rkenjiak/checkin/issues/86)) |
| Exportar os check-ins em CSV | [#131](https://github.com/rkenjiak/checkin/issues/131), sem versão marcada |
| Excluir conta pela interface | Continua fora. O administrador apaga pelo banco; a Conta explica como pedir |
| Seletor manual de tema | Escuro só automático |
| Notas no check-in; horário de cada registro | O modelo guarda o total do dia (decisão consciente) |
| Lembretes/notificações, compartilhamento, ranking, gamificação | Fora (✅ desde o rascunho) |
| Gráficos | Só as barras semanais da página Últimas semanas da atividade ([#146](https://github.com/rkenjiak/checkin/issues/146)); outro exige nova decisão |
| Painel lateral / mestre-detalhe no PC; "Últimos registros" | Sem requisito; coluna única |
| Pausa planejada ("dia de folga") | Fora do escopo por ora ([#143](https://github.com/rkenjiak/checkin/issues/143) fechada como não planejada) |
| MCP: criar/editar/arquivar atividades, lote de check-ins, `stdio`, Resources e Prompts | Pós-1.0 ([MCP.md](MCP.md#7-fora-do-escopo-do-mvp)); excluir atividade e `/admin` nunca entram no MCP |

## 7. Requisitos funcionais

> "Sem JS" = navegador sem JavaScript: o formulário faz POST normal e recebe
> redirect 303. Hoje nos exemplos = **quarta, 16/12/2026**.

### RF-01 Conta e acesso

- **Dado** um e-mail que não é admin nem está entre os e-mails autorizados, **quando** entra com Google, **então** vê "Esta conta não tem acesso ao CheckIn." e nenhum usuário é criado.
- **Dado** uma sessão emitida há 20 dias, **quando** faz qualquer requisição autenticada, **então** recebe cookie novo válido por 30 dias (renova quando faltam < 15 dias). Com 5 dias de uso, não renova.
- **Dado** uma sessão expirada, **quando** um `hx-post` de check-in chega, **então** o servidor responde com `HX-Redirect: /entrar?volta=<caminho>` e o navegador vai para o login (nada de página de login dentro do card). Sem htmx: 303. Depois do login, volta para `volta` (só caminhos locais).
- **Dado** o usuário A, **quando** acessa, edita, registra ou arquiva uma atividade do usuário B, **então** recebe 404.
- **Dado** um usuário logado, **quando** toca "Sair" na Conta, **então** a sessão acaba e ele vai para `/entrar`.

### RF-02 Atividades

- Campos: nome (1–60, obrigatório), descrição (≤ 280), tipo, unidade, valores rápidos, modo de meta, alvo do dia, vezes por semana, dias da semana e, desde a 1.1.0, cor.
- **Cor** (1.1.0): uma das 9 da paleta ([IDENTIDADE_VISUAL.md](IDENTIDADE_VISUAL.md#10-cores-por-atividade-v11)); padrão terracota. Trocar a cor não mexe em meta, sequência nem registros. **Dado** um POST sem cor, **então** a criação usa terracota e a edição mantém a atual; **dado** um valor fora da paleta, **então** 422 no campo e nada muda.
- Formulário em página própria (`/atividades/nova`, `/atividades/{id}/editar`); campos que não se aplicam somem por CSS `:has()`. Sem suporte (ou sem JS), todos aparecem e o servidor ignora os irrelevantes.
- **Dado** o formulário, **quando** salva "  Beber   água ", **então** grava "Beber água" e volta para a Hoje (sem JS: 303).
- **Dado** uma atividade "água" (ativa **ou arquivada**), **quando** cria "ÁGUA", **então** 422 "Você já tem uma atividade com esse nome." (sem diferenciar maiúsculas **nem acentos**, RN-09). Se a existente está arquivada, a mensagem diz isso e leva a Arquivadas.
- **Dado** 100 atividades (somando arquivadas), **quando** cria outra, **então** 422 com a mensagem de limite.
- **Dado** a página Atividades, **então** lista as ativas em ordem alfabética com o resumo ("Quantidade · 2.000 ml por dia", "Sim/não · 3x por semana", "seg, qua, sex") e o link "Arquivadas (n)" quando n > 0.
- **Dado** um erro de validação, **então** 422 com o erro junto do campo (`aria-invalid` + `aria-describedby`) e foco no primeiro campo inválido, com e sem JS.

### RF-03 Tipo, unidade e valores rápidos

| Tipo | Alvo do dia | Unidade | Valores rápidos | Check-in no card |
|---|---|---|---|---|
| Sim/não | fixo (feito) | — | — | Marcar / desmarcar |
| Contagem | inteiro 1–999 | opcional, padrão "vezes" | até 3, inteiros 1–999 | `[−]` + `[+1]` ou `[+1º valor]` + `[⋯]` |
| Quantidade | 0,01–99.999,99 | **obrigatória** | até 3, 0,01–99.999,99 | `[+1º valor]` + `[⋯]`; sem valores: campo + Adicionar |

- Unidade em texto livre (≤ 12). Chips de sugestão no formulário: km, min, h, ml, L, páginas, copos, outra.
- **Valores rápidos** ✅: opcionais, até 3, na ordem digitada; o 1º é o botão do card. Ao escolher uma unidade, o formulário **sugere** valores iniciais se os campos estiverem vazios (ex.: ml → 250, 500, 1.000; min → 15, 30, 60; km → 1, 5, 10). A sugestão é só pré-preenchimento (com JS); sem JS os campos ficam vazios. O que vale é o que foi salvo.
- **Dado** Contagem "Questões" com valores rápidos 5 e 10, **então** o card mostra `[−] [+5] [⋯]`; [⋯] oferece +5, +10 e um campo livre.
- **Dado** Quantidade sem valores rápidos, **então** o card mostra campo numérico com a unidade + "Adicionar".
- **Dado** um valor rápido inválido (Contagem "2,5", repetido, um 4º valor, zero), **então** 422 no campo. Em Sim/não, valores rápidos são ignorados.
- **Dado** uma atividade com algum dia com valor > 0, **quando** abre a edição, **então** o tipo aparece desabilitado com "Para mudar o tipo, crie outra atividade."; um POST forjado que muda o tipo recebe 422 e **nada** muda (nenhuma alteração parcial).
- **Dado** a edição da unidade com registros, **então** aparece "Trocar a unidade não converte os valores já registrados."
- **Dado** uma quantidade, **quando** digita "5,2" ou "5.2", **então** aceita 5,2; "5,255" → 422 "Use no máximo 2 casas decimais."; "0" → 422.

### RF-04 Meta

| Modo | Campos | Período cumprido |
|---|---|---|
| Diária | alvo do dia | dia com total ≥ alvo |
| X por semana | alvo do dia, X (1–7) | semana com ≥ X dias cumpridos |
| Dias fixos | alvo do dia, dias (≥ 1 de seg..dom) | cada dia programado com total ≥ alvo |
| Sem meta | — | não se aplica (sem sequência) |

- **Meta versionada** ✅. **Dado** "Água: 6 copos/dia" desde 01/12, **quando** muda para 8 em 16/12, **então** 16/12 em diante usa 8, 15/12 e antes continuam com 6, e a tela confirma "A nova meta vale a partir de hoje."
- **Dado** duas mudanças em 16/12 (6 → 8 → 7), **então** vale 7 desde 16/12 e o histórico guarda **uma** versão anterior (6).
- **Dado** a troca do **modo** (ex.: Diária → X por semana), **quando** o usuário muda o seletor, **então** vê "Trocar o tipo de meta recomeça a sequência e o recorde. Os registros continuam."; ao salvar, a sequência recomeça (RN-18). Trocar só alvo, X ou dias **não** recomeça.
- **Dado** "Dias fixos" sem nenhum dia, **quando** salva, **então** 422 "Escolha pelo menos um dia."

### RF-05 Modelos prontos

- Lista fixa na camada web (não no domínio, P3). Cada um só pré-preenche o formulário:

| Modelo | Tipo | Unidade | Meta | Valores rápidos |
|---|---|---|---|---|
| Beber água | Quantidade | ml | 2.000 por dia | 250, 500, 1.000 |
| Academia | Sim/não | — | 3x por semana | — |
| Corrida | Quantidade | km | 5 em seg, qua, sex | 3, 5, 10 |
| Estudar | Quantidade | min | 60 por dia | 15, 30, 60 |
| Ler | Quantidade | páginas | 10 por dia | 5, 10, 20 |
| Meditar | Sim/não | — | Diária | — |

- **Dado** Nova atividade, **quando** toca "Beber água", **então** abre `/atividades/nova?modelo=agua` preenchido e **nada é gravado até salvar**. Modelo desconhecido → formulário vazio, sem erro.
- **Dado** que já existe "Beber água", **quando** escolhe o modelo, **então** o salvar dá o erro normal de nome duplicado.

### RF-06 Arquivar, desarquivar e excluir

- Arquivar e Excluir ficam na **zona de perigo** de Editar e em Arquivadas; nunca na lista principal.
- **Dado** uma atividade ativa, **quando** arquiva, **então** ela sai da Hoje e de Atividades, aparece em Arquivadas (com a data), o histórico continua visível **somente leitura** (faixa "Atividade arquivada · Desarquivar") e não aceita check-in.
- **Dado** uma arquivada, **quando** desarquiva, **então** volta à Hoje; os dias exigidos em que ficou arquivada contam como não cumpridos.
- **Dado** uma atividade com 37 dias com registro, **quando** toca Excluir, **então** vê "Excluir “Academia”? Isso apaga 37 dias de registro. Não dá para desfazer." e o botão "Excluir de vez" (sem JS: página de confirmação). **Quando** confirma, **então** apaga a atividade, os registros e as metas anteriores, e volta para a tela de onde a atividade foi aberta (a Hoje ou Atividades; sem ela, Atividades), com o aviso "Atividade excluída.". Sem registros: confirmação simples.

### RF-07 Tela Hoje

- É a rota `/`. Cabeçalho com o dia ("Hoje", "Ontem", "Há 3 dias") e a data ("Quarta, 16 de dezembro"). O resumo "2 de 5 feitas" (RN-22) fica na linha do título "Para hoje", a seção que ele conta.
- **"Para hoje"** (alfabética, Q5): Diária; Sem meta; X por semana ainda não cumprida na semana (ou cumprida hoje); Dias fixos programada hoje.
- **"Fora de hoje"** (recolhida, `<details>`): Dias fixos não programada hoje ("Próxima: sex"); X por semana já cumprida antes de hoje ("Meta da semana batida"). Continua aceitando check-in.
- **Dado** qualquer check-in (inclusive um que bate a meta da semana, ex.: 3/3), **então** o card é atualizado **no lugar**, sem mudar de posição nem de seção; a seção só é recalculada ao carregar a página (RN-16).
- **Dado** tudo de "Para hoje" cumprido (sem contar Sem meta), **então** o resumo vira "Tudo feito hoje ✓" (sem inserir nada acima dos cards).
- **Primeiro uso**: **dado** nenhuma atividade, **então** vê "Olá, Ana! O que você quer acompanhar?" + os modelos + "Criar do zero" (1ª atividade em 2 toques). **Dado** só arquivadas, vê "Nenhuma atividade ativa" + link para Arquivadas. **Dado** nada programado hoje, vê "Dia livre por aqui." com "Fora de hoje" já aberto.
- **Dica inline** enquanto o usuário tem 0 check-ins ("Toque no círculo para marcar. Tocou sem querer? Toque de novo."); some sozinha após o 1º check-in (sem cookie).
- **Virada do dia**: **dado** a Hoje aberta em 16/12 e o app voltando do segundo plano em 17/12 (ou após 30 min), **então** recarrega `/` (hoje), mesmo que estivesse em `/?data=…`. Sem JS: os formulários levam a `data` exibida (RF-08).

### RF-08 Check-in e desfazer

- Todo formulário de check-in envia `data` (a data exibida). O servidor aceita `2000-01-01 ≤ data ≤ hoje` (RN-07). Se `data ≠ hoje`, confirma "Registrado em 15/12 (ontem)".
- **Sim/não**: **dado** "Academia" pendente, **quando** toca, **então** fica feita; **quando** toca de novo, **então** desfaz. O botão envia o **estado desejado** (`feito=1|0`): dois toques rápidos ou reenvio não invertem o resultado.
- **Contagem**: **dado** 3 de 8, **quando** toca "+1" duas vezes rápido, **então** 5 de 8 (nenhum toque se perde). **Quando** toca "−", **então** 4 de 8. O "−" só aparece com total > 0; nunca fica negativo.
- **Quantidade**: **dado** "Beber água" com 1.000 ml, **quando** toca "+250 ml", **então** "1.250 de 2.000 ml". **Quando** abre [⋯], **então** vê os valores rápidos, o chip "faltam 750 ml" (quando faltar menos que o maior valor rápido) e um campo livre.
- **Desfazer**: aviso "Beber água +250 ml · Desfazer" por 5 s. Desfazer em sim/não define 0; em contagem/quantidade subtrai o mesmo valor (piso 0). Depois disso: sim/não toca de novo; contagem usa "−"; quantidade corrige pelo editor de dia.
- **Dado** uma data futura ou atividade arquivada (POST forjado), **então** 422 "Não dá para registrar no futuro." / "Desarquive a atividade para registrar."
- **Com htmx**: só o card (e o resumo, via OOB) é trocado; o resultado é anunciado por `aria-live`. **Sem JS**: 303 de volta para a Hoje (ou para o calendário), com o aviso no topo e sem "Desfazer".
- **Sem conexão**: "Sem conexão. Tente de novo." e o card não muda (nada otimista).

### RF-09 Progresso do período

| Situação | Texto no card |
|---|---|
| Sim/não diária | "Feito hoje" / "Pendente" |
| Contagem diária | "3 de 8 copos" |
| Quantidade diária | "1.250 de 2.000 ml"; acima do alvo: "2.300 de 2.000 ml ✓" |
| X por semana | "2 de 3 nesta semana" + estado de hoje |
| Dias fixos | "Hoje: pendente" / "Próxima: sex" |
| Sem meta | "Hoje: 3 copos" / "Nada hoje" + "9 dias neste mês" |

- **Em dia passado na Hoje** (`/?data=…`, RF-12), o texto acompanha o período do dia exibido: em semana anterior à atual, "2 de 3 na semana"; em mês anterior, "9 dias no mês" / "1 dia no mês". Na semana ou no mês atual, nada muda. Semana (segunda a domingo, Q2) e mês são independentes: um dia pode ser desta semana e do mês anterior. Vale também na resposta htmx do check-in e do Desfazer.
- Números em pt-BR: milhar com ".", decimal com ",", sem ",00" (5 km, 5,2 km, 1.250 ml). A unidade é exatamente a cadastrada (sem converter ml ↔ L).
- Barra de progresso decorativa (`aria-hidden`); o texto é a informação.

### RF-10 Sequência e recorde

- O card mostra a sequência com o período: "12 dias", "3 semanas", "5 seguidos" (Dias fixos). Oculta quando 0 ("Comece hoje", sem destaque de erro).
- **Em risco**: sequência > 0 e período atual ainda não cumprido → selo neutro + "faça hoje para manter" / "faltam 2 até domingo".
- **Em dia passado na Hoje** (`/?data=…`, RF-12), o selo continua e mostra a sequência atual, mas sem as dicas de hoje: nada de "Comece hoje", "faça hoje para manter" ou "faltam 2 até domingo".
- **Recorde**: na página da atividade; no card, indicador quando sequência = recorde > 1.
- **Sem meta**: sem sequência nem recorde; mostra "N dias neste mês".
- Critério de aceite: os exemplos [E1–E13](#9-exemplos-para-testes-de-domínio) passam como testes de domínio.

### RF-11 Histórico (página da atividade)

- `/atividades/{id}?mes=AAAA-MM`: bloco "Hoje" (o mesmo controle do card), 3 números (Sequência, Recorde — ou "Dias no mês" em Sem meta — e "Cumpridos no mês"), calendário mensal, legenda, "Meta: … desde 02/11" e, se houver, as metas anteriores ("até 01/11: 3x por semana"). Ações: Editar.
- Estados do dia: **feito**, **parcial** (0 < total < alvo; contagem/quantidade), **não cumprido** (dia exigido passado), **extra** (total > 0 em dia não exigido), **não programado / antes do início** (neutro), **futuro** (sem link), **hoje** (destacado). Cada estado tem forma e ícone próprios, distinguível sem cor ([IDENTIDADE_VISUAL.md](IDENTIDADE_VISUAL.md#8-estados-do-calendário)). Cada dia tem rótulo completo ("10 de dezembro, quarta-feira: parcial, 1.250 de 2.000 ml").
- X por semana: semana cumprida ganha ✓ na linha.
- **Dado** `?mes=2026-11`, **então** mostra novembro; não há "próximo" além do mês atual; o anterior não tem limite (inclusive antes da criação). Mês inválido ou futuro → 404.
- **Dado** uma atividade arquivada, **então** abre somente leitura.
- **Ir direto a um mês** (#142): o título do mês abre um seletor com `‹ ano ›` e os 12 meses (links; futuros sem link; o exibido e o atual marcados). O mesmo mês do ano anterior fica a 3 toques (título, `‹`, mês). Sem JS, o `‹ ano ›` é a página com `?seletor=AAAA` (de 2000 ao ano de hoje; fora disso → 404), que abre o seletor nesse ano sem mudar o mês exibido. Fora do mês atual, "Ir para dezembro" ("Ir para dezembro de 2026" se o mês exibido é de outro ano) volta a ele em um toque. Cada mês escolhido é uma entrada no histórico, como o `‹ mês ›`; vale também na arquivada.

- **Linha do mês exibido** (Contagem e Quantidade, #144): "38,5 km no mês · média de 4,3 km em 9 dias", na unidade cadastrada. Média = total ÷ dias com registro (dia sem registro fica fora, RN-03), a partir de 2 dias; arredondada meio para cima a inteiro a partir de 100 ("média de 1.833 ml"), a uma casa abaixo de 100 ("4,3 km") e a duas se uma casa der 0 ("0,04"); com 1 dia, só o total; sem registro no mês, a linha some. Acompanha o `‹ mês ›` e é recalculada depois de um check-in ou de uma correção.

- **Últimas semanas** (#147): uma linha de acesso na página leva a `/atividades/{id}/semanas` (ativa ou arquivada, somente leitura; 200 em todas as situações, 404 para atividade inexistente ou de outro usuário). Só semanas completas, de segunda a domingo; a semana atual nunca entra; a janela começa na primeira segunda-feira igual ou posterior ao início. Semanas vazias contam.
  - **Regularidade**, com a meta da época, nas últimas até 8 semanas desde o início da avaliação (RN-19: recomeça na troca de modo) e nunca antes do primeiro registro, a partir de 4 semanas: "Meta cumprida em 44 de 56 dias" (Diária), "em 19 de 24 dias programados" (Dias fixos), "em 6 de 8 semanas" (X por semana); Sem meta não tem. Se cobre menos semanas que as barras, Diária e Dias fixos acrescentam "(últimas 5 semanas)".
  - **Barras**: dias com registro por semana, até 8, desde o primeiro dia com registro, a partir de 4 semanas. **Últimas 4 semanas**: dias com registro e, em Contagem e Quantidade, total e média (total ÷ dias com registro, a partir de 2 dias, na unidade cadastrada). **4 semanas anteriores**: igual, com 8 semanas e registro nos dois blocos. Trocar a meta ou o modo não reinicia barras nem blocos.
  - Na página da atividade: com 4 semanas ou mais, "Últimas 8 semanas ›" (o número real) e a regularidade ou, sem ela, "24 dias nas últimas 4 semanas"; menos de 4 semanas, nada; sem registro nas últimas 4 semanas, só "Sem registros nas últimas 4 semanas.", sem link (arquivada: nada). Em `/semanas`, começando: "As últimas semanas aparecem aqui depois de 4 semanas completas."; parada: a mesma frase da página.
  - Nenhum texto, ícone ou cor afirma melhora, piora ou estabilidade; sem porcentagem nem vermelho (P2, P4, #146). Nenhuma consulta a mais na página da atividade: usa o histórico que ela já lê; a linha é atualizada por OOB ao corrigir um dia.

### RF-12 Correção retroativa

- **Editor de dia** `/atividades/{id}/dias/{AAAA-MM-DD}` (folha com htmx; página sem JS): **define o total do dia**. Sim/não: interruptor; Contagem: `[−] n [+]`; Quantidade: campo "Total do dia" + valores rápidos (somam no campo) + "Zerar dia".
- **Dado** que esqueceu 11/12, **quando** define 2.000 ml em 11/12, **então** calendário e números são recalculados na mesma resposta (E7); se a correção religou a sequência, aviso "Sequência recuperada: 6 dias".
- **Dado** uma data futura ou inválida na URL, **então** 404. **Dado** um dia anterior à criação, **então** é aceito e passa a contar (RN-19).
- **Últimos 7 dias na Hoje**: `‹ ›` no cabeçalho navegam por `/?data=AAAA-MM-DD` (de hoje−7 a hoje). Fora de hoje, faixa fixa "Editando seg, 15 dez · Voltar para hoje" e todo check-in grava naquela data; as seções se chamam "Para este dia" e "Fora deste dia (N)" (as regras da RN-16 não mudam). Data futura ou além de 7 dias → redireciona para `/`.

### RF-13 PWA e mobile

- Manifest (`/manifest.webmanifest`: nome "CheckIn", `id`/`scope`/`start_url` = `/`, `display: standalone`, ícones 192/512 + maskable, atalho "Nova atividade"), `apple-touch-icon`, `viewport-fit=cover` e safe areas.
- **Dado** Chrome Android, **então** é instalável e abre sem a barra do navegador; **dado** iOS Safari, "Adicionar à Tela de Início" abre em tela cheia com o ícone certo.
- **Dado** o PWA instalado no iOS e no Android, **quando** entra com Google, **então** volta logado para dentro do app (validado na 0.3.0).
- Service worker: cache só dos assets versionados e de `/offline`; **nunca** guarda HTML autenticado nem POST. Sem rede, a navegação mostra `/offline`.
- Alvos de toque ≥ 44×44 px (check-in 56 px); funciona de 320 px ao desktop.

### RF-14 Conta e Sobre

- `/conta`: nome, e-mail, "Semana de segunda a domingo", "Horário de Brasília", "Versão x.y.z (abc1234)" (a mesma fonte do `/health`), link "Novidades" (changelog), link "Assistentes de IA" (`/conta/assistentes`), botão "Baixar meus dados" (RF-17), "Para apagar sua conta e seus dados, fale com o administrador.", "Como instalar" (só fora do modo standalone) e **Sair**.

### RF-15 Administração (e-mails autorizados)

- **Dado** um usuário cujo e-mail está em `ADMIN_EMAILS`, **quando** abre a Conta, **então** vê o item "Administração" que leva a `/admin`. Para os demais, o item não aparece e `/admin` responde **404**.
- **Dado** o admin em `/admin`, **quando** adiciona "Bia@Gmail.com ", **então** a lista mostra `bia@gmail.com` como "Ainda não entrou" e Bia já consegue entrar com Google. E-mail inválido ou repetido: 422 no campo ("Esse e-mail já está na lista.").
- **Dado** um e-mail na lista, **quando** o admin toca "Remover" e confirma, **então** ele sai da lista e a pessoa perde o acesso **em até 1 minuto**, mesmo com sessão aberta (vai para `/entrar` com "Esta conta não tem acesso ao CheckIn."). Os dados da pessoa **não** são apagados; se o e-mail voltar à lista, ela reencontra tudo.
- **Dado** a lista, **então** cada linha mostra o e-mail, quem adicionou e quando, e se a pessoa já entrou ("Entrou pela 1ª vez em 18/12 · último login 02/01"). O admin **não** vê atividades nem check-ins de ninguém.
- **Dado** um e-mail de `ADMIN_EMAILS`, **então** ele aparece no topo como "Administrador (variável de ambiente)", sem botão Remover: admin só muda pela variável.
- **Dado** `ALLOWED_EMAILS` ainda definida (legado), **então** esses e-mails continuam autorizados e aparecem como "Da variável ALLOWED_EMAILS", sem Remover. A variável fica **descontinuada** (aviso no log na subida) e sai depois da 1.0.
- Funciona sem JS (formulário + 303); com htmx, adicionar e remover trocam só a lista.

### RF-16 Assistentes de IA (MCP)

Contrato técnico completo em [MCP.md](MCP.md).

- **Dado** qualquer usuário autenticado em `/conta`, **então** vê o item "Assistentes de IA" que leva a `/conta/assistentes` (fora do caminho de quem não usa).
- **Dado** `/conta/assistentes`, **quando** o usuário cria uma chave informando nome (1–40 caracteres), permissão ("Consultar e registrar", padrão, ou "Só consultar") e validade ("90 dias", "1 ano" padrão, ou "Sem vencimento"), **então** o servidor grava apenas o hash e mostra o endereço `/mcp` e a chave **uma única vez** (POST → 303 com cookie flash de uso único e `Cache-Control: no-store`). Recarregar a página não reexibe o segredo nem cria outra chave.
- **Dado** a lista de chaves em `/conta/assistentes`, **então** mostra nome, sufixo (4 últimos caracteres), permissão, data de criação, último uso (precisão de hora/dia) e validade; nunca mostra a chave novamente.
- **Dado** uma chave ativa, **quando** o usuário toca "Desconectar" e confirma (`<dialog>` com htmx; página de confirmação sem JS), **então** a chave é apagada e o assistente perde o acesso imediatamente nesta instância e em até 1 minuto nas demais. Os check-ins já registrados não mudam.
- **Dado** o endpoint `POST /mcp` com `Authorization: Bearer <chave>` válida, **então** o assistente pode chamar as 5 tools do MVP: `ver_dia`, `listar_atividades`, `ver_historico` (escopo `LEITURA` e `ESCRITA`), `registrar_checkin` e `corrigir_dia` (apenas `ESCRITA`).
- **Dado** uma requisição para `/mcp` sem Bearer válido (mesmo com cookie de sessão válido), com chave vencida/desconectada ou de e-mail removido da allow list, **então** recebe **401** em JSON (nunca redirect 303 HTML).
- **Dado** uma chamada MCP com `atividade_id` de outro usuário, **então** retorna erro de domínio "atividade não encontrada" (mesmo isolamento do 404 na web).
- **Dado** uma chamada de `registrar_checkin` ou `corrigir_dia`, **então** aplica as mesmas validações da web (`internal/domain`), devolve `total_anterior`, `total_novo`, progresso formatado em pt-BR, sequência e eventos de celebração serena.
- **Dado** qualquer interação via MCP, **então** datas, cumprimento, sequência e recorde vêm calculados pelo servidor em `America/Sao_Paulo`, com vocabulário neutro e `instructions` reforçando o princípio **P2 (Sem culpa)**.
- A tela `/conta/assistentes` funciona integralmente sem JS (copiar é melhoria progressiva em `app.js`).

### RF-17 Baixar meus dados (1.2.0)

Formato completo em [ARQUITETURA.md](ARQUITETURA.md#baixar-meus-dados).

- **Dado** a Conta, **quando** a pessoa toca "Baixar meus dados", **então** baixa `checkin-dados-AAAA-MM-DD.json` (data de São Paulo) com a conta, todas as atividades (também as arquivadas), as metas anteriores, todos os check-ins (inclusive os de valor 0) e os dados das chaves de conexão. Funciona sem JS.
- O arquivo diz a versão do formato e quando foi gerado, e usa a unidade da pessoa (5,2 km é `5.2`).
- Nunca entram a chave de conexão, o hash ou o final dela, nem a lista de e-mails autorizados.
- **Dado** qualquer parâmetro no pedido, **então** saem só os dados de quem está na sessão. Uma chave de assistente não dá acesso ao arquivo.
- **Dado** um erro ao gerar, **então** aparece uma página de erro com a volta para a Conta; nunca um arquivo pela metade.
- Tabela ou coluna nova no banco exige decidir se ela entra no arquivo (um teste cobra).

### RF-18 Resumo da semana (#144, 1.3.0)

- `/atividades/resumo?semana=AAAA-MM-DD` (qualquer dia da semana; sem parâmetro, a atual), com link na página Atividades. Dia inválido, futuro ou antes de 2000 → 404. `‹ ›` sem JS; nada além da semana atual.
- Uma linha por atividade: todas as ativas e as arquivadas com registro na semana (marcadas como arquivadas), cada uma com link para a página dela.
- Texto pelo modo da meta vigente em min(domingo, hoje) (RN-15), mesmo em semana antiga depois de uma troca de modo:
  - Diária: dias exigidos cumpridos de dias exigidos ("5 de 7 dias");
  - Dias fixos: dias programados cumpridos ("2 de 3 dias programados"), mais os extras;
  - X por semana: dias cumpridos de X ("3 de 3 na semana ✓");
  - Sem meta: dias com registro.
- Cada dia com a meta dele (RN-14). Em Diária e Dias fixos, só dias exigidos contam: dia de Sem meta ou de X por semana na semana da troca não entra, embora o calendário o mostre como feito. Na troca para Sem meta ou X por semana, a semana inteira conta no modo novo. Sem dia exigido mas com registro, mostra os dias com registro, como Sem meta. Dia antes do primeiro registro (RN-19) não é exigido.
- **Semana atual**: conta até hoje ("até agora"); hoje exigido e ainda não cumprido não entra no total (não é perdido); cumprido, entra.
- Contagem e Quantidade: total da semana na unidade cadastrada, sem converter (RF-09).
- O link aparece com qualquer atividade, ativa ou arquivada. Sem nenhuma atividade: "Nenhuma atividade ainda."; sem registro na semana: "Nenhum registro nesta semana.".
- Sem atividade ou sem registro na semana: mensagem neutra. Sem porcentagem, nota, gráfico, vermelho, cobrança nem comparação com a semana anterior (P2, P4, #146).
- Uma consulta, que lê só os registros da semana e o primeiro registro de cada atividade (RNF-04).

## 8. Regras de negócio

### 8.1 Gerais

| Id | Regra |
|---|---|
| RN-01 | O dia de um registro é a data civil em `America/Sao_Paulo` (fuso fixo, Q10). O handler calcula `hoje` **uma vez** por requisição (relógio injetável) e passa ao domínio. Nenhuma função de domínio lê o relógio. |
| RN-02 | Semana = segunda a domingo. `InicioSemana(d)` = a segunda ≤ d (atravessa o ano; não agrupar por número de semana). |
| RN-03 | Uma linha por (atividade, dia); `valor` = **total do dia** em centésimos (inteiro). Sem linha ou valor 0 = sem registro. |
| RN-04 | Sim/não: valor ∈ {0, 100}. Marcar = definir 100; desmarcar = definir 0. Idempotente. |
| RN-05 | Contagem: somar `n` (1 ou um valor rápido) = +n×100; "−" subtrai 100; piso 0. |
| RN-06 | Quantidade: entrada 0,01–99.999,99, com "," ou "." e até 2 casas → centésimos (5,2 → 520). Total do dia com teto 999.999,99. Desfazer subtrai com piso 0. |
| RN-07 | Data aceita: `2000-01-01 ≤ data ≤ hoje`. Sem limite de retroatividade. |
| RN-08 | Atividade arquivada não aceita registro (nem retroativo). |
| RN-09 | Nome: espaços normalizados; único por usuário **incluindo arquivadas**, comparando minúsculas sem acento (`nome_chave`). |
| RN-10 | Até 100 atividades por usuário, contando arquivadas. |
| RN-11 | O tipo não muda se existir dia com valor > 0. A verificação e a gravação são o mesmo comando SQL (sem alteração parcial). |
| RN-12 | Valores rápidos: 0 a 3 por atividade, só em Contagem e Quantidade, cada um válido para o tipo (Contagem: inteiro 1–999; Quantidade: como RN-06), sem repetidos, ordem preservada. Guardados como lista de centésimos. |

### 8.2 Meta vigente (versionamento, Q7)

| Id | Regra |
|---|---|
| RN-13 | Ao salvar uma edição em que modo, alvo, X ou dias mudaram, `meta_desde := hoje` e a meta anterior vai para `metas_anteriores` (`desde`, `ate` exclusivo). Se `meta_desde` já era hoje, só sobrescreve (nenhuma versão nova). Mudar nome, descrição, unidade ou valores rápidos não versiona. |
| RN-14 | **Meta vigente em d**: se `d ≥ meta_desde`, a atual; senão a versão com `desde ≤ d < ate`; se d é anterior a todas, a versão mais antiga. |
| RN-15 | Um **dia** é avaliado com a meta vigente nele. Uma **semana** é avaliada com a meta vigente em `min(domingo da semana, hoje)`, contando todos os dias da semana. |

### 8.3 Seções da Hoje

| Id | Regra |
|---|---|
| RN-16 | "Para hoje": Diária; Sem meta; X por semana não cumprida antes de hoje; Dias fixos programada hoje. O resto vai para "Fora de hoje". Ordem alfabética (Q5). A seção é calculada ao carregar a página; o check-in não move o card. |

### 8.4 Cumprimento por modo

Seja `v(d)` o total do dia e `A(d)` o alvo vigente em d (sim/não: A = 100).

| Modo | Período | Cumprido | Pendente (não quebra) | Exigido |
|---|---|---|---|---|
| Diária | dia | `v(d) ≥ A(d)` | d = hoje, não cumprido | todo dia |
| X por semana | semana seg–dom | `#{d : v(d) ≥ A(d)} ≥ X` | semana atual, não cumprida | toda semana |
| Dias fixos | dia programado (dias da versão vigente em d) | `v(d) ≥ A(d)` | d = hoje programado, não cumprido | só dias programados; os outros **não contam nem quebram** |
| Sem meta | — | — | — | nunca (só registro) |

Exibição: **parcial** = `0 < v(d) < A(d)` (contagem/quantidade); **extra** = `v(d) > 0` em dia não exigido.

### 8.5 Sequência e recorde

| Id | Regra |
|---|---|
| RN-17 | **Sequência atual** = quantos períodos exigidos cumpridos seguidos terminam no período atual (se cumprido) ou no anterior (se o atual está pendente). Um período exigido encerrado e não cumprido zera. |
| RN-18 | Trocar o **modo** da meta faz `sequencia_desde := hoje`. Sequência e recorde só olham períodos a partir do período que contém `sequencia_desde` (semanal: a semana inteira). Trocar só alvo, X ou dias não recomeça. |
| RN-19 | **Início da avaliação** = `sequencia_desde`, se houver; senão o **primeiro dia com registro** (inclusive retroativo, antes da criação). Sem registro → sequência 0. Antes do início, o calendário fica neutro. |
| RN-20 | **Recorde** = maior bloco de períodos cumpridos seguidos dentro da avaliação (inclui o atual, se cumprido). Sempre `recorde ≥ sequência ≥ 0`. |
| RN-21 | **Sem meta** não tem sequência nem recorde; mostra quantos dias do mês têm registro. |
| RN-22 | **Resumo da Hoje** "X de Y feitas": Y = atividades de "Para hoje" exceto Sem meta; X = as cumpridas hoje (semanal: cumprida no dia de hoje). Y = X > 0 → "Tudo feito hoje ✓". |

### 8.6 Acesso e administração

| Id | Regra |
|---|---|
| RN-23 | Pode entrar quem (a) está em `ADMIN_EMAILS`, ou (b) está em `emails_autorizados`, ou (c) está em `ALLOWED_EMAILS` (legado). Comparação sem diferenciar maiúsculas, com espaços removidos. |
| RN-24 | **Lista vazia não libera todo mundo.** Em produção, sem `ADMIN_EMAILS` nem `ALLOWED_EMAILS` o app **recusa subir** (exceto com `ALLOW_NO_AUTH=true`), para nunca abrir para qualquer conta Google. Em dev sem Google, o usuário local é admin. |
| RN-25 | O acesso é conferido **a cada requisição autenticada** (a sessão é um cookie sem estado). Para não pagar uma consulta ao Turso por requisição, a lista fica num cache em memória de **60 s**, invalidado na hora quando o próprio processo altera a lista. Resultado: remover um e-mail vale em ≤ 1 min. |
| RN-26 | Admin é **só** quem está em `ADMIN_EMAILS` (sem papel admin no banco). Admin não pode ser removido pela tela, nem perder o acesso por ela. |
| RN-27 | Remover um e-mail não apaga o usuário nem seus dados. Até 500 e-mails na lista (proteção contra abuso). |

### 8.7 Assistentes de IA e chaves de conexão (MCP)

| Id | Regra |
|---|---|
| RN-28 | Até **5 chaves ativas** por usuário (inserção atômica em 1 comando SQL). A chave tem prefixo identificável (`checkin_`) + ≥ 128 bits de entropia; apenas o hash SHA-256 e os 4 últimos caracteres (`sufixo`) são guardados. Nunca aparece em URL nem em log. |
| RN-29 | Cada chave tem permissão `LEITURA` ("Só consultar") ou `ESCRITA` ("Consultar e registrar", inclui leitura) e validade escolhida na criação (`90 dias`, `1 ano` padrão, ou `Sem vencimento` = `expira_em NULL`). |
| RN-30 | Uma chave acessa **somente** os dados do próprio `usuario_id` e nunca dá acesso a `/admin`. A cada requisição em `/mcp`, o servidor verifica a chave (cache de 60 s) **e** se o e-mail ainda pode entrar (`auth.Acesso`, RN-23/RN-25). Remover o e-mail em `/admin` apaga as chaves da pessoa no banco (trigger) e corta o acesso em ≤ 1 min. |
| RN-31 | `/mcp` **ignora** o cookie de sessão `checkin_sessao` e **não** é aberto por `ALLOW_NO_AUTH`: exige sempre uma chave válida (em dev/preview, o usuário local cria uma chave pela Conta). |
| RN-32 | Toda leitura e escrita via MCP usa `hoje` calculado pelo servidor em `America/Sao_Paulo` (RN-01) e as mesmas regras de negócio da web (RN-02 a RN-22). Valores numéricos chegam em unidade humana (nunca centésimos) e são convertidos sem `float64` pelos parsers do domínio. |
| RN-33 | O MCP no MVP não altera nem exclui atividades nem dados de conta; `excluir_atividade` e `/admin` nunca são expostos no MCP. `registrar_checkin` devolve sempre `total_anterior` e `total_novo` para mitigar duplicidade; `corrigir_dia` (marcado como destrutivo e idempotente) substitui o total do dia. |
| RN-34 | `ultimo_uso_em` é gravado no máximo 1× por hora (guarda em memória + `WHERE` condicional, aguardado antes da resposta). Requisições em `/mcp` têm teto de corpo (64 KiB) e limite por chave (rate limit em memória, 429). |
| RN-35 | A tela `/conta/assistentes` informa claramente que os dados lidos por um assistente passam pela empresa do assistente (transparência com RNF-06). As saídas e `instructions` do servidor usam vocabulário neutro (P2). |

## 9. Exemplos para testes de domínio

Hoje = **qua 16/12/2026** (semana seg 14/12 – dom 20/12), salvo indicação.
Todos viram casos de tabela em `internal/domain`.

**E1 — Diária, quantidade (alvo 2.000 ml)**

| Dia | 10/12 | 11/12 | 12/12 | 13/12 | 14/12 | 15/12 | 16/12 (hoje) |
|---|---|---|---|---|---|---|---|
| v | 2.000 | 1.800 | 2.100 | 2.000 | 2.500 | 2.000 | 750 |
| estado | ✓ | parcial ✗ | ✓ | ✓ | ✓ | ✓ | pendente |

→ sequência **4** (12–15), recorde **4**, "750 de 2.000 ml". Se 16/12 chega a 2.000 → sequência **5**, recorde **5**.

**E2 — Virada do dia (UTC × São Paulo)**: o E1 às 00h30 de 17/12 em SP (03h30 UTC). 16/12 fechou com 750 → ✗. Sequência **0**, recorde **4**. Um registro às 23h59 de 16/12 em SP (02h59 de 17/12 em UTC) entra em **16/12**.

**E3 — X por semana (3x, sim/não)**

| Semana | 23–29/11 | 30/11–06/12 | 07–13/12 | 14–20/12 (atual) |
|---|---|---|---|---|
| dias feitos | 2 | 3 | 4 | 2 (14 e 16) |
| estado | ✗ | ✓ | ✓ | pendente |

→ sequência **2 semanas**, recorde **2**, "2 de 3 nesta semana", em "Para hoje". Feito também em 18/12 → semana ✓ → sequência **3**; o card fica em "Para hoje" até o fim de 18/12 (cumprida hoje, RN-16) e vai para "Fora de hoje" em 19/12.

**E4 — Semana na virada do ano**: X = 2; registros em 29/12/2026 e 02/01/2027 → mesma semana (28/12–03/01) → cumprida.

**E5 — Dias fixos (seg/qua/sex, sim/não)**

| Dia | seg 07 | qua 09 | sex 11 | sáb 12 | seg 14 | ter 15 | qua 16 (hoje) |
|---|---|---|---|---|---|---|---|
| v | ✓ | ✓ | — | ✓ | ✓ | ✓ | — |
| estado | ✓ | ✓ | ✗ | extra | ✓ | extra | pendente |

→ sequência **1** (14/12), recorde **2** (07–09). Sábado **não** compensa a sexta (quem quer flexibilidade usa X por semana). Marcar hoje → sequência **2**.

**E6 — Meta alterada (diária, contagem)**: alvo 6 desde 01/12; em 14/12 muda para 8 (`meta_desde` = 14/12; `metas_anteriores`: desde 01/12, até 14/12, alvo 6).
- 13/12 com 7 → ✓ (alvo 6). 14/12 com 7 → ✗ (alvo 8). 15/12 com 8 → ✓. Hoje com 2 → pendente. Sequência **1**.
- Corrigir 12/12 para 6 depois da mudança → ✓ (continua avaliado com 6).
- Mudar de novo em 14/12 (8 → 7): nenhuma versão nova; 14/12 com 7 passa a ✓.

**E7 — Correção retroativa**: no E1, definir 11/12 = 2.000 → 10–15 todos ✓ → sequência **6**, recorde **6**.

**E8 — X alterado no meio da semana**: X = 4 até 15/12; em qua 16/12 muda para 3. A semana atual tem 3 dias feitos → avaliada com 3 (vigente em min(dom 20/12, hoje)) → ✓. A semana 07–13/12 (3 dias feitos) continua avaliada com 4 → ✗.

**E9 — Troca de modo**: "Academia" diária com sequência de 10 dias até 15/12. Em 16/12 muda para 3x/semana → `sequencia_desde` = 16/12; a avaliação começa na semana 14–20/12 e conta 14, 15 e 16 → semana ✓ → sequência **1 semana**, recorde **1**. O calendário de 01–13/12 continua com a regra diária da época.

**E10 — Sem meta**: registros em 01, 13, 14 e 15/12; nada hoje → **sem sequência nem recorde**; "4 dias neste mês", "Nada hoje". Fica fora do resumo da Hoje (RN-22).

**E11 — Formatação**: 520 → "5,2"; 500 → "5"; 125000 → "1.250"; 520 + 335 = 855 → "8,55 km"; 99999999 → "999.999,99".

**E12 — Início por registro retroativo**: atividade criada em 16/12 (`sequencia_desde` nulo), diária sim/não; registros retroativos em 13, 14 e 15/12 → início = 13/12 → sequência **3**.

**E13 — Valores rápidos**

| Tipo | Entrada no formulário | Resultado |
|---|---|---|
| Quantidade (ml) | 250 · 500 · 1000 | grava `25000,50000,100000`; card `[+250 ml] [⋯]` |
| Quantidade (h) | 0,5 · 1 | grava `50,100`; card `[+0,5 h] [⋯]` |
| Contagem (questões) | 5 · 10 | grava `500,1000`; card `[−] [+5] [⋯]` |
| Contagem | (vazio) | grava `''`; card `[−] [+1]` |
| Quantidade | (vazio) | grava `''`; card com campo + Adicionar |
| Contagem | 2,5 | 422 "Use um número inteiro." |
| Quantidade | 1.000 | 422 "Use no máximo 2 casas decimais." |
| qualquer | 5 · 5 | 422 "Valores repetidos." |
| qualquer | 4 valores | 422 (no máximo 3) |
| Sim/não | 5 | ignorado; grava `''` |

## 10. Requisitos não funcionais

| Id | Requisito | Status |
|---|---|---|
| RNF-01 | Simplicidade: roda local com um comando, binário único | ✅ |
| RNF-02 | Deploy barato: Vercel (Container) + Turso/libSQL; SQLite em arquivo em dev e Docker/VPS | ✅ |
| RNF-03 | Interface, mensagens e código em português | ✅ |
| RNF-04 | Check-in completo < 1 s em 4G; servidor < 200 ms por página; Hoje e `ver_dia` com **≤ 3 consultas** SQL e zero N+1 (atividades, registros, metas anteriores); tool MCP < 1 s em instância quente | ✅ |
| RNF-05 | Segurança: login obrigatório em produção, CSRF, cookies seguros, CSP `'self'` sem inline, `allowEval: false` no htmx; chaves MCP guardadas apenas como hash SHA-256 e nunca em URL ou log | ✅ |
| RNF-06 | Privacidade: guardar só e-mail, nome, os dados de atividades e o hash das chaves de conexão; avisar quando um assistente externo é conectado; a pessoa baixa tudo o que o app guarda dela (RF-17), e o conteúdo nunca vai para o log | ✅ |
| RNF-07 | Backup simples (Turso ou `.dump`), restauração testada antes da 1.0 | ✅ |
| RNF-08 | Acessível: WCAG AA (texto ≥ 4,5:1, não-texto ≥ 3:1), rótulos, teclado e leitor de tela; estado nunca só por cor | ✅ |
| RNF-09 | Tudo funciona sem JavaScript; o JS só melhora | ✅ |
| RNF-10 | Tema claro e escuro automático, ambos AA | ✅ |

## 11. Impacto no que já foi construído

A **v0.1.0 foi lançada em 16/12/2026**. Daqui em diante **só migrações novas**;
a migração inicial não se reescreve. Como os dados da 0.1.0 são só de teste
(✅), a migração da 0.2.0 apaga e recria `atividades` sem converter nada.

| Na 0.1.0 | Requisito | Ação |
|---|---|---|
| `frequencia` `DIARIA`/`SEMANAL` + `meta` em vezes | RF-03, RF-04 | Recriar `atividades` com tipo, unidade, valores rápidos, modo de meta, alvo, X, dias, `meta_desde`, `sequencia_desde`, `nome_chave`, `arquivada_em` |
| Edição inline na lista | RF-02 | Formulário em página própria; `GET /atividades/{id}` vira a página de detalhe |
| `COLLATE NOCASE` no nome | RN-09 | `nome_chave` (sem maiúsculas e sem acentos) |
| Excluir apaga direto | RF-06 | Arquivar + excluir com confirmação |
| Lista de atividades como tela inicial | RF-07 | Hoje vira `/`; a lista fica na aba Atividades |
| Âmbar `#d97706` com texto branco (3,2:1) e campos de 14 px | RNF-08 | Tokens "Caderno Vivo" e campos de 16 px já na 0.2.0 |
| Login Google, isolamento por usuário, stack, CI, deploy | RF-01, RNF | Mantém |

## 12. Roadmap

| Versão | Entrega | Issues |
|---|---|---|
| 0.1.0 | ✅ Esqueleto (lançada em 16/12/2026) | — |
| 0.2.0 | Base visual acessível + atividades configuráveis + meta versionada | [CI-01–CI-09](BACKLOG.md#020--base-visual-e-atividades-configuráveis) |
| 0.3.0 | **Usável no celular**: navegação, Conta, PWA instalável, Hoje, check-in, excluir, **administração de e-mails autorizados** | [CI-10–CI-18, CI-31, CI-32](BACKLOG.md#030--usável-no-celular) |
| 0.4.0 | Sequência e recorde (com a meta da época) | [CI-19–CI-21](BACKLOG.md#040--sequência-e-recorde) |
| 0.5.0 | Histórico, calendário e correção retroativa | [CI-22–CI-24](BACKLOG.md#050--histórico-e-correção) |
| 0.6.0 | **Assistentes de IA (MCP)**: camada de aplicação compartilhada, chaves em `/conta/assistentes` e servidor `/mcp` | [CI-33–CI-37](BACKLOG.md#060--assistentes-mcp) |
| 0.7.0 | Polimento: offline mínimo, fonte, acessibilidade e desempenho (web + MCP) | [CI-25–CI-28](BACKLOG.md#070--polimento) |
| 1.0.0 | MVP (web + MCP) completo e com o uso real aceito pelo dono (próxima versão) | [CI-29](BACKLOG.md#100--lançamento) |
| 1.1.0 | Cor por atividade | [CI-30](BACKLOG.md#110--depois-do-mvp) |
| 1.2.0 | Baixar meus dados em JSON (RF-17) | [#86](BACKLOG.md#120--seus-dados) |
| 1.3.0 | Resumo da semana (RF-18), total do mês, últimas semanas e seletor de mês e ano (RF-11); voltar sem reabrir o formulário (RF-06) | [#139, #142, #144, #147](BACKLOG.md#130--entender-a-evolução) |
| Depois | CSV dos check-ins, CRUD/melhorias MCP, ordem manual ([#145](https://github.com/rkenjiak/checkin/issues/145)) | [BACKLOG.md](BACKLOG.md#roadmap) |
