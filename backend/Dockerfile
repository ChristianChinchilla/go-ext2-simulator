# Etapa 1: compilacion estatica del binario Go
FROM golang:1.24-alpine AS builder

WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/extreamfs .

# Etapa 2: imagen final ligera con usuario no root
FROM alpine:3.21

RUN apk add --no-cache ca-certificates wget \
    && addgroup -g 10001 -S extreamfs \
    && adduser -u 10001 -S -G extreamfs -H -s /sbin/nologin extreamfs \
    && mkdir -p /tmp/extreamfs/workspaces \
    && chown -R extreamfs:extreamfs /tmp/extreamfs \
    && chmod 0750 /tmp/extreamfs /tmp/extreamfs/workspaces

WORKDIR /app

COPY --from=builder --chown=extreamfs:extreamfs /out/extreamfs /usr/local/bin/extreamfs

ENV SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8080 \
    WORKSPACES_DIR=/tmp/extreamfs/workspaces

USER 10001:10001

EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${SERVER_PORT:-8080}/health" >/dev/null 2>&1 || exit 1

ENTRYPOINT ["/usr/local/bin/extreamfs", "-server"]
