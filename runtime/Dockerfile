FROM node:24-bookworm-slim
ARG CODEX_VERSION=0.180.0
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates git bubblewrap \
    && rm -rf /var/lib/apt/lists/* \
    && npm install --global "@openai/codex@${CODEX_VERSION}" \
    && npm cache clean --force \
    && install -d -o node -g node -m 0700 /home/node/.codex \
    && touch /home/node/.codex/.volume-initialized \
    && chown node:node /home/node/.codex/.volume-initialized
COPY phase00.mjs /usr/local/bin/phase00
RUN chmod 0555 /usr/local/bin/phase00
USER node
ENV CODEX_HOME=/home/node/.codex
WORKDIR /workspace
ENTRYPOINT ["/usr/local/bin/phase00"]
CMD ["check"]
