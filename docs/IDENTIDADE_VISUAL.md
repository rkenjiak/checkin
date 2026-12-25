# Identidade visual do CheckIn — "Caderno Vivo"

> Como o app se parece. Comportamento e telas em [UX.md](UX.md); regras em
> [REQUISITOS.md](REQUISITOS.md). Protótipo navegável (claro e escuro, celular e
> PC): [design/prototipo.html](design/prototipo.html). O protótipo é
> demonstração: onde ele divergir deste documento, vale este documento.

## 1. Conceito

**O prazer silencioso de carimbar um dia feito no seu caderno favorito,
traduzido para um toque no celular.**

Papel quente, tinta carvão, um carimbo terracota e o verde-folha do "feito".
Foi escolhido entre três direções:

| Direção | Ideia | Decisão |
|---|---|---|
| **A. Caderno Vivo** | Papel creme + carimbo de tinta quente, raios generosos, sombras quentes | **Escolhida**: confortável de manhã e à noite, destaca o ícone na tela inicial (dominada por verde e roxo) e evolui o tom quente da 0.1.0 |
| B. Pulso Solar | Cores elétricas, gamificação esportiva | Descartada: cansa quando aberta 6 vezes por dia e gera culpa quando a sequência quebra |
| C. Bússola Suíça | Branco, cinza frio, linhas de 1 px | Descartada: fria demais, parece ferramenta de trabalho |

**Personalidade**: **caloroso** (papel, não planilha) · **tátil** (cada toque tem
resposta) · **direto** (sem jargão nem telas inúteis) · **sereno** (celebra sem
teatro, trata o dia perdido com leveza).

## 2. Voz e microcopy

Português do Brasil natural, frases curtas, verbos concretos, "você". Sem
exclamações exageradas, sem "Parabéns, guerreiro!", sem "Falha ao processar
solicitação". Nada de cobrança quando a sequência quebra.

| Contexto | Usar | Evitar |
|---|---|---|
| Criar | `Nova atividade` · `Criar atividade` · `Salvar` | `Adicionar novo registro` |
| Sim/não | `Feito hoje` · rótulo do botão: `Academia feita hoje` (fixo, com `aria-pressed`) | `Concluir tarefa` |
| Contagem / Quantidade | `+1` · `+5` · `+250 ml` · `Adicionar` | `Incrementar contador`, `Submeter valor` |
| Desfazer | `Beber água +250 ml · Desfazer` | `Check-in realizado com sucesso` |
| Arquivar / Excluir | `Arquivar` (mantém o histórico) · `Excluir de vez` | `Deletar permanentemente` |
| Primeiro uso | **O que você quer acompanhar?** Comece com 2 ou 3. Dá para ajustar a meta quando quiser. | `Nenhum dado encontrado.` |
| Nada para hoje | **Dia livre por aqui.** Nenhuma meta para hoje. | `Sem registros para a data atual.` |
| Calendário vazio | **Ainda sem registros neste mês.** Toque num dia passado para anotar. | `0 registros no período.` |
| Meta do dia | `Meta de hoje fechada · 6 dias seguidos` | `Uau!! Você arrasou!!` |
| Dia completo | `Tudo feito hoje ✓` | `100% de aproveitamento diário!` |
| Recorde | `Novo recorde: 10 semanas` | `Recorde superado com êxito` |
| Sequência 0 | `Comece hoje` | `Você quebrou sua sequência de 12 dias :(` |
| Offline | `Sem conexão. Tente de novo.` | `Network Error` |
| Nome duplicado | `Você já tem uma atividade com esse nome.` | `Violação de unicidade` |
| Data futura | `Não dá para registrar no futuro.` | `Data inválida (> current_date)` |
| Erro 500 | `Algo saiu do lugar por aqui. Tente de novo em alguns segundos.` | `Erro interno do servidor (500)` |

## 3. Paleta

Tokens semânticos em OKLCH (o que o CSS aplica); o hex é a conversão sRGB.
**Claro** = "Manhã no papel"; **escuro** = "Caderno noturno", automático por
`prefers-color-scheme` (sem seletor, sem cookie). Valores marcados com **(rev)**
foram corrigidos na revisão de contraste.

### 3.1 Neutros e marca

| Token | Uso | Claro | Escuro |
|---|---|---|---|
| `--cor-fundo` | fundo da página, cabeçalho | `oklch(97.6% .008 78)` `#FAF7F1` | `oklch(18.5% .008 62)` `#15120F` |
| `--cor-superficie` | cartões, folhas | `oklch(100% 0 0)` `#FFFFFF` | `oklch(23.2% .010 62)` `#211C19` |
| `--cor-superficie-sutil` | chips, trilho da barra, hover | `oklch(94.6% .011 75)` `#F2ECE5` | `oklch(28.5% .012 64)` `#2E2924` |
| `--cor-borda` | divisórias, contorno de cartão (decorativa) | `oklch(88.5% .012 75)` `#DED8D1` | `oklch(34% .012 64)` `#3D3732` |
| `--cor-borda-forte` **(rev)** | contorno de campo e do botão de check | `oklch(61% .015 70)` `#89827A` | `oklch(56% .014 65)` `#7A736C` |
| `--cor-texto` | texto principal | `oklch(22% .012 62)` `#1F1915` | `oklch(94.2% .007 78)` `#EEEBE7` |
| `--cor-texto-secundario` | metas, subtítulos | `oklch(44.5% .014 65)` `#5A524C` | `oklch(77.5% .010 74)` `#BAB5AF` |
| `--cor-texto-suave` **(rev)** | datas, placeholder, dia futuro | `oklch(51% .012 68)` `#6B655F` | `oklch(67.5% .010 72)` `#9B9690` |
| `--cor-marca` | botão primário, foco, "hoje", ícone | `oklch(55.5% .160 40)` `#BD4919` | `oklch(71.5% .148 44)` `#EE8150` |
| `--cor-marca-hover` | hover do primário | `oklch(49% .145 39)` `#A13A12` | `oklch(76.5% .135 46)` `#F89666` |
| `--cor-marca-suave` | fundo de selo da marca | `oklch(94.8% .025 48)` `#FDE9E0` | `oklch(29.5% .048 42)` `#412419` |
| `--cor-marca-texto` | links, aba ativa | `oklch(46.5% .135 39)` `#953713` | `oklch(79.5% .118 46)` `#FBA47A` |
| `--cor-sobre-marca` | texto sobre marca, sucesso e perigo | `oklch(99.2% .003 75)` `#FEFCFA` | `oklch(18% .014 42)` `#17100D` |

