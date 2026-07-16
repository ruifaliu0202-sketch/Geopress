# syntax=docker/dockerfile:1

FROM golang:1.25-bookworm AS build

WORKDIR /src/backend

COPY backend/go.mod backend/go.sum ./
RUN go mod download

COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/geopress-api ./cmd/api

FROM node:26-bookworm-slim AS runtime

ENV APP_ENV=production \
    HTTP_ADDR=:18080 \
    GEOPRESS_PROJECT_ROOT=/app \
    GEOPRESS_NODE_BIN=/usr/local/bin/node \
    GEOPRESS_BROWSER_ENGINE=fingerprint_desktop_chromium \
    GEOPRESS_BROWSER_PERSONA=cn_home_linux_desktop \
    GEOPRESS_BROWSER_EGRESS=datacenter_direct \
    GEOPRESS_BROWSER_MOTOR_PROFILE=balanced_desktop_v1 \
    GEOPRESS_FINGERPRINT_CHROMIUM_MANIFEST=/app/deploy/browser/fingerprint-chromium-linux-x64.json \
    GEOPRESS_FINGERPRINT_CHROMIUM_INSTALL_ROOT=/app/runtime/browser-engines \
    GEOPRESS_BROWSER_HEADLESS=false \
    GEOPRESS_CHROMIUM_NO_SANDBOX=true \
    PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        chromium \
        fonts-noto-cjk \
        fonts-noto-color-emoji \
        postgresql-client \
        xauth \
        xvfb \
        xz-utils \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY --from=build /out/geopress-api /app/geopress-api
COPY scripts/ /app/scripts/
COPY deploy/browser/ /app/deploy/browser/
COPY backend/migrations/ /app/backend/migrations/
COPY frontend/package.json /tmp/frontend-package.json

RUN node -p "require('/tmp/frontend-package.json').devDependencies.playwright.replace(/^[^0-9]*/, '')" > /tmp/playwright-version \
    && npm init -y >/dev/null 2>&1 \
    && npm install --no-audit --no-fund "playwright@$(cat /tmp/playwright-version)" \
    && rm -f /tmp/frontend-package.json /tmp/playwright-version \
    && mkdir -p /app/runtime/browser-engines \
    && node /app/scripts/install-fingerprint-chromium.mjs \
        --manifest /app/deploy/browser/fingerprint-chromium-linux-x64.json \
        --install-root /app/runtime/browser-engines \
    && chown -R node:node /app

USER node

EXPOSE 18080

CMD ["xvfb-run", "-a", "-s", "-screen 0 1920x1080x24", "/app/geopress-api"]
