# syntax=docker/dockerfile:1
FROM node:24-alpine AS build
WORKDIR /src
RUN corepack enable
COPY package.json pnpm-lock.yaml nuxt.config.ts tsconfig.json ./
RUN pnpm install --frozen-lockfile
COPY . .
# Empty: the API is on the same address as the site.
RUN NUXT_PUBLIC_API_BASE= pnpm generate

FROM caddy:2-alpine
COPY Caddyfile /etc/caddy/Caddyfile
COPY --from=build /src/.output/csp.caddy /etc/caddy/csp.caddy
COPY --from=build /src/.output/public /srv
EXPOSE 80
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["wget", "-q", "-O", "/dev/null", "http://127.0.0.1/"]
