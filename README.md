# gorklet

A Go image proxy that serves murklet's HTTP contract: resize, crop, rotate,
filter, watermark and re-encode images on request, with per-origin policies,
a disk cache and resource limits. It is a second implementation of
[murklet](https://github.com/guttenbergovitz/murklet), not a fork: the target is
byte-for-byte identical decisions, cache identities and status codes, and the
remaining differences are listed in [PLAN.md](PLAN.md).

No cgo. Codecs are pure Go: WebP via `go-webp/v2`, AVIF via `gav1d`.

## Quick start

```bash
task build                       # bin/gorklet
bin/gorklet -config gorklet.toml # or GORKLET_CONFIG=gorklet.toml bin/gorklet
bin/gorklet -config gorklet.toml -check   # validate config and exit
curl 'http://127.0.0.1:9876/load?url=photo.jpg&w=400&f=webp' -o out.webp
```

Requires Go 1.27 (`go.mod`).

## Requests

`GET /load?url=<source>&...` returns the transformed image.

| Parameter | Meaning |
| --- | --- |
| `url` | Source: a local path, `http(s)://...`, or `s3://bucket/key` (when that origin is enabled). Required. |
| `w`, `h` | Target width and height. |
| `q` | Quality, 1–100. |
| `f` | Output format: `jpeg`, `png`, `gif`, `webp`, `avif`. Otherwise negotiated from `Accept`, when enabled. |
| `filter` | Resampling filter. Defaults to an automatic choice. |
| `fit`, `gravity` | Fit mode (`fill`, `contain`, `cover`, `scale-down`) and anchor (or `fp:x:y`). |
| `rotate`, `flip`, `dpr`, `bg` | Rotation (0/90/180/270), flip (`h`, `v`, `hv`), device pixel ratio, background colour. |
| Pixel filters | `grayscale`, `invert`, `blur`, `sharpen`, `brightness`, `contrast`, `saturation`, `hue`, `gamma`, `sepia`, `tint`/`mono`, `duotone`, `posterize`, `threshold`, `pixelate`, `vignette`. |
| `wm`, `wm_pos`, `wm_opacity`, `wm_scale` | Watermark name from `[watermarks]`, position, opacity (1–100), scale (5–100). |
| `preset` | Named bundle from `[presets.<name>]`; query parameters override it. |
| `sig` | HMAC-SHA256 signature, when `signing_secret` is set. |

Errors are `400` for bad parameters, `403` for policy denials, `404` for a
missing source, `413` for oversized input, `415` for an unsupported source,
`502` for upstream failures, `503` (with `Retry-After`) under backpressure and
`504` on upstream timeout. Bodies match murklet's wording.

Other endpoints:

- `GET /healthz`
- `GET /metrics` (Prometheus text, when `metrics_enabled`)
- `POST /cache/purge?url=<source>` removes one source from the cache.
- `POST /cache/cleanup` clears the cache, or one source with `?url=`.

Both cache endpoints need the header `X-Cache-Cleanup-Token`, matching
`cleanup_token` or `GORKLET_CLEANUP_TOKEN`. Without a configured token they are closed.

## Command line

```
gorklet [-config path] [-check]   serve (default)
gorklet version
gorklet explain '<query>' [config]     show the canonical form, decision and cache path
gorklet sign '<raw query>' [config]    print the signature for a query
gorklet test-policy <suite.toml> [config]   run a policy test suite
```

`explain` and `test-policy` take the same query and suite formats as murklet,
so one suite file works against both.

## Library

`pkg/gorklet` transforms images in Go without the server, cache or origins:

```go
res, err := gorklet.Transform(src, "w=400&f=webp", gorklet.DefaultLimits())
```

The query syntax is the server's. Watermarks are not supported in the library. See
[ADR 0008](docs/adr/0008-public-transform-package.md).

## Configuration

`gorklet.toml`, parsed strictly: unknown keys are errors. Sections:
`[server]`, `[cache]`, `[limits]`, `[origins.local]`, `[origins.http]`,
`[origins.s3]`, `[presets.<name>]`, `[watermarks]`, and per-origin
`[origins.<name>.policy]`. Secrets come from the environment:
`GORKLET_SIGNING_SECRET`, `GORKLET_CLEANUP_TOKEN`, and the AWS variables
(`AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`) when S3 keys are left empty.
See [ADR 0004](docs/adr/0004-toml-configuration-and-secrets.md).

The `[limits]` keys, their defaults and what each one bounds (including the animation cost and what the queue timeout does not cover) are in [docs/configuration.md](docs/configuration.md).

## Container

Multi-arch image (`linux/amd64`, `linux/arm64`), static binary on
`gcr.io/distroless/static`, runs as UID 65532, about 6 MB.

```bash
docker run --rm -p 9876:9876 \
  -v "$PWD/gorklet.toml:/etc/gorklet/gorklet.toml:ro" \
  -v "$PWD/assets:/srv/assets:ro" \
  -e GORKLET_SIGNING_SECRET=... \
  ghcr.io/guttenbergovitz/gorklet:latest
```

The image ships `docker/gorklet.toml` as its default config: it binds `0.0.0.0:9876`,
keeps the cache in `/var/cache/gorklet` and serves local images from `/srv/assets`. Mount
your own file to replace it. Mount the cache directory as a volume if you want it to
survive restarts.

`/metrics` is disabled in the image's default config, because the container listens on all
interfaces. To enable it, mount a config with `metrics_enabled = true` and keep the port
off the public network.

Tags: `latest` and `0.x.y` for releases, `develop` and `main` for branch builds, and a
`sha-…` tag for every publish. Pull requests and feature branches build the image but do
not publish it.

## Development

```bash
task check        # fmt, vet, golangci-lint, race tests, govulncheck
task test:shuffle # random test order; the seed is printed for replay
task smoke        # start the binary and check each format, a preset and traversal
go test -fuzz=FuzzParse -fuzztime=30s ./internal/spec   # fuzz targets: spec, origin, sign, config
task tools:install   # pinned golangci-lint, needed once for `task lint`
```

Work is tracked with [beads](https://github.com/gastownhall/beads) (`bd`),
kept local to each clone. Branches follow git flow: `feature/*` from
`develop`, merged with `--no-ff`; `develop` to `main` only for releases.

The compatibility harness runs murklet and gorklet on one corpus and compares
status, headers, dimensions and PSNR: `go run ./tools/compat -a <murklet> -b <gorklet> -q queries.txt`.

## Layout

| Path | Purpose |
| --- | --- |
| `cmd/gorklet` | Binary: serve, explain, sign, test-policy. |
| `internal/server` | HTTP handlers, singleflight, ETag, cache endpoints, diagnostics. |
| `internal/plan` | Resolves a request into a plan: presets, policy, format negotiation. Does no I/O. |
| `internal/spec` | Query parsing, ranges and canonical form, matching murklet's text. |
| `internal/origin` | Local, HTTP (SSRF guards, DNS pinning) and S3 (SigV4) sources. |
| `internal/transform` | Decode, EXIF orientation, resize, geometry, pixel filters, watermark, encode. |
| `internal/jpegenc` | Baseline JPEG encoder with 4:4:4 chroma (Go's encoder is 4:2:0 only). |
| `internal/cache` | Disk cache: sharded layout, atomic writes, TTL and size eviction, purge epochs. |
| `internal/limits` | Pending, fetch and transform gates, and the in-flight byte budget. |
| `internal/config` | Strict TOML loading and validation. |
| `internal/metrics` | Counters and Prometheus exposition. |
| `internal/sign` | HMAC request signatures. |
| `internal/policytest` | Parser for policy test suites. |
| `tools/compat`, `tools/avifcmp` | Live comparison with murklet; AVIF quality measurement. |

## Decisions and known differences

- [docs/adr](docs/adr/README.md): the decisions behind the design.
- [PLAN.md](PLAN.md): the parity plan and measured differences.

## License

MIT. See [LICENSE](LICENSE).
