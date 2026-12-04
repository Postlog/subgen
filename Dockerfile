# syntax=docker/dockerfile:1
#
# subgen container image. Multi-stage: build a fully static, pure-Go binary
# (modernc sqlite → CGO off), then ship it on distroless/static (no shell, runs as
# nonroot). Templates and assets are embedded in the API and the SQL schema in the migration binary
# (go:embed), so the runtime image needs nothing else.
#
# RU1 has little RAM (~376 MB, no swap) — build the image locally / in CI, not on
# the node; ship it via a registry or `docker save | ssh … docker load`.

ARG TARGETARCH
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

FROM build AS build-api
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/subgen ./cmd/service

FROM build AS build-migrate
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

FROM build AS build-crons
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/crons/ ./cmd/crons/...

FROM scratch AS supercronic-amd64
ADD --checksum=sha256:e618162b8c48b42027460defcfebf68349011c99c65e263a9965623a035be48f https://github.com/aptible/supercronic/releases/download/v0.2.52/supercronic-linux-amd64 /supercronic

FROM scratch AS supercronic-arm64
ADD --checksum=sha256:24b5a952bd025cb4d49f900b9c68e3d7c525e155296b08457cb9bc6514be2a1d https://github.com/aptible/supercronic/releases/download/v0.2.52/supercronic-linux-arm64 /supercronic

FROM supercronic-${TARGETARCH} AS scheduler

FROM alpine:3.23 AS cron
WORKDIR /app
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build-crons /out/crons/ /app/crons/
COPY --from=scheduler --chmod=0555 /supercronic /usr/local/bin/supercronic
COPY crontab /app/crontab
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/supercronic", "/app/crontab"]

FROM gcr.io/distroless/static-debian12:nonroot AS migrate
WORKDIR /app
COPY --from=build-migrate /out/migrate /app/migrate
ENTRYPOINT ["/app/migrate"]

FROM gcr.io/distroless/static-debian12:nonroot AS api
WORKDIR /app
COPY --from=build-api /out/subgen /app/subgen
# Operational data (SQLite) is written under ./db (relative to WORKDIR) — mount a
# volume at /app/db to persist it. Bootstrap config comes from the environment.
EXPOSE 2097
ENTRYPOINT ["/app/subgen"]
