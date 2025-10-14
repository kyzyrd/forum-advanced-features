FROM golang:1.23-alpine

     WORKDIR /forum

     COPY go.mod go.sum ./
     RUN go mod download

     COPY . .
     RUN go build -o forum ./main.go

     ENV DB_PATH=/forum/db/src.db
     ENV PORT=8080
     ENV TEMPLATE_DIR=/forum/internal/web/templates
     ENV STATIC_DIR=/forum/internal/web/static
     ENV SCHEMA_PATH=/forum/internal/db/schema.sql
     ENV SESSION_TTL=24h
     ENV CSRF_TOKEN_TTL=1h
     ENV RATE_LIMIT_ATTEMPTS=10
     ENV RATE_LIMIT_WINDOW=15m
     ENV CACHE_CLEANUP_INTERVAL=1h
     ENV RATE_LIMIT_CLEANUP_INTERVAL=1h

     EXPOSE 8080

     CMD ["./forum"]