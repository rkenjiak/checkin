# Changelog

Todas as mudanças relevantes deste projeto ficam registradas aqui.

O formato segue o [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/) e o
projeto usa [Versionamento Semântico](https://semver.org/lang/pt-BR/). A partir da
`1.0.0`, só uma versão maior quebra compatibilidade; nas `0.x.y`, qualquer versão
menor podia quebrar.

Cada PR para `develop` acrescenta uma linha em **[Não lançado]**, na seção certa
(Adicionado, Modificado, Descontinuado, Removido, Corrigido, Segurança). Na
release, `make release versao=x.y.z` transforma essa seção na versão nova.
Detalhes em [docs/FLUXO_GIT.md](docs/FLUXO_GIT.md).

## [Não lançado]

## [1.3.0] - 2026-12-25

### Adicionado

- **Resumo da semana**: em Atividades, uma página mostra como foi a semana em todas as atividades, uma linha para cada ("5 de 7 dias", "2 de 3 dias programados · 1 extra", "3 de 3 na semana ✓", "4 dias com registro · 96 páginas"), com a meta que valia na época. As setas mudam de semana; a semana atual conta só até hoje.
- **Total do mês na página da atividade**: em atividades de contagem ou quantidade, abaixo do calendário aparece o total do mês exibido e a média nos dias com registro ("38,5 km no mês · média de 4,3 km em 9 dias").

- **Últimas semanas da atividade**: na página da atividade, depois de 4 semanas completas de registros, uma linha leva a uma página com os dias com registro em cada uma das últimas 8 semanas (em barras, com o número em cada uma), quantas vezes a meta foi cumprida ("Meta cumprida em 38 de 56 dias") e, em contagem e quantidade, o total e a média das últimas 4 semanas e das 4 anteriores. Só números para comparar: o app não diz se melhorou ou piorou.
- **Ir direto a um mês no calendário**: na página da atividade, toque no nome do mês para escolher outro mês ou ano (o mesmo mês do ano passado fica a 3 toques). Fora do mês atual, "Ir para dezembro" volta para ele em um toque. O voltar do aparelho passa pelos meses que você viu.

### Modificado

- **Cancelar volta para onde você estava**: ao cancelar uma atividade nova ou uma edição, você volta para a tela de onde veio, no mesmo dia da Hoje, no mesmo mês do calendário e no mesmo ponto da página. Antes, cancelar uma atividade nova levava sempre para Atividades. Em navegadores antigos continua assim.
- **Excluir volta para onde você abriu a atividade**: se foi pela Hoje, volta para a Hoje; se foi por Atividades, para Atividades, com o aviso de que ela foi excluída. Em navegadores antigos, vai sempre para Atividades.

### Corrigido

- **[Desarquivar] cabe na faixa com texto grande**: com o texto do sistema em 200 % numa tela de 320 px, o botão saía da faixa "Atividade arquivada".
- **Nome do mês no calendário com texto grande**: em telas estreitas com texto ampliado, o nome do mês não sai mais da tela nem cria rolagem para o lado.

- **Voltar não reabre mais o formulário**: depois de cancelar, salvar, arquivar ou excluir uma atividade, o voltar do aparelho ou do navegador não mostra de novo o formulário que você acabou de deixar. Experimentar vários modelos prontos também não acumula telas para voltar.
- **Voltar não repete telas**: depois de salvar ou arquivar, a mesma tela não aparece duas vezes ao voltar, e depois de excluir você não chega mais à página da atividade que não existe. Em navegadores antigos isso ainda pode acontecer.
- **Voltar mostra os dados atualizados**: ao registrar na página de uma atividade e voltar para a Hoje, ela já aparece com o registro novo.

## [1.2.0] - 2026-12-23

### Adicionado

- **Baixar meus dados**: na Conta, um toque baixa um arquivo com tudo o que o CheckIn guarda sobre você: sua conta, as atividades (também as arquivadas), as metas que você já teve, todos os check-ins e as conexões com assistentes. As chaves de conexão não vão no arquivo. Ele tem dados pessoais: guarde num lugar seguro.

### Modificado

- **Cabeçalho da Hoje mais alinhado**: no celular, as setas `‹ ›` acompanham as bordas dos cards; no computador, ficam juntas, com o título e a data logo ao lado. O tamanho da área de toque continua o mesmo, e as setas seguem paradas ao trocar de dia.

### Corrigido

- **Os cards da Hoje não saem mais do lugar quando você registra**: marcar, somar, subtrair ou desfazer não empurra mais os cards de baixo, em hoje e nos dias passados. Dá para registrar vários seguidos sem errar o próximo. Para isso, a sequência agora fica ao lado da barra ou do progresso, e a dica ("faça hoje para manter") ganhou uma linha só dela.
- **Com letra grande, o botão de marcar não cobre mais a sequência**: quando não cabe ao lado do texto, ele desce para a linha de baixo, e o nome da atividade não se parte mais em pedaços.

## [1.1.0] - 2026-12-22

### Adicionado

- **Cor por atividade**: escolha uma entre 9 cores ao criar ou editar uma atividade e ache cada uma mais rápido na Hoje. A cor aparece numa faixa no card, na barra de progresso, no botão de valor rápido e na sequência, no claro e no escuro. Quem não escolher continua vendo tudo como antes; o verde segue sendo só do que está feito.

### Corrigido

- **As setas `‹ ›` da Hoje não saem mais do lugar** ao trocar de dia: dá para tocar várias vezes seguidas sem mirar de novo. Nos dias passados, o título agora é curto ("Ontem", "Há 3 dias"), com a data completa logo abaixo, e com letra grande as palavras não se partem mais ao meio.
- **"2 de 5 feitas" agora fica ao lado de "Para hoje"**, a lista que ele conta, em vez de no topo da tela.
- **Ao editar um dia passado, a tela Hoje não fala mais de hoje**: as seções viram "Para este dia" e "Fora deste dia", e os cards não mostram mais "Comece hoje", "faça hoje para manter" nem "faltam 2 até domingo" ao lado do botão que registra em outra data. A sequência continua aparecendo.
- **Ao editar um dia da semana ou do mês anterior, o card não diz mais "nesta semana" nem "neste mês"**: agora aparece "2 de 3 na semana" e "9 dias no mês", porque a contagem é do período daquele dia.

## [1.0.0] - 2026-12-22

### Adicionado

- **CheckIn 1.0**: a primeira versão completa. Registre seus hábitos com um toque, com a meta que fizer sentido para cada um (por dia, por semana, em dias fixos ou sem meta), acompanhe sequência, recorde e calendário, e corrija qualquer dia que ficou para trás. Funciona no celular, instalado como app, e no computador, e um assistente de IA pode consultar e registrar por você. Quem já usa não precisa fazer nada: seus dados e conexões continuam como estão.

### Modificado

- **Trocar de aba responde na hora**: ao tocar em Hoje, Atividades ou Conta, a aba já aparece marcada, sem esperar a página carregar. Se demorar, um traço discreto na aba mostra que o app está trabalhando, e as páginas agora trocam com uma transição suave, com o cabeçalho e a barra de baixo parados. Quem prefere menos movimento no aparelho continua sem a transição.

## [0.7.1] - 2026-12-22

### Corrigido

- Corrigir um dia com os **valores rápidos** não troca mais o número digitado: se o "Total do dia" tem algo que o app não aceita (como "1.000" ou "5,255"), tocar em "+250 ml" mantém o que você escreveu, mostra o que ajustar e volta ao campo. Antes, "1.000" virava "251" sem avisar.
- Abrir o app depois de um tempo sem uso não mostra mais uma página de erro quando o banco de dados falha por um instante: o app tenta se conectar de novo por alguns segundos antes de desistir.
- **Uma falha no login do Google não derruba mais o app**: quem já entrou continua usando o CheckIn, os assistentes de IA seguem conectados, e quem tenta entrar vê "Não deu para entrar. Tente de novo." em cerca de 10 segundos, no máximo. Se o banco de dados parar de responder, o app também desiste depois de alguns segundos em vez de ficar esperando sem fim.

## [0.7.0] - 2026-12-18

### Adicionado

- **Sem internet**: o app instalado agora abre a página "Você está sem internet." com [Tentar de novo] quando não há conexão, em vez da tela de erro do navegador, e recarrega sozinho quando a rede volta. Uma faixa no topo avisa quando a conexão cai ("Conexão de volta." ao voltar), e um check-in que não chegou ao servidor mostra "Sem conexão. Tente de novo." sem mudar o card. Nenhuma página com seus dados fica guardada no aparelho, e sair limpa o que o navegador tinha em cache.

### Modificado

- **Acessibilidade revisada em todas as telas** (claro e escuro): no calendário da atividade, as setas do teclado andam entre os dias (Home/End na semana, PageUp/PageDown entre meses) e o leitor de tela ouve o nome de cada dia da semana; o item focado com Tab não fica mais escondido atrás da barra inferior; com zoom ou texto grande do sistema, títulos e listas não quebram letra a letra e os números e opções descem de linha em vez de sair da tela. Resultado e roteiro em [docs/ACESSIBILIDADE.md](docs/ACESSIBILIDADE.md).
- **Novidades** mostra aberta só a versão mais recente; as anteriores ficam em "Ver versões anteriores", que abre e fecha com toque ou teclado.
- **Fonte Plus Jakarta Sans** em todo o app, servida pelo próprio CheckIn (sem depender de serviço externo) e com números de largura fixa, para que contadores e sequências não "dancem" quando 9 vira 10. Na primeira visita, se a fonte não chegar a tempo, a página fica com a fonte do sistema até a próxima, sem trocar de letra no meio do uso.

### Corrigido

- Tirar de uma contagem ou quantidade num dia ainda sem registro (o "−" na Hoje ou o "tira 1 copo" do assistente) volta a responder tão rápido quanto os outros registros: deixou de fazer uma consulta a mais ao banco.

## [0.6.0] - 2026-12-18

### Adicionado

- **Assistentes de IA** na Conta: em "Assistentes de IA ›", crie uma chave de conexão com um nome, o que o assistente pode fazer ("Consultar e registrar" ou "Só consultar") e a validade (90 dias, 1 ano ou sem vencimento). O endereço e a chave aparecem uma única vez, com [Copiar]; recarregar a página não os mostra de novo. A lista mostra cada conexão com o final da chave, a permissão, quando foi criada, o último uso e a validade, e [Desconectar] corta o acesso do assistente em até 1 minuto, sem mexer nos seus check-ins. Até 5 conexões ativas por pessoa; quem sai da lista de e-mails autorizados perde as chaves.
- **Assistentes de IA consultam o CheckIn**: com a chave, um assistente compatível com MCP conecta no endereço `/mcp` e pode ver um dia (o que falta hoje, como foi ontem), listar suas atividades e ver o histórico de até 31 dias, com datas, totais, situação e sequência calculados pelo app no horário de Brasília e num tom sem culpa. Sem a chave, ou com chave vencida, desconectada ou de quem saiu da lista de e-mails autorizados, o acesso é recusado; a sessão do navegador nunca vale ali.
- **Assistentes de IA registram check-ins**: com uma chave "Consultar e registrar", o assistente marca um Sim/não, soma ou tira de uma contagem ou quantidade ("bebi 500 ml", "tira 1 copo") e corrige o total de um dia, de 2000 até hoje (inclusive zerar), com a mesma regra do app para números (até 2 casas decimais, sem arredondar). Cada registro volta com o total anterior e o novo, o progresso como na Hoje, a sequência e a celebração serena quando fecha o dia, a semana ou bate o recorde. Uma chave "Só consultar" não registra. Se o assistente fizer pedidos demais em pouco tempo, ele recebe um aviso para esperar alguns segundos.

## [0.5.0] - 2026-12-17

### Adicionado

- **Últimos 7 dias na Hoje**: as setas ‹ › ao lado do título levam aos dias anteriores, até uma semana atrás, para corrigir o que ficou sem registro. Fora de hoje, o título vira a data, uma faixa fixa avisa "Editando seg, 15 dez · Voltar para hoje", e seções, progresso, resumo e check-ins são daquele dia, com a meta que valia nele (a sequência continua a de agora). Funciona sem JavaScript: o registro volta para o mesmo dia. Um endereço com data futura ou de mais de 7 dias atrás abre a Hoje de hoje, e o app aberto num dia passado volta para hoje quando o dia vira.
- **Calendário na página da atividade**: o mês com cada dia marcado como feito, parcial, não cumprido, extra (feito num dia fora dos dias fixos) ou sem registro, com forma e ícone próprios (dá para distinguir sem cor) e a semana cumprida marcada com ✓ no X por semana. Ao lado, o mesmo controle de hoje do card, a sequência, o recorde e os dias cumpridos no mês (sem meta: os dias com registro), a meta atual e as anteriores. As setas ‹ › trocam de mês (inclusive antes da criação); cada dia é avaliado com a meta que valia nele. Arquivada abre só para leitura.
- **Corrigir um dia pelo calendário**: tocar num dia abre o editor do dia (folha no celular, janela no computador; página própria sem JavaScript) para dizer quanto foi feito: um interruptor no Sim/não (um toque grava), [−] n [+] na Contagem e o "Total do dia" na Quantidade, com os valores rápidos somando no campo e [Zerar dia]. Vale para qualquer dia de 2000 até hoje, inclusive antes da criação da atividade (a sequência passa a contar dali). Ao salvar, o dia, os números e a sequência se atualizam na hora, e se a correção religou a sequência aparece "Sequência recuperada: 6 dias".

## [0.4.0] - 2026-12-17

### Adicionado

- **Sequência** no card da Hoje, com a chama e o período da meta: "12 dias" (diária), "3 semanas" (X por semana) ou "5 seguidos" (dias fixos), e uma coroa quando a sequência atual é o seu recorde. O dia ou a semana em andamento nunca quebra a sequência: enquanto falta cumprir, o selo fica neutro com "faça hoje para manter" ou "faltam 2 até domingo", sem alarme; dias fora dos dias fixos não contam nem quebram. Sem sequência, o card diz só "Comece hoje"; atividades sem meta continuam sem sequência, com "N dias neste mês". A contagem começa no primeiro dia registrado (inclusive um registro feito depois, para um dia passado).
- A sequência e o recorde avaliam cada dia passado com a **meta que valia naquele dia**: aumentar a meta (de 6 para 8 copos, de 3 para 4 vezes na semana, mais dias fixos) não apaga a sequência que você já tinha nem conta como falha os dias que bateram a meta da época; a semana em andamento usa a meta atual. O card segue a mesma regra: o "2 de 3 nesta semana", a seção, a celebração e o "faltam" de um dia passado usam a meta de cada dia. Trocar o modo da meta (por exemplo, de diária para X por semana) recomeça sequência e recorde no modo novo, a partir da semana ou do dia da troca.

## [0.3.0] - 2026-12-17

### Adicionado

- Navegação por abas **Hoje · Atividades · Conta**: no celular, numa barra inferior ao alcance do polegar (some nos formulários, que mostram "✕ Cancelar"); no computador, no topo, junto com [+ Nova atividade]. A tela inicial passa a ser a Hoje, que por enquanto lista suas atividades (o check-in do dia chega em seguida), e o [Sair] mudou do cabeçalho para a aba Conta.
- Aba **Conta** completa: além de nome, e-mail e [Sair], mostra a versão do app (com o commit), o link **Novidades** (esta lista de mudanças, dentro do próprio app), que a semana vai de segunda a domingo e o horário é o de Brasília, como pedir para apagar a conta e, enquanto o app não estiver instalado, como instalar o CheckIn no Android e no iPhone.
- Dá para instalar o CheckIn na tela inicial do celular (Android e iPhone) e do computador: o app abre em tela cheia, com o ícone novo (o "C" com o ✓ sobre terracota), e um toque longo no ícone oferece o atalho "Nova atividade". A aba do navegador mostra só o ✓, legível mesmo pequeno.
- Tela **Hoje** com check-in de sim/não em um toque: data por extenso, o resumo "2 de 5 feitas" (vira "Tudo feito hoje ✓"), "Para hoje" em ordem alfabética e "Fora de hoje" recolhido (dias fixos não programados para hoje e metas semanais já batidas). Tocar no círculo marca; tocar de novo desmarca, e toques repetidos nunca invertem o resultado. O card mostra o progresso ("Feito hoje", "2 de 3 nesta semana", "Próxima: sex", "9 dias neste mês") e é atualizado no lugar, sem pular de seção. Funciona sem JavaScript; um registro feito numa página aberta ontem confirma o dia ("Academia · feito em 15/12 (ontem)"). Com algum dia registrado, o tipo de registro da atividade não pode mais ser trocado ("Para mudar o tipo, crie outra atividade.").
- Você continua conectado enquanto usar o CheckIn ao menos a cada 15 dias: a sessão se renova sozinha por mais 30 dias. Se ela expirar, o app avisa "Sua sessão expirou. Entre de novo." e, depois de entrar, volta para a tela em que você estava. A tela de entrada explica que usamos só seu nome e e-mail e mostra mensagens mais claras quando a conta não tem acesso ou o login com o Google falha ou é cancelado.
- **Excluir** uma atividade de vez, na zona de perigo de Editar ou em Arquivadas (nunca na lista): antes, uma confirmação diz o que se perde ("Excluir “Academia”? Isso apaga 37 dias de registro. Não dá para desfazer.") e só o botão **Excluir de vez** apaga a atividade, os registros e as metas anteriores. Abre como folha por cima da tela (ou como página, sem JavaScript); [Cancelar], ✕, Esc ou um toque fora fecham sem apagar nada.
- Check-in de **contagem e quantidade** na Hoje: o card mostra o seu 1º valor rápido como botão ("+250 ml", "+5") ou "+1" na contagem sem valores rápidos, e o [−] da contagem desfaz um toque (nunca fica negativo); toques rápidos somam todos. O [⋯] abre uma folha com todos os valores rápidos, o atalho "faltam 750 ml" quando falta pouco para a meta e um campo para outro valor; a quantidade sem valores rápidos tem o campo direto no card. O progresso fica em português ("1.250 de 2.000 ml", "2.300 de 2.000 ml ✓", "2 de 3 nesta semana", "Próxima: sex"), um valor inválido mostra o erro junto do campo e tudo funciona sem JavaScript.
- Tela **Administração** (acessível pela aba **Conta** apenas para administradores) para liberar e remover e-mails autorizados sem mexer em variáveis do servidor: mostra administradores e e-mails de `ALLOWED_EMAILS` (não removíveis), e a lista do banco em ordem alfabética com quando cada pessoa entrou pela primeira vez e o último login (sem mostrar atividades de ninguém). Adicionar normaliza maiúsculas e espaços e avisa no campo quando o e-mail é inválido, repetido ou atinge o limite; remover pede confirmação avisando que a pessoa perde o acesso em até 1 minuto e os dados não são apagados. Funciona com e sem JavaScript.
- Cada check-in na Hoje confirma num aviso discreto com **Desfazer** ("Beber água +250 ml · Desfazer"), que some sozinho em 5 segundos (pausa enquanto o ponteiro ou o foco estão nele, ou enquanto o Desfazer é enviado): no sim/não, desmarca; na contagem e na quantidade, tira o que de fato foi somado — perto do limite do dia (999.999,99, ou 999.999 na contagem), só o que coube; já no limite, o aviso diz que o total está no máximo, sem Desfazer. Um toque duplo no Desfazer conta uma vez só, e vale também para o que foi registrado pela folha [⋯]. O resumo "X de Y feitas" se atualiza na hora e, quando um registro fecha a meta do dia ou da semana, o ✓ dá um carimbo leve ("Meta de hoje fechada", "Semana cumprida") sem mover nada na tela (com "reduzir movimento", só a cor muda). Sem JavaScript, a confirmação fica fixa no topo da Hoje, sem Desfazer.
- **Primeiro uso** sem tour: a Hoje vazia cumprimenta pelo nome ("Olá, Ana! O que você quer acompanhar?") e mostra os 6 modelos prontos e [Criar do zero] — a primeira atividade sai em 2 toques (modelo → [Criar atividade]) e volta para a Hoje. Até o primeiro check-in, uma dica junto dos cards explica como registrar ("Toque no círculo para marcar. Tocou sem querer? Toque de novo.") e some sozinha depois dele. Quem só tem atividades arquivadas vê "Nenhuma atividade ativa." com [Ver arquivadas]; num dia sem nada programado, "Dia livre por aqui." com "Fora de hoje" já aberto. O app aberto de ontem (ou parado há mais de 30 minutos) recarrega a Hoje ao voltar para a tela, e nada é registrado no dia errado.

### Modificado

- Quem pode entrar agora é definido por administradores: os e-mails em `ADMIN_EMAILS` sempre entram, e os demais precisam estar na lista de e-mails autorizados guardada no banco (a tela para cadastrar chega em seguida). O acesso é conferido a cada uso: quem sai da lista perde o acesso em até 1 minuto, mesmo com a sessão aberta, e vê "Esta conta não tem acesso ao CheckIn." (os dados não são apagados). Lista vazia não libera mais qualquer conta Google: em produção, sem `ADMIN_EMAILS` nem `ALLOWED_EMAILS` o app recusa subir. O app passa a guardar a data do último login.

### Descontinuado

- `ALLOWED_EMAILS`: continua liberando a entrada, mas avisa no log ao subir e sai depois da 1.0. Use `ADMIN_EMAILS` para os administradores e cadastre os demais e-mails na lista do banco.

### Corrigido

- Corrida de migrações no boot: quando duas instâncias iniciam juntas contra o mesmo banco (ex.: partidas a frio na Vercel contra o Turso), `goose_db_version` agora impõe unicidade em `version_id` para evitar aplicação duplicada e a instância que perde a corrida espera, confere se ainda há pendências e tenta de novo em vez de sair com erro.

## [0.2.0] - 2026-12-16

### Adicionado

- Mudar a meta não reescreve o passado: a nova meta vale a partir de hoje ("A nova meta vale a partir de hoje.") e as metas anteriores ficam guardadas para avaliar os dias e semanas já passados com a meta da época. Mudar a meta mais de uma vez no mesmo dia guarda só a anterior a hoje. Ao escolher outro tipo de meta na edição, o formulário avisa que a sequência e o recorde recomeçam (os registros continuam).
- Arquivar e desarquivar atividades: [Arquivar] fica na zona de perigo da edição e a página Arquivadas (`/atividades/arquivadas`) lista as arquivadas com a data e [Desarquivar]. A arquivada some de Atividades (que ganha o link "Arquivadas (n)") e sua página fica somente leitura, com a faixa "Atividade arquivada · Desarquivar". Arquivadas continuam contando para o limite de 100 e para nomes repetidos: usar o nome de uma arquivada avisa que ela está arquivada, com link para Arquivadas.

### Modificado

- Novo visual "Caderno Vivo": fundo de papel creme, tinta carvão e laranja terracota, com textos e botões mais legíveis (contraste mínimo de 4,5:1). O app passa a ficar escuro sozinho quando o celular ou computador está no modo escuro.
- Atividades configuráveis: tipo (Sim/não, Contagem, Quantidade), unidade, até 3 valores rápidos e meta Diária, X por semana, Dias fixos ou Sem meta, com números em pt-BR ("5,2" ou "5.2"). Nomes repetidos são recusados sem diferenciar maiúsculas nem acentos ("ÁGUA" × "água"). A migração recria a tabela de atividades: as atividades da 0.1.0 são apagadas.
- Criar e editar atividade agora é uma página própria (`/atividades/nova`, `/atividades/{id}/editar`) com cartões para o tipo, chips de unidade (com "outra"), valores rápidos sugeridos pela unidade, meta em controle segmentado e campos que só aparecem quando fazem sentido (mesmo sem JavaScript). Cada atividade ganha sua página (`/atividades/{id}`) e a lista mostra as ativas em ordem alfabética com o resumo da meta. Erros aparecem junto do campo, com o foco no primeiro.
- Meta em dias fixos: os dias são escolhidos em chips S T Q Q S S D (lidos por extenso, "segunda-feira"…) e o resumo da meta diz "dias úteis", "fim de semana", "todos os dias" ou a lista ("seg, qua, sex"). Sem nenhum dia marcado, o formulário pede "Escolha pelo menos um dia."
- Modelos prontos em Nova atividade: Beber água, Academia, Corrida, Estudar, Ler e Meditar preenchem o formulário com tipo, unidade, meta e valores rápidos (`/atividades/nova?modelo=agua`). Nada é salvo até tocar em "Criar atividade", e dá para ajustar tudo antes.
- Botões, campos e avisos com tamanho confortável para o toque (mínimo de 44 px), foco sempre visível no teclado, link "Pular para o conteúdo" e menos animação para quem pede movimento reduzido no sistema. Erros de formulário passam a ser anunciados por leitores de tela junto do campo.

### Removido

- Edição inline na lista e o botão "Excluir" sem confirmação (`POST /atividades`, `POST /atividades/{id}` e `POST /atividades/{id}/excluir`). Excluir volta com confirmação na 0.3.0.

### Corrigido

- `/health` na Vercel mostra a versão lançada (lida do CHANGELOG no build da imagem) em vez de `dev`; nos previews, com o sufixo `-preview`.

## [0.1.0] - 2026-12-16

### Adicionado

- Esqueleto do app: Go + `net/http`, Templ, htmx 2, Tailwind v4, SQLite (modernc) em modo WAL, sqlc e goose com migrações embutidas.
- CRUD de atividades (nome, descrição, frequência diária/semanal e meta por período), com edição inline via htmx e funcionamento sem JavaScript.
- Login com Google (OIDC + PKCE), sessão em cookie assinado (HMAC) e `ALLOWED_EMAILS`; modo sem login para desenvolvimento ou com `ALLOW_NO_AUTH=true`.
- Proteção CSRF (`http.CrossOriginProtection`), CSP restrita e demais cabeçalhos de segurança.
- Endpoint `/health` com versão e commit injetados no build.
- Testes de domínio, sessão, configuração e handlers (`httptest` + SQLite em memória).
- Makefile (`dev`, `build`, `test`, `lint`, `generate`), hot reload com air, Dockerfile distroless e CI no GitHub Actions.
- Fluxo gitflow com changelog e releases SemVer automatizadas.
- Banco Turso/libSQL remoto (`TURSO_DATABASE_URL` + `TURSO_AUTH_TOKEN`); o SQLite em arquivo continua para dev e Docker/VPS. Como o Turso por HTTP não guarda sessão, não há transações interativas: as do goose vão num lote atômico e a criação de atividade com limite é um comando SQL só.
- Deploy na Vercel como Container: só `main` (produção) e `develop` (preview) fazem deploy. Na produção o app recusa subir sem Turso; no preview sem Turso usa um SQLite descartável e roda sem login. A `BASE_URL` e o commit vêm do ambiente da Vercel.

[Não lançado]: https://github.com/rkenjiak/checkin/compare/v1.3.0...develop
[1.3.0]: https://github.com/rkenjiak/checkin/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/rkenjiak/checkin/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/rkenjiak/checkin/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/rkenjiak/checkin/compare/v0.7.1...v1.0.0
[0.7.1]: https://github.com/rkenjiak/checkin/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/rkenjiak/checkin/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/rkenjiak/checkin/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/rkenjiak/checkin/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/rkenjiak/checkin/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/rkenjiak/checkin/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/rkenjiak/checkin/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/rkenjiak/checkin/releases/tag/v0.1.0