No escuro, os preenchidos ficam claros e o texto sobre eles **escuro** (7,08:1),
mais nítido que branco sobre laranja.

### 3.2 Estados

| Token | Uso | Claro | Escuro |
|---|---|---|---|
| `--cor-sucesso` | feito (preenchido) | `oklch(50.5% .118 154)` `#187844` | `oklch(69.5% .135 154)` `#4DB575` |
| `--cor-sucesso-suave` | fundo de selo "Feito" | `oklch(94.8% .028 154)` `#E0F4E5` | `oklch(28% .044 154)` `#162F1F` |
| `--cor-sucesso-texto` | texto de sucesso | `oklch(43.5% .105 154)` `#0B6135` | `oklch(79.5% .120 154)` `#7AD399` |
| `--cor-sucesso-borda` | decorativa | `oklch(83.5% .062 154)` `#AAD5B7` | `oklch(42% .072 154)` `#2A583B` |
| `--cor-parcial` **(rev)** | borda do dia parcial | `oklch(62% .130 76)` `#B27901` | `oklch(77% .135 80)` `#E1AA40` |
| `--cor-parcial-suave` | fundo do parcial | `oklch(95.5% .036 84)` `#FCEFD5` | `oklch(29.5% .046 75)` `#3A2910` |
| `--cor-parcial-texto` | texto do parcial | `oklch(47.5% .100 72)` `#7E5104` | `oklch(83.5% .118 82)` `#EFC16A` |
| `--cor-pendente-suave` | fundo do não cumprido | `oklch(94% .010 74)` `#EFEAE4` | `oklch(27% .010 62)` `#2A2522` |
| `--cor-pendente-texto` | traço e número do não cumprido | `oklch(48.5% .013 68)` `#645E57` | `oklch(72.5% .010 70)` `#AAA5A0` |
| `--cor-perigo` | botão "Excluir de vez" | `oklch(52% .185 22)` `#BC2534` | `oklch(68% .172 22)` `#F06567` |
| `--cor-perigo-suave` | fundo de alerta | `oklch(95% .024 20)` `#FEE9E8` | `oklch(28% .055 20)` `#401D1D` |
| `--cor-perigo-texto` | texto de erro | `oklch(46.5% .168 22)` `#A31C2B` | `oklch(78.5% .118 22)` `#FC9A97` |
| `--cor-perigo-borda` | decorativa | `oklch(84% .072 20)` `#F6B8B7` | `oklch(44% .095 22)` `#7F3A3A` |
| `--cor-aviso` | ícone da faixa | `oklch(62.5% .140 62)` `#C2710E` | `oklch(75% .140 66)` `#E99A3F` |
| `--cor-aviso-suave` | faixa "Editando dia passado" | `oklch(95.2% .032 68)` `#FEECD9` | `oklch(29% .048 60)` `#3D2511` |
| `--cor-aviso-texto` | texto da faixa | `oklch(46.5% .112 58)` `#864600` | `oklch(83% .115 68)` `#F9B972` |
| `--cor-aviso-borda` | decorativa | `oklch(84.5% .075 64)` `#EFC299` | `oklch(45% .082 62)` `#754A20` |

Removidos na revisão: `--cor-pendente`, `--cor-pendente-borda` (o não cumprido
se indica por **forma**, não por fundo) e `--cor-info-*` (sem uso no MVP).

**Sem culpa**: não cumprido é cinza neutro com traço, nunca vermelho; vermelho só
para erro e exclusão.

### 3.3 Contrastes verificados

Razão WCAG 2.x calculada a partir dos valores OKLCH (OKLCH → sRGB linear →
luminância). Mínimo: texto 4,5:1; bordas, ícones e estados 3:1. Todos passam.
O teste de contraste da CI-01 ([BACKLOG.md](BACKLOG.md)) recalcula esta tabela
a partir do `tailwind.css`.

| Frente / fundo | Uso | Mín. | Claro | Escuro |
|---|---|---:|---:|---:|
| texto / fundo | corpo | 4,5 | 16,17 | 15,73 |
| texto / superficie | corpo em cartão | 4,5 | 17,34 | 14,19 |
| texto / superficie-sutil | texto de chip | 4,5 | 14,80 | 12,13 |
| texto-secundario / fundo | metas, subtítulos | 4,5 | 7,11 | 9,15 |
| texto-secundario / superficie | metas no cartão | 4,5 | 7,62 | 8,25 |
| texto-secundario / superficie-sutil | texto em chip | 4,5 | 6,50 | 7,05 |
| texto-suave / fundo | datas, rodapés | 4,5 | 5,37 | 6,35 |
| texto-suave / superficie | placeholder, dia futuro | 4,5 | 5,76 | 5,72 |
| texto-suave / superficie-sutil | rótulo em chip | 4,5 | 4,91 | 4,89 |
| sobre-marca / marca | botão primário | 4,5 | 4,98 | 7,08 |
| sobre-marca / marca-hover | primário em hover | 4,5 | 6,54 | 8,55 |
| marca-texto / superficie | link, aba ativa | 4,5 | 7,42 | 8,54 |
| marca-texto / fundo | link no fundo | 4,5 | 6,92 | 9,47 |
| marca-texto / marca-suave | selo da marca | 4,5 | 6,34 | 7,15 |
| sobre-marca / sucesso | ✓ no botão, dia feito | 4,5 | 5,42 | 7,33 |
| sucesso-texto / sucesso-suave | selo "Feito" | 4,5 | 6,54 | 7,92 |
| sucesso-texto / superficie | texto de sucesso | 4,5 | 7,54 | 9,28 |
| parcial-texto / parcial-suave | selo e dia parcial | 4,5 | 5,98 | 8,34 |
| pendente-texto / pendente-suave | dia não cumprido | 4,5 | 5,37 | 6,19 |
| perigo-texto / perigo-suave | alerta de erro | 4,5 | 6,54 | 7,22 |
| perigo-texto / superficie | texto de perigo | 4,5 | 7,63 | 8,15 |
| sobre-marca / perigo | "Excluir de vez" | 4,5 | 5,93 | 6,04 |
| aviso-texto / aviso-suave | faixa "Editando dia passado" | 4,5 | 6,27 | 8,29 |
| borda-forte / superficie | contorno de campo e do check | 3 | 3,80 | 3,61 |
| borda-forte / fundo | contorno de campo no fundo | 3 | 3,54 | 4,00 |
| borda-forte / superficie-sutil | contorno sobre chip | 3 | 3,24 | 3,08 |
| marca / superficie | anel de foco, anel "hoje" | 3 | 5,10 | 6,32 |
| marca / fundo | anel de foco no fundo | 3 | 4,76 | 7,00 |
| sucesso / superficie | dia feito vs. cartão | 3 | 5,55 | 6,55 |
| parcial / superficie | borda do dia parcial | 3 | 3,72 | 8,01 |
| parcial / parcial-suave | borda vs. fundo do parcial | 3 | 3,26 | 6,64 |
| marca / superficie-sutil | barra vs. trilho | 3 | 4,35 | 5,40 |
| sucesso / superficie-sutil | barra feita vs. trilho | 3 | 4,73 | 5,60 |

