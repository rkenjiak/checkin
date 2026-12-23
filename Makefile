# CheckIn — tarefas de desenvolvimento.
# Ferramentas externas ficam em ./bin com a versão no nome do arquivo;
# mudar a versão aqui faz o `make` baixar/instalar a nova sozinho.

SQLC_VERSAO          := v1.31.1
AIR_VERSAO           := v1.67.6
GOLANGCI_LINT_VERSAO := v2.16.0
TAILWIND_VERSAO      := v4.3.5
HTMX_VERSAO          := 2.0.11
GOVULNCHECK_VERSAO   := v1.10.0

BIN      := $(CURDIR)/bin
SQLC     := $(BIN)/sqlc-$(SQLC_VERSAO)
AIR      := $(BIN)/air-$(AIR_VERSAO)
LINT     := $(BIN)/golangci-lint-$(GOLANGCI_LINT_VERSAO)
TAILWIND := $(BIN)/tailwindcss-$(TAILWIND_VERSAO)
TEMPL    := go tool templ

VERSAO  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo desconhecido)
LDFLAGS := -s -w -X main.versao=$(VERSAO) -X main.commit=$(COMMIT)

CSS_ENTRADA := static/css/tailwind.css
CSS_SAIDA   := static/css/app.css

# Detecta SO/arquitetura para o binário standalone do Tailwind.
SO   := $(shell uname -s | tr '[:upper:]' '[:lower:]' | sed 's/darwin/macos/')
ARQ  := $(shell uname -m | sed -e 's/x86_64/x64/' -e 's/aarch64/arm64/')

.DEFAULT_GOAL := help

.PHONY: help
help: ## Lista as tarefas
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

## ---------- desenvolvimento ----------

.PHONY: dev
dev: $(AIR) $(TAILWIND) ## Roda com hot reload (templ + tailwind + air)
	@$(MAKE) -j3 --no-print-directory dev-templ dev-css dev-air

.PHONY: dev-templ dev-css dev-air
dev-templ:
	$(TEMPL) generate --watch
dev-css:
	$(TAILWIND) -i $(CSS_ENTRADA) -o $(CSS_SAIDA) --minify --watch=always
dev-air:
	$(AIR)

.PHONY: run
run: generate ## Gera código e roda uma vez (sem hot reload)
	go run ./cmd/app

## ---------- geração de código ----------

.PHONY: generate
generate: $(SQLC) $(TAILWIND) ## Gera templ, sqlc e CSS
	$(TEMPL) generate
	$(SQLC) generate
	$(TAILWIND) -i $(CSS_ENTRADA) -o $(CSS_SAIDA) --minify

# Ícones PNG (PWA, iOS e favicon de reserva) a partir dos SVG. Gerados uma vez
# e commitados; rode de novo só quando os SVG mudarem. Precisa do ImageMagick.
IMG      := static/img
MAGICK   ?= $(shell command -v magick 2>/dev/null || echo convert)
PNG_OPTS := -background none -density 1536 -strip -define png:exclude-chunks=date,time -depth 8

.PHONY: icones
icones: ## Regera os ícones PNG a partir dos SVG (precisa do ImageMagick)
	$(MAGICK) $(PNG_OPTS) $(IMG)/favicon.svg -resize 32x32 $(IMG)/favicon-32.png
	$(MAGICK) $(PNG_OPTS) assets/apple-touch-icon.svg -resize 180x180 -background '#BD4919' -flatten -alpha off $(IMG)/apple-touch-icon.png
	$(MAGICK) $(PNG_OPTS) $(IMG)/icon.svg -resize 192x192 $(IMG)/icon-192.png
	$(MAGICK) $(PNG_OPTS) $(IMG)/icon.svg -resize 512x512 $(IMG)/icon-512.png
	$(MAGICK) $(subst 1536,288,$(PNG_OPTS)) assets/icon-maskable.svg -resize 512x512 -background '#BD4919' -flatten -alpha off $(IMG)/icon-maskable-512.png

