+++
title = "Install"
description = "Run gorklet as a container, a binary, or a Go module."
weight = 2
+++

There are three ways to get gorklet. Pick the one that matches what you are doing.

## Container (recommended for servers)

The image is multi-arch (`linux/amd64` and `linux/arm64`), built on
`gcr.io/distroless/static` and runs as UID 65532.

```bash
docker pull ghcr.io/guttenbergovitz/gorklet:latest
```

Tags:

| Tag | Meaning |
| --- | --- |
| `latest` | The newest release. |
| `1.2.3`, `1.2` | A specific release. Pin one of these in production. |
| `develop`, `main` | Builds from those branches. Not for production. |
| `sha-…` | Every published build, for exact reproduction. |

Pull requests and feature branches build the image but do not publish it.

## Binary

Download a release binary from the [releases page](https://github.com/guttenbergovitz/gorklet/releases),
or build from source. You need Go 1.27.5 or later.

```bash
git clone https://github.com/guttenbergovitz/gorklet
cd gorklet
task build           # writes bin/gorklet, needs go-task
# or, without task:
go build -o bin/gorklet ./cmd/gorklet
```

Check it:

```bash
bin/gorklet version
```

Builds from source report the version from the build flags. Plain `go build` reports the
default, so set `-ldflags "-X main.version=…"` if you need the number in the binary.

## Go module

gorklet is also a library. The public package is `pkg/gorklet`:

```bash
go get github.com/guttenbergovitz/gorklet@latest
```

Using the library does not require running the server. See [library usage](/library/usage/).

## Requirements

- **Go 1.27.5** to build. Older toolchains refuse the module.
- **No C toolchain.** Everything is pure Go, and `CGO_ENABLED=0` builds are the norm.
- **Writable cache directory.** Default `./cache`. The container uses `/var/cache/gorklet`.
