# 0003. Compatibility contract and how it is measured

## Status

Accepted

## Context

"Compatible with murklet" is only useful if it can be checked. Some parts must match exactly (what a URL means, how a cache entry is named, which requests are denied). Others cannot match exactly (encoded bytes, resampled pixels).

## Decision

Exact (checked by golden tests against `murklet explain`, `internal/plan/testdata/murklet_golden.tsv`):

- The canonical representation of a transform (`v1|f=|q=|w=|h=|flt=|fit=|g=|rot=|bg=|flip=|…`).
- The cache key: BLAKE3 over length-prefixed origin id, source key and canonical form; source digest from `src:v1`; shard = first two hex characters of the source digest; file name `<digest>.<ext>`, with `jpeg` stored as `jpg`.
- Allow/deny decisions for the query forms in the golden file.

Checked live by `tools/compat` (both servers on the same corpus):

- HTTP status, Content-Type, Cache-Control, Vary, X-Cache.
- Output dimensions.
- PSNR after decoding both outputs with one decoder. Tolerance is a judgment; a difference is reported, not failed, unless dimensions or statuses differ.

Not compatible by design: encoded bytes, ETag values (the hash is of the bytes, which differ), and pixel-exact resampling (ADR 0002).

## Consequences

- The golden file must be regenerated with murklet when the canonical form changes, and the change is reviewed as a contract change.
- Known deviations are listed in PLAN.md and tracked as beads issues, not left implicit.
