# syntax=docker/dockerfile:1
# MUM (Go/SQLite) container image. Build from the repository root:
#   docker compose -f deploy/docker/docker-compose.yml up -d --build
# The Dockerfile in the repository root builds the same image.

FROM node:26-alpine AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
# Node 26 is the current LTS. The lockfile is maintained with npm 11.7.0;
# pin the same npm before npm ci so the install matches it.
RUN npm install -g npm@11.7.0 --no-audit --no-fund \
 && npm ci --no-audit --no-fund
COPY frontend/ ./
# Vite writes the production bundle to server/dist/ (/src/server/dist).
RUN node node_modules/vite/bin/vite.js build

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY server/ ./server/
COPY --from=frontend /src/server/dist ./server/dist
ARG VERSION=dev
# The TMDB key for Discover comes from an optional build secret (tmdb_key),
# so it never appears in the image history. Without it, Discover searches
# through Radarr and Sonarr.
RUN --mount=type=secret,id=tmdb_key,required=false \
    TMDB_KEY="$(cat /run/secrets/tmdb_key 2>/dev/null || true)" \
 && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.tmdbBuildKey=${TMDB_KEY}" -o /out/mum ./server \
 && /out/mum --version

FROM alpine:3.25
# CA certificates for HTTPS to media services and plex.tv; tzdata for TZ.
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -H -u 1000 mum \
 && mkdir -p /data/backups && chown -R mum:mum /data
COPY --from=build /out/mum /usr/local/bin/mum
COPY LICENSE /usr/share/licenses/mum/LICENSE
LABEL org.opencontainers.image.title="MUM" \
      org.opencontainers.image.source="https://github.com/MrRobotjs/MUM" \
      org.opencontainers.image.licenses="AGPL-3.0-only"
ENV MUM_DATA_DIR=/data \
    MUM_LISTEN=0.0.0.0:5699 \
    MUM_DOCKER=true
VOLUME /data
EXPOSE 5699
USER mum
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD wget -qO- http://127.0.0.1:5699/api/health >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/mum"]
