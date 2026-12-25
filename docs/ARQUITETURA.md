# Arquitetura do CheckIn

App para registrar check-ins em atividades pessoais (academia, corrida, beber
água, estudar para concurso...). Uso pessoal ou de poucas pessoas.

**Princípio-guia: simplicidade.** Roda local com um comando, gera um único
binário (com assets e migrações embutidos) e tem deploy barato (Vercel com
Turso; ou Docker em VPS/Fly.io com SQLite em arquivo). Toda decisão abaixo foi
tomada para manter isso verdadeiro.

## Stack

| Camada | Escolha | Por quê |
|---|---|---|
| Linguagem | Go 1.27 | Binário único, stdlib forte, sem runtime externo |
| HTTP | `net/http` (padrões `GET /atividades/{id}` do Go 1.22+) | Dispensa framework de rotas |
| Templates | Templ | Componentes HTML tipados e compilados; erro de template vira erro de compilação |
| Interatividade | htmx 2.0.x | Troca de fragmentos HTML; sem build de JS |
| Estado local de UI | Alpine.js **só se precisar** (ainda não usado) | — |
| CSS | Tailwind v4, CLI standalone | Sem Node |
| Banco | Dialeto SQLite em dois drivers Go puro (sem CGO): Turso/libSQL remoto via `libsql-client-go` em produção; arquivo local via `modernc.org/sqlite` (WAL) em dev e testes | Funções serverless não têm disco persistente; o mesmo schema, queries e migrações servem aos dois |
| Acesso a dados | sqlc | SQL escrito à mão → Go tipado |
| Migrações | goose (SQL versionado, embutido via `embed`) | Aplicadas sozinhas na subida |
| Validação | Funções próprias em `internal/domain` | Regras testáveis sem HTTP/SQL |
| Autenticação | Cookie assinado (HMAC) + Google OIDC; chaves pessoais (PAT, hash SHA-256) para `/mcp` | Sem tabela de sessões web; sem senhas; chaves MCP revogáveis por usuário |
| MCP | `github.com/modelcontextprotocol/go-sdk` (Streamable HTTP stateless, resposta JSON) | Acompanha revisões da spec MCP; isolado em `internal/mcp` |
| CSRF | `http.CrossOriginProtection` (stdlib, Go 1.25+) + `SameSite=Lax` | Sem tokens nos formulários |
| Logs | `log/slog` (JSON em produção, texto em dev) | stdlib |
| Testes | `testing` + `httptest`, SQLite em memória; store também contra um servidor libSQL (Docker/CI) | Testes de integração rápidos e reais |
| Dev | air + `templ generate --watch` + `tailwindcss --watch` | `make dev` |
| Lint | gofmt, go vet, golangci-lint v2 | — |
| Deploy | Dockerfile multi-stage → distroless (≈16 MB), na Vercel como Container | A mesma imagem roda em qualquer lugar |

### Por que htmx 2 e não 4?

O htmx 4 já é estável, mas muda bastante coisa (fetch no lugar de XHR, herança
de atributos explícita, eventos renomeados). O 2.0.x segue mantido e é o que o
ecossistema e os exemplos usam. Migrar depois é localizado: `static/js/htmx.min.js`,
`views.htmxConfig` e `static/js/app.js`.

## Camadas

```
cmd/app/main.go            → wiring: config, DB, migrações, auth, app, mcp, rotas, servidor, shutdown
internal/config/           → variáveis de ambiente + validação (recusa produção sem auth)
internal/domain/           → regras de negócio PURAS (sem http, sem SQL) — foco dos testes
internal/app/              → casos de uso compartilhados entre web e mcp (Hoje, check-in, correção, histórico)
internal/formato/          → formas em JSON comuns ao mcp e ao Baixar meus dados (números, meta, unidade)
internal/store/            → repositórios: convertem sqlc ⇄ domínio; transações aqui
internal/store/queries/    → SQL das queries (entrada do sqlc)
internal/store/db/         → código GERADO pelo sqlc (não editar)
internal/store/migrations/ → SQL do goose, embutido no binário
internal/mcp/              → servidor MCP (SDK Go, Streamable HTTP stateless, Bearer, tools e instruções)
internal/web/web.go        → roteador + cadeia de middlewares
internal/web/handlers/     → handlers HTTP: parse → valida → app/domain → store → render
internal/web/views/        → componentes Templ (páginas, layout, fragmentos htmx)
internal/web/middleware/   → log, recover, cabeçalhos de segurança, CSRF, auth (sessão)
internal/auth/             → sessão (cookie HMAC), OIDC Google, allow list, chaves de API, usuário no contexto
static/                    → CSS gerado, htmx, app.js, ícone (embed) + URLs com hash
```

Regras de dependência (de fora para dentro):

```
cmd/app → web ─┬→ handlers → app → store → db
               │     └→ views      └──→ domain
               ├→ mcp ───→ app
               └→ auth → domain
```

`handlers` não escreve SQL. `app` calcula `hoje` uma vez por operação (RN-01).

O `depguard` (`.golangci.yml`, em `make lint` e no CI) trava os imports:

| Pacote | Não importa | Arquivos de teste |
|---|---|---|
| `internal/domain` | nada de `checkin/*`, `net/http`, `database/sql` | mesma regra; os testes externos (`domain_test`) só podem importar o próprio `domain` |
| `internal/store` | `checkin/internal/{app,auth,config,mcp,web}` | mesma regra |
| `internal/store` | `net/http` | liberado: simulam o servidor libSQL |
| `internal/app` | `checkin/internal/web` | mesma regra |
| `internal/app` | `net/http` | liberado |
| `internal/mcp` | `checkin/internal/store`, `checkin/internal/web/views` | liberado: montam o banco com o store |
| todos, menos `internal/mcp` | `go-sdk` do MCP | mesma regra |

Cada linha vale também para os subpacotes (`net/http/httptest`,
`database/sql/driver`, `internal/web/handlers`). Como `store` e `config` não se
importam, cada um tem a sua `ehURLRemota`; os testes dos dois usam a mesma tabela.

## Fluxo de uma requisição

**Leitura** — o handler `GET` consulta o store e renderiza a página Templ completa.

**Escrita** — formulário normal (`method="post"`) com `hx-post` por cima:

1. Handler lê o form (`EntradaAtividade`, só strings).
2. `domain.ValidarAtividade` normaliza e valida → `DadosAtividade` ou `ErrosValidacao` (por campo).
3. Store grava (em transação quando há mais de um passo, ex. conferir limite + inserir).
   Violações detectadas no banco (nome duplicado) voltam como `*domain.ErroRegra`,
   e `domain.ComoErrosValidacao` as converte para o mesmo formato dos erros de formulário.
4. Resposta:
   - **htmx** (`HX-Request: true`): só o fragmento — linha da lista, formulário,
     ou formulário limpo + lista via `hx-swap-oob`.
   - **sem htmx**: redirect **303** (sucesso) ou a página inteira com erros.
   - **erro de validação**: status **422** nos dois casos. O htmx 2 não troca
     conteúdo em 4xx por padrão; `views.htmxConfig` (meta `htmx-config`) libera o 422.

`views.htmxConfig` também leva `includeIndicatorStyles: false` (o htmx não injeta
`<style>`) e, a partir da 0.2.0, **`allowEval: false`**: com a CSP sem
`'unsafe-eval'`, recursos do htmx que usam `eval` (`hx-on`, filtros em
`hx-trigger`, `js:` em `hx-vals`) ficam proibidos; comportamento extra vai em
`static/js/app.js`.

Todas as respostas HTML levam `Vary: HX-Request`.

