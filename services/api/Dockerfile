# API Go (cmd/api): binário estático (CGO_ENABLED=0) + distroless.
# Escuta em 8080 (HTTP_PORT).
FROM docker.io/library/golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
# Já traz ca-certificates (OIDC/Google) e roda como nonroot (65532).
COPY --from=build /out/api /usr/local/bin/api
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api"]
