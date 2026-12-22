# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

Before 1.0.0, minor versions may change configuration and behaviour. Parity with
murklet is the compatibility target, and every known difference is listed in PLAN.md.

## [1.4.0] - 2026-12-22

### Added

- `metrics_token` (or `GORKLET_METRICS_TOKEN`): requires `Authorization: Bearer` on `GET /metrics`.
  Unset keeps the endpoint open. A warning is logged at startup when it is open on a non-loopback bind.
- `pkg/gorklet`: `Limits.MaxDecodedBytes`, and `checkAnimationCost`, so the library refuses the same
  animations the server does.
- A contract test: every query key the code accepts must appear in `contracts/openapi.yaml`.

### Changed

- **Behaviour change, deliberate (see PLAN.md).** Under `animation_policy = "passthrough"` only a bare
  request returns the animation unchanged. A request with a preset, a transform parameter other than `f`,
  or a watermark is transformed.
- **Behaviour change, deliberate (see PLAN.md).** `allowed_hosts` entries admit only ports 80 and 443
  unless the entry names a port (`host:port`). Check your config before upgrading.
- `transform_deadline_secs` is set once per transform, when it takes its slot, and is checked before
  decoding and before rendering each image or frame. It is bounded to 86400.
- The idle, write and shutdown timeouts follow the transform deadline. Shutdown waits for the deadline
  plus 5 seconds, and logs a failed shutdown.
- `max_target_dimension` of the origin applies to derived output axes too.
- The OpenAPI contract covers every accepted query parameter, with its ranges and aliases.

### Fixed

- WebP output with an axis above 16383 is refused with 413 before encoding. It was a 500.
- A dangling `cache.dir` symlink into the origin root is refused. It previously passed the overlap check.
- Orphaned `.tmp-*` files from a crash are removed at startup.
- The SSRF guard refuses the deprecated 6to4 relay (`192.88.99.0/24`) and site-local (`fec0::/10`) ranges.
- Cleanup tokens are compared as fixed-length digests, so the token length does not leak.
- The refusal-to-status mapping is shared by the server and the golden tests, so they cannot disagree.

## [1.3.3] - 2026-12-22

### Changed

- Documentation: new recipes and troubleshooting pages; the site and README describe 1.3 behaviour; container and library examples point to the current release.

## [1.3.2] - 2026-12-22

### Changed

- Doc comments on exported identifiers in the internal packages. No change in behaviour.

## [1.3.1] - 2026-12-22

### Changed

- Internal refactor to current Go idioms (stdlib helpers, range over int, min/max, no builtin shadowing). No change in behaviour: the pixel golden tests and the full suite pass.

## [1.3.0] - 2026-12-22

### Added

- `limits.transform_deadline_secs` (default 30): a run-time deadline for each transform, checked before each stage and each animation frame. Expiry returns `504` and releases the slot. A stage already running is not interrupted.
- Library: `Limits.MaxDecodedBytes` (default 1 GiB, zero means the default). Animations on the GIF path are priced as the server prices them and refused with `ErrTooLarge` over the budget.

### Changed

- Transforms that run longer than 30 s now return `504` by default. Raise `transform_deadline_secs` if your workload needs more.
- `gorklet -check` validates through the same path as startup without touching the cache.

## [1.2.2] - 2026-12-22

### Fixed

- `gorklet -check` no longer touches the cache. It runs the same validation as startup, without clearing entries when the render or watermark marker differs.
- Startup refuses a `cache.dir` that equals, lies inside, or contains the local origin root (symlinks resolved). Cleanup deletes two-hex-digit directories under `cache.dir`, so an overlap could delete source files.
- Compatibility harness: golden denial rows carry murklet's HTTP status, checked against gorklet's refusal class.

### Changed

- Documentation site reports version 1.2.2.

## [1.2.1] - 2026-12-22

### Fixed

- Compatibility harness: the PSNR check now scores transparency. Images that differed only in alpha previously scored as identical. Server behaviour is unchanged.

