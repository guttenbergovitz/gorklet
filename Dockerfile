# syntax=docker/dockerfile:1

# The builder runs on the build host's native platform and cross-compiles for
# the target, so multi-arch builds do not run the Go toolchain under emulation.
ARG GO_VERSION=1.27.5

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/gorklet ./cmd/gorklet
RUN mkdir -p /out/cache /out/assets

# Static, no shell, no package manager. The nonroot variant runs as UID 65532.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/gorklet /gorklet
COPY --chown=65532:65532 --from=build /out/cache /var/cache/gorklet
COPY --chown=65532:65532 --from=build /out/assets /srv/assets
COPY docker/gorklet.toml /etc/gorklet/gorklet.toml
WORKDIR /srv
EXPOSE 9876
ENTRYPOINT ["/gorklet"]
CMD ["-config", "/etc/gorklet/gorklet.toml"]