# Fonte Plus Jakarta Sans (CI-25): subset woff2 gerado uma vez e commitado em
# static/fonts. Precisa do fonttools e do brotli (pip install --user fonttools brotli).
# Ao regerar, suba o ?v= em static.URLFonte e no tailwind.css (static/fonte_test.go cobra).
FONTE_TTF_URL := https://github.com/google/fonts/raw/8cd7d0de182c88592d6852c245fe48f66eef55ee/ofl/plusjakartasans/PlusJakartaSans%5Bwght%5D.ttf
# Sem --no-hinting: sem gasp/prep o FreeType (Linux/Android) arredonda os
# avanços e os dígitos tabulares saem com larguras diferentes em 16–30 px.
# Data fixa no head.modified: o mesmo comando gera os mesmos bytes (e o mesmo ?v=).
FONTE_EPOCH    := 1686732584
FONTE_UNICODES := U+0020-007E,U+00A0-00FF,U+0152-0153,U+2013-2014,U+2018-201A,U+201C-201E,U+2022,U+2026,U+2039-203A,U+2190-2192,U+2212

.PHONY: fonte
fonte: ## Regera static/fonts/plus-jakarta-sans.woff2 (precisa do fonttools + brotli)
	@mkdir -p tmp
	curl -sSfL -o tmp/PlusJakartaSans.ttf "$(FONTE_TTF_URL)"
	SOURCE_DATE_EPOCH=$(FONTE_EPOCH) fonttools varLib.instancer -q -o tmp/PlusJakartaSans-400-700.ttf tmp/PlusJakartaSans.ttf wght=400:700
	SOURCE_DATE_EPOCH=$(FONTE_EPOCH) pyftsubset tmp/PlusJakartaSans-400-700.ttf --output-file=static/fonts/plus-jakarta-sans.woff2 \
		--flavor=woff2 --unicodes="$(FONTE_UNICODES)" --layout-features+=tnum --desubroutinize
	@ls -l static/fonts/plus-jakarta-sans.woff2

.PHONY: migracao
migracao: ## Cria nova migração: make migracao nome=adiciona_checkins
	@test -n "$(nome)" || (echo "uso: make migracao nome=descricao_curta" && exit 1)
	@arq=internal/store/migrations/$$(date -u +%Y%m%d%H%M%S)_$(nome).sql; \
	printf -- '-- +goose Up\n\n-- +goose Down\n' > $$arq; echo "criado $$arq"

## ---------- qualidade ----------

.PHONY: test
test: ## Roda os testes (com race detector)
	go test -race -count=1 ./...

# Versão e digest (multi-arquitetura) fixos. O .github/workflows/ci.yml repete
# esta referência: troque nos dois (docs/ARQUITETURA.md#ferramentas).
LIBSQL_IMAGEM := ghcr.io/tursodatabase/libsql-server:v0.24.33@sha256:f8ca0134cdded747793888e48591aece07647d9d598d3ac229aabfa93159ca88

.PHONY: test-turso
test-turso: ## Roda o teste do store contra um servidor libSQL (Docker), como o Turso
	@docker rm -f checkin-libsql-teste >/dev/null 2>&1 || true
	docker run -d --rm --name checkin-libsql-teste -p 18081:8080 $(LIBSQL_IMAGEM) >/dev/null
	@until curl -sf http://127.0.0.1:18081/health >/dev/null; do sleep 0.5; done
	CHECKIN_TESTE_LIBSQL_URL=http://127.0.0.1:18081 go test -count=1 -run TestBancoRemoto -v ./internal/store/; \
		status=$$?; docker rm -f checkin-libsql-teste >/dev/null; exit $$status

# Latência e consultas por rota (RNF-04, CI-28) com 15 atividades e 1 ano de
# registros. BENCH_N fixa as iterações (o relógio do benchmark anda 2 s por
# chamada ao MCP, por causa do limite de uso, e não pode trocar de dia).
BENCH_N ?= 200x

.PHONY: bench
bench: ## Mede latência e consultas por rota em SQLite em memória (tempo do servidor)
	go test -run '^$$' -bench BenchmarkOrcamento -benchtime $(BENCH_N) ./internal/mcp/

