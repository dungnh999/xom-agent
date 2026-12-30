FROM node:24-bookworm-slim AS web
WORKDIR /src
COPY frontend/package*.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM golang:1.25-alpine3.23 AS api
RUN apk add --no-cache gcc musl-dev sqlite-dev
WORKDIR /src
COPY backend/go.* ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=1 go build -tags libsqlite3 -trimpath -ldflags="-s -w" -o /out/xom-agent .

FROM golang:1.25-alpine3.23 AS worker-build
WORKDIR /src
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/xom-agent-worker ./cmd/phase00-worker

FROM scratch AS worker-export
COPY --from=worker-build /out/xom-agent-worker /xom-agent-worker

FROM alpine:3.23
RUN apk add --no-cache sqlite-libs git \
    && addgroup -g 1000 app \
    && adduser -S -D -H -u 1000 -G app app \
    && install -d -o app -g app -m 0700 /data \
    && touch /data/.volume-initialized \
    && chown app:app /data/.volume-initialized
COPY --from=web /src/dist /app/web
COPY --from=api /out/xom-agent /usr/local/bin/xom-agent
USER app
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/xom-agent"]
