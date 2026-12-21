# Benchmarks

Measured on one machine (Apple M1, macOS, same session for both projects), not on a
quiet server. Numbers are for comparing the two implementations, not for absolute capacity.

## Running

```bash
go test -run '^$' -bench . -benchtime 2s -count 3 ./internal/transform ./internal/cache
```

Murklet's own suites (in its repository):

```bash
cargo bench --bench engine_resize -- --warm-up-time 2 --measurement-time 5
cargo bench --bench cache_evict   -- --warm-up-time 2 --measurement-time 5
```

## Transform: 1600x900 JPEG to 800 wide

Decode, resize and encode, one request's work. Same pixel formula on both sides; each
encodes its own JPEG source, so decoder input differs slightly.

| Case | murklet (Criterion, median) | gorklet before fir port (`imaging`, median of 3) | gorklet with fir port (best observed) | ratio, fir port vs murklet |
| --- | --- | --- | --- | --- |
| JPEG, Lanczos | 27.1 ms | 59.4 ms | 93 ms | 3.4× |
| JPEG, linear | 21.6 ms | 53.9 ms | 70 ms | 3.2× |
| WebP (lossless), Lanczos | 20.9 ms | 144.7 ms | 126 ms | 6.0× |

The fir port column is the best of all runs taken on the same machine, while its load average
moved between 5 and 16 from other processes. Individual runs of the same case ranged from
about 93 to 121 ms (JPEG Lanczos) and from 70 to 129 ms (JPEG linear); treat the figures as
approximate. The port is exact (it matches murklet pixel for pixel), but it is scalar Go
without SIMD, which is why resize is slower than the library it replaces. Murklet's
resize uses SIMD (NEON on this machine).

Where gorklet's WebP time went before the port (CPU profile, WebP case): about half in
go-webp's lossless encoder at effort level 6, about 17% in `imaging` resampling, about 7% in
JPEG decoding. The WebP gap is mostly an encoder choice (effort level and encoder), not the
resampler. Murklet's WebP encoder is a different implementation, so output sizes differ as well.

## Cache eviction

| Case | murklet | gorklet |
| --- | --- | --- |
| 1000 entries, evict 10% | `sort_and_evict_10pct/1000`: 129 ms | `BenchmarkEvictSharded/entries_1000`: 38 ms |
| 10000 entries, evict 10% | not measured | `BenchmarkEvictSharded/entries_10000`: 280 ms |
| 1000 entries, within budget (no eviction) | `scan_within_budget/1000`: 30 ms | not measured |

The workloads are close but not identical: murklet's tree uses four variants per source
directory and the same shard count, and its timing includes its own bookkeeping. Read the
eviction row as an order of magnitude, not as a verdict.

## WebP effort

Lossless WebP effort was measured on the five-image corpus (800 px wide, Lanczos), encode time
and size per level. Encode time only, not the whole request; murklet's sizes are its full
output at 800 wide.

| Level | Encode time, 5 images (ms) | Size vs effort 6 | Size vs murklet |
| --- | --- | --- | --- |
| 0 | 8 to 19 | +2.7% to +17% | -15% to +1% |
| 2 (chosen) | 28 to 84 | +1.6% to +4.5% | -25% to -2% |
| 6 (was) | 64 to 188 | baseline | -23% to +0% (vs murklet) |
| 9 | 1530 to 10105 | -0.5% to -2% | not used |

Effort 2 is the default: about 2x faster than effort 6, smaller than murklet on all five files.
Effort 9 is far too slow for a request path. Changing the effort changes output bytes, so
`cache.RenderVersion` was bumped to `2` (ADR 0006): old WebP variants are cleared on startup.

Remaining gap: encode time is still above murklet's whole-request time on most files. Murklet's
WebP encoder is a different implementation, so this is not a like-for-like comparison.
