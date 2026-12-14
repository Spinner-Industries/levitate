# Build context is the repository root, matching the other service
# Dockerfiles and deploy.yml's `context: .` — so COPY paths are repo-root-relative.
FROM node:24-alpine AS base

# ── deps ──────────────────────────────────────────────────────────────────────
FROM base AS deps
WORKDIR /app
COPY levitate/web/package.json levitate/web/package-lock.json* ./
RUN npm ci

# ── builder ───────────────────────────────────────────────────────────────────
FROM base AS builder
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY levitate/web/ ./
# API_BASE_URL is only used at build-time for next.config.ts rewrites; at runtime
# Next.js standalone serves the rewrite rules that were baked in during build.
ARG API_BASE_URL=http://levitate-api:8080
ENV API_BASE_URL=$API_BASE_URL
# The local stack's sign-in stub (levitate/api/docker-compose.yml). Never set
# for a deployment: the API only accepts the stub with APP_ENV=development.
ARG NEXT_PUBLIC_APPLE_SDK_STUB=
ENV NEXT_PUBLIC_APPLE_SDK_STUB=$NEXT_PUBLIC_APPLE_SDK_STUB
RUN npm run build

# ── runner ────────────────────────────────────────────────────────────────────
FROM base AS runner
WORKDIR /app
ENV NODE_ENV=production
ENV PORT=3000

RUN addgroup --system --gid 1001 nodejs && \
    adduser  --system --uid 1001 nextjs

COPY --from=builder /app/public ./public
COPY --from=builder --chown=nextjs:nodejs /app/.next/standalone ./
COPY --from=builder --chown=nextjs:nodejs /app/.next/static ./.next/static

USER nextjs
EXPOSE 3000
CMD ["node", "server.js"]