## [1.2.0] - 2026-12-22

### Changed

- A resizing request whose output has an axis above `max_target_dimension` is refused with `413`, including an axis that follows the aspect ratio. Before, `w=500` on a 100×10000 source produced 500×50000. Unresized originals are served as before. This is a deliberate deviation from murklet, recorded in PLAN.md.

## [1.1.4] - 2026-12-22

### Fixed

- Library: animated GIF input now passes the header guard before any canvas is allocated. A GIF with a huge logical screen returns `ErrTooLarge` instead of allocating gigabytes.
- Server: decoded memory is charged from the output size as well as the source, per frame for animations. Upscaling and many-frame animations can no longer reserve almost nothing.
- A request whose decoded charge exceeds the whole budget returns `413`, not `503`.
- `presets_only`: murklet's aliases (`mono`, `monochrome`, `watermark`) count as ad-hoc overrides and are refused.
- `greyscale` and `negative` are accepted as aliases of `grayscale` and `invert`, as in murklet. They were ignored before.

## [1.1.3] - 2026-12-22

### Changed

- Documentation site theme switch uses the seder icons (royal, dark, light).
- Button and card styling in the documentation site fixed: primary and secondary buttons keep their colours inside prose, and card links are not underlined.

## [1.1.2] - 2026-12-22

### Changed

- Documentation site uses the seder docs scheme: the same stylesheets, fonts, themes (royal, dark, light) and layout structure. The previous site had almost no styling.
- README links to the documentation site near the top.

## [1.1.1] - 2026-12-22

### Changed

- Documentation site (Hugo, en-GB) published from `site/` through GitHub Pages: getting started, guide, operations, library and reference.
- README rewritten: shorter opening, quick start, and a pointer to the docs site.

### Fixed

- Removed a duplicate, unused `head.html` partial in the docs site.
- The OpenAPI contract version now reads `1.0.0`, the first stable HTTP API release (it still said `0.1.0`).

## [1.1.0] - 2026-12-22

### Added

- `pkg/gorklet`: public Go package. `Transform(src, query, Limits)` uses the server's query syntax and returns encoded bytes and dimensions. `DefaultLimits()` mirrors the server defaults. Watermarks are refused in the library. No internal types appear in the API (ADR 0008).

### Notes

- Additive: the server, configuration, HTTP contract and binary are unchanged.
- Importable with `go get github.com/guttenbergovitz/gorklet@v1.1.0`. Requires Go 1.27.5.

## [1.0.0] - 2026-12-22

First stable release. No behaviour changes since 0.1.9.

### Stability promise

Changes that break these after 1.0.0 need a new major version:

- HTTP API: the endpoints, query parameters, headers and error statuses in `contracts/openapi.yaml` and ADR 0003.
- Configuration: the keys, defaults and validation in `docs/configuration.md` and `internal/config`. Unknown keys stay errors (ADR 0004).
- Cache layout and canonical keys: they match murklet's (ADR 0003, ADR 0006).
- Command-line interface: `-config`, `-check`, `explain`, `sign`, `test-policy`.

### Not promised

- Go packages under `internal/`. They are not importable and may change in any release.
- Output bytes of the lossy encoders (JPEG, AVIF) and of the animated GIF resize (`animation_policy = "resize"`, ADR 0007) between releases. Pixel quality is measured, not frozen.

## [0.1.9] - 2026-12-22

### Added

- `limits.animation_policy = "resize"` (gorklet extension, ADR 0007): every frame of an animated GIF is resized when the output format is GIF; frame delays and loop count are kept. Other output formats keep the first frame.
- `limits.max_animation_frames` (default 100, 2..1000): longer animations are refused with 413 before decoding. Decoded memory is charged per frame.

### Changed

- The render marker records the animation policy. The cache is cleared once when the policy changes, and once after upgrading from 0.1.8.

### Performance

- Measured: 30 frames of 800x500 resized to 400 px take 3.6 s (synthetic full-colour content). At the default cap of 100 frames a request can take about 12 s at that size. No transform timeout is in place. Lower the cap or set a timeout if this is too slow.

