# UX e interação do CheckIn

> Como o app se usa no celular e no PC. Regras e critérios de aceite estão em
> [REQUISITOS.md](REQUISITOS.md); cores, tipos e ícones em
> [IDENTIDADE_VISUAL.md](IDENTIDADE_VISUAL.md); restrições técnicas
> (CSP `'self'`, htmx, sem JS obrigatório) em [ARQUITETURA.md](ARQUITETURA.md).
> Protótipo navegável: [design/prototipo.html](design/prototipo.html).

## 1. Princípios de interação

1. **Hoje primeiro.** O app abre na Hoje; check-in a 1 toque em todos os tipos.
2. **O servidor manda o estado final.** Cada ação devolve o fragmento HTML
   atualizado; nada otimista no MVP. O JS (`static/js/app.js`) só melhora:
   folhas, avisos, foco, recarregar quando o dia vira.
3. **Tudo funciona sem JS.** Todo controle é um `<a>` ou um `<form method="post">`;
   o htmx só troca o pedaço da página.
4. **Nada muda de lugar sob o dedo.** O card marcado fica onde está; nada é
   inserido acima dos cards, e um registro não muda a altura do card (§3.1).
5. **Sem culpa.** Não cumprido é cinza com traço; vermelho só para erro e exclusão.

## 2. Navegação

### 2.1 Mapa

```
/entrar                          login (sem sessão)
/                 ← start_url    Hoje            ?data=AAAA-MM-DD (últimos 7 dias)
/atividades                      Atividades (lista, alfabética)
  /nova?modelo=agua              criar (modelos pré-preenchem)
  /arquivadas                    arquivadas
  /resumo?semana=AAAA-MM-DD      Resumo da semana (qualquer dia da semana)
  /{id}?mes=AAAA-MM              detalhe + calendário
  /{id}/editar                   editar + zona de perigo (arquivar, excluir)
  /{id}/excluir                  confirmação
  /{id}/registrar                folha [⋯] (valores rápidos + campo livre)
  /{id}/dias/{data}              editor do dia
/conta                           Conta
  /assistentes                   Assistentes de IA (chaves MCP)
/novidades                       Novidades (CHANGELOG), a partir da Conta
/admin                           Administração: e-mails autorizados (só admin)
/offline                         página do service worker
```

### 2.2 Celular (< 768 px): barra inferior com 3 abas

```
┌──────────────────────────────────────┐
│   (✓)          (≡)          (◯)      │  56 px + env(safe-area-inset-bottom)
│   Hoje      Atividades     Conta     │  cada aba = 1/3 da largura
└──────────────────────────────────────┘
```

- **Hoje** é 90 % do uso e fica na zona do polegar. **Atividades** junta o que é
  configurar. **Conta** guarda versão, instalar e sair.
- Histórico **não é aba**: é por atividade (toque no card).
- Sem FAB "+": "+ Nova atividade" fica no fim da Hoje e no topo de Atividades.
- Abas são `<a href>` com `aria-current="page"`; ícone + rótulo sempre visíveis
  (Lucide `circle-check`, `list`, `circle-user`).
- A barra **some** em formulários e páginas de confirmação; o topo mostra
  "✕ Cancelar" ou "← Voltar".
- Nova e Editar não ficam no histórico: depois de cancelar, salvar, arquivar ou
  excluir, o voltar do aparelho não reabre o formulário. Cancelar volta para a
  tela de onde a pessoa veio (§5.8).

### 2.3 PC (≥ 768 px): coluna única, navegação no topo

```
┌────────────────────────────────────────────────────────────────────────┐
│ [✓] CheckIn     Hoje   Atividades   Conta            [+ Nova atividade]│
├────────────────────────────────────────────────────────────────────────┤
│                 ┌──────────────── max-w-3xl ───────────────┐           │
│                 │  conteúdo da página (mesmos componentes)  │           │
│                 └──────────────────────────────────────────┘           │
└────────────────────────────────────────────────────────────────────────┘
```

- Mesmo modelo mental do celular; sem barra lateral e **sem mestre-detalhe**
  (o card leva à página da atividade).
- Densidade maior: controles do card na mesma linha do texto (`lg:flex-row`),
  check-in de 48 px. Alvos continuam ≥ 44 px.

## 3. Telas

Convenções dos wireframes: `○` check vazio · `●` feito · `▰▱` barra de progresso ·
`♨` ícone de sequência (Lucide `flame`, nunca emoji) · `[ ]` botão · `( )` chip ·
`⋯` mais valores. Celular com ~38 colunas ≈ 360 px. Data: **qua, 16/12/2026**.

### 3.1 Hoje (`/`)

**Objetivo:** fechar o dia em segundos e ver o que falta.

- Cabeçalho: título "Hoje", "Ontem" ou "Há 3 dias" (também no `<title>`), data por
  extenso no subtítulo e `‹ ›` (últimos 7 dias; `›` desabilitado em hoje).
- `‹ ›` ficam **sempre no mesmo lugar** ao trocar de dia, para tocar várias vezes
  seguidas. Têm 44 × 44 px fixos, que não crescem com a fonte. Com fonte padrão, o
  título ocupa uma linha, assim como a data.
  - Celular: nas pontas da linha, com o título centralizado entre elas. O **traço** de
    cada seta alinha com a borda dos cards; o alvo avança 10 px na margem.
  - PC: `‹ ›` juntas (8 px entre os alvos), seguidas do título e da data alinhados à
    esquerda. O traço da `‹` alinha com a borda dos cards. No HTML, a ordem continua
    `‹`, título, `›`.
- **Para hoje** em ordem alfabética; **Fora de hoje** num `<details>` recolhido.
  Em dia passado (`?data=`), os títulos são **Para este dia** e **Fora deste dia**.
- Resumo "2 de 5 feitas" na linha do título "Para hoje", à direita e fora do `<h2>`:
  conta só essa seção (RN-22). `aria-live`, atualizado por OOB sem mover os cards. Se
  não couber (fonte grande), desce inteiro. No dia livre, o alvo fica vazio (`sr-only`).
