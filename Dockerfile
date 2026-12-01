FROM node:25-alpine AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
COPY internal/domain/preview.json /src/internal/domain/preview.json
COPY api/openapi/openapi.yaml /src/api/openapi/openapi.yaml
ARG VITE_PUBLIC_ORIGIN=https://tubepreview.godive.dev
RUN npm run generate:api && npm run typecheck && npm run build

FROM golang:1.26-alpine AS backend
RUN apk add --no-cache build-base
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY api/ ./api/
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/tubepreview ./cmd/server

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && \
    addgroup -S -g 10001 tubepreview && adduser -S -D -H -u 10001 -G tubepreview tubepreview && \
    mkdir -p /app/web /data && chown -R 10001:10001 /app /data
COPY --from=backend /out/tubepreview /usr/local/bin/tubepreview
COPY --from=frontend --chown=10001:10001 /src/frontend/dist/ /app/web/
USER 10001:10001
ENV TUBEPREVIEW_ADDR=0.0.0.0:8080 TUBEPREVIEW_DATA_DIR=/data TUBEPREVIEW_WEB_DIR=/app/web
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/tubepreview"]
