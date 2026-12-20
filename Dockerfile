# syntax=docker/dockerfile:1.7

# Stage 1: Build React + Inertia + Tailwind assets natively on the build host.
FROM --platform=$BUILDPLATFORM node:22-bookworm-slim AS frontend
WORKDIR /app

COPY package.json package-lock.json ./
RUN npm ci

COPY tsconfig.json vite.config.ts ./
COPY resources/ ./resources/
COPY public/ ./public/
RUN rm -f public/hot && npm run build

# Stage 2: Cross-compile static Go binary cleanly without CGO or QEMU.
FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG APP_VERSION=dev
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=frontend /app/public/build ./public/build

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w -X app/version.Version=${APP_VERSION}" -o /out/mysql-dumper-go .

# Stage 3: Minimal Debian runtime with Supervisor managing web, queue worker, and scheduler.
FROM debian:bookworm-slim AS runtime

RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates \
        curl \
        supervisor \
        tzdata \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY --from=builder /out/mysql-dumper-go /app/mysql-dumper-go
COPY --from=frontend /app/public /app/public
COPY docker/app.conf /etc/supervisor/conf.d/app.conf
COPY docker/entrypoint.sh /usr/local/bin/docker-entrypoint.sh

RUN chmod +x /usr/local/bin/docker-entrypoint.sh \
    && mkdir -p /app/storage/app/keys /app/storage/app/private /app/storage/logs /app/storage/framework \
    && chmod 700 /app/storage/app/keys

ENV APP_ENV=production \
    SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8080

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD curl -fsS http://127.0.0.1:${SERVER_PORT}/up || exit 1

ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
CMD ["supervisord"]
