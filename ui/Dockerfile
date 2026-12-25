# syntax=docker/dockerfile:1

# Stage 1: Build cluster bundle
FROM node:26.15-alpine3.25 AS builder
WORKDIR /app
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm \
    npm ci --ignore-scripts
COPY . .
RUN npm run build:cluster

# Stage 2: Serve via NGINX
FROM nginx:1.31.11-alpine3.24-slim

LABEL org.opencontainers.image.title="telark-ui" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.source="https://github.com/telark/telark"

# The base image predates Alpine's zlib 1.4 fix.
RUN apk upgrade --no-cache zlib \
    && rm -f /etc/nginx/conf.d/default.conf \
    && chown -R nginx:nginx \
        /var/cache/nginx \
        /var/log/nginx \
    && touch /tmp/nginx.pid \
    && chown nginx:nginx /tmp/nginx.pid

COPY --from=builder /app/dist /usr/share/nginx/html

COPY nginx/nginx.conf /etc/nginx/nginx.conf
COPY nginx/analyzer/ /etc/nginx/analyzer/
COPY --chmod=755 nginx/entrypoint.sh /usr/local/bin/telark-entrypoint.sh

COPY LICENSE.md THIRD-PARTY-NOTICES.md /licenses/

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- http://localhost:8080/healthz || exit 1

USER nginx

CMD ["/usr/local/bin/telark-entrypoint.sh"]