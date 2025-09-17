FROM golang:1.22 AS builder
WORKDIR /app
COPY go.mod go.sum .
RUN go mod download
COPY . .
RUN go build -o src ./cmd/server

FROM debian:bullseye-slim
WORKDIR /app
RUN useradd -m appuser
COPY --from=builder /app/src .
USER appuser
EXPOSE 8080
CMD ["./src"]