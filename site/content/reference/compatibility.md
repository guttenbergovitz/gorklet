+++
title = "Compatibility with murklet"
description = "What is identical to murklet, what differs and why, and how the compatibility harness measures it."
weight = 4
+++

gorklet implements murklet's HTTP contract. The goal is that a client cannot tell them apart,
and the harness that checks this is in the repository. This page summarises the result. The full,
current list of measured differences is in [PLAN.md](https://github.com/guttenbergovitz/gorklet/blob/develop/PLAN.md).

## What is identical

- **The HTTP contract.** Endpoints, parameter names and ranges, status codes, and the wording of
  error bodies.
- **Cache keys and layout.** The canonical form, the hashing and the directory layout match, so
  the same key means the same variant in both.
- **Query aliases.** `mono` and `monochrome` for `tint`, `wm` for `watermark`. Duplicate aliases
  are refused as murklet's serve path refuses them.
- **Presets and policies.** Same keys and the same validation.
- **Decisions.** `explain` and `test-policy` take the same query and suite formats, so one suite
  runs against both.

## What is measured, not identical

Byte sizes differ, because encoders differ. Decoded pixels are the measure that matters, and the
harness compares them with PSNR.

| Output | Result |
| --- | --- |
| PNG | Pixel-exact. |
| Lossless WebP | Pixel-exact, including transparent pixels (`exact` in libwebp). |
| JPEG output | 4:4:4 chroma, like murklet. The encoder is gorklet's own; see [formats](/guide/formats/). |
| JPEG input | Decoded by Go's standard library, not `zune-jpeg`. A 35–37 dB difference on dense detail at full resolution, 48–51 dB at 120–200 px. Accepted. |
| AVIF, lossy WebP | Within the quality bars, not byte-identical. |

The harness enforces bars: 40 dB for lossless output and 30 dB for lossy. At the time of writing,
98 compatibility queries ran against murklet: 94 matched in status, headers, dimensions and quality
bars without change, and the 4 that fell below 40 dB are the JPEG-input cases above.

## Deliberate differences

These are stricter than murklet, or additional. Each is recorded in PLAN.md with its reason.

- **Output size guard.** The aspect-ratio side of the output is bounded before any pixel memory is
  allocated. murklet does not bound it.
- **Source axis guard.** `max_source_dimension` is enforced. murklet defines it, but does not apply
  it to every path.
- **Decoded-memory budget.** A request reserves its decoded memory from
  `max_in_flight_decoded_bytes`. murklet bounds only raw source bytes.
- **Passthrough respects `allowed_formats`.** murklet checks only the requested format.
- **Signature expiry.** Optional `exp`, covered by the signature. murklet signatures do not expire.
- **Stricter host allowlist.** Single-label wildcards are refused, and Teredo and 6to4 addresses are
  classified by their embedded IPv4.
- **Watermark content in the cache identity.** Replacing a watermark file clears the cache. murklet
  keys do not include the file, so it can keep serving the old watermark.
- **Animated GIF resize.** `animation_policy = "resize"` is new. murklet does not resize animations.

## Known gaps

- **Raw-source cache.** `[cache.source]` is not implemented. Purge and eviction therefore do not
  cover raw sources.
- **Byte budget rounding.** Our limit counts exact bytes; murklet rounds to KiB. Ours is stricter by
  under a kibibyte per request.
- **Body length.** A request body longer than `Content-Length` is not flagged; Go reads only the
  declared length. murklet rejects it.
- **Coalesced requests** report `X-Cache: HIT`, as murklet does, although the contract text names only
  `HIT` and `MISS`.
- **S3 endpoints** can be `http` as well as `https`, as murklet allows. Use `https` outside your
  network.

## How to reproduce

The harness runs both servers on one query file and compares them:

```bash
go run ./tools/compat -a http://murklet:8080 -b http://gorklet:9876 -q tools/compat/queries.txt
```

It needs a murklet binary and a config that points both at the same local corpus. Add `-min-psnr`
and `-min-psnr-lossy` to change the bars.

The corpus of real photographs in the repository is five CC0 images from the WordPress.org Photo
Directory, with attribution in `internal/transform/testdata/photos/ATTRIBUTION.md`. Synthetic
images cover alpha, blocks and noise.
