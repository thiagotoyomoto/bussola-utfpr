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
# Entrypoint oficial do nginx executa /docker-entrypoint.d/*.sh antes de subir:
# gera /usr/share/nginx/html/config.js a partir de $API_BASE_URL (runtime).
COPY docker-entrypoint.d/ /docker-entrypoint.d/
RUN chmod +x /docker-entrypoint.d/30-config-js.sh
EXPOSE 80