Referência: branco sobre `#d97706` (botão e ícone da 0.1.0) dá **3,19:1** e
reprova; por isso a troca de paleta entra já na 0.2.0.

## 4. Tipografia

- **Fonte**: **Plus Jakarta Sans** (OFL-1.1), auto-hospedada desde a 0.7.0 (CI-25).
  Como reserva, a pilha do sistema; tudo aponta para `--font-sans`, então a
  troca não mexe em templates.
  - Tem `tnum` no GSUB (conferido com `ttx -t GSUB`: com `tnum`, os dígitos têm
    a mesma largura; sem ele, são proporcionais).
  - Subset `woff2` variável (latin + pt-BR + `‹ › ← → −`), `wght` 400–700, ~17 KB
    (limite **≤ 40 KB**), em `static/fonts/` com `OFL.txt` ao lado. `make fonte`
    regera o arquivo a partir do TTF fixado no repositório do Google Fonts,
    com bytes idênticos.
  - URL literal com `?v=N` (`static.URLFonte`) no `@font-face` e no
    `<link rel="preload" as="font" crossorigin>`; `font-display: optional` (sem
    reflow durante os toques). Trocar o arquivo exige subir o `?v=`
    (`static/fonte_test.go` amarra o hash do conteúdo à versão).
- **Pilha**: `"Plus Jakarta Sans", ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif`.
- **Números**: `tabular-nums` em contadores, sequências e calendário (nada "dança" quando 9 vira 10).

| Papel | Classe | Tamanho | Peso |
|---|---|---|---|
| Título "Hoje" / saudação | `text-2xl lg:text-3xl` | 24 → 30 px | 700 |
| Título de página / mês | `text-xl` | 20 px | 700 |
| Rótulo de seção ("PARA HOJE") | `text-xs uppercase tracking-wide` | 12 px | 600 |
| Nome da atividade | `text-base` | 16 px | 600 |
| Corpo e **campos** | `text-base` | 16 px (sempre; evita zoom no iOS) | 400 |
| Meta / subtítulo do card | `text-sm` | 14 px | 500 |
| Selo, legenda, metadado | `text-xs` | 12 px (mínimo absoluto) | 600 |
| Número em destaque | `text-2xl`–`text-3xl tabular-nums` | 24–30 px | 700 |

## 5. Iconografia

- **Lucide** (lucide.dev), traço `stroke="currentColor"`, `stroke-width="2"`,
  pontas e junções arredondadas, `fill="none"`.
- **Licença: ISC** (com parte derivada do Feather, MIT). A ISC **exige manter o
  aviso de copyright e permissão**: commitar `internal/web/views/icones/LICENSE-lucide.txt`
  e fixar a versão num comentário de `icones.templ`.
- Só os ícones usados, copiados como componentes Templ (`templ IconeCheck(classe string)`),
  com `aria-hidden="true" focusable="false"`. Os atributos de apresentação do SVG
  são permitidos pela CSP.
- **Nada de emoji como ícone** (🔥 vira `flame` + texto).

| Ícone | Uso |
|---|---|
| `circle-check` · `list` · `circle-user` | abas Hoje · Atividades · Conta |
| `check` | feito, semana cumprida, botão de check |
| `plus` · `minus` · `ellipsis` | +1, −, mais valores |
| `chevron-left` · `chevron-right` · `arrow-left` · `x` | navegação de dia/mês, voltar, fechar |
| `flame` · `crown` | sequência, recorde |
| `contrast` (◐) | dia parcial |
| `pencil` · `archive` · `trash-2` | editar, arquivar, excluir |
| `wifi-off` | sem conexão |
| `download` | baixar meus dados |

## 6. Ícone do app

**Carimbo "C+✓"**: o "C" de CheckIn com o ✓ saindo pela abertura, em branco sobre
terracota **sólido** `#BD4919` (5,08:1). Sem gradiente, sem `id`/`<defs>` (colidem
entre SVGs inline), sem opacidades.

| Arquivo | Conteúdo | Uso |
|---|---|---|
| `static/img/icon.svg` (e `assets/icon.svg`) | "C+✓", cantos `rx=16` | logo na interface e no README |
| `static/img/favicon.svg` | **só o ✓**, traço 9/64 | aba do navegador (o "C+✓" vira borrão a 16 px) |
| `static/img/favicon-32.png` | o mesmo, PNG | reserva |
| `apple-touch-icon.png` (180), `icon-192.png`, `icon-512.png` | "C+✓" | iOS e manifest (`any`) |
| `icon-maskable-512.png` | "C+✓" em `scale(7)` centrado, fundo sangrando | manifest (`maskable`) |