**Não existe API REST JSON para a interface web.** O servidor devolve HTML para
o app. JSON existe apenas em `/health`, no servidor MCP em `POST /mcp`
([MCP.md](MCP.md)) e no arquivo de [Baixar meus dados](#baixar-meus-dados).

### Rotas (alvo do MVP)

Mapa decidido para a 1.0 ([REQUISITOS.md](REQUISITOS.md), [UX.md](UX.md#21-mapa)).
A coluna "Desde" diz em que versão cada rota passa a existir com esse papel.

| Método | Caminho | O quê | Desde |
|---|---|---|---|
| GET | `/health` | JSON com status do banco, versão e commit | 0.1.0 |
| GET | `/static/...` | Assets embutidos (`?v=<hash>` → cache de 1 ano, `immutable`) | 0.1.0 |
| GET | `/entrar` | Login (`?erro=`, `?volta=`) | 0.1.0 |
| GET | `/auth/google`, `/auth/google/callback` | Fluxo OIDC (só com Google configurado) | 0.1.0 |
| POST | `/sair` | Encerra a sessão | 0.1.0 |
| GET | `/` | **Hoje** (`?data=AAAA-MM-DD`, até 7 dias atrás). Na 0.1.0–0.2.0, redireciona para `/atividades` | 0.3.0 |
| GET | `/atividades` | Lista das ativas (alfabética) | 0.1.0 |
| GET/POST | `/atividades/nova` | Formulário de criação (`?modelo=`) / cria | 0.2.0 |
| GET | `/atividades/arquivadas` | Arquivadas | 0.2.0 |
| GET | `/atividades/resumo` | Resumo da semana (`?semana=AAAA-MM-DD`, qualquer dia da semana; #144) | 1.3.0 |
| GET | `/atividades/{id}/semanas` | Últimas semanas da atividade, ativa ou arquivada (só leitura; #147) | 1.3.0 |
| GET | `/atividades/{id}` | Detalhe; com calendário (`?mes=AAAA-MM`) a partir da 0.5.0 | 0.2.0 |
| GET/POST | `/atividades/{id}/editar` | Formulário de edição / salva | 0.2.0 |
| POST | `/atividades/{id}/arquivar`, `/atividades/{id}/desarquivar` | Arquivar / desarquivar | 0.2.0 |
| GET/POST | `/atividades/{id}/excluir` | Confirmação (folha ou página) / exclui de vez | 0.3.0 |
| POST | `/atividades/{id}/checkin` | Check-in (ver abaixo) | 0.3.0 |
| GET | `/atividades/{id}/registrar` | Folha `[⋯]`: valores rápidos + campo livre | 0.3.0 |
| GET/POST | `/atividades/{id}/dias/{data}` | Editor do dia: define o total | 0.5.0 |
| GET | `/conta` | Conta, versão, Sobre, sair | 0.3.0 |
| POST | `/conta/dados` | Baixar meus dados: arquivo JSON ([formato](#baixar-meus-dados)) | 1.2.0 |
| GET | `/novidades` | CHANGELOG embutido no binário (link da Conta) | 0.3.0 |
| GET/POST | `/conta/assistentes` | Chaves de conexão para assistentes de IA: lista / cria | 0.6.0 |
| GET/POST | `/conta/assistentes/{id}/desconectar` | Confirmação / revoga uma chave de conexão | 0.6.0 |
| POST | `/mcp` | Servidor MCP (Streamable HTTP stateless, JSON; `GET`/`DELETE`/`OPTIONS` → 405) | 0.6.0 |
| GET/POST | `/admin` | E-mails autorizados: lista / adiciona (só admin; senão 404) | 0.3.0 |
| POST | `/admin/emails/{id}/remover` | Remove um e-mail autorizado (com confirmação) | 0.3.0 |
| GET | `/manifest.webmanifest` | Manifest do PWA (`application/manifest+json`) | 0.3.0 |
| GET | `/apple-touch-icon.png`, `/apple-touch-icon-precomposed.png` | Ícone do iOS na raiz, onde o Safari procura quando a página não aponta um | 0.3.0 |
| GET | `/sw.js`, `/offline` | Service worker (na raiz) e página offline | 0.7.0 |

Saem com a 0.2.0: `POST /atividades` (vira `POST /atividades/nova`),
`POST /atividades/{id}` (vira `/editar`), o fragmento de linha em
`GET /atividades/{id}` (edição inline) e o `POST /atividades/{id}/excluir` sem
confirmação.

**`POST /atividades/{id}/checkin`** — campos do formulário:

| Campo | Valores | Uso |
|---|---|---|
| `data` | `AAAA-MM-DD` (a data exibida) | obrigatório; `2000-01-01 ≤ data ≤ hoje` |
| `acao` | `definir` · `somar` · `subtrair` | `definir` com `feito=1\|0` (sim/não, idempotente); `somar`/`subtrair` com `valor` (contagem e quantidade; piso 0) |
| `feito` | `1` · `0` | só com `definir` |
| `valor` | número pt-BR ("250", "5,2") | só com `somar`/`subtrair`; valor rápido ou livre |
| `voltar` | caminho local | destino do 303 sem JS (padrão `/`) |

Resposta com htmx: o card + resumo do dia e aviso por `hx-swap-oob`. Sem htmx: 303.

Só `GET` e `POST`, para que tudo funcione também sem JavaScript.

## Convenções

- **IDs** `INTEGER PRIMARY KEY AUTOINCREMENT`.
- **Timestamps técnicos** (`criado_em`, `atualizado_em`) em UTC, epoch ms (`INTEGER`),
  preenchidos pelo Go (relógio injetável no store), não por `DEFAULT` do SQL.
- **Datas de calendário** como `TEXT YYYY-MM-DD` no fuso `America/Sao_Paulo`
  (`domain.DataCalendario`). O fuso é embutido (`time/tzdata`), então funciona
  em imagens sem `/usr/share/zoneinfo`. O fuso é **fixo** no MVP (sem coluna por
  usuário): o handler calcula `hoje` uma vez por requisição (relógio injetável) e
  o passa ao domínio, que **nunca** lê o relógio.
- **Números com casas decimais** (quantidades, alvos, valores rápidos) em
  **centésimos** (`INTEGER`): 5,2 km = 520.
- **Dinheiro** em centavos (`INTEGER`).
- **Enums** como `TEXT` em `SNAKE_CASE` com `CHECK` no banco e rótulo pt-BR no
  domínio (`Frequencia.Rotulo()`).
- **Idioma**: código, nomes de domínio, mensagens e logs em português.
- **Dados por usuário**: toda query de atividade filtra por `usuario_id`; acessar
  o id de outro usuário dá 404, não 403 (não revela que existe).
- **Código gerado é commitado** (`*_templ.go`, `internal/store/db`, `static/css/app.css`),
  para que `go build` funcione num clone limpo só com Go. O CI roda
  `make verificar-gerado` e falha se estiver desatualizado.
- **Comentários nos arquivos de `internal/store/queries` sem acentos**: o sqlc
  1.31 calcula posições em bytes e corrompe a query quando há UTF-8 multibyte
  nos comentários.

## Segurança

- **Sessão**: cookie `checkin_sessao` = `base64(JSON{exp, uid, email, nome}).base64(HMAC-SHA256)`.
  O nome do cookie entra no MAC (um valor assinado para um cookie não vale em
  outro). A validade (30 dias) fica dentro do conteúdo assinado. Sem estado no servidor.
  Para derrubar todas as sessões, troque `AUTH_SECRET`. A partir da 0.3.0 a
  sessão é **deslizante**: quando faltam < 15 dias, a resposta leva um cookie novo de 30 dias.
- **Sessão expirada**: sem htmx, 303 para `/entrar?volta=<caminho>`. Com
  `HX-Request: true`, a resposta é **401 sem corpo com `HX-Redirect:
  /entrar?volta=<caminho>`**: o htmx 2 trata o `HX-Redirect` antes de decidir a
  troca (o status não importa) e faz uma navegação completa, então a página de
  login nunca é injetada num card. O `volta` (0.3.0) só aceita caminho local
  (`auth.VoltaSegura`: começa com `/`, não com `//` nem `/\`, sem esquema, host
  ou caracteres de controle, e não aponta para `/entrar`, `/auth/*` ou `/sair`);
  é omitido quando é `/`. Num GET sem htmx, `volta` é a própria URL; num
  pedido htmx ou num POST, é a página onde a pessoa estava (`HX-Current-URL`
  ou `Referer` da mesma origem; sem isso, `/`). O `volta` passa de `/entrar`
  para `/auth/google?volta=` e viaja no cookie assinado do estado OAuth; o
  callback redireciona para ele (e o mantém nas falhas, para a nova tentativa).
  O middleware acrescenta `erro=expirou` ("Sua sessão expirou. Entre de novo.")
  quando havia sessão: cookie vencido/inválido ou pedido htmx (que só sai de
  uma página do app já aberta, já que o navegador apaga o cookie vencido
  sozinho). Uma primeira visita sem cookie não vê a mensagem.
- **Cookies**: `HttpOnly`, `SameSite=Lax`, `Secure` quando `BASE_URL` é `https://`.
- **CSRF**: `http.CrossOriginProtection` recusa com 403 qualquer método não seguro
  cujo `Sec-Fetch-Site`/`Origin` indique outra origem. Todos os navegadores
  atuais enviam esses cabeçalhos. Requisições sem eles (curl, scripts) passam,
  mas não carregam o cookie da vítima.
- **Login com Google**: Authorization Code + PKCE (S256), `state` e `nonce`
  num cookie assinado de 10 minutos, ID token verificado pelo `go-oidc`. Exige
  `email_verified` (e-mail não verificado nunca entra, nem sendo admin). Quem
  entra é decidido por `auth.Acesso` (ver Administração abaixo); e-mails são
  comparados sempre por `domain.NormalizarEmail` (minúsculas, sem espaços nas
  pontas) no login, no middleware e na tabela. O callback grava
  `usuarios.ultimo_login_em`.
- **Discovery OIDC sob demanda**: `auth.NovoGoogle` não acessa a rede. A
  configuração do Google (`oidc.NewProvider`) é buscada no primeiro `Entrar` ou
  `Callback` da instância, então o Google fora do ar não impede a partida nem
  afeta `/health`, `/mcp` e quem já tem sessão. Logins simultâneos dividem um
  discovery só, que roda com contexto próprio (quem desiste não derruba os
  outros); o sucesso fica em memória, a falha não: a tentativa seguinte refaz.
  Limites: 10 s por requisição HTTP (o mesmo cliente serve ao discovery, à troca
  do código e às chaves públicas/JWKS) e 10 s no total da parte de rede de cada
  `Entrar` ou `Callback`. Estourou, volta para `/entrar?erro=falhou`.
- **Login dentro do PWA instalado (0.3.0)**: o fluxo é o mesmo do navegador,
  sem popup nem JS: `/auth/google` → Google → `/auth/google/callback` são
  navegações completas de nível superior, então os cookies `SameSite=Lax`
  (estado OAuth e sessão) são enviados na volta do Google. No iOS em modo
  standalone, a página do Google (fora do `scope`) abre numa folha do
  Safari dentro do app; o redirect para o callback (dentro do `scope`) volta
  ao app. O armazenamento de cookies do PWA no iOS é separado do Safari: entrar
  no Safari não loga o app instalado, e vice-versa. O roteiro manual abaixo
  precisa ser executado e registrado abaixo a cada mudança no login;
  o que precisar de ajuste fica anotado aqui.

  | # | Passo (iOS Safari standalone e Android Chrome instalado) | Esperado |
  |---|---|---|
  | 1 | Instalar pelo "Adicionar à Tela de Início" / "Instalar app", abrir pelo ícone sem sessão | `/entrar` em tela cheia, com "Usamos só seu nome e e-mail." |
  | 2 | [Entrar com Google] e escolher uma conta autorizada | Volta ao app instalado (não ao Safari/Chrome) já na Hoje, sem barra de endereço |
  | 3 | Fechar o app (tirar da multitarefa) e reabrir pelo ícone | Continua logado |
  | 4 | Em `/entrar`, [Entrar com Google] e cancelar/fechar a folha do Google | `/entrar` com "Não deu para entrar. Tente de novo." (ou a própria `/entrar`, se a folha fechar sem redirect) |
  | 5 | Entrar com conta não autorizada | "Esta conta não tem acesso ao CheckIn." + [Usar outra conta], que reabre o seletor de contas |
  | 6 | Logado numa página interna, trocar `AUTH_SECRET` no servidor (ou apagar o cookie) e tocar numa ação htmx | Navegação completa para `/entrar` com "Sua sessão expirou."; depois de entrar, volta à página interna |
  | 7 | Abrir um link do app vindo de fora (ex.: mensagem) com o app instalado | Registrar se abre no app ou no navegador (comportamento do sistema, sem ajuste no app) |

  Resultado da execução:

  | Data | Aparelho | Resultado |
  |---|---|---|
  | 22/12/2026 | Android, app instalado | O dono testou o login e funcionou. Modelo, versão e resultado passo a passo não foram registrados. |
  | — | iPhone (iOS) | **Não testado**, por falta de aparelho. Limitação conhecida da 1.0; o roteiro acima fica para quando houver um. |

  Ao executar, anote data, sistema e versão, versão do app (rodapé da Conta) e
  ✅/❌ por passo. O passo 6 pede apagar o cookie: não troque o `AUTH_SECRET` de
  produção só para testar, porque isso desconecta todo mundo.
- **Administração e e-mails autorizados (0.3.0)**: `ADMIN_EMAILS` (vírgulas)
  define os admins; eles cadastram a allow list na tabela `emails_autorizados`
  pela tela `/admin`. Entra quem é admin, está na tabela ou em `ALLOWED_EMAILS`
  (legado, descontinuada). A sessão continua sem estado, então o middleware de
  auth confere o acesso **a cada requisição** contra um cache em memória da
  lista (60 s; invalidado quando o próprio processo altera a lista) e devolve
  o mesmo tratamento de sessão expirada se o e-mail saiu (htmx: 401 +
  `HX-Redirect`; sem htmx: 303; cookie apagado e nunca renovado), com
  `/entrar?erro=nao-permitido`. O cache guarda a lista inteira (uma consulta a
  cada 60 s por instância, igual para todos); admins e `ALLOWED_EMAILS` não
  consultam o banco. Sem conseguir ler a lista, ninguém de fora do ambiente
  entra (503 no middleware, "falhou" no login). O admin é calculado a cada
  requisição (`domain.Usuario.Admin`), nunca guardado na sessão; no modo sem
  auth, o usuário local é admin. Em produção com Google, sem
  `ADMIN_EMAILS` nem `ALLOWED_EMAILS` o app recusa subir (exceto com
  `ALLOW_NO_AUTH=true`). `/admin` dá 404 para
  quem não é admin (não revela que existe). Regras em
  [REQUISITOS.md](REQUISITOS.md#86-acesso-e-administração).
- **Produção recusa iniciar sem auth**: com `APP_ENV=production`, sem
  `GOOGLE_CLIENT_ID` o processo sai com erro, a menos que `ALLOW_NO_AUTH=true`
  (ex.: atrás de uma VPN ou de um proxy com autenticação própria). Na produção
  da Vercel (`VERCEL_ENV=production`), `ALLOW_NO_AUTH=true` é sempre recusada.
  Também exige `AUTH_SECRET` com 32+ caracteres quando o Google está ativo.
- **Modo sem auth** (dev, ou `ALLOW_NO_AUTH=true`): um usuário local
  (`local@checkin.local`) é criado na subida e usado em todas as requisições;
  ele é admin.
- **Cabeçalhos**: CSP restrita a `'self'` (sem scripts/estilos inline — por isso
  `includeIndicatorStyles: false` no htmx e o JS próprio em `static/js/app.js`),
  `nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`, HSTS sob HTTPS.
- **Servidor MCP e chaves de conexão (0.6.0)**:
  - **Montagem**: `POST /mcp` fica fora de `RequerUsuario` (nunca responde 303
    HTML nem aceita o cookie `checkin_sessao`), mas dentro da cadeia global
    (`Recuperar`, `Log`, `CabecalhosSeguranca`, `CSRF`), protegido por
    verificador Bearer e rate limit por chave. O Bearer é conferido no próprio
    `internal/mcp` (401/503 em JSON, com o relógio do app); o
    `auth.RequireBearerToken` do SDK (`AllowMissingExpiration`, para "Sem
    vencimento") só leva a credencial já verificada às tools
    (`RequestExtra.TokenInfo`). Web e MCP compartilham a mesma instância de
    `app.Servico`, criada em `web.Handler`.
  - **CSRF e Host**: o `mw.CSRF` permanece ativo (clientes servidor-a-servidor
    não enviam `Origin`/`Sec-Fetch-Site`). Se algum cliente legítimo enviar
    `Origin`, `AddInsecureBypassPattern("/mcp")` é seguro porque `/mcp` nunca
    aceita cookies de sessão. No SDK, `DisableLocalhostProtection: true` evita
    403 em túneis de dev, Caddy e Vercel Container (com Bearer, DNS rebinding
    não se aplica).
  - **Verificação (`auth.Tokens`)**: recebe `Authorization: Bearer checkin_<rand.Text()>`,
    calcula SHA-256 (sem pepper do `AUTH_SECRET`, para que trocar `AUTH_SECRET`
    não derrube integrações), consulta cache em memória de **60 s** (e o banco
    no miss), confere validade (`expira_em`) e **sempre** valida
    `auth.Acesso.PodeEntrar(email)` (RN-25, RN-30). Sem `resource_metadata` no
    401 enquanto houver só PAT (Q12).
  - **Rate limit por chave (RN-34)**: em memória, por instância
    (`golang.org/x/time/rate`, 30 req/min com rajada de 20), aplicado logo
    depois de conferir a chave e antes de qualquer trabalho e do último uso;
    acima disso, `429` em JSON com `Retry-After`. Limitadores ociosos são
    varridos no máximo 1× por minuto. Com várias instâncias (serverless), o
    limite efetivo é por instância: protege contra laço de agente e rajada,
    não é cota exata.
  - **Último uso em paralelo**: `RegistrarUso` roda num `sync.WaitGroup.Go`
    junto com a requisição; o `ResponseWriter` embrulhado espera o
    `WaitGroup` antes do primeiro byte, então nada fica rodando depois da
    resposta (o serverless congela o processo). A gravação tem timeout
    próprio de 5 s, para um banco pendurado não prender a requisição.
  - **Escritas sem cancelamento**: `registrar_checkin` e `corrigir_dia` rodam
    com `context.WithoutCancel` (limite próprio de 20 s): o cliente que
    desiste no meio não deixa a escrita pela metade nem sem recibo no banco.
  - **`ALLOW_NO_AUTH` não abre `/mcp`**: no modo sem auth (dev/preview), o
    usuário local cria uma chave em `/conta/assistentes`. Para testar em preview
    da Vercel, o cliente envia `x-vercel-protection-bypass`.
  - **Exibição única da chave (PRG)**: `POST /conta/assistentes` grava o hash,
    coloca a chave gerada num cookie flash (`HttpOnly`, `Secure`,
    `SameSite=Strict`, `Path=/conta/assistentes`, `Max-Age=60`) e responde 303;
    o GET seguinte exibe a chave com `Cache-Control: no-store` e apaga o cookie.
  - **Sem OAuth 2.1 no MVP** (Q12 fechada; `CI-38` descartada): o Muse aceita
    Bearer fixo. Se um cliente futuro exigir OAuth, ele entra sobre o mesmo
    verificador de token (`auth.TokenVerifier`) e tabela, sem alterar as tools. Detalhes do contrato
    em [MCP.md](MCP.md).
- **Baixar meus dados (1.2.0)**: só com sessão web; o usuário vem da sessão, e
  query e corpo são ignorados. É `POST` para outro site não disparar o download
  (403 no CSRF), para o service worker não tocar no pedido e para a sessão
  expirada voltar para `/conta` (pelo `Referer`). O conteúdo nunca vai para o
  log: os erros de leitura e conversão dizem só a etapa
  (`erroExportacao`, no store), porque a mensagem original pode citar o dado.

## Baixar meus dados

`POST /conta/dados` (RF-17) devolve um JSON em UTF-8, com um campo e um check-in
por linha (aqui resumido):

```json
{
  "formato": "checkin-dados",
  "versao_formato": 1,
  "exportado_em": "2026-12-22T21:30:00-03:00",
  "fuso": "America/Sao_Paulo",
  "conta": {"nome": "…", "email": "…", "criada_em": "…", "atualizada_em": "…", "ultimo_login_em": null},
  "atividades": [{
    "id": 12, "nome": "Corrida", "descricao": "", "tipo": "QUANTIDADE", "unidade": "km",
    "valores_rapidos": [2.5, 5], "cor": "agua",
    "meta": {"modo": "DIAS_FIXOS", "alvo_dia": 5.2, "dias_semana": ["seg", "qua", "sex"]},
    "meta_desde": "2026-06-01", "sequencia_desde": "2026-06-01",
    "arquivada_em": null, "criada_em": "…", "atualizada_em": "…",
    "metas_anteriores": [{"desde": "2026-01-10", "ate": "2026-05-31", "meta": {"modo": "SEMANAL", "alvo_dia": 3, "vezes_semana": 2}}],
    "checkins": [{"data": "2026-12-19", "valor": 5.2, "atualizado_em": "2026-12-19T19:40:11-03:00"}]
  }],
  "chaves_assistentes": [{"nome": "Muse", "permissao": "LEITURA", "criada_em": "…", "expira_em": null, "ultimo_uso_em": null}]
}
```

- Instantes em RFC 3339, no fuso de São Paulo, em segundos; dias em `AAAA-MM-DD`.
  `exportado_em` é tomado depois de ler o banco e dá a data do nome do arquivo.
- Números na unidade da pessoa, sem passar por `float64`. No Sim/não, `valor` é
  `true`/`false`. Zero ou `false` quer dizer sem registro, e entra no arquivo.
- `unidade` é `null` no Sim/não e `"vezes"` na Contagem sem unidade. Uma cor fora
  da paleta sai como a pessoa a vê, `terracota`.
- Campo sem valor é `null` e lista vazia é `[]`. Dentro de `meta`, só aparecem os
  campos do modo.
- **Duas diferenças do MCP**: `alvo_dia` aparece em todo modo que tem meta, também
  no Sim/não (`1`), porque o tipo pode ter mudado e a meta antiga não pode sumir;
  e `ate` é o **último dia** em que a meta valeu, como na tela (no banco e no MCP, é
  o dia em que a seguinte começou).
- Ordem: atividades por `nome_chave`, `id`; metas por `desde`, `id`; check-ins por
  data; chaves da mais nova para a mais antiga, inclusive as vencidas.
- Mudança que quebre quem lê o arquivo sobe `versao_formato`.

**O que fica fora, e por quê:**

| Coluna | Motivo |
|---|---|
| `usuarios.id`; `usuario_id` de `atividades` e `tokens_api` | Ligação interna; o arquivo é de uma pessoa só |
| `atividades.nome_chave` | Derivada do nome |
| `id` e `atividade_id` de `metas_anteriores`; `atividade_id` de `checkins_dia` | Já vêm dentro da atividade |
| `tokens_api.id` | Identificador interno |
| `tokens_api.hash`, `tokens_api.sufixo` | Segredo e pedaço da chave: nem são lidos do banco |
| `emails_autorizados` | Lista de acesso do app, com e-mails de outras pessoas |
| `goose_db_version`, `sqlite_sequence` | Controle do banco |

`TestInventarioDoSchema` (`internal/app`) lista as colunas do banco migrado e
falha se alguma não tiver decisão. **Ao criar uma coluna, decida lá se ela entra.**

**Como é montado e enviado:**

- 3 consultas, sem transação: a conta, as atividades (com metas e check-ins em
  colunas JSON) e as chaves.
- O `libsql-server` recusa resposta acima de **10 MB** (`--max-response-size`,
  padrão). Com a data e o instante por extenso, 100 atividades × 10 anos não
  passavam. Por isso cada check-in sai do banco compacto: dias desde 2000-01-01,
  valor e segundos desde a meia-noite do dia. Assim esse caso cabe, com pouca
  folga. Um histórico bem maior dá a página de erro. O limite do Turso de nuvem
  **não foi verificado**.
- O arquivo é montado inteiro na memória, uma atividade por vez, antes do status
  200. Qualquer erro vira uma página 500, sem pedaço de JSON.
- Depois vai em blocos de 64 KiB com `Flush` e sem `Content-Length`: a Vercel limita
  a 4,5 MB as respostas que não são streaming. Que o download acima disso passa
  em produção **não foi verificado**.
- `gzip` quando o `Accept-Encoding` aceita (com `Vary: Accept-Encoding`).
- O `WriteTimeout` de 30 s do servidor vale para a resposta inteira e cortaria um
  download lento. Nesta rota, o prazo de 30 s é renovado a cada bloco.
- Envio interrompido derruba a conexão, e o navegador mostra um download que
  falhou.

**Medições** (22/12/2026, Ryzen 7 7700, média de 10; memória é o maior aumento do
heap, com lixo ainda não coletado). Um check-in por dia em cada atividade:

| Carga | Arquivo | Com gzip | SQLite em memória | libSQL local (HTTP) |
|---|---:|---:|---:|---:|
| 15 atividades, 1 ano | 0,53 MB | 0,09 MB | 9 ms, 2,4 MB | 14 ms, 2,5 MB |
| 15 atividades, 10 anos | 5,2 MB | 0,84 MB | 80 ms, 6,3 MB | 124 ms, 7,7 MB |
| 100 atividades, 10 anos | 34,9 MB | 5,6 MB | 518 ms, 20 MB | 792 ms, 34 MB |

Tempo e memória são com gzip. Sem gzip, o pior caso leva 398 ms e 48 MB em
SQLite, 663 ms e 51 MB no libSQL. Para repetir (com `CHECKIN_BENCH_LIBSQL_URL`,
contra um servidor descartável):
`go test -run '^$' -bench BaixarDados -benchtime 10x ./internal/web/handlers/`.

**Roteiro no PWA instalado:**

| # | Passo | Esperado |
|---|---|---|
| 1 | Abrir o app pelo ícone, ir à Conta e tocar "Baixar meus dados" | O sistema baixa `checkin-dados-AAAA-MM-DD.json`; o app continua na Conta |
| 2 | Abrir o arquivo | JSON inteiro, terminando em `}`, com as atividades e os últimos check-ins |
| 3 | Voltar ao app e trocar de aba | Tudo responde, nada fica carregando |
| 4 | Sem rede, tocar de novo | Nada é baixado; ao voltar a rede, o botão funciona |

| Aparelho | Resultado |
|---|---|
| Chrome no PC (22/12/2026, app local) | Baixou, com e sem JavaScript, e a página continuou normal |
| Android, app instalado | **A testar** pelo dono depois do release |
| iPhone (iOS) | **Não verificado**, por falta de aparelho |

## Banco

- `store.Abrir(ctx, banco, token)` escolhe o driver pelo valor de `banco`:
  - **URL** (`libsql://`, `https://`, `http://`, `wss://`, `ws://`) → servidor
    libSQL (Turso) via `libsql-client-go`, por HTTP. O token vai à parte
    (`TURSO_AUTH_TOKEN`), nunca na URL. O servidor libSQL já liga
    `foreign_keys` por padrão; um `PRAGMA` por conexão não adiantaria, porque o
    driver abre um stream novo a cada uso do pool. O teste remoto confere isso.
  - **Caminho** → arquivo SQLite com `foreign_keys`, `busy_timeout=5000`,
    `journal_mode=WAL`, `synchronous=NORMAL` e `_txlock=immediate` (transações
    pegam o lock de escrita logo no `BEGIN`, evitando `SQLITE_BUSY` ao promover
    leitura para escrita).
- **Partida com o Turso instável** (`store/conectar.go`): o ping inicial é
  repetido até 3 vezes (espera de 200, 400 e 800 ms, mais jitter), com 1,5 s por
  tentativa e 5 s no total. Só falhas passageiras se repetem: rede, HTTP 5xx, 408
  e 429. Token recusado, host inexistente e erro de TLS falham na hora. Cada
  repetição gera um aviso no log. O `/health` não repete: mostra o banco como está.
- Erros: o driver local tem códigos tipados; o remoto só a mensagem do servidor.
  `violaUnicidade` trata os dois.
- **Sem transações interativas.** O Turso de nuvem fala Hrana por HTTP sem
  guardar sessão (não devolve *baton*) e recusa WebSocket. Então `BEGIN` numa
  requisição e comandos nas seguintes é impossível. `store/remoto.go` envolve
  o conector do driver:
  - fora de transação, cada comando usa uma conexão nova do driver;
  - transação vira **lote**: os comandos são guardados e vão juntos no
    `Commit` (`BEGIN; …; COMMIT`, com `ROLLBACK` se um falhar), numa
    requisição só. Só escrita; ler dentro do lote dá erro. É o que o goose usa.
    O `;` entre os comandos vai numa linha própria, para um comentário `--` no
    fim de um comando não o engolir.
  - No app, operação que precisa ser atômica vira **um comando SQL**. Ex.:
    `CriarAtividade` é `INSERT … SELECT … WHERE (SELECT count(*) …) < limite
    RETURNING *`; nenhuma linha devolvida = limite atingido.
- **Limites de tempo.** O driver remoto usa um cliente HTTP sem timeout e só
  respeita o `ctx`:
  - **Partida**: abrir o banco, migrar e, sem autenticação, gravar o usuário
    local dividem um prazo de 20 s (`prazoPartida` em `cmd/app/main.go`). O
    contexto dele termina antes de o servidor subir.
  - **Cada ida ao servidor**: sem prazo no `ctx`, `store/remoto.go` aplica 15 s.
    Um prazo que já exista fica como está (`/health` 2 s, `RegistrarUso` 5 s,
    partida e escritas do MCP 20 s).
  - **`Commit` do lote**: segue o `ctx` do `BeginTx`. Se ele já acabou, nada é
    enviado; se acabar com a requisição no ar, o erro não diz se o servidor
    gravou, mas o lote é atômico e a migração confere o que falta na próxima
    partida. `Rollback` não vai à rede.
- O `libsql-server` do teste local e do CI guarda sessão; o Turso de nuvem não.
  O teste remoto passa nos dois, mas só o Turso de verdade reproduz esse
  comportamento: rode-o contra um banco Turso descartável ao mexer no store.
- Migrações rodam na subida (`store.Migrar`), via `goose.Provider` sobre o
  `embed.FS`. Novas: `make migracao nome=descricao` (versão = timestamp UTC).
- **Migração concorrente.** Na Vercel, cada partida a frio migra, e duas podem
  disputar logo após um deploy com migração nova. `store.Migrar` cuida disso:
  - Sem nada pendente (`HasPending`), termina ali.
  - Antes de aplicar, garante um `UNIQUE INDEX` em `goose_db_version (version_id)`,
    que o goose não cria (e apaga versões repetidas que já existam). Cada migração
    grava a versão na mesma transação, então a instância que perder a corrida falha
    (no próprio SQL da migração ou no `INSERT` da versão) e o `ROLLBACK` desfaz tudo.
  - Depois de qualquer falha, espera (150 ms × tentativa, mais até 200 ms de
    jitter) e confere de novo: se a outra instância já aplicou tudo, segue sem
    erro, com um aviso no log; se ainda falta algo, tenta outra vez, até 3
    tentativas no total. Só então a partida falha.
  - O fim do `ctx` (prazo de 20 s da partida) interrompe as tentativas.
- Nos testes, `store.Memoria` abre `:memory:` com uma única conexão que nunca
  expira (cada conexão teria um banco diferente). `make test-turso` (e o CI)
  roda o store contra um `libsql-server` em Docker, o mesmo servidor do Turso.
- Backup: ver [Backup e restauração](#backup-e-restauração).

### Backup e restauração

O dump tem e-mails, hábitos e hashes de chaves: guarde-o fora do repositório, com
permissão restrita, e apague as cópias de teste.

```sh
umask 077; mkdir -p "$HOME/backups-checkin"
turso db shell <banco> .dump > "$HOME/backups-checkin/backup.sql"
make conferir-backup dump="$HOME/backups-checkin/backup.sql"   # cria backup.sql.db ao lado
```

`make conferir-backup` (`tools/backup`) só lê o dump e escreve num arquivo novo.
Falha, e apaga a cópia, se o dump estiver cortado, se `integrity_check` ou
`foreign_key_check` acusarem algo, ou se as tabelas, índices, triggers e migrações
não forem exatamente os desta versão do código. Recusa também o dump que deixa
transação aberta, e confere a cópia numa conexão nova, que só vê o que foi gravado
no arquivo. Ele não migra a cópia: rode-o no
commit da versão que gerou o dump (o `commit` do `/health`). O dump não consegue
escrever fora da cópia (`ATTACH` e `VACUUM INTO` são recusados). No fim mostra as linhas por tabela, sem conteúdo.
Compare com a origem (se alguém registrar algo entre os dois comandos, a diferença
é esperada):

```sh
turso db shell <banco> "SELECT 'usuarios', count(*) FROM usuarios
  UNION ALL SELECT 'atividades', count(*) FROM atividades
  UNION ALL SELECT 'metas_anteriores', count(*) FROM metas_anteriores
  UNION ALL SELECT 'checkins_dia', count(*) FROM checkins_dia
  UNION ALL SELECT 'emails_autorizados', count(*) FROM emails_autorizados
  UNION ALL SELECT 'tokens_api', count(*) FROM tokens_api"
```

Para ver o app subir, sem login, use **outra cópia**: ele grava um usuário local no
banco, e a cópia conferida é a que vai para a restauração. As variáveis vazias
impedem que um `.env` carregado aponte para o Turso ou ligue o login:

```sh
cp "$HOME/backups-checkin/backup.sql.db" "$HOME/backups-checkin/teste.db"
TURSO_DATABASE_URL= TURSO_AUTH_TOKEN= GOOGLE_CLIENT_ID= \
  DATABASE_PATH="$HOME/backups-checkin/teste.db" go run ./cmd/app
rm "$HOME"/backups-checkin/teste.db*
```

O app sem login usa um usuário local novo, então a Hoje aparece vazia: isso prova
que ele sobe, não que os dados estão certos (as contagens e o schema é que provam).

**Restaurar em produção**: crie outro banco na mesma região a partir da cópia
conferida (`turso db create <novo> --from-file backup.sql.db`), aponte
`TURSO_DATABASE_URL` e `TURSO_AUTH_TOKEN` para ele na Vercel e faça um novo deploy.
Não apague o banco antigo até conferir. Sessões e chaves de conexão continuam
valendo, porque o `AUTH_SECRET` não muda e os hashes vão no dump.

**Banco em arquivo** (Docker/VPS): `sqlite3 checkin.db ".backup backup.db"` com o
app rodando, ou copie o `.db` com ele parado.

**Ensaio de 22/12/2026**, com **dados sintéticos** e tudo local. A origem foi um
`libsql-server` (a imagem do `make test-turso`), não o Turso de produção, e o dump
veio do endpoint `/dump` dele, não da CLI:

- 15 atividades, 5.475 registros, 5 metas anteriores, 2 e-mails e 1 chave: contagens
  e conteúdo iguais na origem e na cópia, nas 7 tabelas;
- os 4 índices e os 2 triggers voltaram, e os triggers funcionaram (trocar
  a meta guardou a anterior; remover o e-mail apagou a chave);
- o app subiu sobre outra cópia sem migração pendente, mostrou as 15 atividades,
  registrou um check-in e respondeu ao `/mcp` com a chave criada na origem.

Falta repetir com um dump do banco de produção (precisa da CLI do Turso
autenticada) e experimentar o `--from-file` no Turso de nuvem. Em 22/12/2026 o dono
dispensou esse ensaio para lançar a 1.0.0.

## Modelo de dados (alvo do MVP)

Regra de ouro (Turso sem transação interativa): **cada operação do app é um
comando SQL**; ler antes de escrever só serve para montar a tela. `usuarios`
ganha só `ultimo_login_em` (0.3.0, gravado no callback do Google; sem coluna de fuso).

**`emails_autorizados`** (0.3.0) — allow list gerenciada pelos admins:

```sql
CREATE TABLE emails_autorizados (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  email           TEXT    NOT NULL UNIQUE COLLATE NOCASE,  -- normalizado em minúsculas
  adicionado_por  TEXT    NOT NULL,                        -- e-mail do admin
  criado_em       INTEGER NOT NULL
);
```

Adicionar é um `INSERT … SELECT … WHERE (SELECT count(*) FROM emails_autorizados) < 500`
(limite atômico num comando, como em `CriarAtividade`). Regras de negócio em
[REQUISITOS.md](REQUISITOS.md#8-regras-de-negócio).

**`atividades`** — recriada na 0.2.0 (`DROP` + `CREATE`, sem converter: os dados
da 0.1.0 são de teste; o SQLite não altera `CHECK`).

```sql
CREATE TABLE atividades (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  usuario_id      INTEGER NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
  nome            TEXT    NOT NULL,
  nome_chave      TEXT    NOT NULL,              -- minúsculas sem acento (Go)
  descricao       TEXT    NOT NULL DEFAULT '',
  tipo            TEXT    NOT NULL CHECK (tipo IN ('SIM_NAO', 'CONTAGEM', 'QUANTIDADE')),
  unidade         TEXT    NOT NULL DEFAULT '',   -- rótulo livre, ≤ 12
  valores_rapidos TEXT    NOT NULL DEFAULT '',   -- até 3, centésimos: '25000,50000,100000'
  modo_meta       TEXT    NOT NULL CHECK (modo_meta IN ('DIARIA', 'SEMANAL', 'DIAS_FIXOS', 'SEM_META')),
  alvo_dia        INTEGER CHECK (alvo_dia > 0),               -- centésimos; NULL só em SEM_META
  vezes_semana    INTEGER CHECK (vezes_semana BETWEEN 1 AND 7),
  dias_semana     INTEGER CHECK (dias_semana BETWEEN 1 AND 127), -- bit0 = seg … bit6 = dom
  meta_desde      TEXT    NOT NULL,              -- AAAA-MM-DD: desde quando vale a meta atual
  sequencia_desde TEXT,                          -- AAAA-MM-DD da última troca de modo
  arquivada_em    INTEGER,                       -- epoch ms; NULL = ativa
  criado_em       INTEGER NOT NULL,
  atualizado_em   INTEGER NOT NULL,
  cor             TEXT    NOT NULL DEFAULT 'terracota', -- 1.1.0, por ADD COLUMN; slug de domain.Cores
  CHECK ((modo_meta = 'SEM_META')   = (alvo_dia IS NULL)),
  CHECK ((modo_meta = 'SEMANAL')    = (vezes_semana IS NOT NULL)),
  CHECK ((modo_meta = 'DIAS_FIXOS') = (dias_semana IS NOT NULL)),
  CHECK (tipo <> 'SIM_NAO' OR alvo_dia IS NULL OR alvo_dia = 100),
  CHECK (tipo <> 'SIM_NAO' OR valores_rapidos = '')
);
CREATE UNIQUE INDEX atividades_usuario_nome ON atividades (usuario_id, nome_chave);
```

`cor` é a exceção à regra dos enums: slug em minúsculas (o mesmo do `data-cor`) e
**sem `CHECK`**, porque mudar a paleta exigiria recriar a tabela. O domínio valida
na escrita, e um slug desconhecido é lido como `terracota`. A migração só
acrescenta a coluna, com padrão: a 1.0.0, que lista as colunas em todo comando,
continua lendo e gravando no mesmo banco durante o deploy, sem apagar a cor.

O formato de `valores_rapidos` (lista de inteiros separados por vírgula, sem
espaços) é validado pelo domínio; o banco só garante que Sim/não não tem nenhum.

**`metas_anteriores`** + trigger (0.2.0) — versionamento da meta sem transação:

```sql
CREATE TABLE metas_anteriores (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  atividade_id INTEGER NOT NULL REFERENCES atividades (id) ON DELETE CASCADE,
  desde        TEXT    NOT NULL,   -- inclusivo
  ate          TEXT    NOT NULL,   -- exclusivo (= meta_desde da versão seguinte)
  modo_meta    TEXT    NOT NULL,
  alvo_dia     INTEGER,
  vezes_semana INTEGER,
  dias_semana  INTEGER
);
CREATE INDEX metas_anteriores_atividade ON metas_anteriores (atividade_id, desde);

-- +goose StatementBegin
CREATE TRIGGER guarda_meta_anterior AFTER UPDATE OF meta_desde ON atividades
WHEN NEW.meta_desde > OLD.meta_desde
BEGIN
  INSERT INTO metas_anteriores (atividade_id, desde, ate, modo_meta, alvo_dia, vezes_semana, dias_semana)
  VALUES (OLD.id, OLD.meta_desde, NEW.meta_desde, OLD.modo_meta, OLD.alvo_dia, OLD.vezes_semana, OLD.dias_semana);
END;
-- +goose StatementEnd
```

Editar é **um `UPDATE`**; no `SET`, as expressões leem os valores antigos, então o
próprio SQL decide se a meta mudou. A guarda do tipo (RN-11) fica no `WHERE`
(entra com `checkins_dia`, na 0.3.0): nenhuma linha devolvida + atividade
existente = 422 **sem alteração parcial**.

```sql
-- name: AtualizarAtividade :one
UPDATE atividades SET
  nome = @nome, nome_chave = @nome_chave, descricao = @descricao,
  tipo = @tipo, unidade = @unidade, valores_rapidos = @valores_rapidos, cor = @cor,
  meta_desde = CASE WHEN modo_meta IS NOT @modo_meta OR alvo_dia IS NOT @alvo_dia
                      OR vezes_semana IS NOT @vezes_semana OR dias_semana IS NOT @dias_semana
                    THEN @hoje ELSE meta_desde END,
  sequencia_desde = CASE WHEN modo_meta IS NOT @modo_meta THEN @hoje ELSE sequencia_desde END,
  modo_meta = @modo_meta, alvo_dia = @alvo_dia, vezes_semana = @vezes_semana, dias_semana = @dias_semana,
  atualizado_em = @agora
WHERE id = @id AND usuario_id = @usuario_id
  AND (tipo = @tipo OR NOT EXISTS (
        SELECT 1 FROM checkins_dia c WHERE c.atividade_id = atividades.id AND c.valor > 0))
RETURNING *;
```

O trigger e o `CASE` são testados nos **dois drivers** (local e libSQL),
inclusive a criação do trigger pelo goose em lote.

**`checkins_dia`** (0.3.0) — uma linha por atividade por dia, com o **total**:

```sql
CREATE TABLE checkins_dia (
  atividade_id  INTEGER NOT NULL REFERENCES atividades (id) ON DELETE CASCADE,
  data          TEXT    NOT NULL,                                  -- AAAA-MM-DD (São Paulo)
  valor         INTEGER NOT NULL CHECK (valor BETWEEN 0 AND 99999999), -- centésimos
  atualizado_em INTEGER NOT NULL,
  PRIMARY KEY (atividade_id, data)
);
```

Comandos (dono e "não arquivada" conferidos no próprio SQL; nenhuma linha
devolvida = 404/422):

```sql
-- name: SomarCheckin :one          -- contagem e quantidade (+valor)
INSERT INTO checkins_dia (atividade_id, data, valor, atualizado_em)
SELECT a.id, @data,
       min(@delta, CASE a.tipo WHEN 'CONTAGEM' THEN 99999900 ELSE 99999999 END),
       @agora
FROM atividades AS a
WHERE a.id = @atividade_id AND a.usuario_id = @usuario_id AND a.arquivada_em IS NULL
ON CONFLICT (atividade_id, data) DO UPDATE
  SET valor = min(checkins_dia.valor + excluded.valor,
                  (SELECT CASE t.tipo WHEN 'CONTAGEM' THEN 99999900 ELSE 99999999 END
                   FROM atividades AS t WHERE t.id = checkins_dia.atividade_id)),
      atualizado_em = excluded.atualizado_em
RETURNING valor;

-- name: DefinirCheckin :one        -- sim/não (0|100) e editor de dia (total)
--   mesma forma, com @valor no SELECT e DO UPDATE SET valor = excluded.valor, ...

-- name: SubtrairCheckin :one       -- "−", desfazer
INSERT INTO checkins_dia (atividade_id, data, valor, atualizado_em)
SELECT a.id, @data,
       CASE WHEN EXISTS (SELECT 1 FROM checkins_dia AS c
                         WHERE c.atividade_id = a.id AND c.data = @data)
            THEN min(@delta, 99999999) ELSE 0 END,
       @agora
FROM atividades AS a
WHERE a.id = @atividade_id AND a.usuario_id = @usuario_id AND a.arquivada_em IS NULL
ON CONFLICT (atividade_id, data) DO UPDATE
  SET valor = max(checkins_dia.valor - excluded.valor, 0), atualizado_em = excluded.atualizado_em
RETURNING valor;
```

(Os `CAST` que o sqlc exige foram omitidos; o texto exato está em
`internal/store/queries/checkins.sql`.)

- `SomarCheckin` para no teto do tipo (`domain.TetoDia`): 999.999 na Contagem,
  sempre inteiro, e 999.999,99 na Quantidade.
- `SubtrairCheckin` para no piso 0 e também é um `INSERT … ON CONFLICT`, para
  sempre devolver o total quando a atividade aceita registro: um dia sem linha
  ganha uma com valor 0. Assim, nenhuma linha devolvida só quer dizer atividade
  inexistente, de outro usuário ou arquivada, e o caso comum não precisa de uma
  segunda consulta.
- Linhas com valor 0 ficam e contam como "sem registro".
- **Hoje ≤ 3 consultas**: atividades ativas **já com as versões anteriores
  da meta** (`ListarAtividadesComMetas`); `checkins_dia` dessas atividades
  (`ListarCheckinsDesde`, por `JOIN` com `usuario_id`); e, só quando o lido
  não basta para o estado da tela, uma 3ª barata (sem ativas: quantas
  arquivadas; ativas sem registro: se há algum check-in). Nunca uma consulta
  por atividade. Progresso, seção, resumo, sequência e recorde são
  calculados em Go puro (`internal/domain`). Os registros vêm **sem janela
  de datas** (desde `DataMinimaCheckin`): a sequência começa no primeiro
  registro (RN-19) e o recorde olha todo o histórico (RN-20). Só a Hoje
  completa e a resposta htmx do check-in (que avalia a sequência só do card
  devolvido) leem o histórico; a folha [⋯] e o check-in sem JS leem só a
  janela do dia (`InicioJanelaHoje`) e montam a Hoje sem sequência
  (`MontarHojeSemSequencia`). O check-in com htmx fica em **4 comandos**:
  a atividade (`ObterAtividade`, para validar), as ativas com as versões, os
  registros e a gravação. Referência: 100 atividades × 10 anos de registros
  diários montam a Hoje em ~40 ms (`BenchmarkMontarHoje_…`).
- **Versões da meta numa coluna JSON** (decisão da CI-20): a meta da época
  (RN-14, RN-15) vale para todo o card, não só para a sequência: progresso
  da semana, seção (RN-16), celebração (`Fechou`) e o resumo da seção
  (que soma as **outras** atividades também, inclusive na resposta OOB do
  check-in). Por isso a Hoje, a folha e o check-in com htmx precisam das
  versões de **todas** as ativas. Em vez de uma consulta a mais (que
  estouraria os 4 comandos do check-in e não caberia nas 3 da Hoje com o
  estado vazio), `ListarAtividadesComMetas` traz em cada linha de atividade
  uma subconsulta correlacionada `json_group_array(json_array(id, desde, ate,
  modo_meta, alvo_dia, vezes_semana, dias_semana))` sobre
  `metas_anteriores` (índice `(atividade_id, desde)`; `'[]'` sem versões).
  O Go lê o JSON (`lerMetasJSON`) e **ordena por `(desde, id)`**: não
  dependemos da ordem de agregação do SQLite. A listagem de Atividades
  (`ListarAtividades`) continua sem a coluna.
- **Meta do card** (`CardHoje.Meta`, `MetaDoCard`): o dia exibido (hoje ou
  um dia passado da folha) usa a meta vigente nele: modo, alvo do dia e
  dias programados; em X por semana, o X vigente em `min(domingo, hoje)`,
  com cada dia da semana contado com o alvo vigente nele (como o motor de
  períodos). Na semana de uma troca de modo para X por semana, os dias
  anteriores à troca são exibidos como dias dessa semana (RN-18). As views
  leem modo, alvo, X e dias de `CardHoje.Meta`, nunca da meta atual da
  atividade; "faltam X" na folha também (`Atividade.ChipFaltam(meta, …)`).
- Motor de períodos (`internal/domain/sequencia.go`): `AvaliarPeriodos(modo,
  metaEm, registros, inicio, hoje)` lista os períodos exigidos (dias ou
  semanas seg–dom) como cumprido, não cumprido ou pendente (na semana, cada
  dia até `min(domingo, hoje)` com o alvo vigente nele; um dia com meta de
  outro modo, na semana da troca de modo, usa a meta da semana); `Sequencia` e
  `Recorde` contam sobre essa lista. A meta entra como `MetaNoDia` (a meta
  vigente em cada data): na Hoje e no check-in, `MetaDaEpoca(atividade,
  versões)`, que é `MetaVigente` (RN-14) sobre a meta atual e as versões de
  `metas_anteriores`. Assim cada dia é avaliado com o alvo e os dias
  programados da época, e cada semana com o X vigente em `min(domingo,
  hoje)` (RN-15): aumentar a meta não apaga uma sequência nem pinta o
  passado de cinza (Q7). A troca de modo recomeça sequência e recorde pelo
  início da avaliação em `sequencia_desde` (RN-18). `MetaUnica(meta)` avalia
  todo o passado com uma meta só (testes, e o mesmo resultado quando a meta
  nunca mudou).
- Arquivar/desarquivar = `UPDATE … SET arquivada_em = @agora | NULL`. Excluir =
  `DELETE` (cascata). Número para a confirmação:
  `SELECT count(*) FROM checkins_dia WHERE atividade_id = ? AND valor > 0`.

**`tokens_api`** (0.6.0) — chaves de conexão para assistentes de IA (MCP):

```sql
CREATE TABLE tokens_api (
  id            INTEGER PRIMARY KEY AUTOINCREMENT,
  usuario_id    INTEGER NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
  nome          TEXT    NOT NULL,                  -- 1–40: "Muse no celular"
  hash          TEXT    NOT NULL UNIQUE,           -- hex(sha256(chave))
  sufixo        TEXT    NOT NULL,                  -- 4 últimos caracteres
  escopo        TEXT    NOT NULL CHECK (escopo IN ('LEITURA', 'ESCRITA')),
  expira_em     INTEGER,                           -- epoch ms; NULL = sem vencimento
  ultimo_uso_em INTEGER,                           -- epoch ms; gravado no máx. 1×/h
  criado_em     INTEGER NOT NULL,
  CHECK (expira_em IS NULL OR expira_em > criado_em)
);
CREATE INDEX tokens_api_usuario ON tokens_api (usuario_id);

-- +goose StatementBegin
CREATE TRIGGER apaga_tokens_ao_remover_email AFTER DELETE ON emails_autorizados
BEGIN
  DELETE FROM tokens_api WHERE usuario_id IN (SELECT id FROM usuarios WHERE email = OLD.email);
END;
-- +goose StatementEnd
```

- **Limite atômico (RN-28)**: `INSERT INTO tokens_api (…) SELECT … WHERE (SELECT count(*) FROM tokens_api WHERE usuario_id = @usuario_id AND (expira_em IS NULL OR expira_em > @agora)) < 5 RETURNING id`.
- **Revogação**: `DELETE FROM tokens_api WHERE id = @id AND usuario_id = @usuario_id RETURNING hash` e invalidação imediata do cache local (outras instâncias expiram em ≤ 60 s).
- **Atualização de `ultimo_uso_em` (RN-34)**: `UPDATE tokens_api SET ultimo_uso_em = @agora WHERE id = @id AND (ultimo_uso_em IS NULL OR ultimo_uso_em < @agora - 3600000)`, executada em paralelo com a tool (`sync.WaitGroup.Go`) e aguardada antes da resposta, com guarda em memória para evitar escritas repetidas no Turso.
- **Trigger de allow list**: apagar um e-mail em `emails_autorizados` remove imediatamente os tokens daquele usuário no banco, impedindo que tokens antigos voltem a valer se o e-mail for readicionado depois. Testado nos dois drivers (local e libSQL).

## Testes

- `internal/domain`: tabelas de casos para validação e regras (o foco).
- `internal/auth`: assinatura, adulteração e expiração do cookie.
- `internal/config`: combinações proibidas em produção.
- `internal/web/handlers`: o `http.Handler` completo (roteador + middlewares)
  com `httptest` e SQLite em memória, cobrindo htmx vs. sem htmx, 422, OOB,
  CSRF, isolamento entre usuários e redirect de login.

`make test` roda tudo com `-race`.

### Desempenho (RNF-04, CI-28)

Cada consulta ao Turso é uma ida e volta HTTP (sem sessão, ver [Banco](#banco)),
então o que importa é o **número de consultas** por pedido, não o tamanho do
histórico. `internal/mcp/orcamento_test.go` sobe o app inteiro (web + `/mcp`,
com cookie de sessão e chave de conexão) sobre 15 atividades ativas com 1 ano
de `checkins_dia`, metas versionadas (linhas em `metas_anteriores`), uma arquivada e outro usuário no banco,
e trava o orçamento de cada rota:

| Rota | Orçamento | Hoje |
|---|---:|---:|
| `GET /` (e `?data=`) | ≤ 3 | 2 |
| `GET /atividades/{id}` (e `?mes=`, calendário) | ≤ 3 | 3 |
| `POST /atividades/{id}/checkin` com htmx (definir, somar, subtrair) | ≤ 4 | 4 |
| `POST /atividades/{id}/checkin` sem JS (Sim/não; somar e subtrair) | ≤ 4 | 2–4 |
| `POST /conta/dados` ([medições](#baixar-meus-dados)) | ≤ 3 | 3 |
| MCP `ver_dia`, `listar_atividades`, `ver_historico` | ≤ 3 | 2–3 |
| MCP `registrar_checkin`, `corrigir_dia` | ≤ 4 | 4 |
| Autenticação do MCP (nova sessão, cache quente) | 0 | 0 |

O mesmo teste roda com 3 atividades e uma semana e exige o **mesmo** número
de consultas (zero N+1). Baixar um orçamento é bem-vindo; subir exige rever o
RNF-04 e o [MCP.md](MCP.md).

Latência: `make bench` mede cada rota (p50/p95 e consultas por operação) em
SQLite em memória, o tempo do servidor sem rede; `make bench-turso` faz o
mesmo contra um `libsql-server` em Docker ou, com
`CHECKIN_BENCH_LIBSQL_URL`/`CHECKIN_BENCH_LIBSQL_TOKEN`, contra um banco Turso
**descartável** (o benchmark migra o schema e cria e apaga os próprios
usuários). O relógio do app anda 2 s por requisição ao MCP (limite de uso);
o dos caches de autenticação e da sessão fica parado, como numa instância
quente. Estimativa no Turso real: tempo do `make bench-turso` + consultas ×
ida e volta até a região do banco. Medido em 2026-12-18 (Ryzen 7 7700, 200
iterações, p50/p95 em ms):

| Rota | Em memória | libSQL local (HTTP) |
|---|---:|---:|
| `GET /` | 4,5 / 5,2 | 20,3 / 21,5 |
| `GET /atividades/{id}` | 0,7 / 1,2 | 4,4 / 5,3 |
| `POST …/checkin` (htmx) | 3,7 / 4,2 | 23,7 / 24,9 |
| `POST …/checkin` (somar, sem JS) | 0,6 / 1,1 | 7,6 / 8,3 |
| MCP `ver_dia` | 4,9 / 5,4 | 20,8 / 21,9 |
| MCP `ver_historico` (todas, 31 dias) | 8,6 / 9,5 | 25,9 / 27,3 |
| MCP `registrar_checkin` | 4,6 / 12,2 | 24,1 / 25,4 |
| MCP autenticação (sessão nova, cache quente) | 1,0 / 1,4 | 0,9 / 1,4 |

A Hoje lê o histórico inteiro das ativas (a sequência e o recorde olham desde
o primeiro registro, RN-19, RN-20): ~3.800 linhas por pedido nesta carga. É o
que domina o tempo no libSQL local e o que o Turso cobra como linhas lidas. A
consulta (`ListarCheckinsDesde`) não tem `ORDER BY`: ordenar numa `TEMP B-TREE`
contaria cada linha de novo, e o store põe tudo num mapa. Um teste trava o plano.

Em produção, a linha `requisição` do log traz a `duracao` e o grupo `saida`,
com o tempo de rede dos pedidos HTTP que ela fez (as consultas ao Turso e, no
login, o Google): `pedidos`, `conexoes_novas`, `ociosidade` (maior tempo parada
de uma conexão reaproveitada), `dns`, `tcp`, `tls` e `espera` (do pedido enviado
ao 1º byte da resposta, sem a leitura do corpo). No JSON, as durações saem em
nanossegundos. Como ler um pedido lento:

- `tcp` e `tls` altos: conexão reaberta;
- `espera` alta com `conexoes_novas` = 0: demora do banco ou da rede;
- `duracao` bem maior que a soma dos tempos de `saida`: tempo no próprio
  processo (CPU, instância voltando de uma suspensão) ou lendo um corpo grande;
- `ociosidade` bem menor que o intervalo entre os logs: indício de instância
  suspensa, com o relógio dela parado.

`pedidos` conta conexões obtidas: uma nova tentativa após a conexão cair soma
mais um sem ser outra consulta, e uma falha antes de conectar aparece com 0. Os
tempos supõem consultas em série; no `/mcp`, o registro do último uso da chave
pode rodar junto e misturá-los. Suspensão antes de o pedido chegar ao app não
aparece na `duracao`.

**Em produção** (conferido em 22/12/2026):

- **Região**: a função da Vercel e o banco Turso de produção estão os dois em `iad1`
  (Virgínia), segundo a configuração do deploy e a da integração Turso.
- **p50/p95: amostra insuficiente.** A Vercel (plano Hobby) guarda 1 h de log, e as
  consultas de observabilidade exigem um plano pago. Na janela lida (23h34 de 22/12 a
  0h29 de 23/12, UTC) não houve nenhuma requisição de uso. O que existe são as
  leituras registradas na [#35](https://github.com/rkenjiak/checkin/issues/35), com
  menos de 20 pedidos por rota. Nesse tamanho o p95 é o próprio pior caso:

  | Rota (v0.7.0) | Pedidos | p50 | Pior caso |
  |---|---:|---:|---:|
  | `GET /` | 17 | 10 ms | 154 ms |
  | `POST /atividades/{id}/checkin` | 18 | 62 ms | 202 ms |
  | `/mcp` (tools) | 4 | — | 148 ms |

  Na v0.7.1, um check-in levou 554 ms no servidor, 550 deles esperando o Turso, sem
  causa confirmada. O alvo de 200 ms **não está comprovado** para o check-in.
- **Linhas no Turso**: o banco de produção somou 9.218 linhas lidas e 231 escritas da
  criação (16/12) até 22/12, 23h10 UTC, contra 500 milhões de leituras por mês no
  plano gratuito. O número junta web e assistente; o Turso não os separa.

Para medir o p50/p95, junte num arquivo as linhas JSON de `requisição`, uma por
linha, copiando os logs dentro da janela de 1 h depois do uso. Procure ao menos 100
pedidos por rota:

```sh
jq -rs 'map(select(.msg == "requisição" and .status < 400)
    | .rota = "\(.metodo) \(.caminho | gsub("/[0-9]{4}-[0-9]{2}-[0-9]{2}"; "/{data}") | gsub("/[0-9]+"; "/{id}"))")
  | group_by(.rota)[] | (map(.duracao / 1e6) | sort) as $ms | ($ms | length) as $n
  | [.[0].rota, $n, $ms[(($n * 0.50) | ceil) - 1], $ms[(($n * 0.95) | ceil) - 1]] | @tsv' requisicoes.jsonl
```

As colunas são rota, pedidos, p50 e p95 em milissegundos.

## Ferramentas

Versões fixadas no `Makefile` e instaladas em `./bin` com a versão no nome
(mudar a versão faz o `make` instalar a nova). O `templ` é dependência de
ferramenta do `go.mod` (`go tool templ`), para que gerador e runtime tenham
sempre a mesma versão.

| Comando | O quê |
|---|---|
| `make dev` | templ watch + tailwind watch + air (hot reload) |
| `make generate` | templ + sqlc + CSS minificado |
| `make icones` | regera os PNG dos ícones (favicon, iOS, PWA) a partir dos SVG em `static/img` e `assets` (precisa do ImageMagick; os PNG são commitados) |
| `make fonte` | regera o subset `static/fonts/plus-jakarta-sans.woff2` a partir do TTF oficial fixado (precisa do fonttools; o woff2 é commitado e trocar a fonte exige subir o `?v=` de `static.URLFonte`) |
| `make test` | testes com race detector |
| `make bench` / `make bench-turso` | latência e consultas por rota com 15 atividades e 1 ano de registros, em memória / contra libSQL ou Turso ([Desempenho](#desempenho-rnf-04-ci-28)) |
| `make conferir-backup dump=…` | restaura um dump numa cópia local e confere ([Backup e restauração](#backup-e-restauração)) |
| `make lint` | gofmt + go vet + golangci-lint |
| `make vuln` | govulncheck: vulnerabilidades conhecidas que o código realmente chama (também no CI e toda segunda) |
| `make build` | gera e compila `./bin/checkin` com versão/commit via `-ldflags` |
| `make docker` | imagem Docker |

**Dependências**: o Dependabot (`.github/dependabot.yml`) abre PRs semanais
para a `develop` com as libs Go (`go.mod`, inclusive o `templ`), as GitHub
Actions e as imagens do `Dockerfile`; as atualizações menores de Go vêm num
PR só. As ferramentas fixadas no `Makefile` e o htmx são atualizados à mão,
trocando a versão no topo do `Makefile`.

**Imagem do `libsql-server`** (`make test-turso`, `make bench-turso` e CI): fixada
por versão e digest em dois lugares, `LIBSQL_IMAGEM` no `Makefile` e o serviço
`libsql` em `.github/workflows/ci.yml`. O Dependabot não a atualiza. Para trocar:

1. Veja as versões em
   [ghcr.io/tursodatabase/libsql-server](https://github.com/tursodatabase/libsql/pkgs/container/libsql-server).
2. Pegue o digest do índice multi-arquitetura (a linha `Digest` do topo, não a de
   uma plataforma): `docker buildx imagetools inspect ghcr.io/tursodatabase/libsql-server:vX.Y.Z`.
3. Ponha a mesma referência `…:vX.Y.Z@sha256:…` nos dois arquivos. Com o digest,
   o Docker ignora a tag, então os dois têm de mudar juntos.
4. Rode `make test-turso`.

## Deploy

**Vercel + Turso** (principal): o projeto usa o preset **Container**, que
constrói o `Dockerfile` e roda a imagem como Vercel Function. Na Vercel:

1. Na integração Turso (Marketplace), crie um banco para o checkin e conecte-o
   ao projeto **só no ambiente Production**. Ela cria `TURSO_DATABASE_URL` e
   `TURSO_AUTH_TOKEN`.
2. Variáveis do projeto (Production): `PORT=8080` (a Vercel assume a porta 80
   sem ela), `AUTH_SECRET`, `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`,
   `ADMIN_EMAILS`. `APP_ENV=production` já vem da imagem. `ALLOWED_EMAILS`
   ainda funciona, mas está descontinuada (aviso no log).
3. `BASE_URL` é opcional: sem ela o app usa o domínio de produção da Vercel
   (`VERCEL_PROJECT_PRODUCTION_URL`). Defina-a ao usar domínio próprio. O
   callback do Google é `$BASE_URL/auth/google/callback`.

O commit do `/health` vem de `VERCEL_GIT_COMMIT_SHA`; a versão, da última release do `CHANGELOG.md` (o build da Vercel não passa `VERSAO`), com `-preview` nos previews.

**Ambientes e branches**:

| Branch | Ambiente Vercel | Banco |
|---|---|---|
| `main` | Production | Turso de produção (obrigatório: sem ele o app recusa subir) |
| `develop` | Preview, só por deploy manual | Turso de preview, se conectado; senão SQLite descartável em `/tmp` |
| demais | nenhum deploy | — |

- **Produção é automática**: o merge na `main` cria o deploy na Vercel pela
  integração com o GitHub (na v0.7.1, 3 s depois do merge, no ar em pouco mais de
  1 min). Nenhum workflow daqui publica na Vercel; o `release.yml` só cria a tag e
  o GitHub Release e faz o back-merge. Confira a versão em `/health`.
- **Preview não é automático**: nem PR nem push na `develop` geram um. O dono o
  desligou no projeto da Vercel para não estourar o limite de deploys, embora o
  `vercel.json` (`git.deploymentEnabled`) ainda libere a `develop`; ele desliga
  todas as outras branches, menos a `main`. Quando precisar de um, faça um deploy
  manual.
- A branch de produção é configuração do projeto, não do `vercel.json`: em
  *Settings → Environments → Production*, troque para `main`. A Vercel começa
  com a branch padrão do repositório, que aqui é a `develop`.
- **Banco descartável do preview**: sem `TURSO_DATABASE_URL` no ambiente
  Preview, o app usa `/tmp/checkin.db` e avisa no log. Ele começa vazio a cada
  partida a frio e cada instância tem o seu, então serve para ver a tela, não
  para testar dados. Para um preview com dados que persistem, conecte um
  **segundo** banco Turso (ex. `checkin-preview`) ao ambiente Preview. Nunca o
  de produção, porque o preview roda as migrações da `develop`.
- **Sem login no preview**: o preview roda com `ALLOW_NO_AUTH=true` (usuário
  local único), definida **só no ambiente Preview** (na produção da Vercel,
  `VERCEL_ENV=production`, o app recusa subir se `ALLOW_NO_AUTH=true` estiver
  definida). As variáveis do Google (`GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`)
  e `ADMIN_EMAILS` ficam **só em Production**: se `GOOGLE_CLIENT_ID` chegar ao
  preview, o login com Google liga e o callback não bate com o domínio. Quem
  barra o acesso ao preview é a Deployment Protection da Vercel (Vercel
  Authentication), que precisa ficar ligada; sem ela, qualquer um com o link usa
  o app. Conferido em 22/12/2026: proteção ligada para tudo menos os domínios de
  produção, `ALLOW_NO_AUTH` só no Preview, e pedidos anônimos a `/`, `/health` e
  `/mcp` de um preview antigo da `develop` (URL do deploy e da branch) recebem 302 para o login da
  Vercel, sem chegar ao app. Para repetir: `curl -sI <url-do-preview>/`.

**Docker/VPS**: a imagem final é `distroless/static` (sem shell), roda como
`nonroot`, escuta em `$PORT` (8080) e, sem `TURSO_DATABASE_URL`, guarda o banco
no arquivo `/data/checkin.db`: monte um volume em `/data`.

```sh
docker run -d --name checkin -p 8080:8080 -v checkin-dados:/data \
  -e BASE_URL=https://checkin.exemplo.com \
  -e AUTH_SECRET="$(openssl rand -base64 32)" \
  -e GOOGLE_CLIENT_ID=... -e GOOGLE_CLIENT_SECRET=... \
  -e ADMIN_EMAILS=voce@gmail.com \
  checkin:<versao>
```

Coloque um proxy com TLS na frente (Caddy é o mais simples). Gere o
`AUTH_SECRET` uma vez e guarde: trocá-lo desloga todo mundo.

**Fly.io**: a mesma imagem; crie um volume e monte em `/data`, defina os
segredos com `fly secrets set` e use `/health` como health check. Uma única
máquina (SQLite não é compartilhado entre instâncias).

## Próximos passos

O trabalho até a 1.0 e o que vem depois estão em [BACKLOG.md](BACKLOG.md): issues em ordem de
execução, uma PR vertical cada, com critérios de aceite. Contrato MCP em
[MCP.md](MCP.md), telas em [UX.md](UX.md) e visual em
[IDENTIDADE_VISUAL.md](IDENTIDADE_VISUAL.md).
