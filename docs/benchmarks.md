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

| Case | murklet (Criterion, median) | gorklet (`BenchmarkTransform1600x900To800w`, median of 3) | ratio |
| --- | --- | --- | --- |
| JPEG, Lanczos | 27.1 ms | 59.4 ms | 2.2× |
| JPEG, linear | 21.6 ms | 53.9 ms | 2.5× |
| WebP (lossless), Lanczos | 20.9 ms | 144.7 ms | 6.9× |

Where gorklet's WebP time goes (CPU profile, WebP case): about half in go-webp's lossless
encoder at effort level 6, about 17% in `imaging` resampling, about 7% in JPEG decoding.
The WebP gap is an encoder choice (effort level and encoder), not the resampler. Murklet's
WebP encoder is a different implementation, so output sizes differ as well.

## Cache eviction

| Case | murklet | gorklet |
| --- | --- | --- |
| 1000 entries, evict 10% | `sort_and_evict_10pct/1000`: 129 ms | `BenchmarkEvictSharded/entries_1000`: 38 ms |
| 10000 entries, evict 10% | not measured | `BenchmarkEvictSharded/entries_10000`: 280 ms |
| 1000 entries, within budget (no eviction) | `scan_within_budget/1000`: 30 ms | not measured |

The workloads are close but not identical: murklet's tree uses four variants per source
directory and the same shard count, and its timing includes its own bookkeeping. Read the
eviction row as an order of magnitude, not as a verdict.

## Known gap

WebP encoding is the largest difference (about 7×). Options, not yet evaluated: lower
encoder effort, or a faster encoder preset. Either changes output size. Tracked as a beads issue.