```svg
<!-- icon.svg -->
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" fill="none">
  <rect width="64" height="64" rx="16" fill="#BD4919"/>
  <path d="M36.31 18.13 A15.5 15.5 0 1 0 42.02 42.87" stroke="#FFFFFF" stroke-width="5.6" stroke-linecap="round"/>
  <path d="M24 32.5 L30.5 38.5 L47.5 20.5" stroke="#FFFFFF" stroke-width="5.6" stroke-linecap="round" stroke-linejoin="round"/>
</svg>

<!-- favicon.svg: só o ✓, legível a 16 px -->
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" fill="none">
  <rect width="64" height="64" rx="16" fill="#BD4919"/>
  <path d="M17 33 L27 43 L47 22" stroke="#FFFFFF" stroke-width="9" stroke-linecap="round" stroke-linejoin="round"/>
</svg>

<!-- icon-maskable.svg (rasterizar em 512): glifo em scale(7), raio ≈ 155 px,
     dentro da zona segura (círculo de raio 204,8 px) com ≥ 50 px de folga -->
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" fill="none">
  <rect width="512" height="512" fill="#BD4919"/>
  <g transform="translate(32 32) scale(7)">
    <path d="M36.31 18.13 A15.5 15.5 0 1 0 42.02 42.87" stroke="#FFFFFF" stroke-width="5.6" stroke-linecap="round"/>
    <path d="M24 32.5 L30.5 38.5 L47.5 20.5" stroke="#FFFFFF" stroke-width="5.6" stroke-linecap="round" stroke-linejoin="round"/>
  </g>
</svg>
```

Os PNG são gerados uma vez e commitados. Manifest: `background_color` e
`theme_color` `#FAF7F1` (o splash fica claro também no modo escuro;
`background_color` só aceita uma cor).

## 7. Forma, elevação e espaço

- **Raios** (padrões do Tailwind): `rounded-lg` 8 px (célula do calendário) ·
  `rounded-xl` 12 px (botão, campo, chip) · `rounded-2xl` 16 px (cartão) ·
  `rounded-3xl` 24 px (topo da folha) · `rounded-full` (check, selo, barra).
- **Sombras**: claro com marrom-carvão translúcido (`shadow-cartao`, `shadow-flutuante`
  para aviso e barra inferior); escuro quase sem sombra, a hierarquia vem do
  degrau das superfícies (`#15120F` → `#211C19` → `#2E2924`) + fio superior.
- **Espaço**: múltiplos de 4 px. Celular `px-4` (16 px), `gap-3` entre cartões,
  cartão `p-4`. PC `max-w-3xl mx-auto`, cartão `lg:p-5`, controles na mesma linha.
- **Alvos**: tudo ≥ 44 px (`min-h-11`) em qualquer tela; check 56 px no celular
  (`size-14`) e 48 px no PC (`lg:size-12`).
- **Cor de destaque** da atividade (`--destaque`): a marca, ou a cor escolhida, que
  também põe uma faixa no card (§10).

## 8. Estados do calendário

Cada estado tem **forma e ícone próprios**; em escala de cinza continuam
distinguíveis (feito é escuro e cheio; parcial e não cumprido se separam pela
forma). A legenda usa os mesmos ícones. Cada dia é `<a class="dia" data-estado=…
aria-label="10 de dezembro, quarta-feira: feito, 2.000 de 2.000 ml">` numa `<table>`.

| Estado | Forma | Ícone | Cor |
|---|---|---|---|
| feito | quadrado preenchido | `check` | `sucesso` + `sobre-marca` |
| parcial | contorno 2 px + metade de baixo preenchida | `contrast` (◐) | `parcial` / `parcial-suave` / `parcial-texto` |
| não cumprido | fundo neutro | `minus` (−) | `pendente-suave` / `pendente-texto` |
| extra (feito em dia não exigido) | só contorno | `check` pequeno | `sucesso` / `sucesso-texto` |
| não programado / antes do início | só o número, peso normal | — | `texto-suave` |
| futuro | só o número, **sem link**, sem opacidade | — | `texto-suave` |
| hoje | anel externo (combina com os demais), `aria-current="date"` | — | `marca` |
| semana cumprida (X por semana) | ✓ numa 8ª coluna da linha | `check` | `sucesso-texto` |

### 8.1 Barras de Últimas semanas (#147)

O único gráfico do app (P4): em `/atividades/{id}/semanas`, uma `<ol class="barras">`
com até 8 semanas. Cada `<li>` tem o número visível ("7", `font-semibold`,
`tabular-nums`) sobre uma barra `aria-hidden` na **cor da atividade**
(`--destaque`), com a altura por `data-dias="0…7"` em CSS, **1 rem por dia**
(sem `style=`, a CSP proíbe; sem JS nem SVG). As barras dividem a largura por
igual (`grid-auto-columns: minmax(0, 1fr)`), até 2,5 rem cada; com menos de 8,
ocupam a largura toda. Linha de base `borda-forte`; abaixo, as datas das pontas
("26 out" e "20 dez") em `texto-secundario`. Nada de linha de tendência,
porcentagem, nota nem vermelho; o mesmo número está no texto ao lado.

O cartão da página e a faixa "Atividade arquivada" usam respiro lateral em px:
com texto a 200 % em 320 px, nenhuma palavra se parte e [Desarquivar] cabe.

## 9. Movimento

Personalidade: **carimbo tátil**. Resposta imediata, leve elasticidade, nada de espetáculo.

| Token | Valor | Uso |
|---|---|---|
| toque | 100 ms, `active:scale-[0.97]` (check `0.90`) | pressionar |
| cor | 150 ms | hover, foco, troca htmx (`.htmx-swapping`) |
| `--ease-padrao` | `cubic-bezier(0.2, 0, 0, 1)` | transições |
| `--ease-carimbo` | `cubic-bezier(0.34, 1.56, 0.64, 1)` | overshoot do carimbo |
| `animate-carimbo` | 380 ms, scale .84 → 1.09 → 1 | ✓ ao fechar o período (`[data-celebrar]`) |
| `animate-pulso` | 220 ms, scale 1 → 1.14 → 1 | número que acabou de mudar |
| `animate-entrar` | 260 ms, fade + 8 px | aviso entrando |
| troca de página | 150 ms, fade (`::view-transition-*`) | conteúdo entre páginas; cabeçalho e barra inferior parados |
| `aba-espera` | 700 ms, traço de 2 px que cresce e encolhe, após 400 ms | aba cuja página demora |