### Documentation

- PLAN.md: "Animated GIF resize" deviation with the measured cost; ADR 0007 accepted for the GIF phase.

## [0.1.8] - 2026-12-22

### Added

- Golden pixel tests on five CC0 photographs (`internal/transform/testdata/photos`, attribution in `ATTRIBUTION.md`).

### Documentation

- PLAN.md: JPEG decoder difference vs murklet (zune-jpeg vs Go stdlib) measured and accepted: 35–37 dB on dense detail at full resolution, 48–51 dB at 120–200 px.

## [0.1.7] - 2026-12-22

### Changed

- JPEG encoding is faster: the forward DCT in `internal/jpegenc` uses the AAN factorisation
  (38 ms vs 65 ms for 1600x900, Go's encoder 15 ms). Output is the same up to rounding of
  quantised coefficients: checked against the naive transform within one step.

### Documentation

- PLAN.md measurements updated after the 4:4:4 JPEG change (tint 44.9 dB on leather.jpg).

## [0.1.6] - 2026-12-22

### Changed

- JPEG output is 4:4:4 chroma, as murklet's encoder writes it. It comes from the new
  `internal/jpegenc` package, a baseline encoder (tables from Go's BSD-licensed encoder). Go's
  `image/jpeg` is 4:2:0 only. JPEG encoding is about 4x slower than before (65 ms vs 15 ms for
  1600x900). Output bytes differ from every other encoder.

### Fixed

- Lossless WebP output keeps the RGB under fully transparent pixels (libwebp `exact`), as murklet
  does. This was measured as a difference (13 dB) once compat checks decoded pixels.

### Changed (tooling)

- `tools/compat` enforces PSNR bars on decoded outputs: 40 dB lossless, 30 dB lossy. Earlier runs
  checked dimensions and error bodies only.

## [0.1.5] - 2026-12-22

### Fixed

- Lossless WebP keeps the RGB under fully transparent pixels (libwebp `exact` encoding), as murklet
  does. Before, some of those colours were rewritten, so decoded WebP differed from murklet.

### Changed

- `tools/compat` (developer tool) now enforces PSNR bars on decoded outputs: 40 dB for lossless,
  30 dB for lossy. Earlier compat runs checked dimensions and error bodies only.

### Known differences

- JPEG output uses 4:2:0 chroma subsampling (Go standard library); murklet uses 4:4:4. Accepted; see
  PLAN.md.

## [0.1.4] - 2026-12-22

### Added

- Optional `exp` (Unix seconds) on signed requests, enforced when present. Requests after `exp`
  get 401 "signature expired". Requests without `exp` verify as before. See PLAN.md.

### Changed

- Host allowlist drops single-label wildcards such as `*.com`. A config that lists only such
  entries now fails validation. Teredo (`2001::/32`) is refused, and 6to4 (`2002::/16`) is
  judged by its embedded IPv4. See PLAN.md.
- Watermark content is tracked: a changed watermark file clears the cache at startup
  (`.gorklet-watermarks` digest). Cache keys are unchanged.
- The image's default config has `metrics_enabled = false`. The container listens on all
  interfaces; enable metrics in your own config if you need them.

### Fixed

- Query aliases `mono`, `monochrome` (for `tint`) and `watermark` (for `wm`) are accepted, as in
  murklet. Giving a parameter together with its alias returns 400.
- Animated WebP first frame gets its EXIF orientation applied, as in murklet.
- Cache writes are fsynced before the entry is reported stored, so a crash cannot leave a short
  file that is served as a hit.
- Cache cleanup removes only gorklet's shard directories. Other files in the cache root survive.
- Local origin opens files through `os.Root`, closing a symlink race after the path check.
- Animated passthrough respects `allowed_formats` for the source format (403 otherwise).

## [0.1.3] - 2026-12-21

### Added

- Decoded-memory budget: `limits.max_in_flight_decoded_bytes` (default 1 GiB). Each request
  reserves 2 × width × height × 4 bytes before decoding, and over-budget requests get 503.
  murklet has no such budget; see PLAN.md.
- Synthetic pixel corpus with golden digests (`internal/transform`), and invariant tests for
  rotation, flip and invert. The alpha resize cases were checked exact against murklet.

### Fixed

- Animated passthrough respects `allowed_formats`. A source format the origin does not permit
  gets 403 with the same text as a disallowed `f`. This is a deliberate difference from
  murklet; see PLAN.md.
- Upstream error text no longer leaks signed query strings into logs (carried over from 0.1.2 CI work).

## [0.1.2] - 2026-12-21

### Fixed

- Output size is bounded by `limits.max_decoded_pixels`. Aspect-ratio outputs used to be
  unbounded, so a tall source with a large `w` could allocate gigabytes. Such requests now
  return 413.
- `limits.max_source_dimension` is enforced on each source axis, as in murklet. It was
  defined but not checked.
- An empty `w` or `h` keeps the base value, so `preset=…&w=` keeps the preset's width, as in murklet.
- Animated GIF first frames are placed on the logical screen at the frame's offset, as in murklet.
- Upstream error text no longer carries the query string, which can hold a signed CDN token, into logs.
- CI: govulncheck is pinned to v1.11.0. v1.1.4 crashes on Go 1.27, which had failed CI on `develop`.

### Changed

- Output pixel guard is a deliberate difference from murklet, which does not bound the output
  size. See PLAN.md.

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

[1.4.0]: https://github.com/guttenbergovitz/gorklet/compare/v1.3.3...v1.4.0
[1.3.3]: https://github.com/guttenbergovitz/gorklet/compare/v1.3.2...v1.3.3
[1.3.2]: https://github.com/guttenbergovitz/gorklet/compare/v1.3.1...v1.3.2
[1.3.1]: https://github.com/guttenbergovitz/gorklet/compare/v1.3.0...v1.3.1
[1.3.0]: https://github.com/guttenbergovitz/gorklet/compare/v1.2.2...v1.3.0
[1.2.2]: https://github.com/guttenbergovitz/gorklet/compare/v1.2.1...v1.2.2
[1.2.1]: https://github.com/guttenbergovitz/gorklet/compare/v1.2.0...v1.2.1
[1.2.0]: https://github.com/guttenbergovitz/gorklet/compare/v1.1.4...v1.2.0
[1.1.4]: https://github.com/guttenbergovitz/gorklet/compare/v1.1.3...v1.1.4
[1.1.3]: https://github.com/guttenbergovitz/gorklet/compare/v1.1.2...v1.1.3
[1.1.2]: https://github.com/guttenbergovitz/gorklet/compare/v1.1.1...v1.1.2
[1.1.1]: https://github.com/guttenbergovitz/gorklet/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/guttenbergovitz/gorklet/releases/tag/v1.1.0
[1.0.0]: https://github.com/guttenbergovitz/gorklet/releases/tag/v1.0.0
[0.1.9]: https://github.com/guttenbergovitz/gorklet/releases/tag/v0.1.9
[0.1.8]: https://github.com/guttenbergovitz/gorklet/releases/tag/v0.1.8
[0.1.7]: https://github.com/guttenbergovitz/gorklet/releases/tag/v0.1.7
[0.1.6]: https://github.com/guttenbergovitz/gorklet/releases/tag/v0.1.6
[0.1.5]: https://github.com/guttenbergovitz/gorklet/releases/tag/v0.1.5
[0.1.4]: https://github.com/guttenbergovitz/gorklet/releases/tag/v0.1.4
[0.1.3]: https://github.com/guttenbergovitz/gorklet/releases/tag/v0.1.3
[0.1.2]: https://github.com/guttenbergovitz/gorklet/releases/tag/v0.1.2
[0.1.1]: https://github.com/guttenbergovitz/gorklet/releases/tag/v0.1.1
[0.1.0]: https://github.com/guttenbergovitz/gorklet/releases/tag/v0.1.0
