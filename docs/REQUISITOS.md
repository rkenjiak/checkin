# Requisitos do CheckIn

> **Status: rascunho em validação** (15/12/2026). Este documento manda no que
> será construído; [ARQUITETURA.md](ARQUITETURA.md) diz *como*. Mudanças aqui
> entram por PR, como código.

Legenda de cada item:

- ✅ **Confirmado**: decidido por você.
- 🔶 **Suposição**: decidido por mim (no esqueleto ou neste rascunho). Vale até você dizer o contrário.
- ❓ **Em aberto**: precisa de resposta antes de implementar. Lista completa na [seção 9](#9-questões-em-aberto).

## 1. Visão

Um app simples para registrar **check-ins** em atividades que a pessoa quer
manter como hábito (academia, corrida, beber água, estudar para concurso...) e
ver se está cumprindo as metas. Uso principal no **celular**.

## 2. Usuários e contexto

| | | |
|---|---|---|
| Quem usa | Poucas pessoas (família/amigos), cada uma vê **só os próprios dados** | ✅ |
| Onde usa | Principalmente no celular, como app instalado (PWA) | ✅ |
| Acesso | Login com Google; lista de e-mails autorizados (`ALLOWED_EMAILS`) | 🔶 |
| Idioma | Português (Brasil) | ✅ (brief) |

## 3. Glossário

- **Atividade**: algo que a pessoa quer acompanhar. Ex.: "Beber água".
- **Categoria**: agrupamento de atividades (ex.: Saúde, Estudos). ❓ ver Q1.
- **Tipo de registro**: como um check-in é medido (sim/não, contagem, quantidade).
- **Check-in**: um registro de que a atividade foi feita, numa data, com um valor.
- **Meta**: quanto se espera em cada período (ex.: 2 L por dia, 4 vezes por semana).
- **Período**: a janela em que a meta é avaliada (dia ou semana).
- **Sequência (streak)**: quantos períodos seguidos a meta foi cumprida.

## 4. Escopo

### MVP (versão 1.0)

1. Cadastro de atividades com tipo de registro e meta configuráveis (RF-02 a RF-04)
2. Check-in rápido do dia (RF-05, RF-06)
3. Progresso do período e sequência (RF-07) ✅
4. Histórico/calendário com correção de dias anteriores (RF-08) ✅
5. Uso no celular como app: PWA (RF-09) ✅

### Fora do MVP (talvez depois)

- Lembretes/notificações (push ou e-mail): ✅ fora do MVP
- Compartilhar progresso, grupos e rankings: ✅ fora (cada um vê só o seu)
- Nota/observação no check-in: 🔶 fora do MVP (não foi escolhida como essencial)
- Funcionar offline com sincronização posterior: 🔶 fora (ver Q8)
- Exportar dados (CSV/JSON), integrações (Strava, Google Fit), app nativo: 🔶 fora

## 5. Requisitos funcionais

### RF-01 Conta e acesso

- Entrar com conta Google; o primeiro login cria o usuário. 🔶
- Cada usuário só vê, altera e exclui os próprios dados. ✅
- Só entram os e-mails autorizados pelo administrador (`ALLOWED_EMAILS`). 🔶
- Sair encerra a sessão; a sessão dura 30 dias. 🔶

### RF-02 Atividades

- Criar, editar e listar atividades. ✅ (no esqueleto)
- Campos: nome (obrigatório, até 60 caracteres), descrição opcional, categoria,
  tipo de registro, unidade (quando houver) e meta. 🔶
- Nome único por usuário, sem diferenciar maiúsculas. 🔶
- **Arquivar** em vez de excluir quando já há check-ins (sai da tela "Hoje" mas
  mantém o histórico); excluir de vez só com confirmação. 🔶 (Q4)
- Ordem manual das atividades na tela "Hoje". ❓ (Q5)

### RF-03 Tipo de registro configurável ✅

Cada atividade usa um tipo:

| Tipo | Check-in registra | Exemplo |
|---|---|---|
| **Sim/não** | que fez naquele dia (no máximo 1 por dia) | Academia, estudar |
| **Contagem** | +1 a cada toque; o dia soma os toques | Copos de água |
| **Quantidade** | um número numa unidade; o dia soma os valores | Correr 5 km, estudar 90 min |

- Unidades sugeridas para "Quantidade": km, min, h, ml, L, páginas, ou texto livre. 🔶
- Mudar o tipo de uma atividade que já tem check-ins: proibido (crie outra). 🔶 (Q6)
- **Categorias**: ❓ (Q1) — se forem *modelos prontos* (ex.: "Hidratação" já vem como
  Quantidade em ml com meta de 2 L/dia) ou *agrupamento* das atividades na tela.

### RF-04 Meta configurável ✅

Modos de meta, combináveis com qualquer tipo:

| Modo | Significa | Exemplo |
|---|---|---|
| **Diária** | atingir um valor todo dia | 2000 ml/dia; sim/não todo dia |
| **X por semana** | atingir o valor em X dias da semana, quaisquer | Academia 4x/semana |
| **Dias fixos** | cumprir em dias da semana escolhidos; os outros não contam | Corrida seg/qua/sex |
| **Sem meta** | só registrar | Leitura livre |

- Para Contagem/Quantidade, um dia "conta como feito" quando a soma do dia
  atinge o valor diário (ex.: 8 copos). 🔶
- Mudar a meta não reescreve o passado: períodos antigos são avaliados com a meta
  que valia na época. 🔶 (Q7, impacta o modelo de dados)
- Meta mensal ou "X por mês": ❓ (Q3)

### RF-05 Tela "Hoje" 🔶

Tela inicial no celular: as atividades com meta para hoje, cada uma com a ação
de check-in a um toque e o progresso do dia/semana. As que não valem para hoje
(dia fixo que não é hoje, meta semanal já batida) aparecem recolhidas no fim.

### RF-06 Registrar check-in

- Sim/não: um toque marca; outro toque desfaz. 🔶
- Contagem: botão "+1"; dá para desfazer o último. 🔶
- Quantidade: campo numérico com a unidade; valores rápidos sugeridos (ex.: 250 ml). 🔶
- Não é permitido check-in em data futura. 🔶

### RF-07 Progresso e sequência ✅

- Mostrar o progresso do período atual: "1,2 L de 2 L hoje", "3 de 4 nesta semana". 🔶
- Mostrar a sequência atual e a melhor sequência de cada atividade. ✅
- Regra da sequência por modo de meta: 🔶 (Q2)
  - Diária: dias seguidos com a meta cumprida.
  - X por semana: semanas seguidas com a meta cumprida.
  - Dias fixos: dias *programados* seguidos cumpridos (os outros dias não quebram).
  - Sem meta: dias seguidos com pelo menos um check-in.
- O período corrente ainda não cumprido não quebra a sequência até terminar. 🔶

### RF-08 Histórico e calendário ✅

- Calendário mensal por atividade, mostrando os dias cumpridos, parciais e não cumpridos. 🔶
- Tocar num dia passado permite registrar, corrigir ou apagar check-ins
  (para quando a pessoa esqueceu de marcar). ✅
- Até quanto tempo para trás dá para corrigir: ❓ (Q9)

### RF-09 Uso no celular (PWA) ✅

- Instalável na tela inicial (manifest, ícones, tela cheia). ✅
- Layout pensado primeiro para celular, com alvos de toque grandes. 🔶
- Sem conexão: mostra aviso; não registra offline no MVP. 🔶 (Q8)

## 6. Regras de negócio

| Id | Regra | Status |
|---|---|---|
| RN-01 | O "dia" de um check-in é a data no fuso `America/Sao_Paulo` | 🔶 (brief); ❓ Q10 |
| RN-02 | A semana começa na **segunda-feira** | 🔶 (Q2) |
| RN-03 | Sim/não: no máximo 1 check-in por atividade por dia | 🔶 |
| RN-04 | Contagem/Quantidade: vários check-ins por dia, somados | 🔶 |
| RN-05 | Nada de check-in no futuro | 🔶 |
| RN-06 | Limite de 100 atividades por usuário (proteção contra abuso) | 🔶 |
| RN-07 | Nome de atividade único por usuário | 🔶 |

## 7. Requisitos não funcionais

| Id | Requisito | Status |
|---|---|---|
| RNF-01 | Simplicidade: roda local com um comando, binário único | ✅ (brief) |
| RNF-02 | Deploy barato: Vercel (Container) com banco Turso/libSQL; SQLite em arquivo segue em dev e em Docker/VPS | ✅ |
| RNF-03 | Interface, mensagens e código em português | ✅ (brief) |
| RNF-04 | Check-in em menos de 1 s no celular em 4G; servidor < 200 ms por página | 🔶 |
| RNF-05 | Segurança: login obrigatório em produção, CSRF, cookies seguros, CSP | ✅ (brief) |
| RNF-06 | Privacidade: guardar só e-mail, nome e os dados de atividades | 🔶 |
| RNF-07 | Backup simples (backups do Turso ou `turso db shell <db> .dump`) | 🔶 |
| RNF-08 | Acessível: contraste, rótulos, uso por teclado/leitor de tela | 🔶 |
| RNF-09 | Formulários funcionam sem JavaScript (o PWA melhora, não é obrigatório) | 🔶 |

## 8. Impacto no que já foi construído

O esqueleto (ainda não lançado; em [Não lançado] no CHANGELOG) foi feito antes
deste documento. O que muda:

| No esqueleto | Requisito | Ação |
|---|---|---|
| Frequência só `DIARIA`/`SEMANAL` + meta em "vezes" | RF-03, RF-04 | Trocar por tipo de registro + modo de meta + dias da semana + unidade |
| Sem categoria | RF-03 / Q1 | Adicionar depois da resposta da Q1 |
| Excluir apaga a atividade | RF-02 | Arquivar quando houver check-ins |
| Lista de atividades como tela inicial | RF-05 | Tela "Hoje" vira a inicial; a lista vai para "Gerenciar atividades" |
| SQLite em arquivo, deploy em VPS/Fly.io | RNF-02 | Turso + Vercel (branch `feature/deploy-vercel-turso`) |
| Login Google, isolamento por usuário, stack, CI | RF-01, RNF | Mantém |

Como nenhuma versão foi lançada, a migração inicial ainda pode ser reescrita;
depois da primeira release, só migrações novas.

### Roadmap proposto 🔶

| Versão | Entrega |
|---|---|
| 0.1.0 | Esqueleto + este documento aprovado |
| 0.2.0 | Atividade configurável: tipo, unidade, meta, categoria, arquivar |
| 0.3.0 | Tela "Hoje" + check-in rápido |
| 0.4.0 | Progresso e sequência |
| 0.5.0 | Histórico/calendário + correção retroativa |
| 0.6.0 | PWA instalável, mobile-first |
| 1.0.0 | MVP completo e em uso por algumas semanas |

## 9. Questões em aberto

Responda nos comentários do PR (ou edite direto); cada resposta vira ✅.

1. **Categorias**: são *modelos prontos* (ex.: "Hidratação" já vem como Quantidade/ml/2 L por dia)
   ou só um *agrupamento* para organizar a tela? Fixas ou cada pessoa cria as suas?
2. **Sequência e semana**: as regras de sequência do RF-07 fazem sentido? Semana de segunda a domingo?
3. **Meta mensal** ("ler 2 livros por mês", "X vezes por mês") é necessária no MVP?
4. **Excluir vs. arquivar**: ok arquivar quando há histórico e só excluir com confirmação extra?
5. **Ordem na tela "Hoje"**: ordem manual (arrastar), alfabética ou por categoria?
6. **Mudar o tipo** de uma atividade com check-ins: proibir (criar outra) está ok?
7. **Mudar a meta**: o passado deve ser avaliado com a meta antiga (mais correto, um pouco mais complexo)
   ou com a atual (mais simples)?
8. **Offline**: precisa marcar check-in sem internet (ex.: academia sem sinal)? Isso aumenta bastante a complexidade.
9. **Correção retroativa**: qualquer data passada ou só os últimos N dias?
10. **Fuso**: todos os usuários estão no horário de Brasília, ou o fuso deve ser por usuário?
11. **Acesso**: só login Google está bom para as pessoas que vão usar?
