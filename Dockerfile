FROM golang:1.22-alpine AS build

WORKDIR /src

COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux go build -o /out/server ./cmd/server

FROM alpine:3.20

WORKDIR /app

RUN adduser -D -u 10001 appuser \
    && mkdir -p /app/log \
    && chown -R appuser:appuser /app/log

COPY --from=build /out/server /app/server
COPY data /app/data

ENV ALCOVIA_DATA_DIR=/app/data \
    ALCOVIA_ACTIONS_LOG=/app/log/actions_log.jsonl

USER appuser

EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://localhost:8080/health || exit 1

ENTRYPOINT ["/app/server"]
