# syntax=docker/dockerfile:1.7
# Dream Social web (Next.js standalone). Build context: apps/web

ARG NODE_IMAGE=node:24-alpine

FROM ${NODE_IMAGE} AS deps
WORKDIR /app
RUN apk add --no-cache libc6-compat
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

FROM ${NODE_IMAGE} AS builder
WORKDIR /app
# Rewrites are serialized at build time: /api/* is proxied to this origin when the request reaches Next.
# In production Caddy routes /api/* straight to Go, so this only matters for direct access to the web container.
ARG API_ORIGIN=http://api:8080
ENV API_ORIGIN=${API_ORIGIN} \
    NEXT_TELEMETRY_DISABLED=1 \
    NODE_ENV=production
COPY --from=deps /app/node_modules ./node_modules
COPY . .
# next/font downloads IBM Plex from Google Fonts at build time (network required during build only).
RUN npm run build
# Third-party notices; the build fails when a shipped dependency has a licence that is not allowed.
RUN node scripts/notices.mjs /app/THIRD_PARTY_NOTICES

FROM ${NODE_IMAGE} AS runner
WORKDIR /app
ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    PORT=3000 \
    HOSTNAME=0.0.0.0
RUN addgroup -S -g 1001 nodejs && adduser -S -u 1001 -G nodejs nextjs
COPY --from=builder --chown=nextjs:nodejs /app/public ./public
COPY --from=builder --chown=nextjs:nodejs /app/.next/standalone ./
COPY --from=builder --chown=nextjs:nodejs /app/.next/static ./.next/static
# Copies of the repository's licence files (this build context is apps/web; a test keeps them equal).
COPY LICENSE.md NOTICE ./
# Licences of everything in this image: the project, the npm packages, fonts, libvips and Node.js itself.
COPY --from=builder /app/licenses/LICENSE.md /app/licenses/NOTICE /app/THIRD_PARTY_NOTICES /licenses/
RUN wget -q -O /licenses/NODE-LICENSE "https://raw.githubusercontent.com/nodejs/node/v${NODE_VERSION}/LICENSE"
USER nextjs
EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:3000/login || exit 1
CMD ["node", "server.js"]
