+++
title = "Capacity and limits"
description = "How the gates and byte budgets work, what 503 means, how to size them, and what the queue timeout does not cover."
weight = 3
+++

gorklet is bounded by design. When it is full, it says so with `503` and `Retry-After: 2`, instead
of queueing forever. That is the right behaviour for a proxy, and it means capacity planning is
about choosing the bounds.

## The gates

Each request passes through up to three gates. A full gate answers `503`.

| Gate | Config | Default | Bounds |
| --- | --- | --- | --- |
| Fetch | `max_concurrent_fetches` | 32 | Origin fetches in progress. |
| Transform | `max_concurrent_transforms` | 8 | CPU transforms in progress. |
| Pending | `max_pending_transforms` | 64 | Requests waiting for a transform slot. |

A request waits for a slot for up to `transform_queue_timeout_secs` (default 10). If it does not get
one, it gets `503`.

## The byte budgets

Two more limits cap memory across all requests:

| Budget | Config | Default | Charged |
| --- | --- | --- | --- |
| Source bytes | `max_in_flight_source_bytes` | 256 MiB | The raw bytes of every source in flight. |
| Decoded pixels | `max_in_flight_decoded_bytes` | 1 GiB | `(source + output) × 8` bytes per still image: the decoded source, the output and their working copies. Upscaling counts. |

For `animation_policy = "resize"`, the charge is `frames × (source + output) × 2` plus `3 × largest × 4`, where `largest` is the bigger of source and output. A large animation can use up the budget on its own.

## Sizing

A rough approach, to be checked against your own images:

1. **Transforms.** Start with `max_concurrent_transforms` close to the number of CPU cores you can
   give gorklet. Transforms are CPU-bound, so more than that only adds queueing.
2. **Memory.** A still image reserves `(source + output) × 8` bytes. For a 2400×2400 source resized to 800 px that is
   about 51 MB per request, so eight of them at once is about 410 MB, inside the 1 GiB default. A
   6000×4000 camera original reserves about 192 MB on its own. If your typical source is that size,
   raise `max_in_flight_decoded_bytes` to match the concurrency you want.
3. **Pending.** Leave `max_pending_transforms` modest. A long queue delays every request, and the
   client will retry anyway.
4. **Cache.** Size the disk for the working set, not for every variant. `max_total_bytes` makes the
   cache self-limiting.

## Benchmarks

On one Apple M1, a 1600×900 JPEG resized to 800 px took about 93 ms on gorklet (best observed,
Lanczos) and 27 ms on murklet. A lossless WebP case was about 6× slower. The resampler is pure Go
without SIMD, so resize is the expensive step. Full numbers, method and caveats are in
[benchmarks](/reference/benchmarks/).

## What the queue timeout does not cover

**`transform_queue_timeout_secs` bounds the wait for a slot. `transform_deadline_secs` (default 30)
bounds the transform once it has one.** The deadline is checked before decoding and before
rendering each image or animation frame. A single decode, resize or encode already running is not interrupted, so a very
large still can overrun by that one stage.

The consequences:

- A few expensive requests can take every transform slot for up to the deadline. Everything else
  waits up to 10 seconds and then gets `503`.
- The `transform` rejections in [metrics](/operations/observability/) rise, and the cause is
  invisible unless you look at the duration histogram.

Mitigations available today:

- Lower `max_animation_frames`.
- Keep `max_target_dimension` and `max_decoded_pixels` tight for public origins.
- Use presets and `presets_only` so clients cannot ask for arbitrary work.
- Put a CDN in front, so repeat requests never reach gorklet.

A request that exceeds the deadline gets `504`. Interrupting a stage in progress would need
cancellable decoders and encoders, which the current libraries do not offer.

## Defaults

The full table is in the [configuration reference](/reference/configuration/#limits).