.PHONY: bench-turso
bench-turso: ## Mede latência e consultas por rota contra um libSQL (Docker), ou o Turso com CHECKIN_BENCH_LIBSQL_URL
	@if [ -n "$$CHECKIN_BENCH_LIBSQL_URL" ]; then \
		go test -run '^$$' -bench BenchmarkOrcamento -benchtime $(BENCH_N) ./internal/mcp/; exit $$?; \
	fi; \
	set -e; \
	docker rm -f checkin-libsql-bench >/dev/null 2>&1 || true; \
	docker run -d --rm --name checkin-libsql-bench -p 18082:8080 $(LIBSQL_IMAGEM) >/dev/null; \
	trap 'docker rm -f checkin-libsql-bench >/dev/null 2>&1 || true' EXIT; \
	timeout 60 sh -c 'until curl -sf http://127.0.0.1:18082/health >/dev/null; do sleep 0.5; done' \
		|| { echo "libsql-server não respondeu em 60 s"; exit 1; }; \
	CHECKIN_BENCH_LIBSQL_URL=http://127.0.0.1:18082 CHECKIN_BENCH_LIBSQL_TOKEN= \
		go test -run '^$$' -bench BenchmarkOrcamento -benchtime $(BENCH_N) ./internal/mcp/

.PHONY: lint
lint: $(LINT) ## gofmt + go vet + golangci-lint
	@test -z "$$(gofmt -l cmd internal static tools)" || (gofmt -l cmd internal static tools && echo "arquivos acima não estão formatados (rode: gofmt -w cmd internal static tools)" && exit 1)
	go vet ./...
	$(LINT) run

.PHONY: vuln
vuln: ## Procura vulnerabilidades conhecidas que o código realmente usa (govulncheck)
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSAO) ./...

.PHONY: verificar-gerado
verificar-gerado: generate ## Falha se o código gerado commitado estiver desatualizado
	@git diff --exit-code -- '*_templ.go' internal/store/db $(CSS_SAIDA) \
		|| (echo "código gerado desatualizado: rode 'make generate' e commite" && exit 1)

# Restaura um dump (turso db shell <banco> .dump) num SQLite novo, ao lado dele,
# e confere integridade, schema e contagens (docs/ARQUITETURA.md#backup-e-restauração).
.PHONY: conferir-backup
conferir-backup: ## Restaura e confere um backup: make conferir-backup dump=backup.sql
	@test -n "$$dump" || (echo "uso: make conferir-backup dump=arquivo.sql" && exit 1)
	@go run ./tools/backup "$$dump" "$$dump.db"

## ---------- build ----------

.PHONY: build
build: generate ## Gera código e compila o binário em ./bin/checkin
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN)/checkin ./cmd/app

.PHONY: docker
docker: ## Constrói a imagem Docker
	docker build --build-arg VERSAO=$(VERSAO) --build-arg COMMIT=$(COMMIT) -t checkin:$(VERSAO) .

## ---------- gitflow / releases (ver docs/FLUXO_GIT.md) ----------

.PHONY: release hotfix hotfix-finalizar
release: ## Abre release/x.y.z a partir da develop: make release versao=0.2.0
	@./scripts/release.sh release $(versao)
hotfix: ## Abre hotfix/x.y.z a partir da main: make hotfix versao=0.1.1
	@./scripts/release.sh hotfix $(versao)
hotfix-finalizar: ## Carimba o CHANGELOG do hotfix atual e abre PR para a main
	@./scripts/release.sh hotfix-finalizar

## ---------- ferramentas ----------

.PHONY: tools
tools: $(SQLC) $(AIR) $(LINT) $(TAILWIND) ## Instala as ferramentas em ./bin

$(SQLC):
	@mkdir -p $(BIN)
	GOBIN=$(BIN) go install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSAO)
	@mv $(BIN)/sqlc $@

$(AIR):
	@mkdir -p $(BIN)
	GOBIN=$(BIN) go install github.com/air-verse/air@$(AIR_VERSAO)
	@mv $(BIN)/air $@

$(LINT):
	@mkdir -p $(BIN)
	GOBIN=$(BIN) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSAO)
	@mv $(BIN)/golangci-lint $@

$(TAILWIND):
	@mkdir -p $(BIN)
	curl -sSfL -o $@ https://github.com/tailwindlabs/tailwindcss/releases/download/$(TAILWIND_VERSAO)/tailwindcss-$(SO)-$(ARQ)
	@chmod +x $@

.PHONY: atualizar-htmx
atualizar-htmx: ## Baixa o htmx (versão em HTMX_VERSAO) para static/js
	curl -sSfL -o static/js/htmx.min.js https://cdn.jsdelivr.net/npm/htmx.org@$(HTMX_VERSAO)/dist/htmx.min.js

.PHONY: limpar
limpar: ## Remove binários e arquivos temporários
	rm -rf $(BIN) tmp
