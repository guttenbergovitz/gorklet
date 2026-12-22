+++
title = "Caching"
description = "How variants are keyed and stored, how eviction and purge work, and what clears the cache on upgrade."
weight = 8
+++

gorklet keeps every variant it makes on disk. The same request later is a read, not a
transform, which is most of why the service is fast enough.

## Keys

Each request is reduced to a canonical form: the source, the output format and every parameter
that changes the pixels, in a fixed order. The canonical form is hashed with BLAKE3. Two
requests with the same canonical form share an entry, whatever order their parameters came in.

The key format is murklet's, so a cache directory is laid out the same way:

```
<dir>/<shard>/<source digest>/<variant digest>.<ext>
```

The shard is the first two hex characters of the source digest, which keeps directories small.

Presets are resolved before the key is built, so `preset=thumb` and the same parameters spelled
out share an entry.

## Writes are safe

A variant is written to a temporary file, flushed to disk, renamed into place and the directory
is synced. A crash in the middle leaves either the old state or the new one, never a half-written
file served as a HIT.

If the write fails, the request still succeeds. The error is counted in `gorklet_cache_errors_total`
and logged. The client gets the image either way; the next identical request just does the work
again.

## Concurrent requests

Identical requests that arrive while one is in progress wait for it, and share the result. Only
one transform runs. The others report `X-Cache: HIT`, because they did not do the work.

## Size and age

| Key | Default | Meaning |
| --- | --- | --- |
| `max_entry_bytes` | 52428800 (50 MiB) | A single variant larger than this is not stored. The request still succeeds; the refusal is logged. |
| `max_total_bytes` | unset | Optional disk budget. The oldest entries are evicted to stay under it. |
| `ttl_secs` | unset | Optional lifetime. Expired entries are ignored on read and removed by sweeps. |
| `sweep_interval_secs` | 300 | How often the sweep runs, when a budget or TTL is set. |

Leave both `max_total_bytes` and `ttl_secs` unset if you manage the disk another way, for
example with a cron job or a volume that is recreated.

## Purge

Remove one source, with all its variants:

```bash
curl -X POST -H "X-Cache-Cleanup-Token: $TOKEN" \
  'http://gorklet:9876/cache/purge?url=photos/cat.jpg'
```

Purge is safe under load. A variant being written while the purge runs is not stored, so a purge
cannot be undone by a request that started before it.

Clear everything:

```bash
curl -X POST -H "X-Cache-Cleanup-Token: $TOKEN" http://gorklet:9876/cache/cleanup
```

Both endpoints need `cleanup_token` (or `GORKLET_CLEANUP_TOKEN`). Without a token configured,
they are closed.

## What clears the cache automatically

gorklet stores two markers in the cache directory and clears the cache at startup when either
changes:

- **Render version.** `.gorklet-render` records the implementation version and the animation
  policy. A new gorklet version that changes output bytes or pixels bumps it, so no stale variant
  is served. Changing `animation_policy` clears the cache once.
- **Watermark digests.** `.gorklet-watermarks` records a digest for every watermark file. Variants
  do not record which watermark they used, so replacing a file clears the whole cache. It is
  blunt, and deliberate.

Upgrading from one version to another therefore usually means one cold cache. Plan for the extra
origin load, or warm the cache with your most common URLs before the switch.

## Do not share with murklet

A cache directory must not be shared between gorklet and murklet. The render marker is how gorklet
recognises its own files, and a missing marker counts as foreign content and is cleared.
