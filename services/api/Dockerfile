# syntax=docker/dockerfile:1

ARG GO_VERSION=1.26
ARG NODE_VERSION=26
ARG DEBIAN_RELEASE=bookworm

FROM docker.io/library/golang:${GO_VERSION}-${DEBIAN_RELEASE} AS deps
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
RUN dir="$(go list -m -f '{{.Dir}}' github.com/playwright-community/playwright-go)" \
    && sed -n 's/^const playwrightCliVersion = "\(.*\)"$/\1/p' "$dir/run.go" > /playwright-version \
    && test -s /playwright-version

FROM deps AS build
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/api ./cmd/api

FROM docker.io/library/node:${NODE_VERSION}-${DEBIAN_RELEASE}-slim AS playwright
ENV PLAYWRIGHT_BROWSERS_PATH=/ms-playwright
WORKDIR /opt/playwright-driver
RUN --mount=type=bind,from=deps,source=/playwright-version,target=/tmp/playwright-version \
    set -eux; \
    version="$(cat /tmp/playwright-version)"; \
    npm pack --silent "playwright-core@${version}" --pack-destination /tmp; \
    mkdir package; \
    tar -xzf "/tmp/playwright-core-${version}.tgz" -C package --strip-components=1; \
    rm -rf package/types "/tmp/playwright-core-${version}.tgz" /root/.npm; \
    node package/cli.js --version | grep -F "$version"; \
    node package/cli.js install --only-shell chromium; \
    rm -rf "$PLAYWRIGHT_BROWSERS_PATH"/ffmpeg-*; \
    find "$PLAYWRIGHT_BROWSERS_PATH" -path '*/locales/*.pak' \
        ! -name 'en-US.pak' ! -name 'pt-BR.pak' -delete

RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends binutils; \
    strip -o /opt/playwright-driver/node /usr/local/bin/node; \
    /opt/playwright-driver/node --version

FROM docker.io/library/debian:${DEBIAN_RELEASE}-slim AS runtime

RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
        ca-certificates tzdata libatomic1 \
        fontconfig fonts-liberation \
        libasound2 libatk-bridge2.0-0 libatk1.0-0 libatspi2.0-0 libdbus-1-3 \
        libexpat1 libgbm1 libglib2.0-0 libnspr4 libnss3 libx11-6 libxcb1 \
        libxcomposite1 libxdamage1 libxext6 libxfixes3 libxkbcommon0 \
        libxrandr2; \
    rm -rf /var/lib/apt/lists/* /var/cache/apt/* /var/log/apt /var/log/dpkg.log; \
    groupadd --system --gid 65532 nonroot; \
    useradd --system --uid 65532 --gid 65532 --create-home --home-dir /home/nonroot nonroot

ENV PLAYWRIGHT_DRIVER_PATH=/opt/playwright-driver \
    PLAYWRIGHT_BROWSERS_PATH=/ms-playwright

COPY --link --from=playwright /ms-playwright /ms-playwright
COPY --link --from=playwright /opt/playwright-driver/package /opt/playwright-driver/package
COPY --link --from=playwright /opt/playwright-driver/node /opt/playwright-driver/node
COPY --link --from=build /out/api /usr/local/bin/api

USER nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api"]
