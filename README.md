# gorklet

An image proxy in Go. Ask for a picture with a URL, get back a resized, cropped, filtered or
re-encoded version, and let the cache do the repeat work.

**Documentation: [guttenbergovitz.github.io/gorklet](https://guttenbergovitz.github.io/gorklet/)**

- **One static binary, or a small container.** Pure Go, no cgo, no native libraries.
- **Query-string URLs.** `/load?url=photo.jpg&w=400&f=webp`, with the same contract as
  [murklet](https://github.com/guttenbergovitz/murklet), so the two are interchangeable.
- **Per-origin policies.** Local folders, allowlisted HTTP hosts and S3, each with its own rules.
- **Limits that hold.** Source and output size, memory budgets, concurrency gates, a deadline on each
  transform, and a `503` instead of a queue that never drains.
- **Signed URLs, with optional expiry.**
- **Usable as a Go package.** `pkg/gorklet` runs the pipeline without the server.

## Quick start

```bash
docker run --rm -p 127.0.0.1:9876:9876 \
  -v "$PWD/assets:/srv/assets:ro" \
  ghcr.io/guttenbergovitz/gorklet:latest

curl -s 'http://127.0.0.1:9876/load?url=photo.jpg&w=400&f=webp' -o photo.webp
```

The container serves `/srv/assets` with the default config. For your own config, mount a
`gorklet.toml` over `/etc/gorklet/gorklet.toml`. Validate it first with `-check`.

From source, with Go 1.27.5 or later:

```bash
go build -o bin/gorklet ./cmd/gorklet
bin/gorklet -config gorklet.toml
```

## Documentation

The full documentation is at **[guttenbergovitz.github.io/gorklet](https://guttenbergovitz.github.io/gorklet/)**.
It covers the request syntax, formats, presets, origins, caching and signing, deployment, capacity
planning, the library, and a reference for every configuration key.

The short version of the reference:

| | |
| --- | --- |
| Endpoints | `GET /load`, `GET /healthz`, `GET /metrics`, `POST /cache/purge`, `POST /cache/cleanup` |
| Formats out | JPEG, PNG, GIF, WebP, AVIF |
| Formats in | JPEG, PNG, GIF, WebP. Animations follow `animation_policy`; frame-by-frame resize is for GIF output |
| Presets | `preset=<name>` from `[presets.<name>]`; an origin can accept only presets (`presets_only`), which suits public hosting |
| Config | `gorklet.toml`, strict: unknown keys are errors |
| Secrets | `GORKLET_SIGNING_SECRET`, `GORKLET_CLEANUP_TOKEN`, `GORKLET_METRICS_TOKEN`, `AWS_*` |

The contract is in [`contracts/openapi.yaml`](contracts/openapi.yaml).

## Library

```go
import "github.com/guttenbergovitz/gorklet/pkg/gorklet"

res, err := gorklet.Transform(src, "w=400&f=webp", gorklet.DefaultLimits())
```

Watermarks are not supported in the library. See [ADR 0008](docs/adr/0008-public-transform-package.md).

## Compatibility

gorklet targets murklet's HTTP contract. Status codes, parameter names, cache keys and error
wording match. Pixels match for PNG and lossless WebP. JPEG output uses 4:4:4 chroma, like murklet.
The remaining differences, and how each is measured, are in [PLAN.md](PLAN.md) and on the
[compatibility page](https://guttenbergovitz.github.io/gorklet/reference/compatibility/).

## Development

```bash
task check          # fmt, vet, golangci-lint, race tests, govulncheck
task test:shuffle   # random test order; the seed is printed for replay
task smoke          # start the binary and check each format, a preset and traversal
```

`task tools:install` installs the pinned linter, once. Branches follow git flow: `feature/*` from
`develop`, merged with `--no-ff`, and `develop` into `main` only for releases. Architecture is in
[docs/adr](docs/adr/README.md). The compatibility harness and the benchmarks are described in the docs.

## Licence

MIT. See [LICENSE](LICENSE).
