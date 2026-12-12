FROM oven/bun:1.4.5 AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/bun.lock ./
RUN bun install --frozen-lockfile
COPY frontend/ ./
COPY internal/domain/preview.json /src/internal/domain/preview.json
COPY api/openapi/openapi.yaml /src/api/openapi/openapi.yaml
ARG VITE_PUBLIC_ORIGIN=https://tubepreview.godive.dev
ARG VERIFY_FRONTEND=true
RUN if [ "$VERIFY_FRONTEND" = true ]; then \
      bun run --bun generate:api && bun run --bun typecheck || exit 1; \
    fi && bun run --bun build

FROM golang:1.27-alpine AS backend
RUN apk add --no-cache build-base
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
# Keep the expensive SQLite compilation in a layer the registry cache can
# restore even when application sources change. Match the final build flags.
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" github.com/mattn/go-sqlite3 net/http
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY api/ ./api/
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/tubepreview ./cmd/server

FROM alpine:3.25
RUN apk add --no-cache ca-certificates && \
    addgroup -S -g 10001 tubepreview && adduser -S -D -H -u 10001 -G tubepreview tubepreview && \
    mkdir -p /app/web /data && chown -R 10001:10001 /app /data
# A backend edit should not force BuildKit to unpack the frontend builder (or vice versa).
COPY --link --from=backend /out/tubepreview /usr/local/bin/tubepreview
COPY --link --from=frontend --chown=10001:10001 /src/frontend/dist/ /app/web/
USER 10001:10001
ENV TUBEPREVIEW_ADDR=0.0.0.0:8080 TUBEPREVIEW_DATA_DIR=/data TUBEPREVIEW_WEB_DIR=/app/web
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/tubepreview"]
