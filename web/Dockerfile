# syntax=docker/dockerfile:1

# Builder: full Node toolchain, produces the static Vite build. Mirrors the
# shape of api/Dockerfile (builder -> minimal runtime), per
# docs/adr/0009-local-container-topology.md.
FROM node:alpine AS build
WORKDIR /src

COPY package.json package-lock.json ./
RUN npm ci

COPY . .

# Build-time configuration (not hard-coded): defaults to /api, which nginx
# below proxies to the `api` Compose service. A cloud build overrides this
# with --build-arg to point at a different origin — see
# docs/agents/deploy-flow.md.
ARG VITE_API_BASE_URL=/api
ENV VITE_API_BASE_URL=$VITE_API_BASE_URL
RUN npm run build

# Runtime: nothing but the static build and nginx, per
# docs/adr/0009-local-container-topology.md.
FROM nginx:alpine AS run
COPY --from=build /src/dist /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf

EXPOSE 80