- Aba tocada: a marca (pill `marca-suave` + `marca-texto`) troca **na hora**, sem
  os 150 ms de cor, que ficam só para o hover (UX §5.7).
- Celebração **só** no fragmento que o servidor marcou com `data-celebrar`; nada
  inserido acima dos cards (não empurra os botões).
- Barra de progresso: a troca `outerHTML` cria um elemento novo, então não há
  transição de largura (e não precisa).
- `prefers-reduced-motion: reduce`: animações e transições em `0.01ms`
  (não `100ms`, que faria tudo animar) e `scale` de `:active` anulado. A troca de
  página fica em `no-preference`, porque o `*` do bloco `reduce` não alcança os
  `::view-transition-*`.

## 10. Cores por atividade (v1.1)

Desde a 1.1.0 (CI-30), cada atividade tem uma cor: um slug da paleta fechada
`domain.Cores`, gravado na coluna `cor`. Os templates põem `data-cor="<slug>"` no
card, na página da atividade e no conteúdo das folhas (`[⋯]` e editor de dia), e
o CSS estático troca os quatro `--destaque*` ali dentro.

| Slug | Nome | Base no claro | Base no escuro |
|---|---|---|---|
| `terracota` (padrão) | Terracota | `--cor-marca` | `--cor-marca` |
| `agua` | Água | `oklch(52% 0.11 240)` `#1870A1` | `oklch(74% 0.11 240)` `#65B4E9` |
| `indigo` | Índigo | `oklch(50% 0.17 274)` `#4954C2` | `oklch(71% 0.13 274)` `#899AF2` |
| `ameixa` | Ameixa | `oklch(48% 0.15 315)` `#7C3D96` | `oklch(72% 0.13 315)` `#C38ADC` |
| `framboesa` | Framboesa | `oklch(52% 0.18 355)` `#B12B6E` | `oklch(72% 0.15 355)` `#EC79A9` |
| `ocre` | Ocre | `oklch(52% 0.105 92)` `#7F6604` | `oklch(77% 0.13 92)` `#D2B145` |
| `turquesa` | Turquesa | `oklch(53% 0.09 205)` `#037A84` | `oklch(78% 0.105 205)` `#57CBD7` |
| `grafite` | Grafite | `oklch(45% 0.02 255)` `#4E5661` | `oklch(74% 0.02 255)` `#A3ACB8` |
| `esmeralda` | Esmeralda | `oklch(50% 0.094 175)` `#017460` | `oklch(72% 0.12 175)` `#39BDA0` |

- **Onde aparece**: barra de progresso, chip de valor rápido, selo de sequência,
  chama e coroa da página da atividade e uma **faixa** de 4 px à esquerda do card
  (o Sim/não não tem barra nem chip). Em `terracota` não há faixa: quem não
  escolhe cor vê o app como antes.
- **Onde não aparece**: foco, "hoje", links, botões primários e abas (marca);
  feito, parcial e erro (estados, §3.2). A barra completa segue verde. A cor
  ajuda a achar a atividade e nunca é a única informação: o nome está sempre ao lado.
- Quatro tokens por slug: `--destaque` (base), `-hover`, `-suave` (fundo do selo)
  e `-texto`, num bloco **claro e** num **escuro** (sem o escuro, `[data-cor]`
  traria as cores do claro).
- `esmeralda` tem matiz 175, a 21° de `--cor-sucesso` (154), para não parecer "feito".
- `static/cores_test.go` confere, nos 9 slugs e nos dois modos: texto sobre a base
  e sobre o hover, `-texto` sobre `-suave` e superfícies (≥ 4,5:1); base sobre
  superfícies, fundo e `-suave` (≥ 3:1); e os matizes a pelo menos 15° entre si e
  do sucesso. Mínimos obtidos: `sobre-marca` sobre a base, 4,96:1 no claro
  (`turquesa`; a marca dá 4,98:1) e 7,07:1 no escuro (`framboesa`).
- **Cor nova**: acrescentar o slug e o rótulo em `internal/domain/cor.go` e os dois
  blocos no `tailwind.css`. Não precisa de migração.

## 11. Tailwind v4

`static/css/tailwind.css` final (Tailwind v4.3.5 standalone). `--color-*: initial`
remove a paleta padrão (`stone-*`, `amber-*`, `white` deixam de existir) e obriga
o uso dos tokens; `@theme inline` faz a classe usar `var(--cor-…)` no ponto de
uso, então o escuro (e o `[data-cor]` do §10) funcionam sem `dark:` em cada
elemento.

