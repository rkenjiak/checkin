# Fluxo de trabalho: gitflow, changelog e versões

## Branches

| Branch | Sai de | Volta para | Para quê |
|---|---|---|---|
| `main` | — | — | Só código **lançado**. Cada merge aqui vira uma tag `vX.Y.Z`. |
| `develop` | `main` | — | Integração: a próxima versão em construção. Branch padrão do GitHub. |
| `feature/<nome>` | `develop` | `develop` | Uma funcionalidade, correção ou doc. Vida curta. |
| `release/X.Y.Z` | `develop` | `main` (e `develop` pelo back-merge) | Congela a versão; só ajustes finais. |
| `hotfix/X.Y.Z` | `main` | `main` (e `develop` pelo back-merge) | Correção urgente em produção. |

Ninguém commita direto em `main` ou `develop`: tudo entra por PR, que precisa do
CI verde (lint, testes, código gerado em dia).

### Como fazer o merge

- `feature/*` → `develop`: **squash**. O título do PR vira o commit, então use
  Conventional Commits.
- `release/*` e `hotfix/*` → `main`: **merge commit** (não squash). Assim o
  back-merge `main → develop` não gera conflito nem duplica commits.

## Mensagens de commit: Conventional Commits

`<tipo>(escopo opcional): descrição no imperativo, em português`

| Tipo | Quando | Efeito na versão |
|---|---|---|
| `feat` | funcionalidade nova | menor (`0.X.0`) |
| `fix` | correção de bug | patch (`0.0.X`) |
| `docs`, `refactor`, `test`, `chore`, `ci`, `build`, `perf`, `style` | o resto | nenhum por si só |
| `!` após o tipo, ou `BREAKING CHANGE:` no corpo | quebra compatibilidade | maior (`X.0.0`) |

Exemplos: `feat(checkin): registra check-in do dia`, `fix: corrige fuso no
calendário`, `feat!: troca meta semanal por dias da semana`.

## Changelog

[`CHANGELOG.md`](../CHANGELOG.md) segue o [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/)
e é escrito **para quem usa o app**, não é uma lista de commits.

- Todo PR que muda comportamento acrescenta uma linha em **[Não lançado]**,
  na seção certa: Adicionado, Modificado, Descontinuado, Removido, Corrigido,
  Segurança. Refatoração, CI e testes normalmente não entram.
- Ninguém edita os números de versão à mão: `make release`/`make hotfix-finalizar`
  fazem isso (ferramenta em `tools/changelog`).

## Versionamento semântico

`MAIOR.MENOR.PATCH`, a partir da `1.0.0`: `PATCH` para correções, `MENOR` para
funcionalidades compatíveis e `MAIOR` para quebras. Conta como quebra o que
obriga quem usa a refazer algo: perder dados, reconectar um assistente ou mudar
a configuração de quem hospeda.

A `1.0.0` é a próxima versão: o MVP de [REQUISITOS.md](REQUISITOS.md) está
completo e o dono aceitou o uso real em 22/12/2026. Nas versões `0.x.y`,
qualquer versão menor podia quebrar compatibilidade.

A versão aparece em `/health` e no log de subida (injetada via `-ldflags`
a partir de `git describe --tags`).

## Passo a passo

### Funcionalidade

```sh
git switch develop && git pull
git switch -c feature/checkin-diario
# ... código, testes, linha no CHANGELOG em [Não lançado] ...
git push -u origin HEAD
gh pr create --base develop --fill
```

### Release

```sh
make release versao=0.2.0
```

1. Cria `release/0.2.0` a partir da `develop` atualizada.
2. Move o conteúdo de [Não lançado] para `## [0.2.0] - <data>` e atualiza os links.
3. Commita `chore(release): v0.2.0`, faz push e abre o PR para `main` com as notas.

Ajustes de última hora vão como commits na própria `release/0.2.0` (editando a
seção `[0.2.0]` do changelog). Ao fazer o merge (merge commit) na `main`, o
workflow [`release.yml`](../.github/workflows/release.yml):

1. lê a versão mais recente do CHANGELOG;
2. cria a tag `v0.2.0` e o GitHub Release com as notas e os binários Linux
   (amd64 e arm64) + `SHA256SUMS`;
3. faz o back-merge `main → develop`. Se der conflito, avisa no log e você faz à mão:
   `git switch develop && git pull && git merge origin/main && git push`.

### Hotfix

```sh
make hotfix versao=0.2.1        # cria hotfix/0.2.1 a partir da main
# ... correção + linha em [Não lançado] → Corrigido ...
git commit -am "fix: ..."
make hotfix-finalizar           # carimba o CHANGELOG e abre o PR para main
```

O back-merge de um hotfix costuma conflitar no `CHANGELOG.md` (a `develop` tem
os próprios itens em [Não lançado]). Resolva mantendo os dois: os itens da
`develop` em [Não lançado] e a seção nova do hotfix logo abaixo.

## Proteção de branches

- `main`: PR obrigatório com os checks do `ci.yml` verdes, sem force-push e sem
  deleção.
- `develop`: sem force-push e sem deleção (sem exigir PR para que o back-merge
  automático de `release.yml` via `GITHUB_TOKEN` continue funcionando).
