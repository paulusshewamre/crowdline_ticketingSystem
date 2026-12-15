# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS builder

WORKDIR /src

RUN apk add --no-cache ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/seed-admin ./cmd/seed-admin

FROM alpine:3.21

RUN apk add --no-cache \
      ca-certificates \
      tzdata \
      wget \
      font-noto \
      font-noto-ethiopic \
      font-dejavu && \
    addgroup -S crowdline && \
    adduser -S -G crowdline crowdline && \
    mkdir -p /app/uploads && \
    chown -R crowdline:crowdline /app && \
    chmod 0700 /app/uploads

WORKDIR /app

COPY --from=builder --chown=crowdline:crowdline /out/api /app/api
COPY --from=builder --chown=crowdline:crowdline /out/seed-admin /app/seed-admin

ENV APP_ENV=production \
    APP_PORT=8080 \
    UPLOAD_DIR=/app/uploads \
    ENABLE_SWAGGER=false \
    COOKIE_SECURE=true

USER crowdline:crowdline

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:${APP_PORT}/health >/dev/null || exit 1

ENTRYPOINT ["/app/api"]