```css
/* static/css/tailwind.css — CheckIn · design system "Caderno Vivo"
   Tailwind v4 standalone · CSP style-src 'self' (nenhum style="" nos templates)
   Tema: claro por padrão; escuro AUTOMÁTICO via prefers-color-scheme (sem cookie, sem data-tema). */
@import "tailwindcss" source(none);
@source "../../internal/web/views/**/*.templ";
@source "../js/app.js";

/* 0. Fonte auto-hospedada (CI-25). URL literal com ?v= (cache immutable);
   o <link rel="preload" ... crossorigin> usa EXATAMENTE a mesma URL. */
@font-face {
  font-family: "Plus Jakarta Sans";
  src: url("/static/fonts/plus-jakarta-sans.woff2?v=1") format("woff2");
  font-weight: 400 700;
  font-style: normal;
  font-display: optional;
  unicode-range: U+0020-007E, U+00A0-00FF, U+0152-0153, U+2013-2014, U+2018-201A,
    U+201C-201E, U+2022, U+2026, U+2039-203A, U+2190-2192, U+2212;
}

/* 1. Tokens semânticos. Claro = padrão. */
:root {
  color-scheme: light dark;

  --cor-fundo: oklch(97.6% 0.008 78);             /* #FAF7F1 */
  --cor-superficie: oklch(100% 0 0);              /* #FFFFFF */
  --cor-superficie-sutil: oklch(94.6% 0.011 75);  /* #F2ECE5 */
  --cor-borda: oklch(88.5% 0.012 75);             /* #DED8D1 decorativa */
  --cor-borda-forte: oklch(61% 0.015 70);         /* #89827A ≥3:1 */
  --cor-texto: oklch(22% 0.012 62);               /* #1F1915 */
  --cor-texto-secundario: oklch(44.5% 0.014 65);  /* #5A524C */
  --cor-texto-suave: oklch(51% 0.012 68);         /* #6B655F */

  --cor-marca: oklch(55.5% 0.16 40);              /* #BD4919 */
  --cor-marca-hover: oklch(49% 0.145 39);         /* #A13A12 */
  --cor-marca-suave: oklch(94.8% 0.025 48);       /* #FDE9E0 */
  --cor-marca-texto: oklch(46.5% 0.135 39);       /* #953713 */
  --cor-sobre-marca: oklch(99.2% 0.003 75);       /* #FEFCFA */

  --cor-sucesso: oklch(50.5% 0.118 154);          /* #187844 */
  --cor-sucesso-suave: oklch(94.8% 0.028 154);    /* #E0F4E5 */
  --cor-sucesso-texto: oklch(43.5% 0.105 154);    /* #0B6135 */
  --cor-sucesso-borda: oklch(83.5% 0.062 154);    /* #AAD5B7 decorativa */
  --cor-parcial: oklch(62% 0.13 76);              /* #B27901 */
  --cor-parcial-suave: oklch(95.5% 0.036 84);     /* #FCEFD5 */
  --cor-parcial-texto: oklch(47.5% 0.1 72);       /* #7E5104 */
  --cor-pendente-suave: oklch(94% 0.01 74);       /* #EFEAE4 */
  --cor-pendente-texto: oklch(48.5% 0.013 68);    /* #645E57 */
  --cor-perigo: oklch(52% 0.185 22);              /* #BC2534 */
  --cor-perigo-suave: oklch(95% 0.024 20);        /* #FEE9E8 */
  --cor-perigo-texto: oklch(46.5% 0.168 22);      /* #A31C2B */
  --cor-perigo-borda: oklch(84% 0.072 20);        /* #F6B8B7 decorativa */
  --cor-aviso: oklch(62.5% 0.14 62);              /* #C2710E */
  --cor-aviso-suave: oklch(95.2% 0.032 68);       /* #FEECD9 */
  --cor-aviso-texto: oklch(46.5% 0.112 58);       /* #864600 */
  --cor-aviso-borda: oklch(84.5% 0.075 64);       /* #EFC299 decorativa */

  /* Destaque: a marca, ou a cor da atividade dentro de [data-cor] (§1.1). */
  --destaque: var(--cor-marca);
  --destaque-hover: var(--cor-marca-hover);
  --destaque-suave: var(--cor-marca-suave);
  --destaque-texto: var(--cor-marca-texto);

  --sombra-cartao: 0 1px 2px oklch(22% 0.02 60 / 0.05), 0 4px 12px -4px oklch(22% 0.02 60 / 0.06);
  --sombra-flutuante: 0 8px 24px -6px oklch(22% 0.02 60 / 0.14), 0 2px 6px oklch(22% 0.02 60 / 0.06);
}

@media (prefers-color-scheme: dark) {
  :root {
    --cor-fundo: oklch(18.5% 0.008 62);           /* #15120F */
    --cor-superficie: oklch(23.2% 0.01 62);       /* #211C19 */
    --cor-superficie-sutil: oklch(28.5% 0.012 64);/* #2E2924 */
    --cor-borda: oklch(34% 0.012 64);             /* #3D3732 */
    --cor-borda-forte: oklch(56% 0.014 65);       /* #7A736C */
    --cor-texto: oklch(94.2% 0.007 78);           /* #EEEBE7 */
    --cor-texto-secundario: oklch(77.5% 0.01 74); /* #BAB5AF */
    --cor-texto-suave: oklch(67.5% 0.01 72);      /* #9B9690 */

    --cor-marca: oklch(71.5% 0.148 44);           /* #EE8150 */
    --cor-marca-hover: oklch(76.5% 0.135 46);     /* #F89666 */
    --cor-marca-suave: oklch(29.5% 0.048 42);     /* #412419 */
    --cor-marca-texto: oklch(79.5% 0.118 46);     /* #FBA47A */
    --cor-sobre-marca: oklch(18% 0.014 42);       /* #17100D texto ESCURO sobre preenchidos */

    --cor-sucesso: oklch(69.5% 0.135 154);        /* #4DB575 */
    --cor-sucesso-suave: oklch(28% 0.044 154);    /* #162F1F */
    --cor-sucesso-texto: oklch(79.5% 0.12 154);   /* #7AD399 */
    --cor-sucesso-borda: oklch(42% 0.072 154);    /* #2A583B */
    --cor-parcial: oklch(77% 0.135 80);           /* #E1AA40 */
    --cor-parcial-suave: oklch(29.5% 0.046 75);   /* #3A2910 */
    --cor-parcial-texto: oklch(83.5% 0.118 82);   /* #EFC16A */
    --cor-pendente-suave: oklch(27% 0.01 62);     /* #2A2522 */
    --cor-pendente-texto: oklch(72.5% 0.01 70);   /* #AAA5A0 */
    --cor-perigo: oklch(68% 0.172 22);            /* #F06567 */
    --cor-perigo-suave: oklch(28% 0.055 20);      /* #401D1D */
    --cor-perigo-texto: oklch(78.5% 0.118 22);    /* #FC9A97 */
    --cor-perigo-borda: oklch(44% 0.095 22);      /* #7F3A3A */
    --cor-aviso: oklch(75% 0.14 66);              /* #E99A3F */
    --cor-aviso-suave: oklch(29% 0.048 60);       /* #3D2511 */
    --cor-aviso-texto: oklch(83% 0.115 68);       /* #F9B972 */
    --cor-aviso-borda: oklch(45% 0.082 62);       /* #754A20 */

    --sombra-cartao: inset 0 1px 0 oklch(100% 0 0 / 0.04);
    --sombra-flutuante: 0 12px 28px -8px oklch(0% 0 0 / 0.55);
  }
}

/* 1.1 Cor por atividade (CI-30): data-cor no card, na página da atividade e nas
   folhas. Cada slug de domain.Cores tem o bloco claro E o escuro (sem o escuro,
   a cor clara vazaria). terracota = a marca. */
[data-cor="agua"] {
  --destaque: …; --destaque-hover: …; --destaque-suave: …; --destaque-texto: …;
}
/* … um bloco por slug; valores na tabela do §10 */

@media (prefers-color-scheme: dark) {
  [data-cor="agua"] { /* os mesmos quatro tokens */ }
  /* … */
}

/* 2. Ponte para utilitários. Raios: padrões do Tailwind (lg 8 · xl 12 · 2xl 16 · 3xl 24). */
@theme inline {
  --color-*: initial;
  --font-sans: "Plus Jakarta Sans", ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;

  --color-fundo: var(--cor-fundo);
  --color-superficie: var(--cor-superficie);
  --color-superficie-sutil: var(--cor-superficie-sutil);
  --color-borda: var(--cor-borda);
  --color-borda-forte: var(--cor-borda-forte);
  --color-texto: var(--cor-texto);
  --color-texto-secundario: var(--cor-texto-secundario);
  --color-texto-suave: var(--cor-texto-suave);

  --color-marca: var(--cor-marca);
  --color-marca-hover: var(--cor-marca-hover);
  --color-marca-suave: var(--cor-marca-suave);
  --color-marca-texto: var(--cor-marca-texto);
  --color-sobre-marca: var(--cor-sobre-marca);

  --color-sucesso: var(--cor-sucesso);
  --color-sucesso-suave: var(--cor-sucesso-suave);
  --color-sucesso-texto: var(--cor-sucesso-texto);
  --color-sucesso-borda: var(--cor-sucesso-borda);
  --color-parcial: var(--cor-parcial);
  --color-parcial-suave: var(--cor-parcial-suave);
  --color-parcial-texto: var(--cor-parcial-texto);
  --color-pendente-suave: var(--cor-pendente-suave);
  --color-pendente-texto: var(--cor-pendente-texto);
  --color-perigo: var(--cor-perigo);
  --color-perigo-suave: var(--cor-perigo-suave);
  --color-perigo-texto: var(--cor-perigo-texto);
  --color-perigo-borda: var(--cor-perigo-borda);
  --color-aviso: var(--cor-aviso);
  --color-aviso-suave: var(--cor-aviso-suave);
  --color-aviso-texto: var(--cor-aviso-texto);
  --color-aviso-borda: var(--cor-aviso-borda);

  --color-destaque: var(--destaque);
  --color-destaque-hover: var(--destaque-hover);
  --color-destaque-suave: var(--destaque-suave);
  --color-destaque-texto: var(--destaque-texto);

  --shadow-cartao: var(--sombra-cartao);
  --shadow-flutuante: var(--sombra-flutuante);

  --ease-padrao: cubic-bezier(0.2, 0, 0, 1);
  --ease-carimbo: cubic-bezier(0.34, 1.56, 0.64, 1);
  --animate-carimbo: carimbo 380ms var(--ease-carimbo);
  --animate-pulso: pulso 220ms var(--ease-carimbo);
  --animate-entrar: entrar 260ms var(--ease-padrao);

  @keyframes carimbo { 0% { scale: 0.84; } 55% { scale: 1.09; } 100% { scale: 1; } }
  @keyframes pulso { 0%, 100% { scale: 1; } 45% { scale: 1.14; } }
  @keyframes entrar { from { opacity: 0; translate: 0 8px; } to { opacity: 1; translate: 0 0; } }
}

/* 3. Base */
@layer base {
  html { -webkit-tap-highlight-color: transparent; }
  body { @apply bg-fundo font-sans text-base text-texto antialiased; }
  :focus-visible { outline: 2px solid var(--cor-marca); outline-offset: 2px; }
  .htmx-swapping { opacity: 0; transition: opacity 150ms ease-out; }
}

/* 4. Componentes (usados pelos componentes Templ) */
@layer components {
  .cartao { @apply rounded-2xl border border-borda bg-superficie p-4 shadow-cartao lg:p-5; }

  .botao {
    @apply inline-flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded-xl px-4
      text-base font-semibold transition-colors duration-150
      active:scale-[0.97] disabled:pointer-events-none disabled:opacity-50
      aria-disabled:pointer-events-none aria-disabled:opacity-50;
  }
  .botao-primario   { @apply bg-marca text-sobre-marca hover:bg-marca-hover; }
  .botao-secundario { @apply border border-borda-forte bg-superficie text-texto hover:bg-superficie-sutil; }
  .botao-perigo     { @apply bg-perigo text-sobre-marca; }
  .botao-fantasma   { @apply text-marca-texto hover:bg-marca-suave; }

  /* Sim/não: <button aria-pressed> com rótulo ESTÁVEL ("Academia feita hoje") */
  .botao-checkin {
    @apply grid size-14 shrink-0 cursor-pointer place-items-center rounded-full border-2 border-borda-forte
      bg-superficie text-texto-suave transition-colors duration-150 active:scale-90 lg:size-12;
  }
  .botao-checkin[aria-pressed="true"] { @apply border-sucesso bg-sucesso text-sobre-marca; }

  /* Valor rápido: rótulo livre vindo da atividade ("+250 ml", "+5", "+0,5 h") */
  .chip-rapido {
    @apply inline-flex min-h-11 min-w-11 cursor-pointer items-center justify-center whitespace-nowrap rounded-xl
      border border-borda bg-superficie-sutil px-3 text-sm font-semibold tabular-nums text-texto
      transition-colors duration-150 hover:border-destaque hover:bg-destaque-suave hover:text-destaque-texto active:scale-95;
  }
  .chip-rapido-primario { @apply border-destaque bg-destaque text-sobre-marca hover:bg-destaque-hover hover:text-sobre-marca; }

  .campo {
    @apply block w-full rounded-xl border border-borda-forte bg-superficie px-3.5 py-2.5 text-base text-texto
      placeholder:text-texto-suave focus-visible:border-marca aria-invalid:border-perigo;
  }

  .selo { @apply inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-semibold tabular-nums; }
  .selo-sucesso  { @apply bg-sucesso-suave text-sucesso-texto; }
  .selo-parcial  { @apply bg-parcial-suave text-parcial-texto; }
  .selo-pendente { @apply bg-pendente-suave text-pendente-texto; }
  .selo-marca    { @apply bg-destaque-suave text-destaque-texto; }

  /* <progress aria-hidden="true">. Regras -webkit- e -moz- SEPARADAS: um seletor
     inválido derruba a regra inteira, então não podem ser agrupadas. */
  .barra-progresso { @apply block h-2 w-full appearance-none overflow-hidden rounded-full border-0 bg-superficie-sutil; }
  .barra-progresso::-webkit-progress-bar { background: var(--cor-superficie-sutil); border-radius: 9999px; }
  .barra-progresso::-webkit-progress-value { background: var(--destaque); border-radius: 9999px; }
  .barra-progresso::-moz-progress-bar { background: var(--destaque); border-radius: 9999px; }
  .barra-progresso[data-estado="feito"]::-webkit-progress-value { background: var(--cor-sucesso); }
  .barra-progresso[data-estado="feito"]::-moz-progress-bar { background: var(--cor-sucesso); }

  /* Calendário: forma + ícone por estado (seção 8) */
  .dia {
    @apply relative flex aspect-square min-h-11 flex-col items-center justify-center gap-0.5 rounded-lg
      border-2 border-transparent text-sm font-semibold tabular-nums text-texto;
  }
  .dia[data-estado="feito"]          { @apply border-sucesso bg-sucesso text-sobre-marca; }
  .dia[data-estado="parcial"]        { @apply border-parcial text-parcial-texto;
                                       background: linear-gradient(to top, var(--cor-parcial-suave) 50%, var(--cor-superficie) 50%); }
  .dia[data-estado="nao-cumprido"]   { @apply bg-pendente-suave text-pendente-texto; }
  .dia[data-estado="extra"]          { @apply border-sucesso text-sucesso-texto; }
  .dia[data-estado="nao-programado"] { @apply font-normal text-texto-suave; }
  .dia[data-estado="futuro"]         { @apply font-normal text-texto-suave; }
  .dia[aria-current="date"]          { box-shadow: 0 0 0 2px var(--cor-superficie), 0 0 0 4px var(--cor-marca); }
}

/* 5. Celebração serena: só no fragmento marcado pelo servidor */
[data-celebrar] .botao-checkin,
[data-celebrar] .chip-rapido-primario { animation: var(--animate-carimbo); }
.pulso-numero { display: inline-block; animation: var(--animate-pulso); }
.aviso-entrar { animation: var(--animate-entrar); }

@media (prefers-reduced-motion: reduce) {
  *, ::before, ::after {
    animation-duration: 0.01ms !important;
    animation-iteration-count: 1 !important;
    transition-duration: 0.01ms !important;
    scroll-behavior: auto !important;
  }
  .botao:active, .botao-checkin:active, .chip-rapido:active { scale: none; }
}
```

