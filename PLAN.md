# Gorklet: parity plan with murklet v0.10.0

> Decisions live in `docs/adr/`. Open work is tracked in beads (`bd list`, prefix `gork`); beads is the source of truth for what is still open. This file gives the state and the measured differences.

Target: a functional and compatibility equivalent of [murklet](../murklet) (Rust image proxy) in Go.
Source of truth for behaviour: `murklet/src`, `murklet/specs`, `murklet/docs/adr`.

## Status

Feature set of murklet is implemented, except the items listed under "Open" below.

Done, by area:
- **Core:** `GET /load` with resize, crop, fit modes, gravity, rotate, flip, dpr, background, quality, output formats jpeg, png, gif, webp (lossless, as murklet), avif (gav1d). Inputs: jpeg, png, gif, webp, avif.
- **Pixel filters:** brightness, contrast, saturation, hue, gamma, grayscale, sepia, tint, duotone, posterize, threshold, invert, pixelate, blur, sharpen, vignette. Formulas ported from the `image` crate 0.25.9 that murklet uses.
- **Watermarks:** `[watermarks]` loaded at startup, `wm`, `wm_pos`, `wm_opacity`, `wm_scale`.
- **Presets:** `[presets.<name>]` with the same keys as the query; query parameters override presets.
- **Origin policies:** `[origins.<name>.policy]` with `presets_only`, `allowed_presets`, `allowed_formats`, `max_target_dimension`, `default_watermark`, `cache_control`. `gorklet test-policy` runs murklet's suite format.
- **Origins:** `local` (path validation, symlink containment, size limit); `http(s)` (deny-by-default allowlist, SSRF guard, DNS pinning, manual redirects, proxy disabled); `s3` (SigV4, path-style for custom endpoints, static keys or `AWS_*` variables).
- **Cache:** BLAKE3 key with length-prefixed fields, murklet's layout `root/<source digest 2 chars>/<source digest>/<digest>.<ext>`, atomic writes, purge per source with epochs against races, TTL on read, size budget with eviction in a background sweep.
- **Limits:** pending gate, fetch and transform semaphores with queue timeout, in-flight byte budget. Rejections answer `503` with `Retry-After: 2`; upstream timeout `504`.
- **HTTP details:** strong ETag and `304`, singleflight per variant key, `Vary: Accept` only when negotiation chose the format, `Accept` negotiation (AVIF > WebP > JPEG > PNG), HMAC-SHA256 signing over the canonical query, `POST /cache/purge?url=`, `POST /cache/cleanup` (token `X-Cache-Cleanup-Token`, constant-time compare).
- **Diagnostics:** `X-Original-*`, `X-Processed-*`, `X-Size-Reduction`, `X-Format`, `X-Quality`, `X-Resize-Filter` when `diagnostic_headers` is on; MISS only.
- **EXIF orientation:** JPEG; PNG `eXIf` before the first IDAT; WebP only in VP8X files. Same rules as murklet's decoders.
- **Observability:** `slog` text or json logs without query strings; Prometheus `/metrics` written by hand (no `client_golang`).
- **CLI:** `serve`, `-check`, `version`, `explain`, `sign`, `test-policy`.
- **Quality gates:** `task check` (gofmt, vet, golangci-lint v2.16.0, race tests, govulncheck), `task test:shuffle`, `task smoke`, fuzz targets for query parsing, path validation, signatures and config, a response contract test against `contracts/openapi.yaml`.

## Measured compatibility

How it is measured:
- `internal/plan/testdata/murklet_golden.tsv`: output of `murklet explain` for the golden queries, including rejections. `TestMurkletGolden` checks canonical form, decision and cache path.
- `tools/compat`: runs murklet and gorklet on one corpus and compares status, Content-Type, Cache-Control, Vary, X-Cache, output dimensions, error bodies and PSNR (both decoded with the same decoder). PSNR is the lower of the RGB score and the alpha score, so a difference that lives only in transparency counts. Query list: `tools/compat/queries.txt`. The corpus is not in the repo; recreate it from any JPEG and PNG files in one directory.
- `contracts/openapi.yaml` and `TestResponsesMatchContract`: status codes, content types and required headers of real responses.

Latest results:
- Golden rows: all match.
- Live comparison, success paths: 65/65 with identical status and headers; PSNR 37–56 dB for photographs.
- Live comparison, error paths: 41/41 with identical status and body bytes.
- Filters: 17 queries, 0 differences in status and headers; PSNR 35–55 dB; `+Inf` where the filter is exact.
- Watermarks: 13 queries, PSNR 37–56 dB.
- Policies and `test-policy`: 20/20 with identical decisions and headers.

