FROM golang:1.23-alpine

WORKDIR /forum

RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -o forum ./main.go

ENV DB_PATH=/forum/db/src.db \
    PORT=8080 \
    TEMPLATE_DIR=/forum/internal/web/templates \
    STATIC_DIR=/forum/internal/web/static \
    SCHEMA_PATH=/forum/internal/db/schema.sql \
    SESSION_TTL=24h \
    CSRF_TOKEN_TTL=1h \
    RATE_LIMIT_ATTEMPTS=10 \
    RATE_LIMIT_WINDOW=15m \
    CACHE_CLEANUP_INTERVAL=1h \
    RATE_LIMIT_CLEANUP_INTERVAL=1h

EXPOSE 8080

CMD ["./forum"]
