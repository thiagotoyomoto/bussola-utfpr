# Imagem do servico cdc-heartbeat (ticker de UPDATE em conduit.heartbeat).
#
# Modulo Go proprio (br.edu.utfpr.bussola/cdc-heartbeat); o contexto de build
# e services/cdc-heartbeat.
FROM docker.io/library/golang:1.27-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" \
    -o /out/cdc-heartbeat ./cmd/cdc-heartbeat

FROM docker.io/library/alpine:3.22

RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 10001 cdcheartbeat \
    && adduser -S -D -H -u 10001 -G cdcheartbeat cdcheartbeat

COPY --from=build /out/cdc-heartbeat /usr/local/bin/cdc-heartbeat

USER cdcheartbeat:cdcheartbeat

EXPOSE 8083

ENTRYPOINT ["/usr/local/bin/cdc-heartbeat"]