## Known differences from murklet (open or accepted)

- **Deprecated reserved ranges refused (deliberate, stricter).** `192.88.99.0/24` (6to4 relay anycast, RFC 7526) and `fec0::/10` (IPv6 site-local, RFC 3879) are forbidden by the origin guard. murklet does not list them. Both are deprecated, so no legitimate origin should be on them; the cost is one rejected address per range. Pinned by `TestDeprecatedReservedRangesAreForbidden`.
- **Allowlist ports (deliberate, stricter).** murklet checks the host only, so an allowed name answers on any port. gorklet admits only ports 80 and 443 unless the entry names a port (`host:port`). A malformed port drops the entry. Pinned by `TestAllowlistPortRules`. Cost: an origin on another port needs an explicit entry.
- **Passthrough honours transforms (deliberate).** murklet returns an animated source unchanged for any request under `animation_policy = "passthrough"`, ignoring width, format, filters, presets and watermarks. Here only a bare request is passed through; a request with a preset, a transform parameter other than `f`, or a watermark is transformed (`Plan.Transformed`). Passthrough also applies only when `f` is absent or equals the source format. Reason: murklet caches the bare bytes under the requested key, so `w=4&wm=brand` and `f=gif&w=4&wm=brand` can return the same unwatermarked entry. Cost: the output of a transforming request on an animation is the first frame, not the animation, so it differs from murklet for those requests. Pinned by `TestAnimationPassthroughServesOriginal` and `TestTransformedFlag`. Measured: not measured; decision from the audit, to revisit if murklet changes.
- **Resampling is a port, not the library.** `internal/transform/fir.go` ports the fast_image_resize 5.1.4 U8x4 path murklet uses: premultiply, vertical-then-horizontal convolution with normalised i16 weights, un-premultiply; nearest copies pixels with no alpha step. Matches murklet pixel for pixel (+Inf) on lossless sources for every filter tested, with and without alpha. The scalar path is ported; SIMD is not, and the scalar result matched. Cost: resize is slower than murklet's SIMD resize (see docs/benchmarks.md). Accepted for now; SIMD is the next step only if profiling under real load shows the CPU is the bottleneck.
- **Encoder bytes.** WebP, PNG, JPEG and AVIF encoders differ, so byte sizes differ (e.g. WebP 80 kB vs 104 kB, both lossless). `X-Processed-Size` and `X-Size-Reduction` follow the encoder.
- **Decoded pixels, measured with `tools/compat` (PSNR of decoded outputs, not just dimensions).** PNG and lossless WebP match exactly, including the RGB under fully transparent pixels (`exact` encoding). JPEG uses 4:4:4 chroma through `internal/jpegenc`, a baseline encoder written for this project, because Go's `image/jpeg` is 4:2:0 only. Against murklet all 68 compat queries pass their bars (40 dB lossless, 30 dB lossy); the lowest JPEG is 39.1 dB (`hvo-showcase.jpg`, 100x100, cover, gravity sw). Output bytes still differ from every other encoder. Cost: JPEG encode is about 2.5x slower than stdlib (38 ms vs 15 ms for 1600x900, AAN DCT).
- **Output pixel guard (deliberate, stricter).** murklet does not bound the aspect-ratio output size, so `w=8192` on a 100×10000 source asks for 8192×819200 pixels (about 26 GB at RGBA8). gorklet refuses it with 413 when the output exceeds `limits.max_decoded_pixels`. Ordinary requests are unaffected (65/65 compat).
- **Output axis cap (deliberate, stricter).** murklet does not bound an aspect-ratio axis either: `w=500` on a 100×10000 source gives 500×50000, which passes the pixel guard (25 Mpx). gorklet refuses any resized output with an axis above `limits.max_target_dimension` (413). Requests without `w`/`h` are unchanged: an original above the cap is still served as it is. The origin policy's `max_target_dimension`, when tighter, applies to derived axes too (`Plan.MaxTarget`). WebP output above 16383 on either axis is refused with 413 before encoding: libwebp cannot encode it, and it was a 500 before.
- **Source axis guard (parity fix).** `limits.max_source_dimension` was defined but not enforced; it now refuses sources with either axis above it, as murklet does at decode time.
- **Animated GIF resize (deliberate, additive, ADR 0007).** Opt-in with `animation_policy = "resize"`. Each frame is quantised on its own, so output is not byte-identical to any reference and colour detail varies between frames. Frames are full-canvas with disposal "none". Animations above `limits.max_animation_frames` (default 100, 2..1000) are refused with 413. Measured cost: 30 frames of 800x500 resized to 400 px take 3.6 s (synthetic full-colour content, worst case); no transform timeout is in place (see Decoded-memory budget). Animated WebP resize is not implemented.
- **Decoded-memory budget (deliberate, stricter).** murklet bounds only raw source bytes. gorklet also reserves 2 × width × height × 4 bytes per request from `limits.max_in_flight_decoded_bytes` (default 1 GiB), and sheds over-budget requests with 503. murklet has no transform execution timeout either. gorklet adds `limits.transform_deadline_secs` (default 30, 504 on expiry), checked before decoding and before rendering each image or frame. It does not interrupt a stage already running, since the decoders and encoders cannot be cancelled, so memory stays bounded by the budgets.
- **Passthrough respects allowed_formats (deliberate, stricter).** murklet checks only the requested `f`; passthrough then returns the source format, which can be outside the origin policy. gorklet refuses a passthrough whose source format is not permitted, with the same 403 and text as a disallowed `f`. Checked live: animated GIF with `allowed_formats = ["webp"]` gives 403 for `f=gif` and `f=webp`; animated WebP gives 200.
- **Optional signature expiry (deliberate, additive).** murklet signatures have no expiry. gorklet enforces an `exp` parameter (Unix seconds) when present; it is part of the signed query, so it cannot be changed. URLs without `exp` verify exactly as in murklet, so existing signed links keep working. Live check: valid 200, expired 401 ("signature expired"), no exp 200, bad signature 401.
- **ETag computed per request (kept, measured).** `etagOf` hashes the variant bytes with BLAKE3 on every request, hits included. Measured at about 0.6 ms per MB (about 1.7 GB/s, `BenchmarkEtagOf1MB` on an M1). That is small next to reading the file from the cache. Storing the digest would change the cache format (ADR 0006), so it stays until a profile shows it matters.
- **Known residual: multi-label public suffixes (parity, not changed).** `*.github.io` or `*.co.uk` passes validation, as in murklet, so an operator who lists one admits every tenant under that suffix. Fixing it needs the Public Suffix List, a new dependency; left for a decision. Operators list the exact host instead.
- **Stricter host allowlist and IPv6 classes (deliberate).** Single-label wildcards such as `*.com` are dropped, so a config that lists only those fails validation. Teredo (`2001::/32`) is refused, and 6to4 (`2002::/16`) is judged by its embedded IPv4. murklet accepts `*.com` and does not classify Teredo or 6to4.
- **Watermark content invalidates the cache (deliberate, stricter).** murklet keys do not include the watermark file, so a replaced file keeps serving old variants after restart. gorklet stores a BLAKE3 digest of each watermark file in `.gorklet-watermarks` under the cache root, and clears the cache when any digest changes. Keys stay identical to murklet. Live check: render with a watermark, replace the file, restart: the variant is removed and the log says so.
- **Lossy sources.** The JPEG decoder differs: murklet decodes with zune-jpeg 0.5.15 (through image 0.25.9), gorklet with Go's standard library. Measured with `tools/compat` on five CC0 photographs (`internal/transform/testdata/photos`): full-resolution PNG output 35–37 dB on dense detail (fireworks, plastic, hanging jars), 48–51 dB at 120–200 px with Lanczos or cover crops. Accepted: porting zune-jpeg's IDCT, upsampling and colour conversion is large and would still be pixel-different on some builds, so the gap stays documented. Reopen if a user reports visible colour error on photographs.
- **Tint.** Formula is integer and identical to murklet. Measured on JPEG output after the 4:4:4 change: 44.9 dB on leather.jpg (tint, duotone, mono and monochrome all in this range). The earlier 35 dB was the 4:2:0 JPEG encoder, not the tint.
- **Coalesced requests.** Followers report `X-Cache: HIT`, as murklet does, although the contract text says only HIT and MISS.
- **Cache identity.** Keys match murklet exactly. A render-version marker (`.gorklet-render`, `cache.RenderVersion`) clears the variant cache at startup when rendering changes (ADR 0006). The cache root must not be shared with murklet.
- **No raw-source cache.** `[cache.source]` is not implemented. Purge and eviction therefore do not cover raw sources.
- **Limits.** Byte budget counts exact bytes; murklet rounds to KiB, so our limit is stricter by under 1 KiB per request. No separate in-flight byte gauge.
- **HTTP body.** A body longer than `Content-Length` is not flagged (Go reads only the declared length); murklet rejects it.
- **S3 endpoint and proxy (operator configuration).** A custom endpoint may be http or https (murklet accepts a custom endpoint too). Embedded credentials in the endpoint are refused. The S3 client honours `HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY` from the environment (`ProxyFromEnvironment`); the HTTP origin disables proxies. Treat the endpoint and environment as trusted configuration.
- **S3.** Only static keys and `AWS_*` variables, as murklet. Signing is verified against the AWS reference vector and against a server-side check, not against live AWS with valid keys.
- **Animations.** `animation_policy` is implemented: `first_frame` (default) and `passthrough`, as murklet. `resize` is a gorklet extension (ADR 0007): every frame of an animated GIF is resized when the output format is GIF, with frame delays and loop count kept; other formats keep the first frame. The first frame of an animated WebP is composed onto the canvas at its offset, as murklet's decoder does: transparent-black canvas, frame placed at its offset, blended only when it carries alpha (VP8L or VP8 with ALPH) and the blend flag is clear. Murklet pins `image-webp` 0.2.4, whose blend formula differs from 0.2.5 (no opaque shortcut, scale without `+1`); gorklet mirrors 0.2.4. Checked 1:1 against murklet on partial-frame fixtures (lossless and lossy, alpha and opaque, blend on and off): byte-identical pixels. Resized partial-alpha frames inherit the alpha resampling gap (`gork-to7`).
- **GIF output.** Matches murklet pixel for pixel when the source decodes identically: exact palette for up to 256 colours, and a port of color_quant 1.1.0 NeuQuant (speed 1, 4 channels) above that, both through the stdlib writer. Murklet ports checked byte-identical on lossless many-colour and alpha sources. Remaining differences come from the source: JPEG decoding differs slightly, and the NeuQuant palette is sensitive to that. Transparent palette entries lose their RGB in the stdlib writer (invisible on composite). Resized alpha inherits `gork-to7`.
- **Benchmarks.** `testing.B` benchmarks are not written yet (`gork-mim`, open), so murklet comparison of speed is anecdotal: AVIF encode was 3–7× faster in gorklet on the same photos, single runs, no load control.

