<img src="assets/icon.svg" width="64" height="64" alt="">

# CheckIn

Check-ins nas suas atividades: academia, corrida, beber água, estudar para o
concurso... Go + Templ + htmx + SQLite (Turso em produção), num binário só.

## Rodar local

Precisa de Go 1.27+ (e `gcc`, só para compilar o sqlc na primeira vez).

```sh
make dev      # instala as ferramentas em ./bin na primeira vez; abre em http://localhost:8080
```

Sem `GOOGLE_CLIENT_ID` o app roda sem login, com um usuário local (que é
admin). Para testar o login com Google, copie `.env.example` para `.env`,
preencha (inclusive `ADMIN_EMAILS` com o seu e-mail: lista vazia não libera
ninguém) e carregue com `set -a; . ./.env; set +a` antes do `make dev`.

## Tarefas

```sh
make test     # testes (com -race)
make lint     # gofmt + go vet + golangci-lint
make vuln     # govulncheck: vulnerabilidades conhecidas nas dependências e no Go
make generate # templ + sqlc + tailwind (código gerado é commitado)
make build    # ./bin/checkin com versão e commit embutidos
make docker   # imagem Docker (distroless)
make migracao nome=adiciona_checkins
make conferir-backup dump=backup.sql   # restaura um dump numa cópia local e confere
make release versao=1.1.0   # gitflow: abre release/1.1.0 e o PR para main
```

## Documentação

- [docs/REQUISITOS.md](docs/REQUISITOS.md): o que o MVP precisa fazer, decisões, regras e exemplos de teste.
- [docs/UX.md](docs/UX.md): navegação, telas (wireframes celular e PC), fluxos, microinterações, acessibilidade e PWA.
- [docs/ACESSIBILIDADE.md](docs/ACESSIBILIDADE.md): auditoria de acessibilidade do MVP (método, resultado) e roteiro manual com leitor de tela e texto grande.
- [docs/IDENTIDADE_VISUAL.md](docs/IDENTIDADE_VISUAL.md): identidade "Caderno Vivo": voz, paleta, tipografia, ícones e tokens do Tailwind.
- [docs/BACKLOG.md](docs/BACKLOG.md): épicos, roadmap e issues em ordem de execução.
- [docs/ARQUITETURA.md](docs/ARQUITETURA.md): decisões técnicas, modelo de dados, rotas, convenções, segurança e deploy.
- [docs/MCP.md](docs/MCP.md): contrato do servidor MCP (transporte, autenticação, tools, erros e limites).
- [docs/FLUXO_GIT.md](docs/FLUXO_GIT.md): gitflow, Conventional Commits, changelog e releases.
- [CHANGELOG.md](CHANGELOG.md): o que mudou em cada versão.

## Sobre o projeto

Este repositório é um projeto de uso pessoal, mantido aberto para fins de
portfólio e referência. Não aceita pull requests externos e não possui licença
open source (todos os direitos reservados ao autor; ativos de terceiros mantêm
suas respectivas licenças).
