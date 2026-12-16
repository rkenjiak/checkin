# syntax=docker/dockerfile:1

# ---- build ----
# O código gerado (templ, sqlc, CSS) é commitado, então o build só precisa do Go.
FROM golang:1.27.5-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
# Sem VERSAO (caso da Vercel, que não passa build args), vale a última versão
# lançada no CHANGELOG; sem nenhuma, "dev". O commit, a Vercel dá em tempo de
# execução (VERCEL_GIT_COMMIT_SHA).
ARG VERSAO=
ARG COMMIT=desconhecido
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    versao="${VERSAO:-$(sed -n 's/^## \[\([0-9][^]]*\)\].*/\1/p' CHANGELOG.md | head -n 1)}" \
 && CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X main.versao=${versao:-dev} -X main.commit=${COMMIT}" \
      -o /out/checkin ./cmd/app \
 && mkdir -p /out/data

# ---- runtime ----
# distroless/static: sem shell nem libc; só o binário (os drivers são Go puro, sem CGO).
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/checkin /app/checkin
COPY --from=build --chown=nonroot:nonroot /out/data /data

# O app escuta em $PORT (a Vercel e o Fly.io a definem). Banco: com
# TURSO_DATABASE_URL usa o Turso; sem ela, o arquivo em DATABASE_PATH, e aí
# monte um volume em /data (docker run -v checkin-dados:/data ...).
ENV APP_ENV=production \
    PORT=8080 \
    DATABASE_PATH=/data/checkin.db

EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/app/checkin"]