## Decisions taken

- **AVIF encoder:** `gav1d` (pure Go, encoder and decoder). Quality on photos is within about ±1–2 dB PSNR of murklet's `ravif` at equal file size; encode time 3–7× faster; no cgo.
- **WebP:** `kolesa-team/go-webp/v2`, pure Go, encode and decode.
- **Repository:** separate repo `gorklet` on GitHub (private). Git flow: `feature/*` from `develop`, `--no-ff` merges, `develop` to `main` at release.
- **Go version:** 1.27, required by `go-webp/v2`.

## Open work (beads)

- `gork-mim` benchmarks for transform, cache and resize, with a murklet comparison.
- `gork-xy0` OpenAPI contract: in progress; the response test runs against the spec.

## Component mapping

| murklet (Rust) | gorklet (Go) |
| --- | --- |
| axum / hyper | `net/http` (Go 1.22+ routing with methods) |
| tokio, `spawn_blocking` | goroutines, `golang.org/x/sync` (semaphore, singleflight) |
| `image` + `fast_image_resize` (SIMD) | `internal/transform/fir.go`, a port of the U8x4 path; scalar, no SIMD |
| `image` decode/encode JPEG, PNG, GIF | stdlib `image/jpeg`, `image/png`, `image/gif`, with EXIF read in `internal/transform` |
| WebP | `github.com/kolesa-team/go-webp/v2` (pure Go, lossless as murklet) |
| `ravif` / `rav1e` AVIF | `github.com/gen2brain/gav1d/avif` (pure Go) |
| `reqwest` (rustls) | `net/http` with a custom `Dialer` and transport for SSRF checks |
| `hmac`, `sha2`, `subtle` | `crypto/hmac`, `crypto/sha256`, `crypto/subtle` |
| `blake3` | `github.com/zeebo/blake3` |
| `toml` + serde | `github.com/pelletier/go-toml/v2` with strict decoding |
| `tracing` pretty/json | `log/slog` (text or json) |
| Prometheus | Prometheus text exposition written by hand (ADR 0005) |
| Criterion | `testing.B` (not yet written) |
| Taskfile | `Taskfile.yml` |

## Out of scope (as in murklet)

DAM, editor, image generation, API gateway, dashboard.
