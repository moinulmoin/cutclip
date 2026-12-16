# syntax=docker/dockerfile:1

FROM node:22-alpine AS base
ENV PNPM_HOME=/pnpm
ENV PATH=$PNPM_HOME:$PATH
RUN corepack enable && corepack prepare pnpm@12.29.0 --activate

# Install dependencies only when needed
FROM base AS deps
# libc6-compat keeps native npm modules compatible with Alpine.
RUN apk add --no-cache libc6-compat
WORKDIR /app
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN --mount=type=cache,id=pnpm,target=/pnpm/store pnpm install --frozen-lockfile

# Rebuild the source code only when needed
FROM base AS builder
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY . .

# Next.js telemetry is disabled during the build.
ENV NEXT_TELEMETRY_DISABLED=1
ARG NEXT_PUBLIC_SITE_URL=""
ARG NEXT_PUBLIC_POLAR_V2_PRO_PRODUCT_ID=""
ARG NEXT_PUBLIC_POLAR_V2_TEAM_PRODUCT_ID=""
ENV NEXT_PUBLIC_SITE_URL=$NEXT_PUBLIC_SITE_URL
ENV NEXT_PUBLIC_POLAR_V2_PRO_PRODUCT_ID=$NEXT_PUBLIC_POLAR_V2_PRO_PRODUCT_ID
ENV NEXT_PUBLIC_POLAR_V2_TEAM_PRODUCT_ID=$NEXT_PUBLIC_POLAR_V2_TEAM_PRODUCT_ID

RUN --mount=type=cache,id=nextjs,target=/app/.next/cache pnpm build \
    && find /app/.next/standalone -type f -name '*.map' -delete \
    && rm -rf /app/.next/standalone/node_modules/typescript \
              /app/.next/standalone/node_modules/.pnpm/typescript@* \
    && rm -f /app/.next/standalone/src/generated/prisma/query_engine_bg.js \
             /app/.next/standalone/src/generated/prisma/query_engine_bg.wasm \
    && rm -rf /app/.next/standalone/node_modules/.pnpm/@img+sharp-linux-* \
              /app/.next/standalone/node_modules/.pnpm/@img+sharp-libvips-linux-* \
              /app/.next/standalone/node_modules/.pnpm/node_modules/@img/sharp-linux-* \
              /app/.next/standalone/node_modules/.pnpm/node_modules/@img/sharp-libvips-linux-*

# Production image; copy only the traced standalone output and runtime assets.
FROM node:22-alpine AS runner
WORKDIR /app

RUN apk add --no-cache tini \
    && rm -rf /usr/local/lib/node_modules/corepack \
              /usr/local/lib/node_modules/npm \
              /opt/yarn-v* \
    && rm -f /usr/local/bin/corepack /usr/local/bin/npm /usr/local/bin/npx \
             /usr/local/bin/yarn /usr/local/bin/yarnpkg

ENV NODE_ENV=production
ENV NEXT_TELEMETRY_DISABLED=1
ENV HOSTNAME=0.0.0.0
ENV PORT=3000

COPY --from=builder --chown=node:node /app/.next/standalone/server.js ./server.js
COPY --from=builder --chown=node:node /app/.next/standalone/package.json ./package.json
COPY --from=builder --chown=node:node /app/.next/standalone/node_modules ./node_modules
COPY --from=builder --chown=node:node /app/.next/standalone/.next ./.next
# The generated Prisma client contains the Alpine query engine for this image platform.
COPY --from=builder --chown=node:node /app/.next/standalone/src/generated ./src/generated
COPY --from=builder --chown=node:node /app/.next/static ./.next/static
COPY --from=builder --chown=node:node /app/public ./public

USER node
EXPOSE 3000

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD wget --no-verbose --tries=1 --spider http://127.0.0.1:3000/api/health || exit 1

ENTRYPOINT ["/sbin/tini", "--"]
# server.js is created by next build from the standalone output.
CMD ["node", "server.js"]
