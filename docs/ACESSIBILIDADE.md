# Acessibilidade — auditoria do MVP

Registro da auditoria da CI-27 ([issue #34](https://github.com/rkenjiak/checkin/issues/34)),
feita em dezembro de 2026 sobre a `develop` da 0.7.0 (com CI-25, CI-26 e CI-35).
As regras de acessibilidade que valem para o app estão em
[UX › 7. Acessibilidade](UX.md#7-acessibilidade) e no RNF-08
([REQUISITOS › 10](REQUISITOS.md#10-requisitos-não-funcionais)). Este documento
diz **como** a auditoria foi feita, **o que** ela achou e o roteiro manual que
falta (leitor de tela e texto grande num aparelho de verdade).

## 1. Como foi feita

Tudo automatizado com Playwright (Chromium headless), com o app rodando local
(modo sem login, banco SQLite de teste com 5 atividades e 40 dias de histórico;
um segundo servidor com o login ligado só para a `/entrar`). Os scripts ficaram
fora do repositório: são descartáveis e dependem de um servidor montado à mão.

| Verificação | Como | Abrangência |
|---|---|---|
| Regras WCAG | [axe-core](https://github.com/dequelabs/axe-core) 4.10, tags `wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa`, `wcag22aa` e `best-practice` | 32 estados × claro/escuro × 390 e 1280 px (128 execuções) |
| Contraste do calendário | Cálculo próprio (o axe marca os dias como "incompleto": número curto e fundo em gradiente no parcial) | Todos os estados de dia, nos dois temas |
| Foco visível e não escondido | Tab e Shift+Tab até o fim de cada página: indicador (outline/box-shadow), elemento dentro da tela e não coberto | 20 telas × 2 temas × 2 larguras |
| Fluxos só com teclado | Criar atividade, check-in Sim/Não e contagem, Desfazer, folha [⋯], corrigir dia (‹ dia anterior e editor do calendário), criar e desconectar chaves MCP | Celular (390 px) |
| Árvore de acessibilidade | `ariaSnapshot` do Playwright e `Accessibility.getFullAXTree` (CDP) | Hoje, calendário, chaves MCP |
| Zoom e texto grande | Overflow horizontal da página, elemento saindo da tela, texto vazando da caixa e textos sobrepostos, com capturas | 21 telas em 320 px; zoom 200 % (640 px CSS); fonte raiz 200 % em 390 px; fonte raiz 150 % em 320 px |

Telas e estados do axe: Hoje (vazia, com atividades, dia passado, com aviso de
check-in, com a folha [⋯] aberta), Atividades (lista, arquivadas), formulário
de criar (vazio e com erro), editar, confirmação de excluir, página da atividade
(Quantidade, Dias fixos, Semanal, Sem meta, arquivada, mês anterior, com a
folha do dia aberta), editor de dia como página (Quantidade, Sim/Não,
Contagem), Conta, Novidades, `/conta/assistentes` (vazia, com lista, no limite
de 5, com a chave exibida, confirmação de desconectar), `/admin`, `/entrar`
(normal e com erro), `/offline` e 404.

## 2. Resultado

**axe: 0 violações antes e depois**, em todas as telas, nos dois temas e nas
duas larguras. Os únicos "incompletos" foram o contraste dos dias do calendário
(conferido à mão, abaixo) e um `<textarea>` parcialmente coberto pela barra
inferior no momento da captura (não é problema de contraste).

Contraste dos dias do calendário (texto/ícone sobre o fundo do dia; no parcial,
as duas metades do gradiente):

| Estado | Claro | Escuro |
|---|---|---|
| feito | 5,39 | 7,33 |
| parcial | 6,85 / 6,02 | 10,05 / 8,31 |
| não cumprido | 5,35 | 6,20 |
| extra | 7,57 | 9,32 |
| sem registro, futuro, não programado | 5,75 | 5,75 |

Os problemas reais estavam fora do alcance do axe e foram corrigidos:

| # | Tela | Problema | Critério | Correção |
|---|---|---|---|---|
| 1 | Página da atividade | Calendário só com Tab (31 paradas por mês) | UX §7 | Roving tabindex no `app.js`: uma parada; setas, Home/End, PageUp/PageDown; passar do mês troca o mês e leva o foco ao dia |
| 2 | Página da atividade | Cabeçalhos do calendário com nome "S", "T", "Q" (S = segunda, sexta ou sábado) | 1.3.1 | Letra com `aria-hidden` e o nome do dia em `sr-only` |
| 3 | Todas com barra inferior (celular) | Elemento focado por Tab no fim da página ficava atrás da barra inferior fixa (ex.: "Nova atividade" na Hoje, opções de validade da chave) | 2.4.11 | `scroll-padding-bottom` no `<html>` com barra; `scroll-padding-top` de 8rem com a faixa "Editando…" presa no topo (ela tem 3,4rem numa linha e até ~7,3rem em 3 linhas com texto grande em 320 px; em rem, cresce com a fonte) |
| 4 | Página da atividade | Com texto grande, o nome da atividade quebrava letra a letra ao lado de [Editar] e os números (Sequência, Recorde, Cumpridos) vazavam da tela (página com 471 px em 390) | 1.4.4, 1.4.10 | Texto com largura mínima (`basis-48`) antes de dividir a linha com o botão; números em `auto-fit` com mínimo de 5,5rem; grade da página com `grid-cols-1` no celular |
| 5 | Chaves MCP, Admin, Arquivadas | Mesmo padrão: texto ao lado de botão virava uma coluna de letras com texto grande | 1.4.4 | `basis-48` no texto (`basis-40` na lista de chaves MCP, para o botão ficar ao lado em 390 px no tamanho normal; o botão desce de linha com texto grande) |
| 6 | Criar/editar atividade, Hoje vazia, chaves MCP | Modelos, "Como você registra?" e validade da chave com o texto saindo da caixa com texto grande | 1.4.4 | Colunas com largura mínima em rem (`auto-fit`), mantendo o máximo de colunas de antes |
| 7 | Conta, títulos | Palavra maior que a linha ("Administração", "dezembro") vazava com texto 200 % | 1.4.4 | `overflow-wrap: break-word` no `<body>` (só age quando a palavra não cabe) |
| 8 | Página da atividade | Título do mês passava 27 px da largura em 320 px com texto a 200 % (`scrollWidth` 347; em setembro, 443) | 1.4.10 | Título quebra a linha (`min-w-0`); sem largura para `‹ título ›`, o título vai para uma linha própria (container query). Depois: `scrollWidth` 320 em todos os meses (#142) |

Depois das correções: nenhuma página com rolagem horizontal, nenhum texto
vazando ou sobreposto nos quatro cenários de zoom/texto grande, e o foco por Tab
e Shift+Tab sempre visível e fora das áreas fixas. As regressões ficam presas
por testes (`static/css_test.go` › `TestCSS_TextoGrandeEFocoVisivel`,
`internal/web/handlers/historico_test.go` ›
`TestPaginaAtividade_CalendarioContratoTeclado` e o cabeçalho do calendário em
`internal/web/views/atividades_test.go`).

Fluxos só com teclado, todos completos: o foco fica no botão depois do
check-in (troca htmx), o aviso é anunciado na região `role="status"` ("Academia
· feito hoje · Meta de hoje fechada"), [Desfazer] devolve o foco ao controle do
card, Esc e [Salvar] na folha devolvem o foco ao gatilho (também ao dia do
calendário, trocado por OOB), desconectar uma chave leva o foco ao título
"Conexões ativas (n de 5)" e criar uma leva ao título "Conexão criada".

Seletor de mês do calendário (#142): o título é um `<summary>` ("dezembro 2026,
escolher mês e ano", recolhido/expandido) com o `<h2>` `aria-live` dentro, que
anuncia o mês novo. Os meses do painel têm rótulo completo ("março 2026, mês
exibido", "dezembro 2026, mês atual"; futuros: "…, indisponível", sem link).
Escolher um mês, o "Ir para dezembro" (que some ao chegar) ou a seta que some no
limite levam o foco ao título; o `‹ ano ›` mantém o foco na seta e anuncia o
ano novo numa região viva que fica fora do painel trocado, ou leva o foco ao ano
se a seta some (2000 ou o ano de hoje; aí só o foco o lê, sem anúncio duplo). Esc fecha o painel e devolve o foco ao título.
Setas e PageUp/PageDown nos dias continuam como antes.

### Mantidos de propósito (moderados)

- **[Desfazer] no fim da ordem de Tab.** O aviso fica numa região única no fim
  da página (precisa estar fora do conteúdo trocado pelo htmx); na Hoje com 4
  atividades são ~13 Tabs. O tempo do aviso pausa com o foco dentro dele, e
  desfazer não é a única forma de corrigir (o próprio controle desmarca/tira,
  e o editor de dia acerta o total), então não fere o 2.2.1.
- **Tab dentro da folha passa pela interface do navegador** entre o último e o
  primeiro controle: é o comportamento nativo do `<dialog>` modal no Chrome; o
  foco não sai para a página de trás.
- **Primeiro foco da folha [⋯] no primeiro valor rápido**, não no campo: decisão
  da UX §3.3 (um toque registra); o campo vem logo depois no Tab.
- **Card mais alto que a tela pode ficar parcialmente sob a faixa "Editando…"**
  ao voltar com Shift+Tab: só com texto 200 % em 320 px, quando o card (872 px)
  não cabe entre a faixa e a barra inferior. O resto do card e o anel de foco
  continuam visíveis, o que o 2.4.11 (mínimo) aceita.
- **Seta do calendário para um dia futuro não anda** (dias futuros não têm link,
  RF-11); PageDown para um dia futuro do mês atual cai em hoje.

## 3. Roteiro manual (dono do produto)

O que não dá para testar em headless. Fazer no celular com o app instalado,
nos temas claro e escuro, e anotar no PR o aparelho e a versão do sistema.

### TalkBack (Android) e VoiceOver (iPhone)

1. **Hoje**: deslizar pelo conteúdo. Cada card lê nome e progresso no link
   ("Beber água, 500 de 2.000 ml, Comece hoje"); o check lê "Academia feita
   hoje, botão de alternar, não pressionado".
2. **Check-in Sim/Não**: tocar duas vezes no check. Ouvir "pressionado" e o
   aviso ("Academia · feito hoje · …"), sem perder a posição no card.
3. **Contagem/Quantidade**: "+5" lê "Adicionar 5 a Ler"; depois do toque, o
   aviso "Ler +5" é anunciado uma vez.
4. **Desfazer**: chegar ao [Desfazer] do aviso (deslizar até o fim) antes de
   ele sumir; ao ativar, o foco volta ao card e o novo estado é lido.
5. **Folha [⋯]**: abrir "Mais valores para Ler"; o leitor entra na folha (não
   lê a página de trás); o gesto de voltar/escapar fecha e volta ao [⋯].
6. **Corrigir dia**: ‹ Dia anterior; a faixa "Editando qui, 17 dez" é lida;
   registrar e voltar para hoje.
7. **Calendário**: na página da atividade, cada dia lê "18 de dezembro,
   sexta-feira: parcial, 500 de 2.000 ml" (hoje começa com "Hoje"); ‹ mês
   anuncia o novo mês; tocar num dia abre o editor e salvar volta ao dia.
8. **Últimas semanas**: na página da atividade, a linha lê "Últimas 8 semanas,
   Meta cumprida em 38 de 56 dias". Na página, cada barra lê o período com o
   mês por extenso e o valor ("14 a 20 de dezembro: 7 dias com registro"; "1
   dia" no singular; na virada de ano, com o ano); o número visível e a barra
   ficam ocultos para o leitor. Os blocos leem "24 dias, 44.400 ml, média
   1.850 ml". "‹ Beber água" volta ao mês que estava aberto.
9. **Criar atividade**: o formulário lê rótulos e grupos ("Como você
   registra?", "Meta"); enviar sem nome leva o foco ao campo com
   erro e o leitor lê a mensagem junto com o rótulo.
10. **Chaves MCP**: criar uma chave; "Conexão criada" é lida e [Copiar] anuncia
   "Chave copiada."; desconectar pela folha de confirmação.
11. **Sem internet** (modo avião): a faixa "Você está sem internet…" é anunciada.

### Texto grande do sistema e zoom

1. Android: Configurações › Tela › Tamanho da fonte no máximo (e "Tamanho da
   exibição" no máximo); iPhone: Acessibilidade › Tela e Tamanho do Texto ›
   Texto Maior no máximo (o PWA segue o tamanho do Safari: conferir também
   aA › 200 % no Safari).
2. Percorrer Hoje, Atividades, criar atividade, página da atividade (com o
   calendário), Últimas semanas (8 barras com o número, sem rolagem para o
   lado), editor de dia, Conta e Assistentes de IA: nada cortado ou
   sobreposto, nenhuma rolagem para o lado (o calendário pode ficar justo).
3. No PC, zoom do navegador em 200 % e em 400 % (equivale a 320 px): mesma
   checagem.