- Selo da sequência: sempre a sequência atual. As dicas ("Comece hoje", "faça hoje
  para manter", "faltam 2 até domingo") só aparecem em hoje; em dia passado fica só o
  selo, inclusive no card devolvido pelo check-in e pelo Desfazer.
- **Ordem no card**: nome → progresso → detalhe → barra e selo → dica. Sem barra
  (Sim/não diário e de Dias fixos), o selo fica ao lado do progresso. A dica tem
  linha própria. O leitor de tela segue a mesma ordem.
- **Altura fixa**: marcar, somar, subtrair e desfazer não mudam a altura do card nem
  a largura da barra. O lugar do selo, da dica (só em hoje), do detalhe, da barra e do
  `[−]` já existe antes do toque; vazio, nada é anunciado. Vale com a fonte padrão.
- **Sim/não no X por semana**: sem registro no dia, a linha do "Feito hoje" mostra
  "Sem registro hoje" ("Sem registro em 16/12" em dia passado), só visual
  (`aria-hidden`): o botão já anuncia o estado.
- **Card estreito** (360 px): ao lado do selo, "Hoje: pendente" aparece como "Pendente" e
  "Feito em 16/12" como "Feito"; o leitor de tela continua com o texto inteiro. A barra
  vai até 128 px no celular e 192 px no PC; se sobrar menos de 44 px para ela, o selo
  fica sempre na linha de baixo.
- **Fonte grande**: no Sim/não, quando não cabe ao lado do texto, o botão desce para uma
  linha própria, à direita. Depende só da largura e da fonte, nunca do estado.
- Período no card: "2 de 3 nesta semana" e "9 dias neste mês" na semana e no mês
  atuais; em dia de semana anterior, "2 de 3 na semana"; de mês anterior, "9 dias no
  mês". Semana (segunda a domingo) e mês são independentes.
- Corpo do card = link para o detalhe; ação à direita (zona do polegar).
- A cor da atividade (1.1.0) pinta a barra, o chip e o selo de sequência e põe uma
  faixa à esquerda do card; em Terracota (o padrão), sem faixa
  ([IDENTIDADE_VISUAL.md](IDENTIDADE_VISUAL.md#10-cores-por-atividade-v11)).

| Tipo | Ação no card | Progresso |
|---|---|---|
| Sim/não | círculo 56 px `aria-pressed` | "Feito hoje" / "2 de 3 nesta semana" / "Hoje: pendente" |
| Contagem | `[−]` (só com total > 0; o lugar fica reservado) + `[+1]` ou `[+1º valor rápido]` + `[⋯]` se houver valores rápidos | "3 de 8 copos" + barra |
| Quantidade | `[+1º valor rápido]` + `[⋯]`; sem valores rápidos: campo + `[Adicionar]` | "1.250 de 2.000 ml" + barra |
| Sem meta | igual ao tipo, sem barra | "Hoje: 3 copos" · "9 dias neste mês" |

**Celular**

```
┌──────────────────────────────────────┐
│ ‹               Hoje               › │
│        Quarta, 16 de dezembro        │
├──────────────────────────────────────┤
│ PARA HOJE              2 de 5 feitas │
│ ┌──────────────────────────────────┐ │
│ │ Academia                   ╭───╮ │ │
│ │ 2 de 3 nesta semana        │ ○ │ │ │
│ │ Sem registro hoje          ╰───╯ │ │
│ │ ▰▰▰▰▱▱  ♨ 3 semanas              │ │
│ │ falta 1 até domingo              │ │
│ └──────────────────────────────────┘ │
│ ┌──────────────────────────────────┐ │
│ │ Beber água                       │ │
│ │ 1.250 de 2.000 ml                │ │
│ │ ▰▰▰▱▱  ♨ 12 dias [+250 ml]  [⋯]  │ │
│ │ faça hoje para manter            │ │
│ └──────────────────────────────────┘ │
│ ┌──────────────────────────────────┐ │
│ │ Questões de concurso             │ │
│ │ 20 de 40 questões                │ │
│ │ ▰▰▰▱▱▱           [−]  [+5]  [⋯]  │ │
│ │ Comece hoje                      │ │
│ └──────────────────────────────────┘ │
│ ┌──────────────────────────────────┐ │
│ │ Meditar                    ╭───╮ │ │
│ │ Feito hoje  ♨ 21 dias      │ ● │ │ │
│ │                            ╰───╯ │ │
│ └──────────────────────────────────┘ │
│ ▸ Fora de hoje (2)                   │
│ + Nova atividade                     │
│ ┌──────────────────────────────────┐ │  ← aviso acima da barra
│ │ Beber água +250 ml   [Desfazer]  │ │
│ └──────────────────────────────────┘ │
├──────────────────────────────────────┤
│   (✓) Hoje   (≡) Atividades  (◯) Conta│
└──────────────────────────────────────┘
```

**PC**

```
┌────────────────────────────────────────────────────────────────────────┐
│ [✓] CheckIn     Hoje   Atividades   Conta            [+ Nova atividade]│
├────────────────────────────────────────────────────────────────────────┤
│        ‹  ›  Hoje                                                      │
│              Quarta, 16 de dezembro                                    │
│        PARA HOJE                                        2 de 5 feitas  │
│        ┌──────────────────────────────────────────────────────────┐    │
│        │ Academia                                                 │    │
│        │ 2 de 3 nesta semana                                      │    │
│        │ Sem registro hoje                                     ○  │    │
│        │ ▰▰▰▰▱▱  ♨ 3 semanas                                      │    │
│        │ falta 1 até domingo                                      │    │
│        └──────────────────────────────────────────────────────────┘    │
│        ┌──────────────────────────────────────────────────────────┐    │
│        │ Beber água                                               │    │
│        │ 1.250 de 2.000 ml                                        │    │
│        │ ▰▰▰▰▱▱  ♨ 12 dias                        [+250 ml]  [⋯]  │    │
│        │ faça hoje para manter                                    │    │
│        └──────────────────────────────────────────────────────────┘    │
│        ┌──────────────────────────────────────────────────────────┐    │
│        │ Questões                                                 │    │
│        │ 20 de 40 questões                                        │    │
│        │ ▰▰▰▱▱▱                                 [−]  [+5]  [⋯]    │    │
│        │ Comece hoje                                              │    │
│        └──────────────────────────────────────────────────────────┘    │
│        ▸ Fora de hoje (2)                                              │
│                                              ┌──────────────────────┐  │
│                                              │ Academia  [Desfazer] │  │
│                                              └──────────────────────┘  │
└────────────────────────────────────────────────────────────────────────┘
```

**Estados da Hoje**

| Estado | O que aparece |
|---|---|
| Nenhuma atividade | Primeiro uso (3.2) |
| Só arquivadas | "Nenhuma atividade ativa." + [Ver arquivadas] |
| Nada programado hoje | "Dia livre por aqui." + "Fora de hoje" **aberto** |
| Tudo feito | Resumo vira "Tudo feito hoje ✓" (nada é inserido acima dos cards) |
| `?data=` ≠ hoje | Faixa fixa âmbar "Editando seg, 15 dez · [Voltar para hoje]"; título vira "Ontem" ou "Há 3 dias", com a data no subtítulo; seções "Para este dia" e "Fora deste dia (N)"; selo da sequência sem dicas |
| Sem conexão | Faixa "Sem conexão. Check-ins voltam quando a internet voltar." |

### 3.2 Primeiro uso (Hoje vazia)

Sem tour nem carrossel: a Hoje vazia **é** o onboarding.

```
┌──────────────────────────────────────┐
│ Hoje · qua, 16 dez                   │
├──────────────────────────────────────┤
│ Olá, Ana!                            │
│ O que você quer acompanhar?          │
│ Comece com 2 ou 3. Dá para ajustar   │
│ a meta quando quiser.                │
│ ┌────────────────┐┌────────────────┐ │
│ │ Beber água     ││ Academia       │ │
│ │ 2.000 ml/dia   ││ 3x por semana  │ │
│ └────────────────┘└────────────────┘ │
│ ┌────────────────┐┌────────────────┐ │
│ │ Corrida        ││ Estudar        │ │
│ │ seg, qua, sex  ││ 60 min por dia │ │
│ └────────────────┘└────────────────┘ │
│ ┌────────────────┐┌────────────────┐ │
│ │ Ler            ││ Meditar        │ │
│ │ 10 páginas/dia ││ todo dia       │ │
│ └────────────────┘└────────────────┘ │
│ [ ✎ Criar do zero                  ] │
├──────────────────────────────────────┤
│   (✓) Hoje   (≡) Atividades  (◯) Conta│
└──────────────────────────────────────┘
```

PC: mesma lista em 3 colunas. Cada modelo é `<a href="/atividades/nova?modelo=…">`.
Depois de criar, o card novo aparece com a **dica inline** "Toque no círculo para
marcar. Tocou sem querer? Toque de novo." enquanto houver 0 check-ins.

### 3.3 Folha "registrar" (`/atividades/{id}/registrar`, botão `[⋯]`)

`<dialog>` carregado por htmx (folha inferior no celular, modal de 420 px no PC);
sem JS, a mesma URL abre como página.

```
├──────────────────────────────────────┤
│ Beber água · hoje               [✕]  │
│ 1.250 de 2.000 ml                    │
│ (+250 ml) (+500 ml) (+1.000 ml)      │  cada chip é um submit: 1 toque registra e fecha
│ (faltam 750 ml)                      │  só quando faltar menos que o maior valor rápido
│ ou outro valor                       │
│ ┌────────────────────────┬───────┐   │
│ │                        │  ml   │   │  inputmode="decimal", 16 px
│ └────────────────────────┴───────┘   │
│                      [ Adicionar ]   │
└──────────────────────────────────────┘
```

Os chips são `<button name="valor" value="…">` no mesmo `<form>` (o htmx 2 envia o
botão que submeteu). Rótulos vêm da atividade, nunca de um mapa por unidade.

### 3.4 Atividade: detalhe e calendário (`/atividades/{id}`)

- Topo: ← (volta), nome, [Editar].
- Bloco "Hoje": o mesmo controle do card + texto do período ("2 de 3 nesta
  semana · falta 1 até domingo").
- A cor da atividade vale no bloco Hoje e na chama e coroa dos números; o calendário
  mantém as cores dos estados.
- 3 números: **Sequência**, **Recorde** (Sem meta: **Dias no mês**), **Cumpridos no mês**.
- Calendário com `‹ mês ›` (htmx troca só o calendário e faz `hx-push-url`).
- **Seletor de mês** (#142): o título ("dezembro 2026 ⌄") é o `<summary>` de um
  `<details>`: abre, por cima do calendário (a altura da página não muda), um
  painel com `‹ ano ›` e os meses em 3 colunas ("jan" … "dez", alvos de 44 px).
  Meses futuros ficam sem link e apagados; o exibido tem fundo da marca, o atual
  borda forte. Escolher um mês é como o `‹ mês ›` (htmx, `hx-push-url`): o painel
  fecha e o foco fica no título. O `‹ ano ›` troca só o painel (htmx, sem
  entrada no histórico); sem JS, é a página com `?seletor=AAAA`. Esc fecha e
  leva o foco ao título (menos com a folha aberta por cima); tocar fora fecha.
  Tocar no mês já exibido só fecha (sem nova entrada no histórico). Fechar sem
  escolher volta o painel ao ano do mês exibido.
- **"Ir para dezembro"** (#142): fora do mês atual, um botão fantasma abaixo das
  setas (+56 px; as setas não se movem) volta ao mês atual; com o ano ("Ir para
  dezembro de 2026") quando o mês exibido é de outro ano. Some no mês atual.
- Sem largura para `‹ título ›` numa linha (texto a 200 % em 320 px), o título
  fica numa linha só dele e as setas abaixo, nas pontas.
- Contagem e Quantidade: abaixo da legenda, a **linha do mês exibido**: "38,5 km
  no mês · média de 4,3 km em 9 dias" (média = total ÷ dias com registro, a
  partir de 2 dias; a partir de 100, inteira, "média de 1.833 ml"; abaixo, uma
  casa; se uma casa der 0, duas; com 1 dia, só o total; sem registro no mês,
  nada). Faz parte do corpo do calendário: muda com o `‹ mês ›` e depois de um
  check-in ou de uma correção de dia (#144, #146).
- Legenda com os mesmos ícones das células; "Meta: 3x por semana desde 02/11";
  metas anteriores, se houver ("até 01/11: 2x por semana").
- Arquivada: faixa "Atividade arquivada · [Desarquivar]", sem controles.
- **Linha "Últimas semanas"** (#147): no celular abaixo da legenda (e da linha
  do mês); no PC na coluna da direita, acima de "Meta:". Linha clicável numa
  lista, como as do Resumo da semana: "Últimas 8 semanas" (o número real, de 4
  a 8) e, em texto secundário, "Meta cumprida em 38 de 56 dias" ou, sem
  regularidade, "24 dias nas últimas 4 semanas"; `›` centralizado. Com o modo
  trocado no período, a regularidade diz as semanas que cobre: "Meta cumprida em
  30 de 35 dias (últimas 5 semanas)" (X por semana já diz). Menos de 4
  semanas completas: nada. Sem registro nas últimas 4 semanas: só "Sem
  registros nas últimas 4 semanas.", sem link (arquivada: nada). O contêiner
  `#acesso-semanas` fica sempre na página (vazio não ocupa espaço) e é trocado
  por OOB ao corrigir um dia.

### 3.4.1 Últimas semanas (`/atividades/{id}/semanas`)

Igual no celular e no PC (coluna estreita, `max-w-xl`), somente leitura.

```
‹ Beber água

Últimas 8 semanas
Beber água
┌──────────────────────────────────────┐
│ Meta cumprida em 38 de 56 dias       │
│ Dias com registro por semana         │
│  7   5   4   6   5   6   6   7       │
│  █   ▅   ▄   ▆   ▅   ▆   ▆   █       │
│ 26 out                       20 dez  │
│ Últimas 4 semanas                    │
│ 24 dias · 44.400 ml · média 1.850 ml │
│ 4 semanas anteriores                 │
│ 22 dias · 35.200 ml · média 1.600 ml │
│ Variar alguns dias entre períodos é  │
│ normal.                              │
└──────────────────────────────────────┘
Meta: 1.500 ml por dia desde 01/10
```

- `h1` igual ao título da linha; subtítulo só com o nome (a meta atual pode não
  ser a daquelas semanas). `<title>`: "Últimas 8 semanas · Beber água · CheckIn".
- Começando (menos de 4 semanas): só "As últimas semanas aparecem aqui depois de
  4 semanas completas."; parada: só "Sem registros nas últimas 4 semanas."; o
  título fica "Últimas semanas".
- Com menos de 8 semanas, as barras ocupam a largura toda; sem "4 semanas
  anteriores" nem a frase final.
- **"‹ {nome}"**: `href` fixo para `/atividades/{id}` (sem JS, o mês atual). Com
  JS, se a tela anterior é a mesma atividade em qualquer mês, volta para ela
  (`telaAnterior`/`voltarPara`, §5.8), sem entrada nova no histórico; senão,
  segue o link. `/semanas` é uma tela (`TELAS`).
- Arquivada: faixa "Atividade arquivada · [Desarquivar]". **Desarquivar** volta
  para a própria `/semanas` (`voltar=semanas`), já sem a faixa; com JS, a
  entrada é trocada, sem duplicar.
- No fim, a meta atual e as anteriores, como na página da atividade.

**Celular**

```
┌──────────────────────────────────────┐
│ ←  Academia                 [Editar] │
├──────────────────────────────────────┤
│ 2 de 3 nesta semana          ╭───╮   │
│ falta 1 até domingo          │ ○ │   │
│                              ╰───╯   │
│ ┌──────────┬──────────┬────────────┐ │
│ │ ♨ 3      │ 8        │ 11         │ │
│ │ semanas  │ recorde  │ no mês     │ │
│ └──────────┴──────────┴────────────┘ │
│  ‹       dezembro 2026 ⌄        ›    │
│  S    T    Q    Q    S    S    D   ✓ │
│ [1✓]  2  [3✓]  4  [5✓]  6    7    ✓ │
│ [8✓]  9   10 [11✓][12✓] 13  14    ✓ │
│ [14✓][15✓](16)  17   18   19   20    │  (16) = hoje: anel da marca
│  21   22   23   24   25   26   27    │  futuro: só o número, sem link
│  28   29   30   31                   │
│ ✓ feito ◐ parcial − não cumprido     │
│ Meta: 3x por semana desde 02/11      │
├──────────────────────────────────────┤
│   (✓) Hoje   (≡) Atividades  (◯) Conta│
└──────────────────────────────────────┘
```

Células de 44–46 px (7 colunas em 328 px úteis) + coluna de "semana cumprida".

**PC**: na própria página, calendário grande à esquerda e bloco Hoje + números à
direita (`lg:grid-cols-[2fr_1fr]`). Células de 64 px mostram o total ("1.250").

```
┌────────────────────────────────────────────────────────────────────────┐
│ [✓] CheckIn     Hoje   Atividades   Conta            [+ Nova atividade]│
├────────────────────────────────────────────────────────────────────────┤
│  ← Beber água                                               [Editar]   │
│  ┌──────────────────────────────────────────┐ ┌────────────────────┐   │
│  │ ‹            dezembro 2026            ›  │ │ 1.250 de 2.000 ml  │   │
│  │  S     T     Q     Q     S     S     D   │ │ [+250 ml]  [⋯]     │   │
│  │ ┌───┐ ┌───┐ ┌───┐ ┌───┐ ┌───┐ ┌───┐ ┌───┐│ │ ♨ 12 dias          │   │
│  │ │1 ✓│ │2 ◐│ │3 ✓│ │4 ✓│ │5 −│ │6 ✓│ │7 ✓││ │ Recorde 30         │   │
│  │ │2 L│ │1,5│ │2,1│ │2 L│ │   │ │2 L│ │2 L││ │ 13 cumpridos no mês│   │
│  │ └───┘ └───┘ └───┘ └───┘ └───┘ └───┘ └───┘│ │ Meta: 2.000 ml/dia │   │
│  │  …                                       │ └────────────────────┘   │
│  │ ✓ feito  ◐ parcial  − não cumprido       │                          │
│  └──────────────────────────────────────────┘                          │
└────────────────────────────────────────────────────────────────────────┘
```

### 3.5 Editor de dia (`/atividades/{id}/dias/{data}`)

"Corrigir" = "dizer quanto foi no dia". Folha (celular), modal (PC), página (sem JS).

| Tipo | Controle | Toques |
|---|---|---|
| Sim/não | interruptor "Feito em qua, 10 dez" (salva ao tocar e fecha) | 1 |
| Contagem | `[−] n [+]` + [Salvar] | 2+ |
| Quantidade | campo "Total do dia" + valores rápidos (somam no campo) + [Zerar dia] + [Salvar] | 2+ |

```
├──────────────────────────────────────┤
│ Beber água · qua, 10 dez        [✕]  │
│ Meta: 2.000 ml                       │
│ Total do dia                         │
│ ┌────────────────────────┬───────┐   │
│ │ 1500                   │  ml   │   │
│ └────────────────────────┴───────┘   │
│ (+250 ml) (+500 ml) (+1.000 ml)      │
│ [Zerar dia]          [   Salvar   ]  │
│ (safe-area-bottom)                   │
└──────────────────────────────────────┘
```

Valor rápido com o campo vazio soma a partir de 0. Se o campo tem algo que o
[Salvar] recusaria (RN-06), nada é somado: o digitado fica, com a mesma mensagem
de erro e o foco no campo; editar limpa o erro.

Salvar atualiza a célula, os 3 números e a sequência na mesma resposta (OOB);
se a sequência voltou, aviso "Sequência recuperada: ♨ 12 dias".

### 3.6 Nova / editar atividade (`/atividades/nova`, `/atividades/{id}/editar`)

Campos, nesta ordem:

1. **Nome** (obrigatório). Placeholder "Ex.: Beber água".
2. **Como você registra?** 3 cartões-opção: **Sim ou não** ("Fui à academia"),
   **Contagem** ("+1, +5"), **Quantidade** ("5 km, 250 ml"). Na edição com
   registros, os outros dois ficam desabilitados com a nota.
3. *(Contagem/Quantidade)* **Unidade**: chips (km)(min)(h)(ml)(L)(páginas)(copos)(outra → campo).
4. *(Contagem/Quantidade)* **Valores rápidos** (opcional): até 3 campos. Ao
   escolher a unidade, o `app.js` sugere valores **se os campos estiverem vazios**
   (as sugestões vêm em `data-sugestoes` de cada chip de unidade). Ajuda: "O
   primeiro aparece no card para registrar com 1 toque."
5. **Meta**: controle segmentado **Todo dia · X por semana · Dias fixos · Sem meta**.
   - *(Contagem/Quantidade com meta)* "Por dia: [ 2000 ] ml".
   - *(X por semana)* stepper `[−] 3 [+] dias por semana`.
   - *(Dias fixos)* chips S T Q Q S S D (`<fieldset>`, rótulos por extenso).
   - Resumo: "Meta: 2.000 ml por dia" (renderizado pelo servidor).
6. **Cor**: 9 opções (radio) com a amostra e o nome; Terracota já vem marcada. A
   marcada tem ✓, borda e fundo. Setas trocam, como em qualquer grupo de radios.
7. **Mais opções** (`<details>`): descrição.
8. **Criar atividade** / **Salvar** (largura total no celular).
9. Só na edição, **Zona de perigo**: [Arquivar] (secundário) e "Excluir…" (link vermelho).

Campos condicionais **sem JS**, com `:has()`:

```css
form:has(#tipo-quantidade:checked, #tipo-contagem:checked) .so-medida { display: block }
form:has(#meta-xsemana:checked) .so-xsemana { display: block }
form:has(#meta-dias:checked) .so-dias { display: block }
```

Sem suporte a `:has()`, tudo aparece com "(só para Quantidade)" e o servidor ignora o que não se aplica.

```
┌──────────────────────────────────────┐
│ ✕  Nova atividade                    │
├──────────────────────────────────────┤
│ Nome                                 │
│ ┌──────────────────────────────────┐ │
│ │ Beber água                       │ │
│ └──────────────────────────────────┘ │
│ Como você registra?                  │
│ ┌──────────┐┌──────────┐┌──────────┐ │
│ │ ✓        ││ +1       ││●Quantid. │ │
│ │ Sim ou   ││ Contagem ││ 5 km,    │ │
│ │ não      ││          ││ 250 ml   │ │
│ └──────────┘└──────────┘└──────────┘ │
│ Unidade                              │
│ (km)(min)(h)(●ml)(L)(páginas)(outra) │
│ Valores rápidos (opcional)           │
│ [ 250 ] [ 500 ] [ 1000 ]  ml         │
│ Meta                                 │
│ ┌────────┬────────┬────────┬───────┐ │
│ │●Todo   │ X por  │ Dias   │ Sem   │ │
│ │ dia    │ semana │ fixos  │ meta  │ │
│ └────────┴────────┴────────┴───────┘ │
│ Por dia  [ 2000 ] ml                 │
│ Meta: 2.000 ml por dia               │
│ Cor                                  │
│ [✓ Terracota] [● Água] [● Índigo] …  │
│ ▸ Mais opções                        │
│ [        Criar atividade         ]   │
└──────────────────────────────────────┘
```

PC: a mesma página em `max-w-xl`, sem prévia ao vivo.

### 3.7 Atividades (`/atividades`) e Arquivadas (`/atividades/arquivadas`)

```
┌──────────────────────────────────────┐
│ Atividades                           │
├──────────────────────────────────────┤
│ [ + Nova atividade                 ] │
│ ┌──────────────────────────────────┐ │
│ │ Academia                       › │ │
│ │ Sim/não · 3x por semana   ♨ 3    │ │
│ ├──────────────────────────────────┤ │
│ │ Beber água                     › │ │
│ │ Quantidade · 2.000 ml/dia ♨ 12   │ │
│ ├──────────────────────────────────┤ │
│ │ Corrida                        › │ │
│ │ Quantidade · seg, qua, sex       │ │
│ └──────────────────────────────────┘ │
│ Arquivadas (3)                     › │
├──────────────────────────────────────┤
│   (✓) Hoje   (≡) Atividades  (◯) Conta│
└──────────────────────────────────────┘
```

- Ordem alfabética; sem modo ordenar no MVP (Q5).
- Acima da lista, o link **Resumo da semana** (§3.7.1), sem uma quarta aba.
- **Arquivadas**: "Corrida · arquivada em 02/12" + [Desarquivar] + "Excluir…".
- PC: tabela Nome · Como registra · Meta · Sequência · [Editar].
- Vazios: "Você ainda não acompanha nada." + [Nova atividade]; "Nada arquivado."

### 3.7.1 Resumo da semana (`/atividades/resumo`)

Uma página de leitura (#144): a semana de segunda a domingo (RN-02) e uma linha
de texto por atividade, cada uma levando à página dela (no mês do último dia
contado). Abre na semana atual.

```
┌──────────────────────────────────────┐
│ ← Atividades                         │
│ Resumo da semana                     │
│  ‹      14 a 20 de dezembro      ›   │
│ ┌──────────────────────────────────┐ │
│ │ Academia                       › │ │
│ │ 3 de 3 na semana ✓               │ │
│ │ Beber água                     › │ │
│ │ 5 de 7 dias · 12.450 ml          │ │
│ │ Inglês                         › │ │
│ │ 2 de 3 dias programados · 1 extra│ │
│ │ Leitura                        › │ │
│ │ 4 dias com registro · 96 páginas │ │
│ └──────────────────────────────────┘ │
└──────────────────────────────────────┘
```

- `?semana=AAAA-MM-DD`: qualquer dia da semana (as setas usam a segunda). Dia
  inválido, depois de hoje ou antes de 2000 → 404. `‹ ›` são links simples
  (sem JS); não há "próxima" além da semana atual. Fora do ano de hoje, o título
  leva o ano; a semana da virada, os dois.
- O link em Atividades aparece com qualquer atividade, ativa ou arquivada.
  "Nenhuma atividade ainda." só para quem não tem nenhuma; com arquivadas e
  nada na semana, "Nenhum registro nesta semana.".
- Atividades: todas as ativas e, depois delas, as arquivadas com registro na
  semana, marcadas "(arquivada)".
- Texto pelo modo da meta **da época** (RN-14, RN-15: o da meta vigente em
  min(domingo, hoje)), nunca o modo atual:

| Modo | Texto |
|---|---|
| Diária | "5 de 7 dias" |
| Dias fixos | "2 de 3 dias programados" e, se houver, "· 1 extra" |
| X por semana | "2 de 3 na semana"; cumprida, "3 de 3 na semana ✓" |
| Sem meta | "4 dias com registro" |

- Diária e Dias fixos contam só dias **exigidos** (os da meta de cada dia);
  dias antes do primeiro registro (RN-19) não contam. Na troca de Sem meta para
  outro modo no meio da semana, os dias de Sem meta não entram (o calendário os
  pinta como feitos). O mesmo vale para dias de X por semana na troca para
  Diária ou Dias fixos: nenhum dia de Sem meta ou de X por semana é exigido
  sozinho. Na troca para Sem meta ou X por semana, a semana inteira conta no
  modo novo. São as únicas diferenças entre os dois. Sem dia exigido mas com
  registro, a linha mostra os dias com registro, como em Sem meta, sem repetir
  os extras.
- **Semana atual**: "Semana atual, até hoje." abaixo do título; Diária e Dias
  fixos dizem "até agora" ("2 de 3 dias até agora"), Sem meta também ("2 dias
  com registro até agora") e X por semana "nesta semana".
  Dias depois de hoje não contam, e hoje exigido ainda não cumprido também não
  (não é dia perdido); feito, conta.
- Contagem e Quantidade: "· 12.450 ml", o total da semana na unidade cadastrada.
- Sem registro desde o início: "Sem registros na semana". Mensagens neutras:
  "Nenhuma atividade ainda." e "Nenhum registro nesta semana.".
- Sem porcentagem, nota, gráfico, vermelho ou comparação com a semana anterior
  (P2, P4, #146).

### 3.8 Excluir (`/atividades/{id}/excluir`)

```
┌──────────────────────────────────────┐
│ ✕  Excluir atividade                 │
├──────────────────────────────────────┤
│ Excluir “Academia”?                  │
│ Isso apaga 37 dias de registro.      │
│ Não dá para desfazer.                │
│                                      │
│ Se quiser só tirar da Hoje, arquive. │
│ [Cancelar]        [Excluir de vez]   │  ← botão perigo
└──────────────────────────────────────┘
```

Folha com htmx; página sem JS. Nada de `hx-confirm`/`window.confirm`.

Depois de excluir a partir de Editar, volta para a tela de onde a atividade foi
aberta (a Hoje, no dia em que estava, ou Atividades), com o aviso "Atividade
excluída." (§5.8). Sem essa tela, a partir de Arquivadas ou sem JS: Atividades,
com o mesmo aviso.

### 3.9 Conta (`/conta`)

```
┌──────────────────────────────────────┐
│ Conta                                │
├──────────────────────────────────────┤
│ Ana Souza                            │
│ ana@…                                │
│ ┌──────────────────────────────────┐ │  só fora do modo standalone
│ │ Instale o CheckIn                │ │
│ │ Android: menu ⋮ → Instalar app.  │ │
│ │ iPhone: Compartilhar → Adicionar │ │
│ │ à Tela de Início.                │ │
│ └──────────────────────────────────┘ │
│ Semana de segunda a domingo          │
│ Horário de Brasília                  │
│ Versão 0.3.0 (abc1234) · Novidades   │
│ Assistentes de IA                  › │
│ Baixar meus dados                  ⭳ │  botão: baixa um arquivo
│ Uma cópia da sua conta, atividades   │
│ e check-ins (arquivo JSON).          │
│ Administração                      › │  só para admin
│ Para apagar sua conta e seus dados,  │
│ fale com o administrador.            │
│ [ Sair ]                             │
├──────────────────────────────────────┤
│   (✓) Hoje   (≡) Atividades  (◯) Conta│
└──────────────────────────────────────┘
```

Sem seletor de tema (escuro automático). PC: a mesma coluna em `max-w-xl`.

**Baixar meus dados**: um `<button>` num formulário comum (`POST /conta/dados`, sem htmx), com o ícone `download` no lugar do `›`, porque não abre outra página. O navegador baixa `checkin-dados-AAAA-MM-DD.json` e a pessoa continua na Conta; quem mostra o andamento é o navegador. Se der erro, nada é baixado: aparece uma página com "Não deu para gerar o arquivo. Tente de novo em instantes." e **Voltar à Conta**. Sessão expirada: login e volta para a Conta, onde é só tocar de novo.

**Novidades** (`/novidades`): o CHANGELOG com só a versão mais recente aberta; as anteriores ficam num `<details>` recolhido "Ver versões anteriores (N)", que some quando há uma versão só.

### 3.9.1 Administração (`/admin`, só admin)

```
┌──────────────────────────────────────┐
│ ← Conta    Administração             │
├──────────────────────────────────────┤
│ Quem pode entrar                     │
│ ┌──────────────────────────┐┌──────┐ │
│ │ e-mail                   ││Adic. │ │
│ └──────────────────────────┘└──────┘ │
│                                      │
│ ana@…            Administrador       │  ADMIN_EMAILS: sem Remover
│ bia@…            Entrou em 18/12     │
│                  último login 02/01  │
│                        [ Remover ]   │
│ caio@…           Ainda não entrou    │
│                        [ Remover ]   │
├──────────────────────────────────────┤
│   (✓) Hoje   (≡) Atividades  (◯) Conta│
└──────────────────────────────────────┘
```

- Adicionar: campo `type="email"` (16 px) + botão; com htmx a lista é trocada e
  o campo limpa, com aviso "bia@… pode entrar." Erro (inválido/repetido) no
  próprio campo (422).
- Remover: confirmação em `<dialog>` ("caio@… perde o acesso em até 1 minuto.
  Os dados da pessoa não são apagados.") e, sem JS, página de confirmação.
- Ordem: admins, depois e-mails em ordem alfabética. Sem busca no MVP (lista curta).
- PC: a mesma coluna em `max-w-xl`.

### 3.9.2 Assistentes de IA (`/conta/assistentes`)

Subpágina sob Conta, no padrão de `/admin`, para que quem não usa assistentes
veja apenas uma linha discreta em `/conta` sem jargão técnico.

**Vocabulário:** usar "chave de conexão" e "Desconectar" (evitar "token",
"revogar" e "chave de acesso", que em pt-BR remete a passkeys).

```
┌──────────────────────────────────────┐
│ ← Conta    Assistentes de IA         │
├──────────────────────────────────────┤
│ Conecte o CheckIn a um assistente    │
│ (como Muse ou Grokbot) para          │
│ consultar e registrar check-ins      │
│ conversando. Opcional.               │
│                                      │
│ O assistente vê e registra apenas    │
│ seus dados; ele não altera nem apaga │
│ atividades. O que ele ler também     │
│ passa pela empresa do assistente.    │
│                                      │
│ ┌──────────────────────────────────┐ │  ← aparece uma única vez após criar
│ │ Conexão criada. Copie agora: a   │ │    (cookie flash + Cache-Control:
│ │ chave não aparece de novo.       │ │     no-store)
│ │ Endereço                         │ │
│ │ [ https://…/mcp       ] [Copiar] │ │
│ │ Chave de conexão                 │ │
│ │ [ checkin_…           ] [Copiar] │ │
│ └──────────────────────────────────┘ │
│                                      │
│ Nova conexão                         │
│ Nome                                 │
│ ┌──────────────────────────────────┐ │
│ │ Ex.: Muse no celular             │ │  16 px
│ └──────────────────────────────────┘ │
│ O que o assistente pode fazer        │
│ (●) Consultar e registrar            │
│ ( ) Só consultar                     │
│ Validade                             │
│ ( ) 90 dias  (●) 1 ano  ( ) Sem venc.│
│ [       Criar chave de conexão     ] │
│                                      │
│ Conexões ativas (1 de 5)             │
│ Muse no celular · …7K9Q              │
│ Consultar e registrar                │
│ Criada em 18/12 · último uso hoje    │
│ Vence em 18/12/2027   [Desconectar]  │
├──────────────────────────────────────┤
│   (✓) Hoje   (≡) Atividades  (◯) Conta│
└──────────────────────────────────────┘
```

- **Sem JS obrigatório (PRG):** `POST /conta/assistentes` grava apenas o hash,
  envia a chave em cookie flash (`HttpOnly`, `Secure`, `SameSite=Strict`,
  `Path=/conta/assistentes`, `Max-Age=60`) e redireciona (303) para
  `/conta/assistentes`. O GET exibe o cartão com `Cache-Control: no-store` e
  apaga o cookie. Recarregar a página não reexibe o segredo nem duplica a chave.
- **Cópia acessível sob CSP `'self'`:** endereço e chave vêm em `<input readonly>`
  de 16 px com `<label>` (sem JS, seleciona e copia pelo sistema). Os botões
  `[Copiar]` nascem com `hidden` e são revelados por `static/js/app.js` via
  atributos `data-*` (sem `onclick` nem `hx-on`), anunciando "Copiado" em
  `#avisos` (`aria-live="polite"`).
- **Desconectar:** confirmação em `<dialog>` com htmx e página cheia sem JS
  (`GET/POST /conta/assistentes/{id}/desconectar`): *"Desconectar “Muse no
  celular”? O assistente perde o acesso em até 1 minuto. Seus check-ins não
  mudam."* Botão perigo (vermelho permitido por ser exclusão da chave).
- **Limite (5 chaves):** ao atingir 5 chaves ativas, o formulário informa o
  limite e orienta desconectar uma conexão antiga antes de criar outra.
- **Instruções curtas de conexão:** exibidas no cartão após criar (e na seção
  de ajuda), ajustadas com o passo a passo real validado na `CI-33`/`CI-37`.
- PC: a mesma coluna em `max-w-xl`.

### 3.10 Entrar (`/entrar`)

```
┌──────────────────────────────────────┐
│              ╭──────╮                │
│              │ C✓   │                │
│              ╰──────╯                │
│              CheckIn                 │
│   Seus hábitos, um toque por dia.    │
│  [ G  Entrar com o Google          ] │
│   Usamos só seu nome e e-mail.       │
└──────────────────────────────────────┘
```

Mensagens: e-mail não autorizado ("**ana@…** não tem acesso ao CheckIn. Peça a
quem administra para liberar." + [Usar outra conta]); falha ou cancelamento
("Não deu para entrar. Tente de novo."); sessão expirada ("Sua sessão expirou.
Entre de novo."). PC: cartão centralizado de 400 px, sem navegação.

### 3.11 Erro e offline

- **404/500**: título humano ("Essa página não existe" / "Algo saiu do lugar por
  aqui. Tente de novo em alguns segundos.") + [Voltar para a Hoje].
- **`/offline`** (em cache no service worker): logo, "Você está sem internet." e
  [Tentar de novo] (`<a href="/">`). Nenhuma página de dados fica em cache.
- **Falha no check-in**: aviso de erro persistente "Não salvou. Sem conexão?
  [Tentar de novo]"; o card não muda.

## 4. Fluxos (toques a partir da Hoje aberta)

O app instalado abre direto na Hoje (`start_url: /`).

| Fluxo | Passos | Toques |
|---|---|---|
| Check-in sim/não | ○ | **1** |
| Contagem +1 (ou +1º valor rápido) | [+1] | **1** por toque |
| Quantidade, valor padrão | [+250 ml] | **1** |
| Quantidade, outro valor rápido | [⋯] → (+500 ml) | **2** |
| Quantidade, completar a meta | [⋯] → (faltam 750 ml) | **2** |
| Quantidade, valor livre | [⋯] → digita → [Adicionar] | **2** + digitação |
| Desfazer logo depois | [Desfazer] no aviso (5 s) | **1** |
| Desfazer sim/não mais tarde | ● de novo | **1** |
| Corrigir ontem | ‹ → ação no card → [Voltar para hoje] | **3** (2 se não voltar) |
| Corrigir dia antigo, sim/não | card → (‹ mês) → dia → interruptor | **3**+ |
| Corrigir dia antigo, quantidade | card → dia → digita total → [Salvar] | **3** + digitação |
| 1ª atividade por modelo | modelo → [Criar atividade] | **2** |
| 1ª atividade do zero | Criar do zero → nome → tipo → unidade → alvo → [Criar] | **4** + 2 digitações |

Erros de validação: 422 com o formulário e os erros por campo; foco no primeiro
campo inválido (`autofocus` renderizado pelo servidor, funciona sem JS).

## 5. Microinterações

Tudo sob CSP `'self'`: nada de `style=""`, `<script>` inline, `hx-on`, filtros em
`hx-trigger` ou `js:` em `hx-vals`. Config do htmx (meta `htmx-config`):
`allowEval: false`, `includeIndicatorStyles: false`, 422 liberado para troca.

### 5.1 Check-in

| Controle | htmx | Por quê |
|---|---|---|
| Sim/não | `hx-post` com `feito=1\|0` e `hx-sync="this:drop"` | Envia o estado desejado; 2º toque em voo é ignorado; idempotente |
| +1 / valor rápido | `hx-sync="closest article:queue all"` | Toques rápidos viram requisições em fila; nenhum se perde |
| [−] e Desfazer | `hx-disabled-elt="this"` + `hx-sync="this:drop"` | Subtrair não é idempotente: bloqueia duplo toque |

- Resposta: o card (`outerHTML`, ids estáveis para o foco voltar ao mesmo botão)
  + resumo da seção e aviso por OOB.
- `:active { scale: .96 }` imediato; indicador só se passar de 400 ms
  (`.htmx-request` com `transition-delay`), para não piscar.
- Sem JS: POST → 303 para `/` com `?aviso=` (mensagem fixa no topo, sem Desfazer).

### 5.2 Aviso (toast)

- Uma região: `<div id="avisos" role="status" aria-live="polite">`; erros num
  filho `role="alert"`.
- O servidor manda o aviso por OOB, com o form de Desfazer dentro
  (`acao=definir&feito=0` em sim/não; `acao=subtrair&valor=X` nos outros).
- Sem JS, ou quando a gravação leva a outra página, o aviso vem do servidor com
  `?aviso=`; quando ela volta para uma tela do histórico, o `app.js` o insere (§5.8).
- `app.js`: some em 5 s (3 s sem ação; erro não some), pausa em `:hover`/`:focus-within`,
  um por vez.
- Posição: celular acima da barra inferior (`56px + safe-area + 8px`), largura
  total − 32 px; PC canto inferior direito, 360 px.

### 5.3 Celebração serena

O servidor sabe se **este** registro fechou o período e marca o fragmento com
`data-celebrar`. A animação é CSS pura, roda na inserção, só nesse fragmento.

| Evento | Visual | Aviso |
|---|---|---|
| Meta do dia | ✓ "carimbo" (scale .84 → 1.09 → 1, 380 ms) | "Meta de hoje fechada · ♨ 13 dias" |
| Meta da semana | igual | "Semana cumprida · ♨ 4 semanas" |
| Novo recorde | igual | "Novo recorde: 15 dias" |
| Tudo feito hoje | resumo da seção vira "Tudo feito hoje ✓" (OOB) | — |

Sem partículas, sem som, sem modal, nada inserido acima dos cards.
`prefers-reduced-motion`: só a troca de cor e o aviso. Sem JS: sem celebração.

### 5.4 Folhas e modais (`<dialog>`)

- Link com `hx-get` → `#folha-conteudo`; `app.js` chama `showModal()` após a troca.
- Fecha com ✕, Esc ou toque no fundo; o foco volta ao gatilho.
- Abertura: sobe de baixo 200 ms (celular) / fade + scale .98 → 1 (PC). Sem arrastar para fechar.
- Sem JS: o `href` abre a página cheia com o mesmo formulário.

### 5.5 Virada do dia

`<body data-hoje="2026-12-16">`. Em `visibilitychange → visible`, se a data em
`America/Sao_Paulo` (`Intl.DateTimeFormat` com `timeZone`) mudou ou a página tem
mais de 30 min, `app.js` navega para `/` (hoje), mesmo que estivesse em `?data=`.
Os formulários levam `data` explícita, então página velha sem JS grava no dia exibido.

### 5.6 Sessão expirada

Num `hx-post`, o middleware responde 401 com `HX-Redirect: /entrar?erro=expirou&volta=<página atual>`
(sem `volta` quando a página é a Hoje) e o htmx faz uma navegação completa
(nada de login dentro do card). Sem htmx: 303. A tela mostra "Sua sessão
expirou. Entre de novo." e, depois do login, volta para a página.

### 5.7 Troca de aba e de página

As abas são links comuns: cada troca é uma navegação completa. Vale para a barra
inferior (celular) e para as abas do topo (PC).

| Momento | O que aparece | Como |
|---|---|---|
| Toque | A aba tocada já fica marcada e a anterior perde o destaque | `:active` em CSS; no clique, `app.js` põe `data-pendente` no link e `data-navegando` no `<nav>` |
| Espera > 400 ms | Traço de 2 px na borda da aba, que cresce e encolhe | `animation-delay`, só CSS |
| Página nova | Fade de 150 ms do conteúdo; cabeçalho e barra inferior parados | `@view-transition { navigation: auto }` |

- Tudo isso é **só visual**: o JS não toca no `aria-current` (a página atual ainda
  é a que está na tela), não há `aria-live` e `#faixa-conexao` não é usada.
- Nunca duas abas marcadas: a última tocada vence. Tocar em outro link comum desfaz a marca.
- Ctrl/Cmd/Shift/Alt+clique, botão do meio, "abrir em nova aba" e clique com
  `preventDefault` não marcam nada.
- Navegação cancelada: a marca sai pelo `signal` do evento `navigate`
  (Navigation API). Em navegador sem essa API não há aviso confiável: a marca fica
  até o próximo toque num link ou a próxima página. Volta do bfcache
  (`pageshow`): a marca sai.
- O fade vale para toda navegação interna. Em tela sem barra inferior (ex.: Nova
  atividade), a barra some ou aparece junto com o conteúdo.
- Durante os 150 ms do fade o navegador não entrega toques à página.
- `prefers-reduced-motion`: sem fade; a marca continua imediata e o traço fica parado.
- Sem JS: só o `:active`. Sem View Transitions: a página troca de uma vez.

### 5.8 Voltar do navegador

Vale para o gesto ou botão do aparelho e para o botão do navegador.

**O formulário de atividade (Nova e Editar) ocupa uma entrada só do histórico e
a cede para a tela seguinte.** Com a Navigation API, sair dele volta para a tela
anterior (`navigation.traverseTo`), quando ela serve; senão, o `app.js` troca a
entrada pelo destino fixo (`location.replace`).

| Ação no formulário | Volta para a tela anterior | Destino fixo |
|---|---|---|
| ✕ Cancelar (`data-cancelar`) | Sempre que há uma: mesmo dia da Hoje, mesmo mês do calendário, mesma rolagem | Atividades (Nova) ou a página da atividade (Editar) |
| Criar atividade | Se ela é a Hoje de hoje (`/`) | Hoje |
| Salvar, Arquivar | Se ela é a página da atividade, em qualquer mês | A página da atividade |
| Excluir de vez | Sempre que há uma, pulando a página da atividade excluída | Atividades |
| Sessão expirada (401) | Nunca | `/entrar` |
| Atividade já arquivada (409) | Como Salvar | A página da atividade |
| Modelo pronto, "Criar do zero" | Nunca | O formulário preenchido ou vazio |

- **Tela anterior**: a entrada mais próxima, para trás em `navigation.entries()`,
  que é uma tela do app: Hoje, Atividades, Arquivadas, página de atividade, Conta,
  Assistentes, Novidades ou Administração. Formulários, confirmações, `/entrar`,
  `/offline` e as páginas de atividades excluídas são pulados. A lista só tem
  entradas do próprio app: Cancelar nunca sai dele.
- **Mesma tela** (Criar, Salvar, Arquivar): mesmo caminho e mesma query, sem
  contar `mes`, `seletor` e `aviso`. Quem salva a partir de um mês anterior continua nele.
  `/?data=…` **não** é a mesma tela que `/`: criar a partir de um dia passado leva
  à Hoje de hoje, onde a atividade nova aparece.
- **Dados novos**: a tela vem da rede ou, restaurada do bfcache, recarrega uma vez
  (abaixo).
- **Aviso**: a tela a que se volta não tem o `?aviso=` do servidor. O texto está em
  `data-aviso-destino` no formulário; o `app.js` o guarda no `localStorage` com a
  chave da entrada e o insere em `#avisos` depois da carga, para o leitor de tela
  anunciar. Só aparece nessa entrada, uma vez: outra aba não o mostra nem apaga.
  Se a pessoa foi para outro lugar, é descartado; com a aba fechada, vence em 5
  minutos.
- **Se a volta falha** (entrada que sumiu, carregamento interrompido), vale o
  destino fixo, com o `?aviso=`; menos se a pessoa já foi para outro lugar ou
  tocou de novo.
- **Atividade excluída com páginas mais antigas no histórico** (visitada mais de uma
  vez, ou excluída por Arquivadas): ao chegar a uma delas pelo voltar ou avançar, o
  `app.js` segue para a tela anterior a ela, em vez de mostrar o 404. Por isso o
  avançar não passa dela. O `localStorage` guarda os endereços das últimas 50.
- **Sem a Navigation API** (Safari antes do 26.2, Firefox antes do 147, Chrome antes
  do 102): sempre o destino fixo. A tela de destino pode aparecer repetida ao
  voltar, e depois de excluir ainda se pode chegar a um 404.
- Excluir a partir de Arquivadas não passa pelo formulário: vai para Atividades,
  com uma entrada nova.
- O avançar do navegador ainda pode levar ao formulário.
- Os modelos do primeiro uso, na Hoje, são links comuns: o voltar retorna à Hoje.
- Ctrl/Cmd/Shift/Alt+clique, botão do meio e clique com `preventDefault` seguem
  o comportamento do navegador.
- O botão de enviar fica desabilitado do toque até a página trocar (ou até a
  resposta, se ela não levar a outra página, como no 422).
- Erro de validação (422) troca só o formulário: nada muda no histórico.
- Sem JS: links comuns e POST → 303, com uma entrada por passo.

**Uma tela restaurada do bfcache recarrega se algo foi gravado depois que ela
saiu da tela.** Ex.: Hoje → atividade → check-in → voltar mostra a Hoje já
atualizada. O Chrome e o Firefox guardam páginas no bfcache
mesmo com `Cache-Control: no-store`.

- O `localStorage` guarda um id sorteado da última gravação enviada (check-in,
  desfazer, correção de dia, atividade, conta); em `pageshow` com `persisted`, o
  `app.js` compara com o id que a página já mostrava. Não é `sessionStorage`: no
  Firefox, a página restaurada não vê o que as seguintes gravaram nele.
- Vale também para gravações feitas em outra aba do mesmo navegador, mas só ao
  voltar: uma página aberta não se atualiza sozinha.
- Marca no envio, para valer também quando a pessoa volta antes da resposta. Um
  envio recusado causa no máximo uma recarga a mais; um que falhou por falta de
  rede é desfeito, e voltar mostra a tela guardada, e não a `/offline`.
- Nova e Editar com algo alterado e não salvo não recarregam: o que foi digitado
  se perderia.
- Se o dia virou, vale a §5.5 (vai para a Hoje).
- Sem `localStorage`, a página aparece como o navegador a guardou, e o formulário
  sempre sai pelo destino fixo depois de gravar.

## 6. Componentes e estados

Estados comuns: **padrão · hover** (só `@media (hover:hover)`) **· foco visível**
(contorno 2 px da marca + offset 2 px) **· pressionado · desabilitado**
(`aria-disabled`, 50 %) **· ocupado** (`aria-busy`) **· erro**.

| Componente | Variações | Estados próprios |
|---|---|---|
| Aba (barra inferior / topo) | 3 itens, ícone + rótulo | ativa (`aria-current`, `text-marca-texto`) |
| Cabeçalho de tela | título; voltar/cancelar; ‹ › de dia | ‹/› desabilitado; faixa "editando dia passado" |
| Card de atividade | sim/não, contagem, quantidade, sem meta | pendente · parcial · cumprido (✓) · excedido · fora de hoje · erro · offline · celebrando |
| Botão de check | 56 px (card), 48 px (PC), 72 px (detalhe) | `aria-pressed` false/true; rótulo estável "Academia feita hoje" |
| Chip de valor rápido | primário (no card), secundário (folha), "faltam X" | rótulo livre, `whitespace-nowrap`, `tabular-nums`, ≥ 44 px |
| Botão `[−]` / `[⋯]` | 44 × 44 | `[−]` só com total > 0 |
| Barra de progresso | contínua (`<progress aria-hidden>`); segmentada (X por semana) | vazia · parcial · feita (verde) |
| Selo de sequência | dias / semanas / seguidos | ativo · em risco (neutro) · recorde · oculto (0) |
| Calendário + célula | 44 px (celular), 64 px com total (PC) | feito · parcial · não cumprido · extra · não programado · futuro · hoje · semana cumprida ([IDENTIDADE_VISUAL.md](IDENTIDADE_VISUAL.md#8-estados-do-calendário)) |
| Navegação de mês | ‹ mês/ano ›; o título abre o seletor de mês (`<details>`: `‹ ano ›` + 12 meses); "Ir para {mês atual}" | próximo desabilitado no mês atual; título `aria-live`; seletor fechado · aberto; mês futuro sem link; exibido e atual marcados; "Ir para" só fora do mês atual |
| Folha / modal | folha (celular), modal (PC) | abrindo · aberta · erro |
| Aviso (toast) | info, sucesso com Desfazer, erro com Tentar de novo | entrando · visível · pausado · saindo |
| Faixa de status | offline; editando dia passado; arquivada | fixa sob o cabeçalho |
| Cartão-opção | tipo de registro | selecionado · desabilitado com nota |
| Controle segmentado | modo de meta | radio group (setas nativas) |
| Chips de dias | S T Q Q S S D | marcado · erro (nenhum) |
| Opção de cor | 9 cores, amostra + nome | marcada (✓, borda e fundo) · erro |
| Chips de unidade | km, min, h, ml, L, páginas, copos, outra | "outra" revela campo (`:has`) |
| Campo | texto, número com sufixo, textarea | erro (`aria-invalid` + `aria-describedby`); **16 px sempre** |
| Botão | primário, secundário, fantasma, perigo, ícone | carregando (após 400 ms) |
| Seção recolhível | "Fora de hoje", "Mais opções", "Ver versões anteriores" | contador no `<summary>` |
| Estatística | número + rótulo | vazio ("—") |
| Estado vazio | ícone + título + texto + ação | — |
| Cartão de modelo | nome + meta | é um `<a>` |
| Confirmação perigosa | página / folha | verbo explícito ("Excluir de vez") |

## 7. Acessibilidade

- **Toque**: alvos ≥ 44 × 44 px; check-in 56 px no celular; ≥ 8 px entre alvos.
  Ação na metade direita/inferior do card.
- **Texto**: base 16 px, nada abaixo de 12 px; campos sempre 16 px (o iOS não dá
  zoom). Zoom 200 % e fonte grande do sistema sem cortar: o card quebra em 2
  linhas e a área de ação desce; grades de opções e os números da atividade
  descem de linha (colunas com largura mínima em rem); palavra maior que a linha
  quebra (`overflow-wrap`). `tabular-nums` em todos os números.
- **Teclado**: "Pular para o conteúdo" primeiro; ordem cabeçalho → cards (corpo,
  ação) → seções → navegação. Foco visível em tudo e preservado após trocas htmx.
  Calendário: Tab entra no dia de hoje (ou no último focado; em mês passado, no
  dia 1); ←/→ um dia, ↑/↓ uma semana, Home/End começo/fim da semana,
  PageUp/PageDown o mesmo dia no mês anterior/seguinte; passar do mês troca o mês
  e o foco segue para o dia (roving tabindex no `app.js`; sem JS, Tab passa por
  todos). O elemento focado nunca fica atrás da barra inferior nem da faixa
  "Editando…" (`scroll-padding`).
- **Leitor de tela**: check com `aria-pressed` e rótulo estável; "+1": "Adicionar
  1 copo a Beber água, 3 de 8"; chip: "Adicionar 250 ml a Beber água". O texto de
  progresso é a informação (barra e anel decorativos). Dia do calendário:
  "10 de dezembro, quarta-feira: feito, 2.000 de 2.000 ml"; hoje com
  `aria-current="date"`. Avisos em `role=status`, erros em `role=alert`.
- **Cor**: nunca é o único indicador (feito ✓, parcial ◐, não cumprido −). A cor da
  atividade não indica estado, e cada opção dela tem o nome visível.
  Contraste AA nos dois temas ([IDENTIDADE_VISUAL.md](IDENTIDADE_VISUAL.md#3-paleta)).
- **Movimento**: `prefers-reduced-motion` anula escalas e animações.
- `lang="pt-BR"`; números pt-BR ("1.500 ml", "1,5 L"); ícones decorativos com
  `aria-hidden="true"`; emojis fora da interface.
- Auditoria do MVP (CI-27): método, resultado e roteiro manual para leitor de tela
  em [ACESSIBILIDADE.md](ACESSIBILIDADE.md).

## 8. PWA

- **Manifest** em `GET /manifest.webmanifest` (raiz): `id`, `scope` e `start_url`
  = `/`, `name`/`short_name` "CheckIn", `lang: pt-BR`, `display: standalone`,
  `background_color` e `theme_color` `#FAF7F1`, ícones 192/512 `any` + 512
  `maskable`, `shortcuts: [{ "name": "Nova atividade", "url": "/atividades/nova" }]`.
- **iOS**: `apple-touch-icon` 180 px PNG; `apple-mobile-web-app-capable`,
  `apple-mobile-web-app-title: CheckIn`, `apple-mobile-web-app-status-bar-style: default`.
- **Viewport**: `width=device-width, initial-scale=1, viewport-fit=cover` (sem
  bloquear zoom). Safe areas no cabeçalho (`top`), barra inferior, folhas e avisos
  (`bottom`) e laterais em paisagem.
- **Barra de status**: dois `<meta name="theme-color">` (`#FAF7F1` claro,
  `#15120F` escuro) com `media`; o cabeçalho usa `bg-fundo`, da mesma cor.
- **Standalone**: `overscroll-behavior-y: contain`; sem "puxar para atualizar" no
  iOS, por isso a recarga na volta (5.5) é essencial.
- **Instalar**: só instruções na Conta, escondidas em `@media (display-mode: standalone)`.
- **Service worker** (`/sw.js` na raiz, registrado pelo `app.js`, 0.7.0): cache
  dos assets com `?v=` e de `/offline`; navegação rede primeiro com fallback
  `/offline`; nunca HTML autenticado, `/mcp`, `/conta/assistentes` nem POST;
  nome do cache com a versão do app, caches antigos apagados no `activate`.
- **Login no PWA**: validar o OAuth do Google no app instalado no iOS e no
  Android já na 0.3.0 (risco nº 1); a sessão deslizante reduz quantas vezes o
  login acontece.
