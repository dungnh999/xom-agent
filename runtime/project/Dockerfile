FROM golang:1.25-bookworm AS compiler
WORKDIR /seed
COPY backend/go.mod backend/go.sum ./
RUN go mod download github.com/mattn/go-sqlite3
FROM node:24-bookworm
COPY --from=compiler /usr/local/go /usr/local/go
COPY --from=compiler /go/pkg/mod /opt/modules
ENV PATH="/usr/local/go/bin:${PATH}" PLAYWRIGHT_BROWSERS_PATH=/opt/firefox
WORKDIR /opt/runner
RUN npm install --no-audit --no-fund --ignore-scripts playwright@1.58.2 vite@7.3.0 typescript@5.9.3 react@19.2.3 react-dom@19.2.3 @types/react@19.2.7 @types/react-dom@19.2.3 \
 && npx playwright install --with-deps firefox \
 && chmod -R a+rX /opt/firefox /opt/modules \
 && rm -rf /var/lib/apt/lists/*
ENV HOME=/tmp GOCACHE=/tmp/go-cache GOMODCACHE=/opt/modules GOFLAGS=-mod=readonly GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off GOMAXPROCS=2
COPY runtime/project/*.mjs ./
USER 1000:1000
ENTRYPOINT ["node", "/opt/runner/main.mjs"]
