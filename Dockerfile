# Stage 1: Build React + Leaflet UI
FROM node:22-alpine AS web-builder
WORKDIR /web
COPY services/web/package.json ./
RUN npm install --no-audit --no-fund
COPY services/web/ ./
RUN npm run build

# Stage 2: Build Go server with embedded UI + SQL migrations
FROM golang:1.24-alpine AS api-builder
WORKDIR /src
COPY services/api/ ./
COPY migrations/ ./migrations/
COPY --from=web-builder /web/dist ./webdist/
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /cartodeck ./cmd/server

# Stage 3: Minimal runtime image
FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget tzdata && mkdir -p /data/media
COPY --from=api-builder /cartodeck /usr/local/bin/cartodeck
ENV PORT=8080 \
    DB_DRIVER=sqlite \
    DATABASE_URL=/data/cartodeck.db \
    BLOB_BACKEND=local \
    LOCAL_DATA_DIR=/data/media
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/cartodeck"]
