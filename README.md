<img src="assets/icon.svg" width="64" height="64" alt="">

# CheckIn

Check-ins nas suas atividades: academia, corrida, beber água, estudar para o
concurso... Go + Templ + htmx + SQLite (Turso em produção), num binário só.

## Rodar local

Precisa de Go 1.27+ (e `gcc`, só para compilar o sqlc na primeira vez).

```sh
make dev      # instala as ferramentas em ./bin na primeira vez; abre em http://localhost:8080
```

Sem `GOOGLE_CLIENT_ID` o app roda sem login, com um usuário local. Para testar
o login com Google, copie `.env.example` para `.env`, preencha e carregue com
`set -a; . ./.env; set +a` antes do `make dev`.

## Tarefas

```sh
make test     # testes (com -race)
make lint     # gofmt + go vet + golangci-lint
make generate # templ + sqlc + tailwind (código gerado é commitado)
make build    # ./bin/checkin com versão e commit embutidos
make docker   # imagem Docker (distroless)
make migracao nome=adiciona_checkins
make release versao=0.2.0   # gitflow: abre release/0.2.0 e o PR para main
```

## Documentação

- [docs/REQUISITOS.md](docs/REQUISITOS.md): o que o app precisa fazer (e o que está em aberto).
- [docs/ARQUITETURA.md](docs/ARQUITETURA.md): decisões técnicas, convenções, segurança e deploy.
- [docs/FLUXO_GIT.md](docs/FLUXO_GIT.md): gitflow, Conventional Commits, changelog e releases.
- [CHANGELOG.md](CHANGELOG.md): o que mudou em cada versão.
