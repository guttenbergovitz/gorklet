# 0002. Pure-Go image engine without cgo

## Status

Accepted

## Context

Murklet uses a pure-Rust engine (ADR 0001 in murklet). gorklet needs the same property: one static binary, no system libraries, easy cross-compilation. Go's standard library covers JPEG, PNG and GIF, but not WebP or AVIF, and has no SIMD resampler.

## Decision

- Decode: stdlib `image/jpeg`, `image/png`, `image/gif`; `go-webp/v2/webp` for WebP; `gav1d/avif` for AVIF.
- Encode: stdlib for JPEG, PNG, GIF; `go-webp/v2` for WebP (lossy); `gav1d/avif` for AVIF (all-intra, 8-bit, speed 6).
- Resample: `github.com/disintegration/imaging`, which has the same kernel names as murklet (`lanczos`, `catmullrom`, `bspline`, `gaussian`, `hermite`, `box`, `linear`, `nearest`).
- No cgo anywhere in the default build.

Measured on five sample photos (q 30/50/75/90), gav1d against murklet's rav1e: similar size/PSNR curves on photos, and gav1d encodes 3–7 times faster in the server runs (single measurement, uncontrolled load).

## Consequences

- Resampling is not bit-exact with `fast_image_resize`. Opaque images score 37–53 dB PSNR against murklet; dense textures at strong downscale score about 26 dB while looking identical.
- Images with partial alpha resample differently (PSNR about 20–30 dB). Premultiplying before resampling was tested and is not the cause; this is open.
- AVIF encoding is all-intra, 8-bit, and not tuned. gav1d is a small project (about 11 stars at the time of the decision); the decision is revisited if its encoder is a quality or stability problem.
- WebP output bytes differ from `cwebp`; tests compare decoded pixels, not bytes.
