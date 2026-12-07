FROM golang:1.23-alpine AS builder

WORKDIR /app
COPY go.mod go.sum* ./
COPY . .

RUN go mod tidy && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/smart_home_service ./cmd/server

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -u 10001 appuser

WORKDIR /app
COPY --from=builder /out/smart_home_service /app/smart_home_service
RUN mkdir -p /app/data && chown -R appuser:appuser /app

USER appuser
EXPOSE 8080

ENTRYPOINT ["/app/smart_home_service"]
