# syntax=docker/dockerfile:1

FROM golang:alpine AS builder
WORKDIR /src
ENV GOTOOLCHAIN=auto

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go run ./scripts/build-web.go && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/block ./cmd/block

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S block \
 && adduser -S -G block block \
 && mkdir -p /data \
 && chown -R block:block /data

COPY --from=builder /out/block /usr/local/bin/block

USER block
VOLUME ["/data"]
EXPOSE 17420

ENV BLOCK_LISTEN=":17420" \
    BLOCK_DATA="/data"

HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -q -O- http://127.0.0.1:17420/health || exit 1

ENTRYPOINT ["/usr/local/bin/block", "--relay"]