`<head>` correspondente (`layout.templ`):

```html
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover"/>
<meta name="theme-color" content="#FAF7F1" media="(prefers-color-scheme: light)"/>
<meta name="theme-color" content="#15120F" media="(prefers-color-scheme: dark)"/>
<link rel="icon" href={ static.URL("img/favicon.svg") } type="image/svg+xml"/>
<link rel="icon" href={ static.URL("img/favicon-32.png") } sizes="32x32" type="image/png"/>
<link rel="apple-touch-icon" href={ static.URL("img/apple-touch-icon.png") }/>
<link rel="manifest" href="/manifest.webmanifest"/>
<link rel="preload" href={ static.URLFonte } as="font" type="font/woff2" crossorigin="anonymous"/>
```

## 12. Regras de CSP

A CSP atual é `default-src 'self'; script-src 'self'; style-src 'self'; …`
([ARQUITETURA.md](ARQUITETURA.md#segurança)). Consequências para o visual:

1. **Nenhum `style=""`** nos templates (teste renderiza as páginas e procura `style=`).
   Estado visual vai em **atributos** (`data-estado`, `aria-pressed`,
   `aria-current`, `aria-invalid`) estilizados no CSS.
2. **Progresso** com `<progress value max>` nativo ou N `<span>` com classes
   (barra segmentada); anel, se existir, é SVG com `stroke-dashoffset` como
   **atributo**. Nunca `width: 60%` inline.
3. **Tema** só por `@media (prefers-color-scheme)`: sem `data-tema`, sem cookie,
   sem script anti-flash.
4. **Nada de `<script>` inline**, `hx-on`, filtros em `hx-trigger` ou `js:` em
   `hx-vals` (dependem de `eval`; `allowEval: false`). Comportamento extra em `static/js/app.js`.
5. **Ícones** como SVG inline em componentes Templ (atributos de apresentação são
   permitidos); nada de `<defs>`/`id` compartilhado entre SVGs.
6. **Fonte e imagens** servidas pelo próprio app (`font-src`/`img-src` caem em
   `'self'`); `manifest-src` e `worker-src` também já cobertos por `default-src 'self'`.
7. **Cor por atividade** (§10) via `data-cor` e CSS estático, nunca `style="--destaque: …"`.

## 13. Protótipo

[design/prototipo.html](design/prototipo.html) aplica os tokens deste
documento às telas de [UX.md](UX.md), no celular e no PC, claro e escuro. É uma
página estática de referência (pode ter um botão de alternar tema só para
demonstração); não é servida pelo app nem entra no binário.
