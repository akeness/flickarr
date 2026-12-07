# Stage 1: Build Swiss-Editorial React/Vite SPA
FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN npm install --no-audit --no-fund
COPY web/ ./
RUN npm run build

# Stage 2: Build single static Go binary with embedded SPA + pure-Go SQLite
FROM golang:1.24-alpine AS go-builder
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum* ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=web-builder /src/web/dist ./web/dist
ARG VERSION=0.3.1
RUN go mod tidy && go build -trimpath -ldflags="-s -w -X main.Version=${VERSION}" -o /out/flickarr ./cmd/flickarr

# Stage 3: Tiny production runtime (~22MB total!)
FROM alpine:3.21
COPY --from=go-builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
WORKDIR /app
COPY --from=go-builder /out/flickarr /usr/local/bin/flickarr
ENV FLICKARR_PORT=8686 \
    FLICKARR_DATA_DIR=/config \
    FLICKARR_FLICKLEDGER_URL=https://flickledger.com
VOLUME ["/config", "/media"]
EXPOSE 8686
HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD wget -qO- http://127.0.0.1:8686/api/health >/dev/null 2>&1 || exit 1
ENTRYPOINT ["/usr/local/bin/flickarr"]
