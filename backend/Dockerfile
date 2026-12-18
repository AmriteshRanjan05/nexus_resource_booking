# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS builder
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/nexus-api ./cmd/api \
  && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/nexus-seed ./cmd/seed

FROM alpine:3.23 AS runner
WORKDIR /app

# tzdata is required for time.LoadLocation() across resource IANA timezones.
RUN apk upgrade --no-cache \
  && apk add --no-cache ca-certificates tzdata \
  && addgroup -S nexus && adduser -S -G nexus nexus

COPY --from=builder /out/nexus-api /usr/local/bin/nexus-api
COPY --from=builder /out/nexus-seed /usr/local/bin/nexus-seed
COPY certs/rds-global-bundle.pem /etc/ssl/certs/rds-global-bundle.pem

ENV APP_ENV=production
ENV DB_SSL_MODE=verify_full
ENV DB_SSL_CA_PATH=/etc/ssl/certs/rds-global-bundle.pem
USER nexus

EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/api/v1/health >/dev/null || exit 1

CMD ["nexus-api"]
