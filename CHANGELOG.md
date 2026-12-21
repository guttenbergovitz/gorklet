# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Before 1.0.0, minor versions may change configuration and behaviour. Parity with
murklet is the compatibility target, and every known difference is listed in PLAN.md.

## [0.1.1] - 2026-12-21

### Added

- Container image `ghcr.io/guttenbergovitz/gorklet`, for `linux/amd64` and `linux/arm64`.
  Static binary on `gcr.io/distroless/static`, runs as UID 65532, about 6 MB. The Go build
  cross-compiles for the target, so multi-arch builds do not run under emulation.
- CI workflow: `task check` on every push to `develop`, `main` and `feature/**`, and on pull requests.
- Container workflow: builds on every branch. Publishes from `develop`, `main` and `v*` tags,
  with provenance and SBOM attached.
- Dependabot for Go modules, GitHub Actions and Docker base images.
- `LICENSE` (MIT).

### Changed

- `docs/benchmarks.md` records timings after the resampling port, with the load caveat.

## [0.1.0] - 2026-12-21

First release. A Go implementation of murklet's HTTP contract and cache layout.

### Added

- HTTP API: `/load` (resize, crop, rotate, flip, fit, gravity, DPR, presets, signed
  queries), `/healthz`, `/metrics` (Prometheus text), `/cache/purge`, `/cache/cleanup`.
- Output formats: JPEG, PNG, GIF, WebP (lossless, effort 2), AVIF. Format negotiation
  from `Accept` when enabled.
- Pixel filters: brightness, contrast, saturation, hue, gamma, grayscale, sepia,
  tint, duotone, invert, threshold, posterize, pixelate, vignette, blur, sharpen.
- Watermarks with position, margin, scale and opacity, loaded from configuration.
- Origins: local directory, HTTP (SSRF guard, DNS pinning, bounded redirects) and
  S3 (SigV4).
- Per-origin policies, `gorklet test-policy` suite runner, `gorklet explain`, `gorklet sign`.
- Resource limits: pending, fetch and transform gates, in-flight bytes, 503 on
  backpressure.
- Disk cache under murklet's layout and key scheme, with TTL and budget eviction.
  Cache entries are cleared on start when the render version changes (`RenderVersion`).
- Diagnostic headers, EXIF orientation for PNG and WebP.
- Animated GIF and WebP: `animation_policy` `first_frame` (default) and `passthrough`.
  Partial-canvas first frames are composed as murklet does.
- Resampling is a port of fast_image_resize's U8x4 path and matches murklet pixel
  for pixel on the tested corpus (lossless sources, with and without alpha).
- OpenAPI 3.1 contract (`contracts/openapi.yaml`), checked by a test.
- Fuzz targets for the parser, paths, signatures and configuration.
- Benchmarks and a comparison method in `docs/benchmarks.md`.

### Known differences from murklet

- JPEG decoding differs slightly, so resized JPEG sources differ by about 50–60 dB.
- Encoded bytes differ (WebP, PNG, JPEG, AVIF encoders are different), while
  pixels and headers match.
- Resampling is scalar Go without SIMD, so it is slower than murklet's SIMD resize.
- Animated resize is not implemented (murklet does not implement it either; see ADR 0001).

[0.1.1]: https://github.com/guttenbergovitz/gorklet/releases/tag/v0.1.1
[0.1.0]: https://github.com/guttenbergovitz/gorklet/releases/tag/v0.1.0
