+++
title = "Benchmarks"
description = "Measured speed of gorklet against murklet on one machine, with the method and the caveats."
weight = 5
+++

Measured on one Apple M1 under macOS, in the same session for both projects. Not a quiet server.
The numbers compare the two implementations; they are not a capacity guarantee for your hardware.

The full write-up, with the profile and the load averages, is in
[docs/benchmarks.md](https://github.com/guttenbergovitz/gorklet/blob/develop/docs/benchmarks.md).

## Transform: 1600×900 JPEG to 800 px wide

Decode, resize and encode: one request's work.

| Case | murklet (median) | gorklet, before the fir port | gorklet, with the fir port (best) | Ratio, port vs murklet |
| --- | --- | --- | --- | --- |
| JPEG, Lanczos | 27.1 ms | 59.4 ms | 93 ms | 3.4× |
| JPEG, linear | 21.6 ms | 53.9 ms | 70 ms | 3.2× |
| WebP lossless, Lanczos | 20.9 ms | 144.7 ms | 126 ms | 6.0× |

The fir port is an exact port of fast_image_resize's U8x4 path, so it matches murklet's pixels. It is
scalar Go without SIMD. murklet's resize uses SIMD (NEON on this machine), which accounts for most of
the gap.

The WebP gap was mostly the encoder, at effort level 6, rather than the resampler.

## Encode time, JPEG 4:4:4

A separate measurement of the built-in JPEG encoder, 1600×900 at quality 75:

| Encoder | Time |
| --- | --- |
| Go standard library (4:2:0) | about 15 ms |
| gorklet `jpegenc` (4:4:4, AAN DCT) | about 38 ms |

The first version used a naive DCT and took about 65 ms. The AAN factorisation brought it down.

## Animated GIF resize

Not in the benchmark suite yet. A one-off measurement, on synthetic full-colour content:

| Case | Time |
| --- | --- |
| 30 frames, 800×500 source, resized to 400 px | about 3.6 s |

Scales roughly with frame count. See [animations](/guide/animations/).

## Running them

```bash
go test -run '^$' -bench . -benchtime 2s -count 3 ./internal/transform ./internal/cache
```

murklet's own suites are in its repository, run with `cargo bench`.

## Caveats

- One machine, one session, load averages that moved during the runs. Treat the numbers as ratios.
- Synthetic and real images behave differently. The JPEG case uses a 1600×900 image as a stand-in
  for a typical photograph.
- These are not end-to-end numbers. They exclude the network, the cache read and the HTTP stack.
