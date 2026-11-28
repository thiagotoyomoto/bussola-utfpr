# Build do front (Vite) + nginx servindo arquivos estáticos.
# O Traefik NÃO serve arquivos: ele faz proxy / -> web:80.
# A rota /api nem chega aqui (o Traefik manda direto p/ api:8080).
#
# VITE_API_BASE_URL é bakeado no build (Vite): para mesma origem via
# Traefik, buildar com --build-arg VITE_API_BASE_URL=/api.
ARG VITE_API_BASE_URL=/api

FROM docker.io/library/node:26-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
ARG VITE_API_BASE_URL
ENV VITE_API_BASE_URL=${VITE_API_BASE_URL}
RUN npm run build

FROM docker.io/library/nginx:1.29-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
